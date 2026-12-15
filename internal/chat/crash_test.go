package chat

import (
	"sync/atomic"
	"testing"
	"time"
)

// One command that panics must end only that person's connection: the
// server stays up, and everyone else keeps talking. The crash is a nil
// command limiter, a bug of the kind a real one would be.
func TestOneBadCommandEndsOnlyThatConnection(t *testing.T) {
	h := newHarness(t)
	h.hub.CommandLimiter = nil
	crasher := h.join("crasher")
	bystander := h.join("bystander")

	crasher.send(map[string]any{"type": "join", "room_id": 1})
	for {
		if _, err := crasher.read(); err != nil {
			break // the crashed command's connection is closed
		}
	}

	bystander.send(map[string]any{"type": "chat", "room_id": 1, "content": "still here"})
	for {
		f := bystander.expect("chat")
		if f["content"] == "still here" {
			return
		}
	}
}

// A crash that leaves a hub lock held must not leave a frozen server: the
// guard sees the lock never comes free and stops the process, as a crash
// did before, so the service manager restarts it.
func TestACrashThatLeavesALockHeldStopsTheServer(t *testing.T) {
	h := newHarness(t)
	p := h.join("holder")
	h.hub.mu.RLock()
	c := h.hub.clients[p.id]
	h.hub.mu.RUnlock()
	was := lockCheckFor
	lockCheckFor = 50 * time.Millisecond
	t.Cleanup(func() { lockCheckFor = was })
	var stopped atomic.Bool
	h.hub.stopAfterCrash = func(any) { stopped.Store(true) }

	func() {
		defer h.hub.surviveCrash(c)
		h.hub.mu.Lock() // no deferred Unlock, as in about thirty places
		panic("crashed while holding the hub lock")
	}()
	h.hub.mu.Unlock()

	if !stopped.Load() {
		t.Fatal("a held hub lock after a crash did not stop the server")
	}
	if c.closed.Load() {
		t.Error("the connection was closed although the server was told to stop")
	}
}

// With every lock free after a crash, the server is not stopped.
func TestACrashWithFreeLocksDoesNotStopTheServer(t *testing.T) {
	h := newHarness(t)
	p := h.join("freeLocks")
	h.hub.mu.RLock()
	c := h.hub.clients[p.id]
	h.hub.mu.RUnlock()
	var stopped atomic.Bool
	h.hub.stopAfterCrash = func(any) { stopped.Store(true) }

	func() {
		defer h.hub.surviveCrash(c)
		panic("crashed outside any lock")
	}()

	if stopped.Load() {
		t.Fatal("a crash outside any lock stopped the server")
	}
	if !c.closed.Load() {
		t.Error("the crashed command's connection stayed open")
	}
}
