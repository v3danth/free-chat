package chat

import (
	"context"
	"encoding/json"
	"time"

	"github.com/v3danth/free-chat/internal/karma"
)

// defaultBlockUndo is how long a chat ended by Leave and block waits for
// Undo. The page offers Undo for 10 seconds (LEAVE_UNDO_MS in
// web/room/people.js); the extra time covers a slow network, so an Undo
// pressed at the last moment still finds the chat. It must stay above the
// page's time.
const defaultBlockUndo = 15 * time.Second

// heldDoor is a chat Leave and block ended that Undo may still bring back
// (Hub.held). Only the two connections it was taken from may have it
// back: a reload on either side has already drawn the chat as ended.
type heldDoor struct {
	door          *door
	blocker, peer *Client
	// added is whether the block was new. Karma counts it only once the
	// block is final, so a block taken back leaves no mark on anyone.
	added bool
	// timer ends the chat for good when BlockUndo runs out.
	timer *time.Timer
}

// isFor reports whether held was taken from exactly these two
// connections, so both pages still show the chat as it was.
func (held *heldDoor) isFor(blocker, peer *Client) bool {
	return held != nil && held.blocker == blocker && held.peer == peer
}

// block is mutual and silent: each side simply disappears for the other.
// It takes effect at once. Leave and block (cmd.undo) only sets the chat
// aside for BlockUndo instead of ending it, so its Undo can bring the
// chat back; a block from a card or a knock is final at once.
func (h *Hub) block(c *Client, cmd blockCmd) error {
	target := cmd.user
	if target == c.id() {
		return errSelf
	}
	var added bool
	if err := h.withDB(func(ctx context.Context) (err error) {
		added, err = h.Blocks.Add(ctx, c.id(), target)
		return err
	}); err != nil {
		return err
	}

	k := pairOf(c.id(), target)
	h.mu.Lock()
	c.blocked[target] = struct{}{}
	peer := h.clients[target]
	if peer != nil {
		peer.blocked[c.id()] = struct{}{}
	}
	// A chat set aside cannot come back past a second block, from either
	// side: it ends now.
	earlier := h.takeHoldLocked(k)
	d, hadDoor := h.doors[k]
	delete(h.doors, k)
	held := hadDoor && cmd.undo && peer != nil &&
		h.holdDoorLocked(k, &heldDoor{door: d, blocker: c, peer: peer, added: added})
	h.forgetEndedLocked(c.id(), target)
	h.mu.Unlock()

	if earlier != nil {
		h.settleHold(earlier)
	}
	if added && !held { // a repeat block, or block-unblock-block, must not pile up (karma counts distinct blockers)
		h.karmaBy(target, karma.BlockedBy, c.id())
	}
	c.deliver(presenceFrame("leave", target, nil))
	if peer != nil {
		// A leave alone now means "away for a moment", so their chat is
		// ended the way a real leave ends it, and the block stays silent.
		// A chat set aside ends that way when its Undo time is over.
		if hadDoor && !held {
			peer.deliver(leftFrame(c.id()))
		}
		peer.deliver(presenceFrame("leave", c.id(), nil))
	}
	return nil
}

// unblock lifts c's block on cmd.user. Undo of a Leave and block
// (cmd.undo) also brings the chat back as it was, while the server still
// holds it for the same two connections. When it cannot, both sides are
// told the chat ended, so a page that drew the chat again shows it ended.
func (h *Hub) unblock(c *Client, cmd unblockCmd) error {
	target := cmd.user
	var mine, theirs map[uint64]struct{}
	err := h.withDB(func(ctx context.Context) (err error) {
		if err = h.Blocks.Remove(ctx, c.id(), target); err != nil {
			return err
		}
		if mine, err = h.Blocks.Between(ctx, c.id()); err != nil {
			return err
		}
		theirs, err = h.Blocks.Between(ctx, target)
		return err
	})
	if err != nil {
		return err
	}

	k := pairOf(c.id(), target)
	h.mu.Lock()
	c.blocked = mine
	peer := h.clients[target]
	var visible bool
	var cCard, pCard json.RawMessage
	var shared []uint64
	if peer != nil {
		peer.blocked = theirs
		visible = !blockedLocked(c, peer)
		cCard, pCard = c.compact, peer.compact
		if visible {
			shared = sharedRoomsLocked(c, peer)
		}
	}
	held := h.takeOwnHoldLocked(k, c.id())
	kept := cmd.undo && visible && held.isFor(c, peer) && h.clients[c.id()] == c
	if kept {
		h.doors[k] = held.door
	}
	h.mu.Unlock()

	// A chat that cannot come back ends before the joins: a page that drew
	// it again then moves it from ended to new and offers Knock again.
	if held != nil && !kept && peer != nil {
		peer.deliver(leftFrame(c.id()))
	}
	if cmd.undo && !kept {
		c.deliver(leftFrame(target))
	}
	if visible {
		c.deliver(presenceFrame("join", target, pCard))
		peer.deliver(presenceFrame("join", c.id(), cCard))
		// The block hid each from the other in every room they share (the
		// leave dropped them from the page's room lists, and no change
		// about them came since), so each comes back in those rooms.
		for _, rid := range shared {
			c.deliver(oneChangeFrame(rid, target, true))
			peer.deliver(oneChangeFrame(rid, c.id(), true))
		}
	}
	return nil
}

// holdDoorLocked sets held's door aside for BlockUndo instead of ending
// it, and reports whether it did; a hub shutting down holds nothing. The
// caller holds h.mu.
func (h *Hub) holdDoorLocked(k pair, held *heldDoor) bool {
	if h.closed {
		return false
	}
	held.timer = time.AfterFunc(h.BlockUndo, func() { h.endHold(k, held) })
	h.held[k] = held
	return true
}

// takeHoldLocked removes k's held chat, stops its timer and returns it,
// or nil when there is none. The caller holds h.mu.
func (h *Hub) takeHoldLocked(k pair) *heldDoor {
	held, ok := h.held[k]
	if !ok {
		return nil
	}
	held.timer.Stop()
	delete(h.held, k)
	return held
}

// takeOwnHoldLocked is takeHoldLocked for a chat uid's own block set
// aside: lifting a block never touches a chat the other person's block
// holds. The caller holds h.mu.
func (h *Hub) takeOwnHoldLocked(k pair, uid uint64) *heldDoor {
	if held := h.held[k]; held == nil || held.blocker.id() != uid {
		return nil
	}
	return h.takeHoldLocked(k)
}

// takeHoldsLocked removes every chat set aside by a Leave and block that
// uid made or was the target of, stops their timers and returns them.
// The caller holds h.mu.
func (h *Hub) takeHoldsLocked(uid uint64) []*heldDoor {
	var holds []*heldDoor
	for k := range h.held {
		if _, in := k.other(uid); in {
			holds = append(holds, h.takeHoldLocked(k))
		}
	}
	return holds
}

// endHold runs when held's Undo time is over: nobody took the block back,
// so the chat ends for good. A timer that fires as Undo takes the chat
// back finds it gone and does nothing.
func (h *Hub) endHold(k pair, held *heldDoor) {
	h.mu.Lock()
	if h.held[k] != held {
		h.mu.Unlock()
		return
	}
	delete(h.held, k)
	h.mu.Unlock()
	h.settleHold(held)
}

// settleHold makes held's block final once its chat can no longer come
// back: karma counts the block now, and the person blocked, wherever they
// are connected now, sees the chat end as if the blocker had left.
func (h *Hub) settleHold(held *heldDoor) {
	if held.added {
		h.karmaBy(held.peer.id(), karma.BlockedBy, held.blocker.id())
	}
	h.mu.RLock()
	peer := h.clients[held.peer.id()]
	h.mu.RUnlock()
	if peer != nil {
		peer.deliver(leftFrame(held.blocker.id()))
	}
}

// leftFrame ends the chat with who as if they had left; the person told
// cannot tell it from a real leave, which keeps a block silent.
func leftFrame(who uint64) []byte {
	return encode(doorClosedEvent{Type: "door_closed", With: who, Reason: "left"})
}

func blockedLocked(a, b *Client) bool {
	// Most people block nobody: two length checks skip two map lookups on
	// every member of every room line (4% of the CPU at 10,000 people).
	if len(a.blocked) == 0 && len(b.blocked) == 0 {
		return false
	}
	_, ab := a.blocked[b.id()]
	_, ba := b.blocked[a.id()]
	return ab || ba
}
