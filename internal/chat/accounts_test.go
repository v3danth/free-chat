package chat

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/user"
)

// deleteAccount deletes p's account as its owner does from Me, typing the
// name, whether p is online or away.
func (h *harness) deleteAccount(p *peer) {
	h.t.Helper()
	u, err := h.users.GetByID(context.Background(), p.id)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.auth.DeleteAccount(context.Background(), auth.IdentityOf(u), u.Profile.Name); err != nil {
		h.t.Fatal(err)
	}
}

// expectLeftAtOnce reads p's frames until door_closed from who, and fails
// unless it says they left and offers no letter: nobody can write to a
// deleted account.
func expectLeftAtOnce(p *peer, who uint64) {
	p.t.Helper()
	for {
		f := p.expect("door_closed")
		if uint64(f["with"].(float64)) != who {
			continue
		}
		if f["reason"] != "left" || f["letter_until"] != nil {
			p.t.Fatalf("door_closed = %v, want left, with no letter", f)
		}
		return
	}
}

// The delete sheet and the note after a delete must say by when signing
// in still brings the account back, once DELETED_ACCOUNT_DAYS is set, or
// they promise more than the janitor keeps (web-client F6). hello carries
// the days; at 0 the account waits for good, and hello leaves them out.
func TestHelloSaysHowLongADeletedAccountIsKept(t *testing.T) {
	h := newHarness(t)
	asha := h.joinMember("asha", user.Settings{})
	if days, sent := helloOf(asha)["keep_deleted_days"]; sent {
		t.Fatalf("keep_deleted_days = %v while DELETED_ACCOUNT_DAYS is 0", days)
	}
	h.hub.mu.Lock()
	h.hub.KeepDeleted = 28 * 24 * time.Hour
	h.hub.mu.Unlock()
	if days := helloOf(asha)["keep_deleted_days"]; days != float64(28) {
		t.Fatalf("keep_deleted_days = %v, want 28", days)
	}
}

// A deleted account's open chat and waiting knock end at once for the
// other side, as if they had left, with no letter offered and none
// allowed; nothing waits out the rejoin grace (a minute here), and their
// line leaves the room's history.
func TestDeletedAccountEndsItsChatsAtOnce(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	bob := h.join("bob")
	openDoor(ravi, asha)
	bob.send(map[string]any{"type": "dm", "to": ravi.id, "content": "knock knock"})
	ravi.expect("dm")
	bob.expect("dm")
	for _, p := range []*peer{asha, ravi} {
		p.send(map[string]any{"type": "join", "room_id": 1})
		p.expect("history")
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "bye all"})
	for {
		if f := asha.expect("chat"); f["content"] == "bye all" {
			break
		}
	}

	h.deleteAccount(ravi)
	expectLeftAtOnce(asha, ravi.id)
	expectLeftAtOnce(bob, ravi.id)
	h.waitOffline(ravi)
	h.hub.mu.RLock()
	kept := h.hub.hasChatsLocked(ravi.id)
	h.hub.mu.RUnlock()
	if kept {
		t.Fatal("the hub still keeps chats for the deleted account")
	}
	asha.send(map[string]any{"type": "letter", "to": ravi.id, "content": "come back"})
	asha.expectError("FORBIDDEN")
	if got := letterTo(asha.reconnect())[ravi.id]; got != nil {
		t.Fatalf("asha's hello offers a letter to the deleted account: %v", got)
	}
	asha.send(map[string]any{"type": "join", "room_id": 1})
	for _, m := range asha.expect("history")["messages"].([]any) {
		if m.(map[string]any)["content"] == "bye all" {
			t.Fatal("the deleted account's line is still in the room's history")
		}
	}
}

// An account deleted while its owner is away (a reload, a locked phone)
// ends the chat the grace period was keeping, at once.
func TestDeletedAccountEndsChatsWhileAway(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	openDoor(ravi, asha)
	h.drop(ravi)
	if n := h.awayCount(); n != 1 {
		t.Fatalf("away = %d, want ravi held for the grace", n)
	}

	h.deleteAccount(ravi)
	expectLeftAtOnce(asha, ravi.id)
	if n := h.awayCount(); n != 0 {
		t.Fatalf("away = %d after the delete, want 0", n)
	}
}

// A chat set aside by Leave and block ends for good when either side's
// account is deleted: the person blocked is told now, not when Undo runs
// out, and Undo can no longer bring it back.
func TestDeletedAccountSettlesALeaveAndBlock(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	leaveAndBlock(ravi, asha)
	asha.expect("presence") // the block hides ravi at once
	if n := h.heldChats(); n != 1 {
		t.Fatalf("held = %d, want the chat set aside for Undo", n)
	}
	h.deleteAccount(ravi)
	expectLeftAtOnce(asha, ravi.id)
	if n := h.heldChats(); n != 0 {
		t.Fatalf("held = %d after the blocker deleted their account, want 0", n)
	}

	kim, lee := h.join("kim"), h.join("lee")
	openDoor(kim, lee)
	leaveAndBlock(kim, lee)
	kim.expect("presence")
	h.deleteAccount(lee)
	if n := h.heldChats(); n != 0 {
		t.Fatalf("held = %d after the person blocked deleted their account, want 0", n)
	}
	undoLeave(kim, lee)
	expectLeftAtOnce(kim, lee.id)
}
