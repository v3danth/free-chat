package chat

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
)

// The hub is the server's hot path: every room line fans out to everyone
// in the room and every arrival sends the newcomer the whole room. These
// benchmarks run the real hub with socketless clients whose queues are
// drained, so they measure the hub alone.

type discardWriter struct{}

func (discardWriter) Enqueue(message.Message) bool { return true }

type nopPresence struct{}

func (nopPresence) Touch(context.Context, uint64) error { return nil }

func benchHub() *Hub {
	return NewHub(Deps{
		Writer: discardWriter{}, IDs: &id.Generator{}, Media: ownImages{}, Users: nopPresence{},
		Blocks:       &memBlocks{pairs: map[[2]uint64]bool{}},
		Limiter:      ratelimit.New(ratelimit.Config{Rate: 1 << 30, Window: time.Minute}),
		KnockLimiter: ratelimit.New(ratelimit.Config{Rate: 1 << 30, Window: time.Minute}),
		Filter:       filter.NewLive(filter.New(100, []filter.Rule{{Word: "darn", Action: filter.Mask}})),
		HistoryLimit: 20, Letters: &memLetters{}, LetterDelay: time.Hour,
	}, []rooms.Room{{ID: rooms.Main, Slug: "main", Name: "Main Room"}}, nil)
}

// benchClient registers a socketless client in room 1 and drains its queue
// until stop is closed, as a fast reader would.
func benchClient(b *testing.B, h *Hub, uid uint64, stop <-chan struct{}) *Client {
	b.Helper()
	u := user.User{ID: uid, Kind: user.KindGuest, Role: user.RoleUser,
		Profile:  user.Profile{Name: fmt.Sprintf("person %d", uid), Gender: user.GenderOther, Age: 30, Tags: []string{"just talk"}},
		Settings: user.Settings{KnocksFrom: user.KnocksAnyone}}
	c := queuedClient(u, map[uint64]struct{}{})
	go func() {
		for {
			select {
			case _, ok := <-c.send:
				if !ok {
					return
				}
			case <-stop:
				return
			}
		}
	}()
	h.register(c)
	if err := h.join(c, 1); err != nil {
		b.Fatal(err)
	}
	return c
}

func fillRoom(b *testing.B, h *Hub, n int, stop <-chan struct{}) []*Client {
	b.Helper()
	clients := make([]*Client, 0, n)
	for i := range n {
		clients = append(clients, benchClient(b, h, uint64(i+1), stop))
	}
	return clients
}

// wordLines are n room lines in room 1 that differ in a word, from
// format with one %s. Lines that differ only in a number are one line to
// the repeat check (lineShape), which mutes the sender within a few.
func wordLines(format string, n int) []roomSendCmd {
	cmds := make([]roomSendCmd, n)
	for i := range cmds {
		word := string([]byte{'a' + byte(i%26), 'a' + byte(i/26%26)})
		cmds[i] = roomSendCmd{room: 1, content: fmt.Sprintf(format, word)}
	}
	return cmds
}

func BenchmarkRoomMessage(b *testing.B) {
	for _, n := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("members=%d", n), func(b *testing.B) {
			h, stop := benchHub(), make(chan struct{})
			defer close(stop)
			sender := fillRoom(b, h, n, stop)[0]
			// Distinct lines, as people send: repeats are muted as spam.
			cmds := wordLines("anyone else awake tonight, %s?", 64)
			b.ReportAllocs()
			b.ResetTimer()
			i := 0
			for b.Loop() {
				if err := h.sendRoom(sender, cmds[i%len(cmds)]); err != nil {
					b.Fatal(err)
				}
				i++
			}
		})
	}
}

// BenchmarkArrival is one person joining a room of n: their hello carries
// everyone's card and everyone hears about them.
func BenchmarkArrival(b *testing.B) {
	for _, n := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("online=%d", n), func(b *testing.B) {
			h, stop := benchHub(), make(chan struct{})
			defer close(stop)
			fillRoom(b, h, n, stop)
			newcomer := benchClient(b, h, uint64(n+1), stop)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				h.register(newcomer)
			}
		})
	}
}

// BenchmarkProfileEdit is one card update reaching everyone online.
func BenchmarkProfileEdit(b *testing.B) {
	for _, n := range []int{100, 1000} {
		b.Run(fmt.Sprintf("online=%d", n), func(b *testing.B) {
			h, stop := benchHub(), make(chan struct{})
			defer close(stop)
			editor := fillRoom(b, h, n, stop)[0]
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				h.publishCard(editor)
			}
		})
	}
}

// The people list splices cards in as they were encoded. Whatever the
// number of cards, the frame must read back as that many people.
func TestPeopleFrameHoldsEveryCard(t *testing.T) {
	a := compactCard(user.Card{ID: 1, Name: "a", Age: 20})
	b := compactCard(user.Card{ID: 2, Name: "b", Age: 30, Tags: []string{"x"}})
	for _, cards := range [][][]byte{nil, {a}, {a, b}} {
		got := decodeBatchOfOne(t, peopleFrame(cards))
		people, _ := got["people"].([]any)
		if got["type"] != "people" || len(people) != len(cards) {
			t.Fatalf("%d cards read back as %v", len(cards), got)
		}
		for k, p := range people {
			if id := p.(map[string]any)["id"]; id != float64(k+1) {
				t.Fatalf("card %d has id %v", k, id)
			}
		}
	}
}

// BenchmarkNewClient is the memory one join costs before the socket is
// attached to a sender. It caught a 6 KB queue made for every join and
// dropped at once on the shared sender's path (docs/test-plan.md, F156).
func BenchmarkNewClient(b *testing.B) {
	u := user.User{ID: 1, Profile: user.Profile{Name: "night_owl", Gender: user.GenderOther, Age: 30}}
	b.ReportAllocs()
	for b.Loop() {
		newClient(u, nil, nil, nil, "")
	}
}
