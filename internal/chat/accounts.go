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
	h.takeAbsenceLocked(uid)
	chats := h.removeChatsLocked(uid)
	holds := h.takeHoldsLocked(uid)
	h.forgetAllEndedLocked(uid)
	peers := make([]*Client, 0, len(chats))
	for other := range chats {
		if peer, online := h.clients[other]; online {
			peers = append(peers, peer)
		}
	}
	h.mu.Unlock()

	if c != nil {
		c.close()
	}
	for _, peer := range peers {
		peer.deliver(leftFrame(uid))
	}
	for _, held := range holds {
		h.settleHold(held)
	}
	h.Forget(0, []uint64{uid})
}
