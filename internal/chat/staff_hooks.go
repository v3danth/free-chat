package chat

import "time"

// SignOut ends a live session after a new password (see auth.Presence).
// The live row's token version moves with the table's, so Resume refuses
// the old token at once, before the closed socket unregisters. The name
// is free at once too (dismissLocked). The chats wait as after a drop:
// the tab that changed the password comes straight back.
func (h *Hub) SignOut(userID uint64) {
	h.mu.Lock()
	c := h.signOutLocked(userID)
	h.mu.Unlock()
	if c != nil {
		c.close()
	}
}

// Leave is SignOut after the person pressed Leave (auth's Logout). They
// are not coming back to their chats, so the chats end at once, with the
// usual letter offer, rather than show them "stepped away" for the rejoin
// grace (review note 23).
func (h *Hub) Leave(userID uint64) {
	h.mu.Lock()
	c := h.signOutLocked(userID)
	closed := h.endVisitLocked(c, userID, chatsEndWithLetters)
	h.mu.Unlock()
	if c != nil {
		c.close()
	}
	tellChatsEnded(userID, closed)
}

// signOutLocked ends uid's visit on purpose and moves their live row's
// token version on, and returns their connection for the caller to close
// (nil when offline). The caller holds h.mu.
func (h *Hub) signOutLocked(uid uint64) *Client {
	c := h.dismissLocked(uid)
	if c != nil {
		c.user.TokenVersion++
	}
	// What the session proved ends with it, also for someone already away:
	// the card held for the chats that wait shows no staff badge, since an
	// admin's reset may have just turned two-step off. The next socket
	// works it out again.
	if held := h.presentLocked(uid); held != nil {
		held.staffReady = false
		held.refreshCardLocked()
	}
	return c
}

// Unmute lifts a mute on a live connection at once: the hub checks the
// live row's MutedUntil before every line, so clearing only the table
// would keep the person silent until they reconnect.
func (h *Hub) Unmute(userID uint64) {
	h.mu.Lock()
	c := h.clients[userID]
	if c != nil {
		c.user.MutedUntil = nil
	}
	h.mu.Unlock()
	if c != nil {
		c.deliver(noticeFrame("unmuted", "A moderator lifted your mute. You can write again.", time.Time{}))
	}
}
