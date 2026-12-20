package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/botclient"
	"github.com/v3danth/free-chat/internal/user"
)

func TestPresenceMerge(t *testing.T) {
	tests := []struct{ first, next, want string }{
		{"join", "update", "join"}, // listeners never heard of the join
		{"join", "leave", "leave"},
		{"update", "update", "update"},
		{"update", "leave", "leave"},
		{"leave", "join", "join"}, // a reconnect within the batch
	}
	for _, tt := range tests {
		got := presenceChange{event: tt.first}.merged(presenceChange{event: tt.next})
		if got.event != tt.want {
			t.Errorf("%s then %s = %s, want %s", tt.first, tt.next, got.event, tt.want)
		}
	}
}

// bareClient is a socketless client of uid who has blocked no one.
func bareClient(uid uint64) *Client {
	return queuedClient(user.User{ID: uid}, map[uint64]struct{}{})
}

// batchHub is a hub with listeners online and batching on, without sockets.
func batchHub(t *testing.T, ids ...uint64) (*Hub, map[uint64]*Client) {
	t.Helper()
	h := NewHub(Deps{PresenceEvery: time.Hour}, nil, nil)
	clients := make(map[uint64]*Client, len(ids))
	for _, uid := range ids {
		c := bareClient(uid)
		h.clients[uid] = c
		clients[uid] = c
	}
	return h, clients
}

// testCard is a card with only an id and a name, as the wire carries it.
func testCard(id uint64, name string) []byte {
	return compactCard(user.Card{ID: id, Name: name})
}

// queued returns the presence lines waiting for c, frame by frame.
func queued(t *testing.T, c *Client) [][]map[string]any {
	t.Helper()
	var out [][]map[string]any
	for {
		select {
		case frame := <-c.send:
			var lines []map[string]any
			raws, err := botclient.Frames(frame)
			if err != nil {
				t.Fatalf("frames %x: %v", frame, err)
			}
			for _, raw := range raws {
				ev, err := decodeFrame(raw)
				if err != nil {
					t.Fatalf("frame %s: %v", raw, err)
				}
				lines = append(lines, ev)
			}
			out = append(out, lines)
		default:
			return out
		}
	}
}

// eventsOf lists a frame's lines as "event:user".
func eventsOf(frame []map[string]any) []string {
	out := make([]string, 0, len(frame))
	for _, ev := range frame {
		out = append(out, fmt.Sprintf("%s:%d", ev["event"], uint64(ev["user_id"].(float64))))
	}
	return out
}

func TestFlushPresenceSendsOneFramePerListener(t *testing.T) {
	h, cs := batchHub(t, 1, 2)
	for _, uid := range []uint64{10, 11} {
		cs[uid] = bareClient(uid)
	}
	h.announce(cs[10], "join", testCard(10, "old"))
	h.announce(cs[11], "join", testCard(11, ""))
	h.announce(cs[10], "update", testCard(10, "new"))
	h.announce(cs[11], "leave", nil)
	if got := queued(t, cs[1]); len(got) != 0 {
		t.Fatalf("sent before the batch: %v", got)
	}

	h.flushPresence()
	for _, uid := range []uint64{1, 2} {
		frames := queued(t, cs[uid])
		if len(frames) != 1 {
			t.Fatalf("listener %d got %d frames, want 1", uid, len(frames))
		}
		if got, want := strings.Join(eventsOf(frames[0]), " "), "join:10 leave:11"; got != want {
			t.Errorf("listener %d heard %q, want %q", uid, got, want)
		}
		if name := frames[0][0]["user"].(map[string]any)["name"]; name != "new" {
			t.Errorf("join carries card %v, want the edited one", name)
		}
	}

	h.flushPresence()
	if got := queued(t, cs[1]); len(got) != 0 {
		t.Errorf("an empty batch sent %v", got)
	}
}

func TestFlushPresenceHidesBlockedPeople(t *testing.T) {
	h, cs := batchHub(t, 1, 2, 3)
	x := queuedClient(user.User{ID: 10}, map[uint64]struct{}{2: {}}) // x blocked 2
	y := bareClient(11)
	cs[3].blocked[11] = struct{}{} // 3 blocked y
	h.announce(x, "join", testCard(10, ""))
	h.announce(y, "join", testCard(11, ""))
	h.flushPresence()

	want := map[uint64]string{1: "join:10 join:11", 2: "join:11", 3: "join:10"}
	for uid, w := range want {
		frames := queued(t, cs[uid])
		if len(frames) != 1 {
			t.Fatalf("listener %d got %d frames, want 1", uid, len(frames))
		}
		if got := strings.Join(eventsOf(frames[0]), " "); got != w {
			t.Errorf("listener %d heard %q, want %q", uid, got, w)
		}
	}
}

func TestIntroduceSendsAWaitingJoinFirst(t *testing.T) {
	h, cs := batchHub(t, 1)
	x := bareClient(10)
	h.introduceLocked(x, cs[1])
	if got := queued(t, cs[1]); len(got) != 0 {
		t.Fatalf("introduced someone with no waiting join: %v", got)
	}

	h.announce(x, "join", testCard(10, ""))
	h.introduceLocked(x, cs[1])
	frames := queued(t, cs[1])
	if len(frames) != 1 || strings.Join(eventsOf(frames[0]), " ") != "join:10" {
		t.Fatalf("introduction = %v, want join:10", frames)
	}
}

func TestARoomHearsOfANewcomerBeforeTheirFirstLine(t *testing.T) {
	h, cs := batchHub(t, 1, 2)
	x := bareClient(10)
	cs[2].blocked[10] = struct{}{} // 2 blocked x: no line, so no introduction
	x.blocked[2] = struct{}{}
	r := &room{members: map[*Client]struct{}{cs[1]: {}, cs[2]: {}, x: {}}}

	h.introduceRoomLocked(x, r)
	if got := queued(t, cs[1]); len(got) != 0 {
		t.Fatalf("introduced someone with no waiting join: %v", got)
	}

	h.announce(x, "join", testCard(10, ""))
	h.introduceRoomLocked(x, r)
	frames := queued(t, cs[1])
	if len(frames) != 1 || strings.Join(eventsOf(frames[0]), " ") != "join:10" {
		t.Fatalf("the room heard %v, want join:10", frames)
	}
	if got := queued(t, cs[2]); len(got) != 0 {
		t.Fatalf("someone who blocked the newcomer heard of them: %v", got)
	}

	h.flushPresence()
	queued(t, cs[1])
	h.introduceRoomLocked(x, r)
	if got := queued(t, cs[1]); len(got) != 0 {
		t.Fatalf("a join that already went out was sent again: %v", got)
	}
}

// drainSent empties every listener's queue and returns the bytes it held:
// what a flush puts on the wire before compression.
func drainSent(clients map[uint64]*Client) int {
	n := 0
	for _, c := range clients {
		for len(c.send) > 0 {
			n += len(<-c.send)
		}
	}
	return n
}

// flushSizes are the crowds the flush benchmarks run at. 16,000 is today's
// capacity on one core with a 2 GB box, and 8,900 was the capacity before
// the load test retried and the garbage collector was tuned
// (docs/perf/README.md).
var flushSizes = []int{1000, 5000, 8900, 16000}

// flushJoiners is how many people arrive in one batch in the flush
// benchmarks: a second of the soak test's ramp.
const flushJoiners = 50

// BenchmarkFlushPresence is one batch of 50 joins (a second of the soak
// test's ramp) sent to everyone online. sent-B/op is the bytes queued to
// all listeners by one flush.
func BenchmarkFlushPresence(b *testing.B) {
	for _, online := range flushSizes {
		b.Run(fmt.Sprintf("online=%d", online), func(b *testing.B) {
			h := NewHub(Deps{PresenceEvery: time.Hour}, nil, nil)
			for uid := range uint64(online) {
				h.clients[uid] = bareClient(uid)
			}
			joiners := make([]*Client, flushJoiners)
			for i := range joiners {
				joiners[i] = bareClient(uint64(online + i))
			}
			card := compactCard(user.Card{ID: 1, Name: "night_owl", Gender: user.GenderFemale, Age: 24, Tags: []string{"music"}})
			sent := 0
			b.ReportAllocs()
			for b.Loop() {
				for _, j := range joiners {
					h.announce(j, "join", card)
				}
				h.flushPresence()
				b.StopTimer()
				sent += drainSent(h.clients)
				b.StartTimer()
			}
			b.ReportMetric(float64(sent)/float64(b.N), "sent-B/op")
		})
	}
}

// BenchmarkFlushRoomPeople is what the same batch of 50 joins adds for
// room_people (roompeople.go): each joiner's list of each room it joins,
// then the flush that tells every room who came in. Everyone online is
// from one country, so one room holds them all (a launch in one market,
// the worst case), split over 20 city rooms, with two of 40 tags each.
// User ids have seven digits, as after a million sign-ups. Here, as on the
// goroutine path, each listener gets its own copy; on the shared sender
// each room's message is one publish. sent-B/op is the bytes queued to
// everyone by one batch.
func BenchmarkFlushRoomPeople(b *testing.B) {
	const cities, tags, firstID = 20, 40, 1_000_000
	for _, online := range flushSizes {
		b.Run(fmt.Sprintf("online=%d", online), func(b *testing.B) {
			h := NewHub(Deps{PresenceEvery: time.Hour}, nil, nil)
			country := roomOf(h, 2, "IN")
			cityRooms, tagRooms := make([]*room, cities), make([]*room, tags)
			for i := range cityRooms {
				cityRooms[i] = roomOf(h, uint64(100+i), fmt.Sprintf("IN/city%d", i))
			}
			for i := range tagRooms {
				tagRooms[i] = roomOf(h, uint64(200+i), fmt.Sprintf("#tag%d", i))
			}
			roomsOf := func(uid uint64) []*room {
				return []*room{country, cityRooms[uid%cities], tagRooms[uid%tags], tagRooms[(uid+1)%tags]}
			}
			everyone := make(map[uint64]*Client, online+flushJoiners)
			for uid := uint64(firstID); uid < firstID+uint64(online); uid++ {
				c := bareClient(uid)
				everyone[uid] = c
				for _, r := range roomsOf(uid) {
					r.members[c] = struct{}{}
				}
			}
			joiners := make([]*Client, flushJoiners)
			joinerRooms := make([][]*room, flushJoiners)
			for i := range joiners {
				uid := uint64(firstID + online + i)
				joiners[i], joinerRooms[i] = bareClient(uid), roomsOf(uid)
				everyone[uid] = joiners[i]
			}
			sent := 0
			b.ReportAllocs()
			for b.Loop() {
				for i, j := range joiners {
					for _, r := range joinerRooms[i] {
						h.mu.Lock()
						r.members[j] = struct{}{}
						h.sendRoomPeopleLocked(j, r)
						h.noteRoomChangeLocked(r, j, true)
						h.mu.Unlock()
					}
				}
				h.flushRoomPeople()
				b.StopTimer()
				for i, j := range joiners {
					for _, r := range joinerRooms[i] {
						delete(r.members, j)
					}
				}
				sent += drainSent(everyone)
				b.StartTimer()
			}
			b.ReportMetric(float64(sent)/float64(b.N), "sent-B/op")
		})
	}
}

// queuedClient is a client on the goroutine path, as a socket the shared
// sender could not take: tests read what it was sent from c.send.
func queuedClient(u user.User, blocked map[uint64]struct{}) *Client {
	c := newClient(u, blocked, nil, nil, "")
	c.queueOwnFrames()
	return c
}

// A join on the shared sender's path must not make the goroutine path's
// queue as well (finding F156).
func TestNewClientMakesNoQueueOfItsOwn(t *testing.T) {
	c := newClient(user.User{ID: 1}, nil, nil, nil, "")
	if c.send != nil || c.hurry != nil {
		t.Fatal("newClient made a send queue; only queueOwnFrames may")
	}
	c.queueOwnFrames()
	if cap(c.send) != sendBuffer {
		t.Fatalf("own queue holds %d frames, want %d", cap(c.send), sendBuffer)
	}
}
