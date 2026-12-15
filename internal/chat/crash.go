package chat

import (
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"
)

// How long surviveCrash waits to see the locks free, and how often it
// looks. A lock in normal use is free again within microseconds, so two
// seconds of never finding it free means it will not come back.
var (
	lockCheckFor   = 2 * time.Second
	lockCheckEvery = 10 * time.Millisecond
)

// surviveCrash keeps one bad command from ending the server. Each socket's
// reader runs outside net/http's own recovery, so a panic in any command
// used to stop the process: everyone dropped at once and every chat, kept
// only in memory, was lost (docs/perf/google-search-designs.md, item 1).
// handle defers it: the crash is logged with its stack and only that
// person's connection is closed.
//
// A panic between a Lock and its Unlock leaves that lock held, and a held
// hub lock would freeze everyone, which is worse than a restart. So the
// locks are checked first: if one never comes free, the panic goes on and
// stops the server, as it did before, and the service manager restarts it.
func (h *Hub) surviveCrash(c *Client) {
	crash := recover()
	if crash == nil {
		return
	}
	// The panic value is a runtime error or one of ours; it never holds a
	// message body.
	slog.Error("command crashed", "user", c.id(), "crash", fmt.Sprint(crash), "stack", string(debug.Stack()))
	if !h.locksComeFree(c) {
		slog.Error("a lock is still held after the crash, stopping so the service restarts", "user", c.id())
		h.stopAfterCrash(crash)
		return
	}
	c.close()
}

// locksComeFree reports whether the hub's locks and c's own are free
// within lockCheckFor. Each is taken and given back at once.
func (h *Hub) locksComeFree(c *Client) bool {
	tries := []func() bool{
		func() bool { return tryThenUnlock(h.mu.TryLock, h.mu.Unlock) },
		func() bool { return tryThenUnlock(h.callMu.TryLock, h.callMu.Unlock) },
		func() bool { return tryThenUnlock(c.mu.TryLock, c.mu.Unlock) },
	}
	deadline := time.Now().Add(lockCheckFor)
	for _, isFree := range tries {
		for !isFree() {
			if time.Now().After(deadline) {
				return false
			}
			time.Sleep(lockCheckEvery)
		}
	}
	return true
}

func tryThenUnlock(try func() bool, unlock func()) bool {
	if !try() {
		return false
	}
	unlock()
	return true
}
