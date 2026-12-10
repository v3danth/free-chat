package chat

import "time"

// Read receipts tell the sender how far the other side has read, as one
// "Seen" line. The CEO review's rule (docs/ceo-review-2026-12-10.md,
// section 9): only once both chose to get closer, never on a knock, where
// they would show a woman ignoring someone; and both ways, so turning them
// off also stops seeing others'. Passed on live, never stored.

type seenCmd struct {
	to      uint64
	message uint64
}

func (seenCmd) isCommand() {}

type seenEvent struct {
	Type      string `json:"type"`
	From      uint64 `json:"from"`
	MessageID uint64 `json:"message_id"`
	Timestamp int64  `json:"ts"`
}

// relaySeen passes c's "seen" on when the rule allows it, and otherwise
// drops it without an error: an error would tell the reader that the
// other side turned receipts off.
func (h *Hub) relaySeen(c *Client, cmd seenCmd) {
	h.mu.Lock()
	peer, d, err := h.openPeerLocked(c, cmd.to)
	allowed := err == nil && d.isClose() && !c.user.Settings.NoReceipts && !peer.user.Settings.NoReceipts
	h.mu.Unlock()
	if allowed {
		peer.deliver(encode(seenEvent{Type: "seen", From: c.id(), MessageID: cmd.message, Timestamp: time.Now().Unix()}))
	}
}
