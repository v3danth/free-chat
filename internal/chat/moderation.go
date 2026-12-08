package chat

import (
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/message"
)

// Kick shows a notice and disconnects the user if online. Their name is
// not held (dismissLocked): a kicked person may come straight back with
// it ("Continue as"). Their chats end at once rather than wait for a
// return, and a letter may follow, as after Leave (review note 23).
func (h *Hub) Kick(userID uint64, code, text string, until time.Time) {
	h.sendAway(userID, chatsEndWithLetters, noticeFrame(code, text, until), h.dismissLocked)
}

// Ban is Kick for a ban: the chats end at once with no letter, and any
// letter either side could still write the other is off, so a ban for
// harassing someone cannot end in a letter to them (review note 22). A
// banned person cannot come back on this session (banLocked).
func (h *Hub) Ban(userID uint64, text string, until time.Time) {
	h.sendAway(userID, chatsEndQuietly, noticeFrame("banned", text, until), func(uid uint64) *Client {
		return h.banLocked(uid, until)
	})
}

// banLocked ends uid's visit for a ban until until, and returns their
// connection (nil when offline). Their live row is banned too, and its
// token version moves on, as SetBan did to the table's: Resume answers
// from the live row until the banned socket has closed, which a client
// that stops reading can stretch to seconds, and a socket opened
// meanwhile on the same token was let in (finding F107). The caller
// holds h.mu.
func (h *Hub) banLocked(uid uint64, until time.Time) *Client {
	c := h.dismissLocked(uid)
	if c != nil {
		c.user.TokenVersion++
		c.user.BannedUntil = &until
	}
	return c
}

// sendAway ends userID's visit on purpose with notice, and their chats as
// how says. dismiss ends the visit under h.mu and returns the connection.
func (h *Hub) sendAway(userID uint64, how farewell, notice []byte, dismiss func(uint64) *Client) {
	h.mu.Lock()
	c := dismiss(userID)
	closed := h.endVisitLocked(c, userID, how)
	h.mu.Unlock()
	if c != nil {
		c.deliver(notice)
		c.close()
	}
	tellChatsEnded(userID, closed)
}

// Mute takes effect immediately for a live connection. A spam mute this
// process has not saved yet can end later than the one given, so the
// later end wins here too.
func (h *Hub) Mute(userID uint64, until time.Time) {
	h.mu.Lock()
	c := h.clients[userID]
	if c != nil {
		until = c.user.MuteEnd(until)
		c.user.MutedUntil = &until
	}
	h.mu.Unlock()
	if c != nil {
		c.deliver(noticeFrame("muted", "A moderator muted you.", until))
	}
}

// ThankReporters tells everyone online whose report led to action that it
// did. People keep reporting, and keep coming back, when they see reports
// work.
func (h *Hub) ThankReporters(ids []uint64) {
	frame := noticeFrame("report_actioned", "A moderator acted on your report. Thank you for flagging it.", time.Time{})
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, uid := range ids {
		if c := h.clients[uid]; c != nil {
			c.deliver(frame)
		}
	}
}

// RemoveMessage pulls a message out of room history and off every screen
// that may be showing it.
func (h *Hub) RemoveMessage(m message.Message) {
	frame := encode(removedEvent{Type: "removed", MessageID: m.ID})
	h.mu.Lock()
	defer h.mu.Unlock()
	if !m.IsDirect() {
		if r, ok := h.rooms[m.RoomID]; ok {
			r.recent = slices.DeleteFunc(r.recent, func(ev chatEvent) bool { return ev.ID == m.ID })
			h.broadcastRoomLocked(r, frame, nil)
		}
		return
	}
	for _, uid := range []uint64{m.SenderID, m.RecipientID} {
		if c := h.clients[uid]; c != nil {
			c.deliver(frame)
		}
	}
}
