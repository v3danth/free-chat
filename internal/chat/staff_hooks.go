package chat

import "time"

// SignOut ends a live session after logout (see auth.Presence). The live
// row's token version moves with the table's, so Resume refuses the old
// token at once, before the closed socket unregisters. The name is free
// at once too (dismissLocked): Leave, a new password and a deleted
// account all end the visit on purpose.
func (h *Hub) SignOut(userID uint64) {
	h.mu.Lock()
	c := h.signOutLocked(userID)
	h.mu.Unlock()
	if c != nil {
		c.close()
	}
}

// signOutLocked ends uid's visit on purpose and moves their live row's
// token version on, and returns their connection for the caller to close
// (nil when offline). The caller holds h.mu.
func (h *Hub) signOutLocked(uid uint64) *Client {
	c := h.dismissLocked(uid)
	if c != nil {
		c.user.TokenVersion++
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
