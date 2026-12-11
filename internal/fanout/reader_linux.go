//go:build linux

package fanout

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Reader reads every attached socket from one goroutine waiting on an
// epoll set, instead of a goroutine blocked on each: an idle connection
// then costs a small struct, not a stack and a read buffer (~25-30 KB).
// docs/perf/design-epoll-reads.md has the design and its rules.
//
// Lock order: Reader.mu, then Conn.mu or a readConn's. Nothing takes
// Reader.mu while holding either.
type Reader struct {
	opts ReaderOptions
	epfd int // the epoll set holding every socket; closed through poll

	// poll is epfd as Go's runtime sees it: the one descriptor of ours its
	// netpoller watches. The loop parks on it like any goroutine waiting
	// for a socket. Blocking in epoll_wait instead would hold a thread
	// and, on a one-core server, the only P until the runtime noticed:
	// each message then waited about 100 microseconds for its handler.
	poll *os.File
	wait syscall.RawConn

	// Owned by the loop goroutine. The wait's callback and what it finds
	// are fields so that a wake allocates nothing: as a closure and its
	// captured variables they cost three allocations for every wake.
	events   []unix.EpollEvent
	found    int
	waitErr  error
	pollOnce func(fd uintptr) bool
	buf      []byte // the one read buffer
	plain    []byte // where compressed messages inflate

	// wake is an eventfd in the epoll set: a worker writes it to get the
	// loop to read held-back connections again (resuming).
	wake int

	mu       sync.Mutex
	conns    map[int]*readConn // by descriptor
	resuming []*readConn       // held back, and their handlers have caught up
	closed   bool              // Close began: epfd, wake and the workers are going

	// ready lists connections with messages waiting, for the workers.
	ready chan *readConn
	// idle counts the goroutines serving ready that are not inside a
	// handler. While a connection is listed it is never zero, so nobody
	// waits behind handlers that are all blocked (leaveIdle).
	idle atomic.Int32

	stop, stopped chan struct{} // the workers' signal; the loop's end
	workers       sync.WaitGroup
	closeOnce     sync.Once
}

// readyBacklog is how many connections may wait for a worker. It covers
// several full epoll batches; past it they get goroutines of their own.
const readyBacklog = 1024

// What the epoll set reports for a socket that is read, and for one held
// back (errors and hang-ups are always reported).
const (
	readInterest = unix.EPOLLIN | unix.EPOLLRDHUP
	noInterest   = 0
)

// sweepEvery is how often the loop looks for silent connections.
const sweepEvery = time.Second

// readConn is one socket's reading state.
type readConn struct {
	r  *Reader
	c  *Conn
	h  ReadHandler
	fd int

	// Owned by the loop goroutine.
	frames   frameReader
	lastPong time.Time // or when it was added, before its first pong

	// handling counts messages a worker took but has not handed to h yet:
	// with waiting, it is what MaxWaiting bounds.
	handling atomic.Int32

	mu       sync.Mutex
	waiting  inbox // messages read and not taken by a worker yet
	spare    inbox // the last batch handled, kept for its capacity
	running  bool  // a worker is handing messages to h
	heldBack bool  // MaxWaiting was reached; the loop awaits resumeLater
	ended    bool  // nothing more is accepted; Closed comes after waiting
	done     bool  // Closed was called
}

// inbox holds messages back to back in one reused buffer, so queueing a
// message is a copy into memory the connection already has, not a fresh
// allocation per read.
type inbox struct {
	bytes []byte
	ends  []int // where each message ends in bytes
}

func (in *inbox) add(p []byte) {
	in.bytes = append(in.bytes, p...)
	in.ends = append(in.ends, len(in.bytes))
}

// emptied is in with nothing in it, keeping its buffers unless a burst
// grew them past keepBuf: an idle person should cost little memory.
func (in inbox) emptied() inbox {
	if cap(in.bytes) > keepBuf || cap(in.ends) > keepBuf/8 {
		return inbox{}
	}
	return inbox{bytes: in.bytes[:0], ends: in.ends[:0]}
}

// NewReader starts the epoll loop and its workers.
func NewReader(opts ReaderOptions) (*Reader, error) {
	opts.fill()
	epfd, err := unix.EpollCreate1(unix.EPOLL_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("fanout: epoll: %w", err)
	}
	// Non-blocking is what makes os.NewFile give it to the netpoller.
	if err := unix.SetNonblock(epfd, true); err != nil {
		_ = unix.Close(epfd)
		return nil, fmt.Errorf("fanout: epoll: %w", err)
	}
	poll := os.NewFile(uintptr(epfd), "fanout-epoll")
	wait, err := poll.SyscallConn()
	if err == nil {
		err = poll.SetReadDeadline(time.Now().Add(sweepEvery)) // fails unless the netpoller took it
	}
	if err != nil {
		_ = poll.Close()
		return nil, fmt.Errorf("fanout: epoll: %w", err)
	}
	wake, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err == nil {
		err = unix.EpollCtl(epfd, unix.EPOLL_CTL_ADD, wake, &unix.EpollEvent{Events: unix.EPOLLIN, Fd: int32(wake)})
		if err != nil {
			_ = unix.Close(wake)
		}
	}
	if err != nil {
		_ = poll.Close()
		return nil, fmt.Errorf("fanout: epoll wake: %w", err)
	}
	r := &Reader{
		opts: opts, epfd: epfd, poll: poll, wait: wait, wake: wake,
		events: make([]unix.EpollEvent, 256), buf: make([]byte, 64<<10),
		conns: make(map[int]*readConn), ready: make(chan *readConn, readyBacklog),
		stop: make(chan struct{}), stopped: make(chan struct{}),
	}
	r.pollOnce = r.pollEvents
	r.idle.Store(int32(opts.Workers))
	r.workers.Add(opts.Workers)
	for range opts.Workers {
		go r.worker()
	}
	go r.loop()
	return r, nil
}

// Add reads c from now on and hands h each message, in order, and then
// Closed once, after the last message, when the connection ends for any
// reason. Call it right after AttachUnpolled (or Attach) and never read
// ws yourself. With AttachUnpolled only this Reader watches the socket.
func (r *Reader) Add(c *Conn, h ReadHandler) error {
	rc := &readConn{r: r, c: c, h: h, fd: c.fd, lastPong: time.Now()}
	rc.frames.plain = &r.plain
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return ErrClosed
	}
	// The sender may be finishing c already (its socket died before this
	// call): then its descriptor may belong to someone else by now, so it
	// must not be added. Under c.mu, closed and reader are set together
	// with finish's check of them.
	c.mu.Lock()
	closed := c.closed
	if !closed {
		c.reader = r
	}
	c.mu.Unlock()
	if closed {
		return ErrClosed
	}
	if _, taken := r.conns[c.fd]; taken {
		return errors.New("fanout: descriptor already read")
	}
	ev := unix.EpollEvent{Events: readInterest, Fd: int32(c.fd)}
	if err := unix.EpollCtl(r.epfd, unix.EPOLL_CTL_ADD, c.fd, &ev); err != nil {
		return fmt.Errorf("fanout: watch descriptor: %w", err)
	}
	r.conns[c.fd] = rc
	return nil
}

// remove stops reading c, before its descriptor is closed (Sender.finish),
// and queues Closed for its handler. Reads happen under r.mu, so after
// this returns no read can reach a descriptor number that is reused.
func (r *Reader) remove(c *Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rc := r.conns[c.fd]
	if rc == nil || rc.c != c {
		return
	}
	delete(r.conns, c.fd)
	if !r.closed { // afterwards epfd is closed, and its number may be reused
		_ = unix.EpollCtl(r.epfd, unix.EPOLL_CTL_DEL, c.fd, nil)
	}
	// Still under r.mu, so Close cannot retire the workers between the
	// check of closed and the hand-off.
	rc.end(!r.closed)
}

// Close stops the loop and the workers; it is safe to call more than
// once. Close the Sender first: it removes its sockets, and a connection
// still attached here never gets its Closed.
func (r *Reader) Close() {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.closed = true
		r.mu.Unlock()
		_ = r.poll.Close() // wakes the loop; epfd closes once it has left
		<-r.stopped
		_ = unix.Close(r.wake) // closed is set, so resumeLater no longer writes it
		close(r.stop)          // only now: until it ended, the loop could still list work
		r.workers.Wait()
	})
}

func (r *Reader) loop() {
	defer close(r.stopped)
	for {
		events, err := r.readyEvents()
		switch {
		case errors.Is(err, os.ErrDeadlineExceeded):
			now := time.Now()
			r.sweep(now)
			if err := r.poll.SetReadDeadline(now.Add(sweepEvery)); err != nil {
				return
			}
		case err != nil:
			return // closed
		}
		for _, ev := range events {
			if int(ev.Fd) == r.wake {
				r.resumeHeldBack()
				continue
			}
			r.readOne(int(ev.Fd), ev.Events)
		}
	}
}

// readyEvents is the sockets that have something to read, parking the
// goroutine in Go's netpoller while there are none. It fails with
// os.ErrDeadlineExceeded when the sweep is due, which also bounds how
// long a wake-up the kernel failed to deliver could go unnoticed.
func (r *Reader) readyEvents() ([]unix.EpollEvent, error) {
	r.found, r.waitErr = 0, nil
	err := r.wait.Read(r.pollOnce)
	if err == nil {
		err = r.waitErr
	}
	return r.events[:max(r.found, 0)], err
}

// pollEvents asks the epoll set once, without waiting, and reports
// whether readyEvents is done: false parks the loop until epfd is ready.
func (r *Reader) pollEvents(fd uintptr) bool {
	r.found, r.waitErr = unix.EpollWait(int(fd), r.events, 0)
	if errors.Is(r.waitErr, unix.EINTR) {
		r.found, r.waitErr = 0, nil
	}
	return r.found != 0 || r.waitErr != nil
}

// readOne reads what fd has, under r.mu, and parses it outside the lock.
// An event with nothing to read is an error or a hang-up: a held-back
// socket reports only those.
func (r *Reader) readOne(fd int, events uint32) {
	r.mu.Lock()
	rc := r.conns[fd]
	if rc == nil {
		r.mu.Unlock()
		return
	}
	if events&readInterest == 0 {
		r.mu.Unlock()
		r.drop(rc)
		return
	}
	n, err := unix.Read(fd, r.buf)
	r.mu.Unlock()
	switch {
	case errors.Is(err, unix.EAGAIN), errors.Is(err, unix.EINTR):
		return
	case err != nil || n == 0: // an error, or the peer closed its side
		r.drop(rc)
		return
	}
	r.parse(rc, r.buf[:n], true)
}

// parse feeds rc's parser data (none, to go on with what it kept) and
// matches what the epoll set reports to the outcome. reading says the
// socket is being read now. A full inbox holds the connection back: its
// socket is left alone, so the kernel's buffer fills and slows the client
// down, as a reader goroutine busy in a handler would.
func (r *Reader) parse(rc *readConn, data []byte, reading bool) {
	err := rc.frames.feed(data, r.opts.Limit, rc)
	switch {
	case err == nil && reading, errors.Is(err, errInboxFull) && !reading:
		return
	case err == nil:
		err = r.setInterest(rc, readInterest)
	case errors.Is(err, errInboxFull):
		err = r.setInterest(rc, noInterest)
	}
	if err != nil {
		r.drop(rc)
	}
}

// setInterest changes what the epoll set reports for rc, unless rc has
// left it: then its descriptor may be someone else's by now.
func (r *Reader) setInterest(rc *readConn, events uint32) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.conns[rc.fd] != rc {
		return nil
	}
	ev := unix.EpollEvent{Events: events, Fd: int32(rc.fd)}
	if err := unix.EpollCtl(r.epfd, unix.EPOLL_CTL_MOD, rc.fd, &ev); err != nil {
		return fmt.Errorf("fanout: watch descriptor: %w", err)
	}
	return nil
}

// resumeLater asks the loop to read rc again: its handler has caught up.
// Only the loop may touch rc's parser, so a worker cannot do it itself.
func (r *Reader) resumeLater(rc *readConn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.conns[rc.fd] != rc {
		return
	}
	r.resuming = append(r.resuming, rc)
	if len(r.resuming) == 1 { // the first wakes the loop for all
		_, _ = unix.Write(r.wake, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	}
}

// resumeHeldBack goes on with the connections resumeLater listed: first
// the frames each had read already, then its socket.
func (r *Reader) resumeHeldBack() {
	var count [8]byte
	r.mu.Lock()
	_, _ = unix.Read(r.wake, count[:]) // resets it
	resuming := r.resuming
	r.resuming = nil
	r.mu.Unlock()
	for _, rc := range resuming {
		r.parse(rc, nil, false)
	}
}

// drop ends a connection the loop found broken, closed, silent or abusive.
// It leaves the epoll set at once, or a closed socket would wake the loop
// on every wait.
func (r *Reader) drop(rc *readConn) {
	r.remove(rc.c)
	rc.c.Close()
}

// sweep drops connections with no pong for longer than IdleTimeout. Only
// a pong counts, as with the read deadline a reader goroutine sets: the
// sender pings every connection well within the timeout.
func (r *Reader) sweep(now time.Time) {
	var silent []*readConn
	r.mu.Lock()
	for _, rc := range r.conns {
		if now.Sub(rc.lastPong) > r.opts.IdleTimeout {
			silent = append(silent, rc)
		}
	}
	r.mu.Unlock()
	for _, rc := range silent {
		r.drop(rc)
	}
}

// message queues a complete message for the handler. payload points
// into the loop's buffer, which the next read reuses, so it is copied
// into the connection's inbox. errInboxFull says it was queued and is the
// last that may be until drain has emptied the inbox.
//
// The handler cannot run here on the loop: commands take the hub's lock
// and some reach the database, and one slow command would stall every
// socket. The hand-off is the cheapest safe one: a copy into a buffer the
// connection reuses and, only when the person had nothing waiting, one
// channel send to the workers. Control frames need neither and are
// handled on the loop (control).
func (rc *readConn) message(_ byte, payload []byte) error {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.ended {
		return nil
	}
	rc.waiting.add(payload)
	rc.scheduleLocked(true)
	if len(rc.waiting.ends)+int(rc.handling.Load()) >= rc.r.opts.MaxWaiting {
		rc.heldBack = true
		return errInboxFull
	}
	return nil
}

// control answers pings and closes and notes pongs, on the loop: none of
// it can block. The ping payload is copied: the sender keeps it.
func (rc *readConn) control(op byte, payload []byte) error {
	switch op {
	case opPing:
		rc.c.queuePong(append([]byte(nil), payload...))
	case opPong:
		rc.lastPong = time.Now()
	case opClose:
		return errClosedByPeer
	}
	return nil
}

var errClosedByPeer = errors.New("fanout: peer closed")

// end queues Closed, after every message already waiting. pooled says
// the workers are still there to run it.
func (rc *readConn) end(pooled bool) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if !rc.ended {
		rc.ended = true
		rc.scheduleLocked(pooled)
	}
}

// scheduleLocked gets rc drained unless it already is being, so one
// person's commands run in order. Normally it lists rc for the workers: a
// channel send, where a goroutine per connection with messages cost a
// start and a stack each time. With the list full, or the workers gone
// (not pooled), rc gets a goroutine of its own. The caller holds rc.mu.
func (rc *readConn) scheduleLocked(pooled bool) {
	if rc.running {
		return
	}
	rc.running = true
	r := rc.r
	if pooled {
		select {
		case r.ready <- rc:
			if r.idle.Load() == 0 { // after the send: see leaveIdle
				r.startHelper()
			}
			return
		default:
		}
	}
	go rc.drain()
}

// worker serves the connections listed in ready until the Reader closes,
// and then those still listed: each is owed its Closed.
func (r *Reader) worker() {
	for {
		select {
		case rc := <-r.ready:
			r.serve(rc)
		case <-r.stop:
			r.serveListed()
			return
		}
	}
}

// serveListed serves ready until it is empty and then ends the goroutine:
// all a helper does, and how a worker finishes.
func (r *Reader) serveListed() {
	defer r.workers.Done()
	for {
		select {
		case rc := <-r.ready:
			r.serve(rc)
		default:
			r.leaveIdle()
			return
		}
	}
}

func (r *Reader) serve(rc *readConn) {
	r.leaveIdle()
	rc.drain()
	r.idle.Add(1)
}

// leaveIdle is called by a goroutine serving ready before it enters a
// handler or ends. A fixed pool alone would let a few slow commands (they
// may all be waiting on the database) hold up everyone listed behind
// them, so the last idle goroutine leaves a helper in its place while
// anyone is listed. Blocked handlers then have a goroutine each, as with
// a reader goroutine per connection, and quick ones share the pool.
//
// It counts down and then looks at the list; scheduleLocked lists and
// then looks at the count. Whichever comes second sees the other, so a
// listed connection always has someone idle to take it.
func (r *Reader) leaveIdle() {
	if r.idle.Add(-1) == 0 && len(r.ready) > 0 {
		r.startHelper()
	}
}

// startHelper adds a goroutine that serves ready until it is empty. Its
// callers are the loop, a goroutine serving ready, or remove before Close
// began: the workers are still counted then, as WaitGroup.Add needs.
func (r *Reader) startHelper() {
	r.idle.Add(1)
	r.workers.Add(1)
	go r.serveListed()
}

// drain hands rc's waiting messages to the handler a batch at a time,
// then Closed once if the connection ended, until nothing waits. A
// connection held back is read again once its inbox is empty.
func (rc *readConn) drain() {
	for {
		rc.mu.Lock()
		batch := rc.waiting
		if len(batch.ends) == 0 {
			callClosed := rc.ended && !rc.done
			rc.done = rc.done || callClosed
			resume := rc.heldBack && !rc.ended
			rc.heldBack = false
			rc.running = false
			rc.mu.Unlock()
			if resume {
				rc.r.resumeLater(rc)
			}
			if callClosed {
				rc.h.Closed()
			}
			return
		}
		rc.waiting = rc.spare
		rc.spare = inbox{}
		rc.handling.Store(int32(len(batch.ends)))
		rc.mu.Unlock()
		start := 0
		for _, end := range batch.ends {
			rc.handling.Add(-1) // it no longer waits once handed over
			rc.h.Message(batch.bytes[start:end:end])
			start = end
		}
		rc.mu.Lock()
		rc.spare = batch.emptied()
		rc.mu.Unlock()
	}
}

// fill applies the defaults ReaderOptions documents.
func (o *ReaderOptions) fill() {
	if o.Limit <= 0 {
		o.Limit = 16 << 10
	}
	if o.IdleTimeout <= 0 {
		o.IdleTimeout = time.Minute
	}
	if o.MaxWaiting <= 0 {
		o.MaxWaiting = 64
	}
	if o.Workers <= 0 {
		o.Workers = 4 * runtime.GOMAXPROCS(0)
	}
}
