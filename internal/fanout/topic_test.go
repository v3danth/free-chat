package fanout

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// readLines reads messages until want lines have arrived, splitting
// joined messages on the separator.
func readLines(t *testing.T, ws *websocket.Conn, want int) []string {
	t.Helper()
	var got []string
	for len(got) < want {
		got = append(got, strings.Split(string(read(t, ws)), "\n")...)
	}
	return got
}

// quiet reports whether nothing more arrives on ws for a moment.
func quiet(ws *websocket.Conn) bool {
	_ = ws.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	_, _, err := ws.ReadMessage()
	var ne interface{ Timeout() bool }
	return errors.As(err, &ne) && ne.Timeout()
}

func topicServer(t *testing.T, mode Mode) *server {
	return newServer(t, Options{Mode: mode, Separator: []byte("\n"), Window: func() time.Duration { return 20 * time.Millisecond }})
}

// Every subscriber gets every published line, in order; the connection's
// own queue goes first; a late subscriber gets only what follows.
func TestTopicDeliversInOrderAfterOwnQueue(t *testing.T) {
	forEachMode(t, func(t *testing.T, mode Mode) {
		srv := topicServer(t, mode)
		room := srv.s.NewTopic()
		wsA, a := srv.dial(t, true)
		wsB, b := srv.dial(t, false)
		a.Send([]byte("history a"))
		room.Subscribe(a)
		room.Subscribe(b)
		for _, l := range []string{"one", "two", "three"} {
			room.Publish([]byte(l), nil)
		}
		if got := strings.Join(readLines(t, wsA, 4), ","); got != "history a,one,two,three" {
			t.Fatalf("a got %s", got)
		}
		if got := strings.Join(readLines(t, wsB, 3), ","); got != "one,two,three" {
			t.Fatalf("b got %s", got)
		}
		wsC, c := srv.dial(t, true)
		room.Subscribe(c)
		room.Publish([]byte("four"), nil)
		if got := strings.Join(readLines(t, wsC, 1), ","); got != "four" {
			t.Fatalf("a late subscriber got %s", got)
		}
	})
}

// A subscriber in a line's skip list never gets that line, and still gets
// the rest; everyone else gets it.
func TestTopicSkipsBlockedSubscribers(t *testing.T) {
	forEachMode(t, func(t *testing.T, mode Mode) {
		srv := topicServer(t, mode)
		room := srv.s.NewTopic()
		wsA, a := srv.dial(t, true)
		wsB, b := srv.dial(t, true)
		room.Subscribe(a)
		room.Subscribe(b)
		room.Publish([]byte("for all"), nil)
		room.Publish([]byte("not for b"), []*Conn{b})
		room.Publish([]byte("for all again"), nil)
		if got := strings.Join(readLines(t, wsA, 3), ","); got != "for all,not for b,for all again" {
			t.Fatalf("a got %s", got)
		}
		if got := strings.Join(readLines(t, wsB, 2), ","); got != "for all,for all again" {
			t.Fatalf("b got %s", got)
		}
		if !quiet(wsB) {
			t.Fatal("b got more")
		}
	})
}

// After Unsubscribe nothing more arrives, and the log is trimmed once read.
func TestTopicUnsubscribeAndTrim(t *testing.T) {
	forEachMode(t, func(t *testing.T, mode Mode) {
		srv := topicServer(t, mode)
		room := srv.s.NewTopic()
		ws, a := srv.dial(t, false)
		room.Subscribe(a)
		room.Publish([]byte("one"), nil)
		readLines(t, ws, 1)
		room.Unsubscribe(a)
		room.Publish([]byte("two"), nil)
		if !quiet(ws) {
			t.Fatal("an unsubscribed connection got a line")
		}
		room.mu.Lock()
		n := len(room.log)
		room.mu.Unlock()
		if n != 0 {
			t.Fatalf("a topic nobody reads holds %d entries", n)
		}
	})
}

// Many subscribers with the same cursor share one compressed frame and
// all decode the same lines.
func TestTopicSharedFrameDecodes(t *testing.T) {
	forEachMode(t, func(t *testing.T, mode Mode) {
		srv := topicServer(t, mode)
		room := srv.s.NewTopic()
		var socks []*websocket.Conn
		for range 5 {
			ws, c := srv.dial(t, true)
			room.Subscribe(c)
			socks = append(socks, ws)
		}
		big := bytes.Repeat([]byte("a fairly ordinary sentence. "), 200)
		room.Publish(big, nil)
		for _, ws := range socks {
			if got := read(t, ws); !bytes.Equal(got, big) {
				t.Fatalf("got %d bytes", len(got))
			}
		}
	})
}

// Listeners whose send is only the room's lines share one frame, without
// a copy; one in a skip list still gets its own. Every one decodes right.
func TestTopicSharedSendsAndSkips(t *testing.T) {
	forEachMode(t, func(t *testing.T, mode Mode) {
		srv := topicServer(t, mode)
		room := srv.s.NewTopic()
		var socks []*websocket.Conn
		var conns []*Conn
		for i := range 6 {
			ws, c := srv.dial(t, i%2 == 0)
			room.Subscribe(c)
			socks, conns = append(socks, ws), append(conns, c)
		}
		room.Publish([]byte("line one"), nil)
		room.Publish([]byte("line two"), []*Conn{conns[3]})
		room.Publish([]byte("line three"), nil)
		for i, ws := range socks {
			want := "line one,line two,line three"
			n := 3
			if i == 3 {
				want, n = "line one,line three", 2
			}
			if got := strings.Join(readLines(t, ws, n), ","); got != want {
				t.Fatalf("listener %d got %s", i, got)
			}
		}
	})
}

// warmUp sends one line to each connection and reads it, so what the test
// publishes next falls inside the sender's window and leaves in one pass.
func warmUp(t *testing.T, socks []*websocket.Conn, conns []*Conn) {
	t.Helper()
	for i, c := range conns {
		c.Send([]byte("warm-up"))
		if got := string(read(t, socks[i])); got != "warm-up" {
			t.Fatalf("warm-up: got %q", got)
		}
	}
}

// Listeners of two rooms that both have news get both rooms' lines, each
// room's in order, whether or not they compress: their send is two frames
// joined once for all of them (framesJob).
func TestTwoTopicsWithNewsReachEveryListenerWhole(t *testing.T) {
	forEachMode(t, func(t *testing.T, mode Mode) {
		srv := topicServer(t, mode)
		lounge, room := srv.s.NewTopic(), srv.s.NewTopic()
		var socks []*websocket.Conn
		var conns []*Conn
		for i := range 6 {
			ws, c := srv.dial(t, i%2 == 0)
			lounge.Subscribe(c)
			room.Subscribe(c)
			socks, conns = append(socks, ws), append(conns, c)
		}
		warmUp(t, socks, conns)
		conns[4].Send([]byte("only for four"))
		for _, l := range []string{"one", "two", "three"} {
			lounge.Publish([]byte("lounge "+l), nil)
			room.Publish([]byte("room "+l), nil)
		}
		for i, ws := range socks {
			want := []string{"lounge one", "lounge two", "lounge three", "room one", "room two", "room three"}
			if i == 4 {
				want = append([]string{"only for four"}, want...)
			}
			got := readLines(t, ws, len(want))
			var lounges, rooms, own []string
			for _, l := range got {
				switch {
				case strings.HasPrefix(l, "lounge "):
					lounges = append(lounges, l)
				case strings.HasPrefix(l, "room "):
					rooms = append(rooms, l)
				default:
					own = append(own, l)
				}
			}
			if all := strings.Join(append(append(own, lounges...), rooms...), ","); all != strings.Join(want, ",") {
				t.Fatalf("listener %d got %v", i, got)
			}
		}
	})
}

// A listener too far behind in one room is dropped. A frame made for it
// from its other room must stay whole for the listeners after it: the
// drop used to take the frame's bytes back while the pass still pointed
// the next listeners at them, and the next send was written over them.
func TestADroppedSlowListenerDoesNotSpoilAFrameForOthers(t *testing.T) {
	forEachMode(t, func(t *testing.T, mode Mode) {
		dropped := make(chan *Conn, 1)
		srv := newServer(t, Options{Mode: mode, Separator: []byte("\n"), MaxQueue: 3,
			Window: func() time.Duration { return 20 * time.Millisecond },
			OnDrop: func(c *Conn, _ error) { dropped <- c }})
		shared, flood, other := srv.s.NewTopic(), srv.s.NewTopic(), srv.s.NewTopic()
		wsSlow, slow := srv.dial(t, false)
		wsNext, next := srv.dial(t, false)
		wsLast, last := srv.dial(t, false)
		shared.Subscribe(slow)
		shared.Subscribe(next)
		flood.Subscribe(slow)
		other.Subscribe(last)
		warmUp(t, []*websocket.Conn{wsSlow, wsNext, wsLast}, []*Conn{slow, next, last})

		shared.Publish([]byte("the shared line, long enough to notice"), nil)
		for range 5 {
			flood.Publish([]byte("flood"), nil)
		}
		other.Publish([]byte("ANOTHER ROOM'S LINE, WRITTEN OVER IT IF THE BUG IS BACK"), nil)

		if got := string(read(t, wsNext)); got != "the shared line, long enough to notice" {
			t.Fatalf("the listener after the dropped one got %q", got)
		}
		if got := string(read(t, wsLast)); !strings.HasPrefix(got, "ANOTHER ROOM") {
			t.Fatalf("the other room's listener got %q", got)
		}
		select {
		case c := <-dropped:
			if c != slow {
				t.Fatal("the wrong listener was dropped")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the listener 5 lines behind a limit of 3 was not dropped")
		}
	})
}
