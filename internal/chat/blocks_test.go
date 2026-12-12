package chat

import (
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/karma"
)

// expectWhileOpen is p's next frame of type typ. It fails the test if a
// door_closed comes first: the chat ended when it should not have.
func expectWhileOpen(p *peer, typ string) map[string]any {
	p.t.Helper()
	for {
		f := p.next(typ)
		switch f["type"] {
		case "door_closed":
			p.t.Fatalf("the chat ended while waiting for %q: %v", typ, f)
		case typ:
			return f
		}
	}
}

// expectEndThenJoin reads p's frames until who's presence join, and fails
// unless door_closed "left" from who came before it: a page that drew the
// chat again must see it end before they are back, or the join cannot
// move it to a new chat.
func expectEndThenJoin(p *peer, who uint64) {
	p.t.Helper()
	ended := false
	for {
		f := p.next("door_closed, then a join")
		switch {
		case f["type"] == "door_closed":
			if f["reason"] != "left" || uint64(f["with"].(float64)) != who {
				p.t.Fatalf("door_closed = %v, want left with %d", f, who)
			}
			ended = true
		case f["type"] == "presence" && f["event"] == "join" && uint64(f["user_id"].(float64)) == who:
			if !ended {
				p.t.Fatalf("%d is back, but the chat never ended", who)
			}
			return
		}
	}
}

// heldChats is how many chats the hub keeps for Undo.
func (h *harness) heldChats() int {
	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	return len(h.hub.held)
}

// setBlockUndo shortens the Undo time, so a test can watch it run out.
func (h *harness) setBlockUndo(d time.Duration) {
	h.hub.mu.Lock()
	defer h.hub.mu.Unlock()
	h.hub.BlockUndo = d
}

// leaveAndBlock sends what the page sends for "Leave and block".
func leaveAndBlock(from, to *peer) {
	from.send(map[string]any{"type": "block", "user_id": to.id, "undo": true})
}

// undoLeave sends what the page sends for Undo on its toast.
func undoLeave(from, to *peer) {
	from.send(map[string]any{"type": "unblock", "user_id": to.id, "undo": true})
}

// Undo after Leave and block brings the chat back as it was: the same open
// door, its closeness and photos, and the person blocked never saw it end.
// The block itself took effect at once.
func TestUndoneLeaveAndBlockKeepsTheChat(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	getCloser(asha, ravi)

	leaveAndBlock(asha, ravi)
	for _, p := range []*peer{asha, ravi} {
		if ev := expectWhileOpen(p, "presence"); ev["event"] != "leave" {
			t.Fatalf("after the block, %d got %v; want the other gone", p.id, ev)
		}
	}
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "still there?"})
	if e := expectWhileOpen(ravi, "error"); e["code"] != "NOT_FOUND" {
		t.Fatalf("a message to whoever blocked you: %v", e)
	}
	if h.hub.PhotosShared(asha.id, ravi.id) {
		t.Fatal("photos still shared while blocked")
	}

	undoLeave(asha, ravi)
	for _, p := range []*peer{asha, ravi} {
		if ev := expectWhileOpen(p, "presence"); ev["event"] != "join" {
			t.Fatalf("after Undo, %d got %v; want the other back", p.id, ev)
		}
	}
	if h.heldChats() != 0 {
		t.Fatal("Undo left the chat held")
	}
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "you are back"})
	if got := expectWhileOpen(asha, "dm"); got["knock"] == true || got["content"] != "you are back" {
		t.Fatalf("the same open chat should carry on: %v", got)
	}
	if !h.hub.PhotosShared(asha.id, ravi.id) {
		t.Fatal("closeness lost: photos no longer shared")
	}
	doors := asha.reconnect()["doors"].([]any)
	if len(doors) != 1 {
		t.Fatalf("doors after Undo = %v", doors)
	}
	if d := doors[0].(map[string]any); d["open"] != true || d["close"] != true || d["asked_by_me"] != true {
		t.Fatalf("the chat came back changed: %v", d)
	}
}

// Without Undo, the chat Leave and block set aside ends when the Undo time
// is over: the person blocked sees it end as if the blocker had left, and
// a late Undo only lifts the block.
func TestLeaveAndBlockEndsTheChatAfterTheUndoTime(t *testing.T) {
	const undoTime = 200 * time.Millisecond
	h := newHarness(t)
	h.setBlockUndo(undoTime)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)

	start := time.Now()
	leaveAndBlock(asha, ravi)
	if ev := ravi.expect("door_closed"); ev["reason"] != "left" || uint64(ev["with"].(float64)) != asha.id {
		t.Fatalf("door_closed after the Undo time = %v", ev)
	}
	if waited := time.Since(start); waited < undoTime {
		t.Fatalf("the chat ended after %v, before the Undo time was over", waited)
	}
	if h.heldChats() != 0 {
		t.Fatal("an ended chat is still held")
	}

	undoLeave(asha, ravi)
	expectEndThenJoin(asha, ravi.id)
	ravi.expect("presence")
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hello again"})
	if got := ravi.expect("dm"); got["knock"] != true {
		t.Fatalf("after the chat ended, a message is a new knock: %v", got)
	}
}

// Undo cannot bring the chat back to a page that reloaded, on either side:
// that page has drawn the chat as ended. Both sides are told it ended at
// once, before the joins, and the next message is a new knock.
func TestUndoAfterAReloadEndsTheChat(t *testing.T) {
	for _, reloads := range []string{"blocker", "blocked"} {
		t.Run(reloads, func(t *testing.T) {
			h := newHarness(t)
			asha, ravi := h.join("asha"), h.join("ravi")
			openDoor(asha, ravi)
			leaveAndBlock(asha, ravi)
			expectWhileOpen(ravi, "presence")
			reloaded := map[string]*peer{"blocker": asha, "blocked": ravi}[reloads]
			if doors := reloaded.reconnect()["doors"].([]any); len(doors) != 0 {
				t.Fatalf("a held chat must not be in hello: %v", doors)
			}

			undoLeave(asha, ravi)
			expectEndThenJoin(asha, ravi.id)
			expectEndThenJoin(ravi, asha.id)
			ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hi again"})
			if got := asha.expect("dm"); got["knock"] != true {
				t.Fatalf("a chat that could not come back must stay ended: %v", got)
			}
		})
	}
}

// framesUntilAwake asks the server for an awake answer and returns every
// frame p got before it. One connection's commands run in turn, so the
// list holds all that p's earlier commands sent p.
func framesUntilAwake(p *peer) []map[string]any {
	p.t.Helper()
	p.send(map[string]any{"type": "hidden", "hidden": false})
	var got []map[string]any
	for {
		f := p.next("awake")
		if f["type"] == "awake" {
			return got
		}
		got = append(got, f)
	}
}

// An Undo that cannot keep the chat ends it with door_closed (left), and
// their join follows only if they are still here and neither blocks the
// other. So after they left, the chat stays ended until they come back;
// after they blocked back, no join comes at all.
func TestUndoThatCannotKeepTheChatSendsAJoinOnlyIfTheyAreHere(t *testing.T) {
	for _, why := range []string{"they left", "they blocked back"} {
		t.Run(why, func(t *testing.T) {
			h := newHarness(t)
			asha, ravi := h.join("asha"), h.join("ravi")
			openDoor(asha, ravi)
			leaveAndBlock(asha, ravi)
			expectWhileOpen(ravi, "presence")
			if why == "they left" {
				h.drop(ravi)
			} else {
				ravi.send(map[string]any{"type": "block", "user_id": asha.id})
				ravi.expect("door_closed") // the block back has taken the kept chat
			}

			undoLeave(asha, ravi)
			frames := framesUntilAwake(asha)
			ended := false
			for _, f := range frames {
				switch {
				case f["type"] == "door_closed" && f["reason"] == "left" && uint64(f["with"].(float64)) == ravi.id:
					ended = true
				case f["type"] == "presence" && f["event"] == "join" && uint64(f["user_id"].(float64)) == ravi.id:
					t.Fatalf("ravi's join came after the Undo, but ravi is not here for asha: %v", frames)
				}
			}
			if !ended {
				t.Fatalf("no door_closed (left) after an Undo that could not keep the chat: %v", frames)
			}
			if why == "they left" {
				ravi.reconnect()
				for {
					if f := asha.expect("presence"); f["event"] == "join" && uint64(f["user_id"].(float64)) == ravi.id {
						break
					}
				}
			}
		})
	}
}

// A block from a card or a knock is final at once: the person blocked sees
// the chat end, then the blocker leave, and nothing is held for Undo.
func TestBlockWithoutUndoEndsTheChatAtOnce(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)

	asha.send(map[string]any{"type": "block", "user_id": ravi.id})
	if ev := ravi.next("door_closed"); ev["type"] != "door_closed" || ev["reason"] != "left" {
		t.Fatalf("the first frame after a block = %v, want door_closed left", ev)
	}
	if ev := ravi.next("presence"); ev["type"] != "presence" || ev["event"] != "leave" {
		t.Fatalf("then = %v, want asha's leave", ev)
	}
	if h.heldChats() != 0 {
		t.Fatal("a block without undo held the chat")
	}
}

// Once the person blocked blocks back, the chat set aside ends: two Undos
// in turn lift both blocks but bring back no chat, since each page drew
// it as ended.
func TestABlockBackEndsTheChatSetAside(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	leaveAndBlock(asha, ravi)
	expectWhileOpen(ravi, "presence")

	leaveAndBlock(ravi, asha)
	if ev := ravi.expect("door_closed"); uint64(ev["with"].(float64)) != asha.id {
		t.Fatalf("door_closed = %v", ev)
	}
	if h.heldChats() != 0 {
		t.Fatal("the chat is still held after a block back")
	}
	undoLeave(ravi, asha)
	ravi.expect("door_closed")
	undoLeave(asha, ravi)
	expectEndThenJoin(asha, ravi.id)
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "start over"})
	if got := asha.expect("dm"); got["knock"] != true {
		t.Fatalf("the chat came back after both blocked: %v", got)
	}
}

// A block taken back with Undo leaves no karma mark on the person blocked;
// one that runs out counts once, when it is final.
func TestUndoneLeaveAndBlockLeavesNoKarma(t *testing.T) {
	h := newHarness(t)
	log := &karmaLog{}
	h.hub.Karma = log
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	leaveAndBlock(asha, ravi)
	undoLeave(asha, ravi)
	expectWhileOpen(ravi, "presence") // the block's leave
	expectWhileOpen(ravi, "presence") // the Undo's join
	if n := log.count(ravi.id, karma.BlockedBy); n != 0 {
		t.Fatalf("a block taken back counted %d times", n)
	}

	h.setBlockUndo(50 * time.Millisecond)
	leaveAndBlock(asha, ravi)
	ravi.expect("door_closed")
	if !log.has(ravi.id, karma.BlockedBy) {
		t.Fatal("a block that ran out was not counted")
	}
	if n := log.count(ravi.id, karma.BlockedBy); n != 1 {
		t.Fatalf("counted %d times, want once", n)
	}
}

// Closing the hub stops every chat held for Undo, so shutdown leaves no
// timer to fire into a stopped hub.
func TestCloseStopsHeldChats(t *testing.T) {
	h := newHarness(t)
	h.setBlockUndo(time.Hour)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	leaveAndBlock(asha, ravi)
	expectWhileOpen(ravi, "presence")
	if h.heldChats() != 1 {
		t.Fatalf("held = %d, want 1", h.heldChats())
	}
	h.hub.Close()
	if h.heldChats() != 0 {
		t.Fatalf("Close left %d chats held", h.heldChats())
	}
}

// Leave chat ends the talk for both and blocks nobody: both stay online
// for each other, and either may knock again.
func TestLeaveChatEndsItWithoutABlock(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)

	asha.send(map[string]any{"type": "leave_chat", "user_id": ravi.id})
	if ev := asha.expect("door_closed"); ev["reason"] != "left" || ev["by_me"] != true || uint64(ev["with"].(float64)) != ravi.id {
		t.Fatalf("the leaver was told %v", ev)
	}
	if ev := ravi.expect("door_closed"); ev["reason"] != "left" || ev["by_me"] == true || uint64(ev["with"].(float64)) != asha.id {
		t.Fatalf("the other side was told %v", ev)
	}

	// A blocked pair cannot write to each other at all: this knock
	// arriving shows nobody was blocked.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "one more thing"})
	if got := asha.expect("dm"); got["knock"] != true {
		t.Fatalf("the first line after Leave chat = %v, want a knock", got)
	}
}

// Leave chat takes back a knock still waiting, and a knock turned down
// before does not stand in the way afterwards.
func TestLeaveChatTakesBackAKnock(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hi"})
	asha.expect("dm")
	ravi.expect("dm")
	asha.send(map[string]any{"type": "leave_chat", "user_id": ravi.id})
	asha.expect("door_closed")
	ravi.expect("door_closed")
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hi again"})
	if got := ravi.expect("dm"); got["knock"] != true {
		t.Fatalf("a knock after a knock taken back = %v", got)
	}

	// With no chat between them only the sender hears back.
	cara := h.join("cara")
	cara.send(map[string]any{"type": "leave_chat", "user_id": ravi.id})
	cara.expect("door_closed")
	cara.send(map[string]any{"type": "leave_chat", "user_id": cara.id})
	cara.expectError("INVALID")
}
