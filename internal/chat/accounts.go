package chat

// EndAccount ends everything the hub holds for an account its owner just
// deleted (janitor.Accounts), once the row is switched off. The
// connection closes and its live row stops answering Resume. Every chat,
// knock and Leave and block waiting for Undo ends at once for the other
// person, as if the owner had left: nobody waits for someone who is not
// coming back, so their chats get no rejoin grace, their name no hold,
// and no letter may follow. Their lines leave the rooms' history.
func (h *Hub) EndAccount(uid uint64) {
	h.mu.Lock()
	c := h.signOutLocked(uid)
	closed := h.endVisitLocked(c, uid, chatsEndQuietly)
	holds := h.takeHoldsLocked(uid)
	h.mu.Unlock()

	if c != nil {
		c.close()
	}
	tellChatsEnded(uid, closed)
	for _, held := range holds {
		h.settleHold(held)
	}
	h.Forget(0, []uint64{uid})
}
