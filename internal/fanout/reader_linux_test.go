//go:build linux

package fanout

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/sys/unix"
)

// collector is a ReadHandler that keeps what it gets, slowly when slow is
// set, to let messages pile up.
type collector struct {
	mu       sync.Mutex
	got      []string
	closed   chan struct{}
	isClosed bool
	late     int // messages after Closed, which must never happen
	slow     time.Duration
}

func newCollector() *collector { return &collector{closed: make(chan struct{})} }

func (c *collector) Message(p []byte) {
	time.Sleep(c.slow)
	c.mu.Lock()
	c.got = append(c.got, string(p))
	if c.isClosed {
		c.late++
	}
	c.mu.Unlock()
}

func (c *collector) Closed() {
	c.mu.Lock()
	c.isClosed = true
	c.mu.Unlock()
	close(c.closed) // a second Closed panics the test
}

func (c *collector) lines() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.got...)
}

func (c *collector) waitFor(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got := c.lines(); len(got) >= n {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("got %d messages, want %d", len(c.lines()), n)
	return nil
}

func (c *collector) waitClosed(t *testing.T) {
	t.Helper()
	select {
	case <-c.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Closed never came")
	}
}

// readerConn dials srv with compression on or off and puts the server's
// side on an epoll Reader.
func readerConn(t *testing.T, srv *server, r *Reader, compress bool, col *collector) (*websocket.Conn, *collector) {
	t.Helper()
	ws, c := srv.dial(t, compress)
	if err := r.Add(c, col); err != nil {
		t.Fatal(err)
	}
	return ws, col
}

// readerServer is a sender test server whose connections are read by a
// Reader, not by the test server's own read loop.
func readerServer(t testing.TB, opts ReaderOptions) (*server, *Reader) {
	t.Helper()
	srv := newServer(t, Options{Mode: Writes, Separator: []byte("\n"), Window: func() time.Duration { return 10 * time.Millisecond }})
	srv.noReads.Store(true)
	srv.unpolled.Store(true)
	r, err := NewReader(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return srv, r
}

func TestReaderMessagesInOrder(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	for _, compress := range []bool{false, true} {
		ws, col := readerConn(t, srv, r, compress, newCollector())
		want := []string{"one", strings.Repeat("a long line ", 300), "three"}
		for _, m := range want {
			if err := ws.WriteMessage(websocket.TextMessage, []byte(m)); err != nil {
				t.Fatal(err)
			}
		}
		if got := col.waitFor(t, 3); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("compress=%v: got %q", compress, got)
		}
	}
}

func TestReaderAnswersPingAndClose(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, col := readerConn(t, srv, r, false, newCollector())
	pong := make(chan string, 1)
	ws.SetPongHandler(func(s string) error { pong <- s; return nil })
	go func() {
		for { // reading on the client side lets its pong handler run
			if _, _, err := ws.ReadMessage(); err != nil {
				return
			}
		}
	}()
	if err := ws.WriteControl(websocket.PingMessage, []byte("hi"), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-pong:
		if s != "hi" {
			t.Fatalf("pong %q", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no pong")
	}
	if err := ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	col.waitClosed(t)
}

func TestReaderDropsSilentConnections(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{IdleTimeout: 1500 * time.Millisecond})
	_, col := readerConn(t, srv, r, false, newCollector())
	col.waitClosed(t)
}

// Only a pong keeps a connection, as with a reader goroutine's read
// deadline: one that talks but never answers pings is dropped.
func TestReaderKeepsOnlyConnectionsThatPong(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{IdleTimeout: 1500 * time.Millisecond})
	talker, talkerCol := readerConn(t, srv, r, false, newCollector())
	ponger, pongerCol := readerConn(t, srv, r, false, newCollector())
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
				_ = talker.WriteMessage(websocket.TextMessage, []byte("still talking"))
				_ = ponger.WriteControl(websocket.PongMessage, nil, time.Now().Add(time.Second))
			}
		}
	}()
	talkerCol.waitClosed(t)
	select {
	case <-pongerCol.closed:
		t.Fatal("a connection that pongs was dropped")
	case <-time.After(2 * time.Second): // longer than IdleTimeout
	}
}

// numbered is n short messages, each its own masked frame, back to back
// as one write would carry them, and the messages themselves.
func numbered(n int) (stream []byte, want []string) {
	want = make([]string, 0, n)
	for i := range n {
		m := fmt.Sprintf("message %d", i)
		want = append(want, m)
		stream = append(stream, clientFrame(opText, true, false, []byte(m), [4]byte{9, 8, 7, 6})...)
	}
	return stream, want
}

// More frames than MaxWaiting already sitting in the socket is not a
// flood: nothing waited on a slow handler. A reader goroutine serves
// them one by one, and so must the Reader.
func TestReaderServesABurstLargerThanMaxWaiting(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{MaxWaiting: 64})
	ws, col := readerConn(t, srv, r, false, newCollector())
	burst, want := numbered(300)
	if _, err := rawSocket(ws).Write(burst); err != nil {
		t.Fatal(err)
	}
	if got := col.waitFor(t, len(want)); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %d messages out of order or changed: %q", len(got), got)
	}
	select {
	case <-col.closed:
		t.Fatal("the connection was closed for a burst")
	default:
	}
	// It is read again afterwards.
	if err := ws.WriteMessage(websocket.TextMessage, []byte("after")); err != nil {
		t.Fatal(err)
	}
	if got := col.waitFor(t, len(want)+1); got[len(want)] != "after" {
		t.Fatalf("after the burst got %q", got[len(want)])
	}
}

// A client faster than its handler is held back, not closed: its socket
// is left unread while MaxWaiting messages wait, and nothing is lost.
func TestReaderHoldsBackAFlood(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{MaxWaiting: 4})
	slow := newCollector()
	slow.slow = 5 * time.Millisecond
	ws, col := readerConn(t, srv, r, false, slow)
	want := make([]string, 0, 50)
	for i := range 50 {
		want = append(want, fmt.Sprintf("flood %d", i))
		if err := ws.WriteMessage(websocket.TextMessage, []byte(want[i])); err != nil {
			t.Fatal(err)
		}
	}
	if got := col.waitFor(t, len(want)); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}

// A held-back connection still ends: when its client goes away, and when
// it stays silent past the idle timeout because its pongs sit unread.
func TestReaderEndsAHeldBackConnection(t *testing.T) {
	for name, leave := range map[string]func(*websocket.Conn){
		"client resets": func(ws *websocket.Conn) {
			_ = rawSocket(ws).(*net.TCPConn).SetLinger(0)
			_ = ws.Close()
		},
		"idle timeout": func(*websocket.Conn) {},
	} {
		t.Run(name, func(t *testing.T) {
			srv, r := readerServer(t, ReaderOptions{MaxWaiting: 2, IdleTimeout: 1500 * time.Millisecond})
			stuck := newCollector()
			stuck.slow = 300 * time.Millisecond
			ws, col := readerConn(t, srv, r, false, stuck)
			burst, _ := numbered(40)
			if _, err := rawSocket(ws).Write(burst); err != nil {
				t.Fatal(err)
			}
			col.waitFor(t, 1)
			leave(ws)
			col.waitClosed(t)
			if n := len(col.lines()); n >= 40 {
				t.Fatalf("all %d messages were handled: the connection was never held back", n)
			}
		})
	}
}

// stalling is a ReadHandler whose first few messages, over every
// connection sharing it, block until release is closed, as commands
// waiting on the database would; it counts the rest.
type stalling struct {
	stall   int32
	arrived atomic.Int32
	ran     atomic.Int32
	release chan struct{}
}

func (s *stalling) Message([]byte) {
	if s.arrived.Add(1) <= s.stall {
		<-s.release
		return
	}
	s.ran.Add(1)
}

func (*stalling) Closed() {}

// Slow commands that fill the worker pool must not hold up people whose
// messages were listed for the workers before the pool filled.
func TestReaderSlowHandlersDoNotStallListedConnections(t *testing.T) {
	const workers, conns = 2, 12
	srv, r := readerServer(t, ReaderOptions{Workers: workers})
	h := &stalling{stall: workers, release: make(chan struct{})}
	defer close(h.release)
	socks := make([]net.Conn, conns)
	for i := range socks {
		ws, c := srv.dial(t, false)
		if err := r.Add(c, h); err != nil {
			t.Fatal(err)
		}
		socks[i] = rawSocket(ws)
	}
	frame := clientFrame(opText, true, false, []byte("hello"), [4]byte{1, 2, 3, 4})
	r.mu.Lock() // the loop cannot read: the frames land in one epoll batch
	for _, sock := range socks {
		if _, err := sock.Write(frame); err != nil {
			r.mu.Unlock()
			t.Fatal(err)
		}
	}
	time.Sleep(50 * time.Millisecond)
	r.mu.Unlock()
	deadline := time.Now().Add(2 * time.Second)
	for h.ran.Load() < conns-workers {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d quick handlers ran while %d slow ones blocked", h.ran.Load(), conns-workers, workers)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// One message arriving alone, which is how chat lines reach a server of
// mostly idle sockets, costs no allocation from socket to handler.
func TestReaderLoneReadDoesNotAllocate(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, c := srv.dial(t, false)
	handled := make(chan struct{}, 1)
	var n atomic.Int64
	if err := r.Add(c, counter{n: &n, want: -1, handled: handled}); err != nil {
		t.Fatal(err)
	}
	sock := rawSocket(ws)
	frame := clientFrame(opText, true, false, []byte(`{"type":"chat","room_id":1,"content":"hello there"}`), [4]byte{1, 2, 3, 4})
	allocs := testing.AllocsPerRun(500, func() {
		if _, err := sock.Write(frame); err != nil {
			t.Fatal(err)
		}
		<-handled
	})
	if allocs >= 1 {
		t.Fatalf("%.1f allocations per lone read, want 0", allocs)
	}
}

// After the sender finishes a connection, the reader no longer holds its
// descriptor, so a new connection that reuses the number is read as
// itself.
func TestReaderForgetsFinishedConnections(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, col := readerConn(t, srv, r, false, newCollector())
	_ = ws.Close()
	col.waitClosed(t)
	r.mu.Lock()
	n := len(r.conns)
	r.mu.Unlock()
	if n != 0 {
		t.Fatalf("reader still holds %d connections", n)
	}
	ws2, col2 := readerConn(t, srv, r, false, newCollector())
	if err := ws2.WriteMessage(websocket.TextMessage, []byte("fresh")); err != nil {
		t.Fatal(err)
	}
	if got := col2.waitFor(t, 1); !bytes.Equal([]byte(got[0]), []byte("fresh")) {
		t.Fatalf("got %q", got)
	}
}

// rawSocket is the client's TCP connection under ws, for writing frames
// byte by byte as a slow or bursty network would deliver them.
func rawSocket(ws *websocket.Conn) net.Conn { return ws.UnderlyingConn() }

func TestReaderJoinsFramesSplitAcrossReads(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, col := readerConn(t, srv, r, false, newCollector())
	key := [4]byte{1, 2, 3, 4}
	var stream []byte
	stream = append(stream, clientFrame(opText, true, false, []byte("split one"), key)...)
	stream = append(stream, clientFrame(opText, false, false, []byte("frag-"), key)...)
	stream = append(stream, clientFrame(opContinuation, true, false, []byte(strings.Repeat("x", 300)), key)...)
	sock := rawSocket(ws)
	for i := range stream {
		if _, err := sock.Write(stream[i : i+1]); err != nil {
			t.Fatal(err)
		}
		if i%7 == 0 {
			time.Sleep(time.Millisecond) // separate reads on the server
		}
	}
	got := col.waitFor(t, 2)
	if got[0] != "split one" || got[1] != "frag-"+strings.Repeat("x", 300) {
		t.Fatalf("got %q", got)
	}
}

func TestReaderHandlesManyFramesInOneRead(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, col := readerConn(t, srv, r, false, newCollector())
	burst, want := numbered(50)
	burst = append(burst, clientFrame(opPing, true, false, []byte("p"), [4]byte{9, 8, 7, 6})...)
	if _, err := rawSocket(ws).Write(burst); err != nil {
		t.Fatal(err)
	}
	if got := col.waitFor(t, 50); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}

func TestReaderClosesOversizedFrame(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{Limit: 1024})
	for _, compress := range []bool{false, true} {
		ws, col := readerConn(t, srv, r, compress, newCollector())
		big := strings.Repeat("y", 1025) // compressed, it is small but inflates past the limit
		_ = ws.WriteMessage(websocket.TextMessage, []byte("fine"))
		_ = ws.WriteMessage(websocket.TextMessage, []byte(big))
		col.waitClosed(t)
		if got := col.lines(); len(got) != 1 || got[0] != "fine" {
			t.Fatalf("compress=%v: got %d messages", compress, len(got))
		}
	}
}

// The server closes connections while their clients keep writing: every
// handler still gets Closed exactly once and nothing after it, and the
// descriptors are let go.
func TestReaderCloseDuringReads(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{MaxWaiting: 1 << 20})
	const n = 20
	cols := make([]*collector, n)
	var writers sync.WaitGroup
	for i := range n {
		ws, c := srv.dial(t, i%2 == 0)
		cols[i] = newCollector()
		if err := r.Add(c, cols[i]); err != nil {
			t.Fatal(err)
		}
		writers.Add(1)
		go func() {
			defer writers.Done()
			for {
				if err := ws.WriteMessage(websocket.TextMessage, []byte("busy")); err != nil {
					return
				}
			}
		}()
		go func() {
			time.Sleep(time.Duration(i) * time.Millisecond)
			if i%2 == 0 {
				c.Close() // through the sender, as the hub closes people
			} else {
				_ = ws.Close() // the client goes away
			}
		}()
	}
	for _, col := range cols {
		col.waitClosed(t)
	}
	writers.Wait()
	for i, col := range cols {
		col.mu.Lock()
		late := col.late
		col.mu.Unlock()
		if late != 0 {
			t.Fatalf("connection %d: %d messages after Closed", i, late)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		r.mu.Lock()
		left := len(r.conns)
		r.mu.Unlock()
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("reader still holds %d connections", left)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// AttachUnpolled leaves the socket to the Reader alone: Go's net.Conn is
// closed, yet the sender still writes the same socket.
func TestUnpolledSocketStillWrites(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, c := srv.dial(t, false)
	if err := r.Add(c, newCollector()); err != nil {
		t.Fatal(err)
	}
	if err := c.ws.UnderlyingConn().SetReadDeadline(time.Now()); err == nil {
		t.Fatal("Go's net.Conn is still open")
	}
	c.Send([]byte("still here"))
	if got := read(t, ws); string(got) != "still here" {
		t.Fatalf("got %q", got)
	}
}

// epollSetsWatching counts this process's epoll sets that hold the socket
// behind fd, from the list the kernel keeps in /proc.
func epollSetsWatching(t *testing.T, fd int) int {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		t.Fatal(err)
	}
	watched := fmt.Sprintf(" ino:%x ", st.Ino)
	infos, err := filepath.Glob("/proc/self/fdinfo/*")
	if err != nil {
		t.Fatal(err)
	}
	sets := 0
	for _, info := range infos {
		text, err := os.ReadFile(info)
		if err != nil {
			continue // a descriptor closed meanwhile
		}
		for line := range strings.Lines(string(text)) {
			if strings.HasPrefix(line, "tfd:") && strings.Contains(line, watched) {
				sets++
				break
			}
		}
	}
	return sets
}

// The point of AttachUnpolled: the socket is in the Reader's epoll set
// and no longer in Go's, where plain Attach leaves it in both.
func TestUnpolledSocketLeavesGoNetpoller(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	_, unpolled := srv.dial(t, false)
	srv.unpolled.Store(false)
	_, polled := srv.dial(t, false)
	for _, c := range []*Conn{unpolled, polled} {
		if err := r.Add(c, newCollector()); err != nil {
			t.Fatal(err)
		}
	}
	if n := epollSetsWatching(t, polled.fd); n != 2 {
		t.Fatalf("a socket attached with Attach is in %d epoll sets, want 2 (Go's and the Reader's)", n)
	}
	if n := epollSetsWatching(t, unpolled.fd); n != 1 {
		t.Fatalf("a socket attached with AttachUnpolled is in %d epoll sets, want 1", n)
	}
}

// A sender that cannot take the connection leaves it as it was, so the
// caller can still use it the ordinary way.
func TestAttachUnpolledFailureLeavesSocketUsable(t *testing.T) {
	dead, err := New(Options{Mode: Writes})
	if err != nil {
		t.Fatal(err)
	}
	dead.Close()
	usable := make(chan error, 1)
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			usable <- err
			return
		}
		defer func() { _ = ws.Close() }()
		if _, err := dead.AttachUnpolled(ws, false); !errors.Is(err, ErrClosed) {
			usable <- fmt.Errorf("AttachUnpolled: got %v, want ErrClosed", err)
			return
		}
		usable <- ws.WriteMessage(websocket.TextMessage, []byte("still usable"))
	}))
	defer hs.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(hs.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.Close() }()
	if err := <-usable; err != nil {
		t.Fatal(err)
	}
	if got := read(t, ws); string(got) != "still usable" {
		t.Fatalf("got %q", got)
	}
}

// Closing the Reader with connections still on it: nothing hangs, later
// Adds are refused, and a connection the sender finishes afterwards still
// gets its Closed.
func TestReaderCloseWithConnectionsAttached(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, c := srv.dial(t, false)
	col := newCollector()
	if err := r.Add(c, col); err != nil {
		t.Fatal(err)
	}
	if err := ws.WriteMessage(websocket.TextMessage, []byte("before")); err != nil {
		t.Fatal(err)
	}
	col.waitFor(t, 1)
	r.Close()
	r.Close()
	_, late := srv.dial(t, false)
	if err := r.Add(late, newCollector()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Add after Close: got %v, want ErrClosed", err)
	}
	c.Close()
	col.waitClosed(t)
}
