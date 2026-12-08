package chat

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/user"
)

// Someone who pressed Leave or was kicked is not coming back to their
// chats, so the other person sees the chat end at once, with the usual
// letter offer between members, and not "stepped away" for the rejoin
// grace. A logout that arrives after the socket already dropped ends the
// chats held for them too (review note 23).
func TestLeaveAndKickEndChatsAtOnceWithALetter(t *testing.T) {
	logout := func(h *harness, p *peer) {
		if err := h.auth.Logout(context.Background(), p.id); err != nil {
			h.t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		leave func(h *harness, p *peer)
	}{
		{"logout", logout},
		{"kick", func(h *harness, p *peer) {
			h.hub.Kick(p.id, "kicked", "A moderator removed you from the chat.", time.Time{})
		}},
		{"logout after a drop", func(h *harness, p *peer) {
			h.drop(p)
			logout(h, p)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarnessWithGrace(t, time.Minute)
			asha := h.joinMember("asha", user.Settings{})
			ravi := h.joinMember("ravi", user.Settings{})
			openDoor(asha, ravi)

			tt.leave(h, asha)
			closed := ravi.expect("door_closed")
			if closed["reason"] != "left" || closed["letter_until"] == nil {
				t.Fatalf("door_closed = %v, want left with a letter offer", closed)
			}
			h.waitOffline(asha)
			if h.hasChats(asha) {
				t.Fatal("the hub still holds asha's chats")
			}
			ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "it was lovely talking"})
			ravi.expect("letter_sent")
		})
	}
}

// A new password signs the old tab out, but that tab comes straight back,
// so its chats wait for it as after a dropped connection.
func TestNewPasswordKeepsTheChats(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	openDoor(asha, ravi)

	h.hub.SignOut(asha.id)
	h.waitOffline(asha)
	if !h.hasChats(asha) || h.awayCount() != 1 {
		t.Fatal("asha's chats must wait for her return")
	}
}

// hasChats reports whether the hub still holds a chat or a knock of p's.
func (h *harness) hasChats(p *peer) bool {
	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	return h.hub.hasChatsLocked(p.id)
}

// A ban ends the banned person's chats at once with no letter offer, and
// takes back the letter either side could still write after an earlier
// chat: a member banned for harassing someone must not write to them once
// the ban ends (review note 22).
func TestBanEndsChatsWithNoLetter(t *testing.T) {
	h := newHarnessWithGrace(t, 20*time.Millisecond)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	sid := h.joinMember("sid", user.Settings{})
	endChat(h, asha, sid) // sid and asha may now write each other a letter
	asha.reconnect()
	openDoor(asha, ravi)

	h.hub.Ban(asha.id, "You have been banned.", time.Now().Add(time.Hour))
	if n := asha.expect("notice"); n["code"] != "banned" {
		t.Fatalf("notice = %v, want banned", n)
	}
	if closed := ravi.expect("door_closed"); closed["reason"] != "left" || closed["letter_until"] != nil {
		t.Fatalf("door_closed = %v, want left with no letter", closed)
	}
	for _, p := range []*peer{ravi, sid} {
		p.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
		p.expectError("FORBIDDEN")
	}
}
