package chat

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
)

var delhi = geo.Place{Country: "IN", CountryName: "India", City: "Delhi"}

// roomPeopleOf reads p's frames until a room_people message about room
// rid and returns it. It fails on one about the main room: everyone online
// is in it, so it has no list.
func roomPeopleOf(p *peer, rid uint64) map[string]any {
	p.t.Helper()
	for {
		f := p.next("room_people")
		if f["type"] != "room_people" {
			continue
		}
		if f["room_id"] == float64(rooms.Main) {
			p.t.Fatalf("a room_people message for the main room: %v", f)
		}
		if f["room_id"] == float64(rid) {
			return f
		}
	}
}

// fullListOf reads p's frames until the full list of room rid.
func fullListOf(p *peer, rid uint64) []uint64 {
	p.t.Helper()
	for {
		if f := roomPeopleOf(p, rid); f["ids"] != nil {
			return idsIn(f, "ids")
		}
	}
}

// awaitRoomChange reads p's frames until a room_people message about room
// rid whose key ("in" or "out") lists uid.
func awaitRoomChange(p *peer, rid uint64, key string, uid uint64) {
	p.t.Helper()
	for {
		if slices.Contains(idsIn(roomPeopleOf(p, rid), key), uid) {
			return
		}
	}
}

// idsIn is the user ids under key in a room_people message, sorted.
func idsIn(f map[string]any, key string) []uint64 {
	list, _ := f[key].([]any)
	ids := make([]uint64, 0, len(list))
	for _, v := range list {
		ids = append(ids, uint64(v.(float64)))
	}
	slices.Sort(ids)
	return ids
}

// sortedIDs is ids in order, to compare with idsIn.
func sortedIDs(ids ...uint64) []uint64 {
	slices.Sort(ids)
	return ids
}

// framesUntilLine reads p's frames up to and including the room line with
// content, and returns them.
func framesUntilLine(p *peer, content string) []map[string]any {
	p.t.Helper()
	var seen []map[string]any
	for {
		f := p.next("the line " + content)
		seen = append(seen, f)
		if f["type"] == "chat" && f["content"] == content {
			return seen
		}
	}
}

// namesInRoomPeople reports whether any room_people message in frames
// names uid.
func namesInRoomPeople(frames []map[string]any, uid uint64) bool {
	for _, f := range frames {
		if f["type"] != "room_people" {
			continue
		}
		for _, key := range []string{"ids", "in", "out"} {
			if slices.Contains(idsIn(f, key), uid) {
				return true
			}
		}
	}
	return false
}

// Only the people in a room learn who is in it: a full list on joining,
// then who comes and goes. Someone outside hears nothing, and the main
// room, which is everyone online, has no list.
func TestRoomPeopleGoOnlyToThePeopleInTheRoom(t *testing.T) {
	h, _, store := placeHarness(t)
	asha := h.joinTags("asha", []string{"music"})
	music := store.opened["#music"]
	if got := fullListOf(asha, music); !slices.Equal(got, []uint64{asha.id}) {
		t.Fatalf("asha's list of #music = %v, want only her", got)
	}
	ravi := h.joinTags("ravi", []string{"music"})
	kiran := h.join("kiran")
	if got := fullListOf(ravi, music); !slices.Equal(got, sortedIDs(asha.id, ravi.id)) {
		t.Fatalf("ravi's list of #music = %v, want asha and ravi", got)
	}
	awaitRoomChange(asha, music, "in", ravi.id)
	awaitRoomChange(ravi, music, "in", ravi.id) // his own arrival comes to him too

	ravi.send(map[string]any{"type": "leave", "room_id": music})
	awaitRoomChange(asha, music, "out", ravi.id)
	asha.send(map[string]any{"type": "chat", "room_id": rooms.Main, "content": "anyone for jazz?"})
	for _, f := range framesUntilLine(kiran, "anyone for jazz?") {
		if f["type"] == "room_people" {
			t.Fatalf("kiran, in no tag room, got %v", f)
		}
	}
	for _, f := range framesUntilLine(ravi, "anyone for jazz?") {
		if f["type"] == "room_people" && f["room_id"] == float64(music) {
			t.Fatalf("ravi heard about #music after leaving it: %v", f)
		}
	}
}

// People on either side of a block never see each other in a room's list
// or its changes, while everyone else does; lifting the block brings each
// back in the rooms they share.
func TestRoomPeopleHideBlockedPeople(t *testing.T) {
	h, _, store := placeHarness(t)
	asha := h.joinTags("asha", []string{"music"})
	ravi := h.joinTags("ravi", []string{"music"})
	mira := h.joinTags("mira", []string{"music"})
	music := store.opened["#music"]
	awaitRoomChange(asha, music, "in", mira.id)

	asha.send(map[string]any{"type": "block", "user_id": ravi.id})
	for {
		if ev := ravi.expect("presence"); ev["event"] == "leave" && ev["user_id"] == float64(asha.id) {
			break
		}
	}

	ravi.send(map[string]any{"type": "leave", "room_id": music})
	awaitRoomChange(mira, music, "out", ravi.id)
	ravi.send(map[string]any{"type": "join", "room_id": music})
	if got := fullListOf(ravi, music); !slices.Equal(got, sortedIDs(ravi.id, mira.id)) {
		t.Fatalf("ravi's list of #music = %v: asha blocked him, so she must not be on it", got)
	}
	awaitRoomChange(mira, music, "in", ravi.id)
	asha.send(map[string]any{"type": "leave", "room_id": music})
	asha.send(map[string]any{"type": "join", "room_id": music})
	awaitRoomChange(mira, music, "in", asha.id)
	mira.send(map[string]any{"type": "chat", "room_id": music, "content": "who is still here?"})
	frames := framesUntilLine(asha, "who is still here?")
	if namesInRoomPeople(frames, ravi.id) {
		t.Fatalf("asha heard about ravi, whom she blocked: %v", frames)
	}
	if !namesInRoomPeople(frames, mira.id) {
		t.Fatalf("asha's new list of #music left mira out: %v", frames)
	}

	asha.send(map[string]any{"type": "unblock", "user_id": ravi.id})
	awaitRoomChange(asha, music, "in", ravi.id)
	awaitRoomChange(ravi, music, "in", asha.id)
}

// roomOf makes a live room with id and place on h, for tests that drive
// the hub without sockets.
func roomOf(h *Hub, id uint64, place string) *room {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.addRoomLocked(rooms.Room{ID: id, Name: place, Place: place})
	return h.rooms[id]
}

// changesIn is a room_people message's room and its in and out ids.
type changesIn struct {
	room    uint64
	in, out []uint64
}

func changesOf(f map[string]any) changesIn {
	return changesIn{room: uint64(f["room_id"].(float64)), in: idsIn(f, "in"), out: idsIn(f, "out")}
}

// Within one batch the later change about a person wins, and each room
// that changed gets one message.
func TestFlushRoomPeopleMerges(t *testing.T) {
	h, cs := batchHub(t, 1)
	listener := cs[1]
	music, chess := roomOf(h, 7, "#music"), roomOf(h, 8, "#chess")
	music.members[listener], chess.members[listener] = struct{}{}, struct{}{}
	x, y := bareClient(10), bareClient(11)
	h.mu.Lock()
	h.noteRoomChangeLocked(music, x, false)
	h.noteRoomChangeLocked(music, x, true) // a reconnect: one in
	h.noteRoomChangeLocked(music, y, true)
	h.noteRoomChangeLocked(music, y, false) // came and went: one out
	h.noteRoomChangeLocked(chess, x, true)
	h.mu.Unlock()
	if got := queued(t, listener); len(got) != 0 {
		t.Fatalf("sent before the flush: %v", got)
	}

	h.flushRoomPeople()
	frames := queued(t, listener)
	if len(frames) != 2 {
		t.Fatalf("got %d messages, want one per room: %v", len(frames), frames)
	}
	got := []changesIn{changesOf(frames[0][0]), changesOf(frames[1][0])}
	slices.SortFunc(got, func(a, b changesIn) int { return cmp.Compare(a.room, b.room) })
	want := []changesIn{{room: 7, in: []uint64{10}, out: []uint64{11}}, {room: 8, in: []uint64{10}, out: []uint64{}}}
	for i := range want {
		if got[i].room != want[i].room || !slices.Equal(got[i].in, want[i].in) || !slices.Equal(got[i].out, want[i].out) {
			t.Errorf("message %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	h.flushRoomPeople()
	if got := queued(t, listener); len(got) != 0 {
		t.Errorf("an empty flush sent %v", got)
	}
}

// A change about someone with blocks goes alone and skips both sides of
// their blocks; the rest of the room's changes still go in one message.
func TestFlushRoomPeopleSkipsBothSidesOfABlock(t *testing.T) {
	h, cs := batchHub(t, 1, 2)
	music := roomOf(h, 7, "#music")
	music.members[cs[1]], music.members[cs[2]] = struct{}{}, struct{}{}
	x := newClient(user.User{ID: 10}, map[uint64]struct{}{1: {}}, nil, nil, "") // 1 and x block each other
	cs[1].blocked[10] = struct{}{}
	y := bareClient(11)
	h.mu.Lock()
	h.noteRoomChangeLocked(music, x, true)
	h.noteRoomChangeLocked(music, y, true)
	h.mu.Unlock()
	h.flushRoomPeople()

	want := map[uint64][]string{1: {"in:11"}, 2: {"in:10", "in:11"}}
	for uid, w := range want {
		var heard []string
		for _, frame := range queued(t, cs[uid]) {
			for _, id := range changesOf(frame[0]).in {
				heard = append(heard, fmt.Sprintf("in:%d", id))
			}
		}
		slices.Sort(heard)
		if !slices.Equal(heard, w) {
			t.Errorf("listener %d heard %v, want %v", uid, heard, w)
		}
	}
}

// The list a joiner gets is built once and shared until the room's next
// flush; what changed meanwhile comes with that flush. Someone with blocks
// gets their own copy.
func TestRoomPeopleListIsSharedUntilTheNextFlush(t *testing.T) {
	h, cs := batchHub(t, 1)
	music := roomOf(h, 7, "#music")
	music.members[cs[1]] = struct{}{}
	joiner := func(uid uint64, blocked map[uint64]struct{}) *Client {
		c := newClient(user.User{ID: uid}, blocked, nil, nil, "")
		c.tagRooms = []tagRoom{{id: 7, key: "#music"}}
		h.clients[uid] = c // only a person's current socket may join
		if err := h.join(c, 7); err != nil {
			t.Fatal(err)
		}
		return c
	}
	listOf := func(c *Client) []uint64 {
		t.Helper()
		for _, frame := range queued(t, c) {
			if f := frame[0]; f["type"] == "room_people" && f["ids"] != nil {
				return idsIn(f, "ids")
			}
		}
		t.Fatalf("%d got no list", c.id())
		return nil
	}

	a := joiner(10, map[uint64]struct{}{})
	b := joiner(11, map[uint64]struct{}{})
	if got := listOf(a); !slices.Equal(got, []uint64{1, 10}) {
		t.Fatalf("a's list = %v", got)
	}
	if got := listOf(b); !slices.Equal(got, []uint64{1, 10}) {
		t.Fatalf("b's list = %v, want a's shared one (b comes with the flush)", got)
	}
	h.flushRoomPeople()
	if got := changesOf(queued(t, b)[0][0]).in; !slices.Equal(got, []uint64{10, 11}) {
		t.Fatalf("b's flush brought in %v, want 10 and 11", got)
	}
	c := joiner(12, map[uint64]struct{}{})
	if got := listOf(c); !slices.Equal(got, []uint64{1, 10, 11, 12}) {
		t.Fatalf("after the flush the list = %v, want a new one with everyone", got)
	}
	cs[1].blocked[13] = struct{}{}
	d := joiner(13, map[uint64]struct{}{1: {}})
	if got := listOf(d); !slices.Equal(got, []uint64{10, 11, 12, 13}) {
		t.Fatalf("d, who blocks 1, got %v", got)
	}
}

// A socket the same person has replaced cannot join a room. serveWS
// registers a socket, then puts it in its rooms; when a second socket
// registers in between (two tabs restored at once), the first one's joins
// come after it was replaced. Let in, the closed socket sat in the room,
// and its unregister told everyone there that the person went out, while
// their live socket was still in it.
func TestReplacedSocketCannotJoin(t *testing.T) {
	h := benchHub()
	h.PresenceEvery = time.Hour // the changes wait for one flush, as in a server
	music := roomOf(h, 7, "#music")
	listener := bareClient(1)
	music.members[listener] = struct{}{}
	socketOf := func(uid uint64) *Client {
		c := bareClient(uid)
		c.tagRooms = []tagRoom{{id: 7, key: "#music"}}
		return c
	}
	first, second := socketOf(10), socketOf(10)
	h.register(first)
	h.register(second)
	if err := h.join(second, 7); err != nil {
		t.Fatal(err)
	}
	if err := h.join(first, 7); !errors.Is(err, errNoRoom) {
		t.Errorf("the replaced socket's join = %v, want %v", err, errNoRoom)
	}
	h.unregister(first)
	h.flushRoomPeople()
	frames := queued(t, listener)
	if len(frames) != 1 {
		t.Fatalf("the room got %d messages, want one: %v", len(frames), frames)
	}
	if got := changesOf(frames[0][0]); !slices.Equal(got.in, []uint64{10}) || len(got.out) != 0 {
		t.Fatalf("the room heard in %v, out %v; want 10 in, where the live socket is", got.in, got.out)
	}
}

// A place or tag room is only for the people from there or with that
// tag: a join by id for someone else's answers as if it did not exist,
// and is not remembered for the next visit.
func TestJoinRefusesSomeoneElsesPlaceRoom(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.joinTags("asha", []string{"cricket"})
	*where = delhi
	ravi := h.join("ravi")
	city, cricket := store.opened["IN/Mumbai"], store.opened["#cricket"]
	for _, rid := range []uint64{city, cricket} {
		ravi.send(map[string]any{"type": "join", "room_id": rid})
		ravi.expectError("NOT_FOUND")
	}
	asha.send(map[string]any{"type": "chat", "room_id": city, "content": "anyone in Bandra?"})
	asha.send(map[string]any{"type": "chat", "room_id": store.opened["IN"], "content": "hello India"})
	if got := ravi.expect("chat"); got["content"] != "hello India" {
		t.Fatalf("ravi got %v; the refused join let a Mumbai line through", got)
	}
	in := helloOf(ravi)["in"].([]any)
	for _, rid := range []uint64{city, cricket} {
		if slices.Contains(in, any(float64(rid))) {
			t.Fatalf("hello in = %v: a refused join was remembered", in)
		}
	}
}

// A room joined on an earlier visit is left out of the next one when it
// is no longer the person's: another city's room, or another tag's.
func TestStartRoomsKeepOnlyRoomsOneMayPick(t *testing.T) {
	h := &Hub{choices: map[uint64]roomChoice{42: {joined: []uint64{5, 7, 8}}}, rooms: map[uint64]*room{
		rooms.Main: {id: rooms.Main}, 5: {id: 5, place: "IN/Delhi"}, 6: {id: 6, place: "IN"},
		7: {id: 7, place: "#chess"}, 8: {id: 8}, 9: {id: 9, place: "#music"},
	}}
	c := &Client{uid: 42, places: []uint64{6}, tagRooms: []tagRoom{{id: 9, key: "#music"}}}
	if got := h.startRoomsLocked(c); !slices.Equal(got, []uint64{rooms.Main, 6, 9, 8}) {
		t.Fatalf("start rooms = %v, want main, own (6, 9) and the admins' room 8", got)
	}
}

// A leave for a room one is not in changes nothing. It used to restart an
// empty place room's idle time, so a script could keep any room open.
func TestLeavingARoomOneIsNotInChangesNothing(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	city := store.opened["IN/Mumbai"]
	h.drop(asha)
	long := time.Now().Add(-time.Hour)
	h.hub.mu.Lock()
	h.hub.rooms[city].emptySince = long
	h.hub.mu.Unlock()

	*where = delhi
	ravi := h.join("ravi")
	for range 3 {
		ravi.expect("history") // main, Delhi and India
	}
	leaveRoom(ravi, city)
	h.hub.mu.RLock()
	since := h.hub.rooms[city].emptySince
	h.hub.mu.RUnlock()
	if !since.Equal(long) {
		t.Fatalf("emptySince moved from %v to %v", long, since)
	}
}

// Every room_people message is valid JSON and is allocated at its exact
// size, so the country room's list never grows and copies itself.
func TestRoomPeopleFramesAreExact(t *testing.T) {
	big := make([]uint64, 1000)
	for i := range big {
		big[i] = uint64(i) * 997
	}
	frames := [][]byte{
		roomPeopleFrame(7, nil), roomPeopleFrame(7, []uint64{1}), roomPeopleFrame(1<<63, big),
		roomChangesFrame(7, []uint64{1, 22}, nil), roomChangesFrame(7, nil, []uint64{333}),
		roomChangesFrame(7, []uint64{1}, []uint64{2, 18446744073709551615}), oneChangeFrame(9, 4, false),
	}
	for _, f := range frames {
		var v map[string]any
		if err := json.Unmarshal(f, &v); err != nil || v["type"] != "room_people" {
			t.Errorf("%s: %v", f, err)
		}
		if len(f) != cap(f) {
			t.Errorf("%s: %d bytes in a buffer of %d", f, len(f), cap(f))
		}
	}
	if got := string(roomPeopleFrame(7, nil)); got != `{"type":"room_people","room_id":7,"ids":[]}` {
		t.Errorf("an empty list = %s", got)
	}
	if got := string(roomChangesFrame(7, []uint64{1, 22}, []uint64{3})); got != `{"type":"room_people","room_id":7,"in":[1,22],"out":[3]}` {
		t.Errorf("changes = %s", got)
	}
}
