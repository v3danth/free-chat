package chat

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/user"
)

// drop closes p's socket, as a reload or a lost connection does, and
// waits until the hub has seen it go.
func (h *harness) drop(p *peer) {
	p.t.Helper()
	if err := p.conn.Close(); err != nil {
		p.t.Fatal(err)
	}
	h.waitOffline(p)
}

// waitOffline waits until the hub no longer counts p as connected, for
// tests where the server closes the socket (a logout, a kick).
func (h *harness) waitOffline(p *peer) {
	p.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		h.hub.mu.RLock()
		_, online := h.hub.clients[p.id]
		h.hub.mu.RUnlock()
		if !online {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("user %d still online after their socket closed", p.id)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// awayCount is how many people the hub is holding chats for.
func (h *harness) awayCount() int {
	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	return len(h.hub.absent)
}

// heldCount is how many names the hub is holding for people who dropped
// off.
func (h *harness) heldCount() int {
	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	return len(h.hub.heldNames)
}

// setNameHoldAfter sets how long a visit must last to hold its name.
func (h *harness) setNameHoldAfter(d time.Duration) {
	h.hub.mu.Lock()
	defer h.hub.mu.Unlock()
	h.hub.NameHoldAfter = d
}

// nameHoldEnd is when the hold on uid's name ends, or zero when there is
// none.
func (h *harness) nameHoldEnd(uid uint64) time.Time {
	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	if hold, ok := h.hub.heldNames[uid]; ok {
		return hold.until
	}
	return time.Time{}
}

// waitNameFree waits until nobody here holds name, and fails the test if
// that takes more than 3 seconds.
func (h *harness) waitNameFree(name string) {
	h.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for h.hub.IsNameInUse(name) {
		if time.Now().After(deadline) {
			h.t.Fatalf("name %q still in use after 3 seconds", name)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A reload, a lost signal or a locked phone must not hand someone's name
// to a stranger: it waits RejoinGrace for its owner, as their chats do,
// and both kinds of sign-up are refused meanwhile.
func TestNameWaitsForItsOwnerThroughTheGrace(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha := h.join("asha")
	h.drop(asha)
	if !h.hub.IsNameInUse("ASHA") {
		t.Fatal("a name must wait for its owner after their connection drops, ignoring case")
	}
	ctx := context.Background()
	if _, err := h.auth.CreateGuest(ctx, auth.GuestSignup{
		Profile: user.Profile{Name: "asha", Gender: user.GenderOther, Age: 22}, Entry: auth.Entry{AcceptTerms: true},
	}); !errors.Is(err, auth.ErrNameInUse) {
		t.Fatalf("guest sign-up with a held name: want ErrNameInUse, got %v", err)
	}
	if _, err := h.auth.Register(ctx, auth.Registration{
		Profile: user.Profile{Name: "Asha", Gender: user.GenderFemale, Age: 25}, Email: "asha@example.com", Password: "password1",
		Entry: auth.Entry{AcceptTerms: true},
	}); !errors.Is(err, auth.ErrNameInUse) {
		t.Fatalf("member sign-up with a held name: want ErrNameInUse, got %v", err)
	}

	asha.reconnect()
	if n := h.heldCount(); n != 0 {
		t.Fatalf("coming back must end the hold; names held: %d", n)
	}
	if _, err := h.auth.Resume(ctx, asha.token, auth.Origin{}); err != nil {
		t.Fatalf("the owner's session after coming back: %v", err)
	}
}

// Once the grace is over the owner is taken to be gone: the name may move
// on, and the old owner is told why their session ended.
func TestNameIsFreeOnceTheGraceEnds(t *testing.T) {
	h := newHarnessWithGrace(t, 200*time.Millisecond)
	asha := h.join("asha")
	h.drop(asha)
	h.waitNameFree("asha")
	h.join("asha")
	if _, err := h.auth.Resume(context.Background(), asha.token, auth.Origin{}); !errors.Is(err, auth.ErrNameClaimed) {
		t.Fatalf("old owner after the name moved on: want ErrNameClaimed, got %v", err)
	}
}

// Someone the server sent away is not coming back on this session, so
// their name is free at once: after Leave (a logout), a kick or a ban (the
// hub's Kick), and after a logout that arrives once their socket has
// already closed, as Leave's can.
func TestLeavingOnPurposeHoldsNoName(t *testing.T) {
	logout := func(h *harness, p *peer) {
		if err := h.auth.Logout(context.Background(), p.id); err != nil {
			h.t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		leave func(h *harness, p *peer)
	}{
		{"logout", func(h *harness, p *peer) {
			logout(h, p)
			h.waitOffline(p)
		}},
		{"kick", func(h *harness, p *peer) {
			h.hub.Kick(p.id, "kicked", "A moderator removed you from the chat.", time.Time{})
			h.waitOffline(p)
		}},
		{"logout after a drop", func(h *harness, p *peer) {
			h.drop(p)
			if n := h.heldCount(); n != 1 {
				h.t.Fatalf("a drop must hold the name; names held: %d", n)
			}
			logout(h, p)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarnessWithGrace(t, time.Minute)
			asha := h.join("asha")
			tt.leave(h, asha)
			if h.hub.IsNameInUse("asha") {
				t.Fatal("the name must be free at once")
			}
			if n := h.heldCount(); n != 0 {
				t.Fatalf("names held: %d, want 0", n)
			}
			h.join("asha")
		})
	}
}

// A held name is in no list, so nobody can report it and staff cannot
// find it. So only a real visit (NameHoldAfter) earns a hold. A shorter
// visit that began during a hold brings that hold back until its old end,
// never later: a reload keeps the name safe, but connecting for a moment
// again and again cannot keep it for good.
func TestOnlyARealVisitHoldsTheName(t *testing.T) {
	const minVisit = 50 * time.Millisecond
	t.Run("a long visit holds", func(t *testing.T) {
		h := newHarnessWithGrace(t, time.Minute)
		h.setNameHoldAfter(minVisit)
		asha := h.join("asha")
		time.Sleep(minVisit)
		h.drop(asha)
		if !h.hub.IsNameInUse("asha") {
			t.Fatal("a visit of the minimum must hold its name")
		}
	})
	t.Run("a short first visit holds nothing", func(t *testing.T) {
		h := newHarnessWithGrace(t, time.Minute)
		h.setNameHoldAfter(time.Minute)
		asha := h.join("asha")
		h.drop(asha)
		if n := h.heldCount(); n != 0 {
			t.Fatalf("names held after a short visit: %d, want 0", n)
		}
		h.join("asha")
	})
	t.Run("a short visit during a hold keeps only what was left", func(t *testing.T) {
		h := newHarnessWithGrace(t, time.Minute)
		asha := h.join("asha")
		h.drop(asha) // a real visit: the harness counts every visit as one
		end := h.nameHoldEnd(asha.id)
		if end.IsZero() {
			t.Fatal("no hold after a real visit")
		}
		h.setNameHoldAfter(time.Minute)
		asha.reconnect()
		if n := h.heldCount(); n != 0 {
			t.Fatalf("names held while their owner is back: %d", n)
		}
		h.drop(asha)
		if got := h.nameHoldEnd(asha.id); !got.Equal(end) {
			t.Fatalf("after a short visit the hold ends at %v, want its old end %v", got, end)
		}
	})
	t.Run("a connect and drop loop cannot keep the name past the first end", func(t *testing.T) {
		const grace = 300 * time.Millisecond
		h := newHarnessWithGrace(t, grace)
		asha := h.join("asha")
		h.drop(asha)
		end := h.nameHoldEnd(asha.id)
		h.setNameHoldAfter(time.Minute)
		for time.Now().Before(end.Add(grace)) {
			asha.reconnect()
			h.drop(asha)
			if got := h.nameHoldEnd(asha.id); got.After(end) {
				t.Fatalf("a short visit moved the hold's end from %v to %v", end, got)
			}
		}
		h.waitNameFree("asha")
		h.join("asha")
	})
	t.Run("a socket that takes over goes on with the same visit", func(t *testing.T) {
		h := newHarnessWithGrace(t, time.Minute)
		h.setNameHoldAfter(minVisit)
		asha := h.join("asha")
		time.Sleep(minVisit)
		asha.reconnect() // a second socket while the first is still connected
		h.drop(asha)
		if !h.hub.IsNameInUse("asha") {
			t.Fatal("the new socket started the visit again: the name is not held")
		}
	})
}

func TestReconnectInGraceKeepsDoorsKnockAndLadder(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha, ravi, nia := h.join("asha"), h.join("ravi"), h.join("nia")
	openDoor(asha, ravi)
	asha.send(map[string]any{"type": "closer", "user_id": ravi.id})
	asha.expect("closer")
	ravi.expect("closer")
	nia.send(map[string]any{"type": "dm", "to": asha.id, "content": "knock from nia"})
	asha.expect("dm")
	nia.expect("dm")

	h.drop(asha)
	if ev := ravi.expect("presence"); ev["event"] != "leave" {
		t.Fatalf("the room list must show her gone: %v", ev)
	}
	// While she is away, her chats wait, and her peers are told why their
	// messages do not go through.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "still there?"})
	if e := ravi.expect("error"); e["error"] != errAway.Msg {
		t.Fatalf("message to someone away: %v", e)
	}
	ravi.send(map[string]any{"type": "tomorrow", "user_id": asha.id})
	if e := ravi.expect("error"); e["error"] != errAway.Msg {
		t.Fatalf("tomorrow to someone away: %v", e)
	}
	// Ravi reloads too: his hello still has the chat, with her card.
	doors := ravi.reconnect()["doors"].([]any)
	if len(doors) != 1 {
		t.Fatalf("ravi's doors while she is away = %v", doors)
	}
	if d := doors[0].(map[string]any); d["away"] != true || d["card"] == nil || d["open"] != true {
		t.Fatalf("an away peer's door: %v", d)
	}

	hello := asha.reconnect()
	if h.awayCount() != 0 {
		t.Fatalf("coming back must end the grace period")
	}
	byPeer := map[uint64]map[string]any{}
	for _, d := range hello["doors"].([]any) {
		v := d.(map[string]any)
		byPeer[uint64(v["with"].(float64))] = v
	}
	if d := byPeer[ravi.id]; d == nil || d["open"] != true || d["asked_by_me"] != true || d["away"] != nil {
		t.Fatalf("open chat and ladder after reconnect: %v", d)
	}
	if d := byPeer[nia.id]; d == nil || d["open"] != false || d["knock"] == nil {
		t.Fatalf("waiting knock after reconnect: %v", d)
	}
	// Both sides go on as before.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "welcome back"})
	if got := asha.expect("dm"); got["content"] != "welcome back" {
		t.Fatalf("dm after reconnect: %v", got)
	}
}

func TestGraceExpiryEndsDoorsAndDeclines(t *testing.T) {
	h := newHarnessWithGrace(t, 200*time.Millisecond)
	asha, ravi, nia := h.join("asha"), h.join("ravi"), h.join("nia")
	openDoor(asha, ravi)
	nia.send(map[string]any{"type": "dm", "to": asha.id, "content": "knock"})
	asha.expect("dm")
	asha.send(map[string]any{"type": "decline", "user_id": nia.id})
	nia.expect("door_closed")

	h.drop(asha)
	ev := ravi.expect("door_closed")
	if ev["reason"] != "left" || uint64(ev["with"].(float64)) != asha.id {
		t.Fatalf("door_closed after grace = %v", ev)
	}
	if h.awayCount() != 0 {
		t.Fatalf("an ended grace period must be forgotten")
	}
	if doors := asha.reconnect()["doors"].([]any); len(doors) != 0 {
		t.Fatalf("doors after grace = %v", doors)
	}
	// The decline ended with her chats, as it did when she left at once.
	nia.send(map[string]any{"type": "dm", "to": asha.id, "content": "try again"})
	if got := asha.expect("dm"); got["knock"] != true {
		t.Fatalf("knock after the decline ended: %v", got)
	}
}

func TestPeerSeesNoDoorClosedDuringGrace(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	h.drop(asha)
	asha.reconnect()
	// Ravi's frames from her leave to now: a leave and a join, no door_closed.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "marker"})
	for {
		f := ravi.next("the marker dm")
		switch f["type"] {
		case "door_closed":
			t.Fatalf("peer saw the chat end during grace: %v", f)
		case "dm":
			if f["content"] != "marker" {
				continue
			}
			if f["knock"] == true {
				t.Fatalf("the open chat ended during grace: %v", f)
			}
			return
		}
	}
}

func TestDeclineSurvivesAReload(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha, ravi := h.join("asha"), h.join("ravi")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hi"})
	asha.expect("dm")
	asha.send(map[string]any{"type": "decline", "user_id": ravi.id})
	ravi.expect("door_closed")

	h.drop(ravi)
	ravi.reconnect()
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hi again"})
	if e := ravi.expect("error"); e["error"] != errDeclined.Msg {
		t.Fatalf("a reload must not undo a decline: %v", e)
	}
}

func TestRepeatRunSurvivesAReload(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	ravi := h.join("ravi")
	joinRoom(ravi)
	for range repeatLimit {
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "buy now"})
		ravi.expect("chat")
	}
	h.drop(ravi)
	ravi.reconnect()
	joinRoom(ravi)
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "buy now"})
	if n := ravi.expect("notice"); n["code"] != "muted" {
		t.Fatalf("a reload must not reset the repeat count: %v", n)
	}
}

// Each grace period is a timer, not a goroutine: neither waiting, nor
// coming back, nor running out may leave one behind.
func TestGracePeriodsLeakNoGoroutines(t *testing.T) {
	h := newHarnessWithGrace(t, 50*time.Millisecond)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	before := runtime.NumGoroutine()
	for range 20 {
		h.drop(asha)
		asha.reconnect()
	}
	h.drop(asha)
	ravi.expect("door_closed")
	asha.reconnect()

	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines: %d before, %d after", before, runtime.NumGoroutine())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if h.awayCount() != 0 {
		t.Fatalf("grace periods left: %d", h.awayCount())
	}
	if h.heldCount() != 0 {
		t.Fatalf("names held: %d", h.heldCount())
	}
}

// Closing the hub stops every waiting grace period, so shutdown leaves no
// timer to fire into a stopped hub.
func TestCloseStopsGracePeriods(t *testing.T) {
	h := newHarnessWithGrace(t, time.Hour)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	h.drop(asha)
	if h.awayCount() != 1 || h.heldCount() != 1 {
		t.Fatalf("away = %d, held = %d, want 1 each", h.awayCount(), h.heldCount())
	}
	h.hub.Close()
	if h.awayCount() != 0 || h.heldCount() != 0 {
		t.Fatalf("Close left %d grace periods and %d held names", h.awayCount(), h.heldCount())
	}
}
