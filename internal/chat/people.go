package chat

import (
	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/wire"
)

// peopleShare is the "people" message, everyone online in compact form
// (compactCard), built once and sent to every newcomer until the next
// presence flush. A crowd joining used to cost one list each: at 12,000
// online, deflating the list per newcomer was two thirds of the CPU. Now
// the list is encoded and compressed once and every newcomer gets the same
// bytes (fanout.Prepared).
//
// Reusing it until the next flush is exact. Anything that changed after it
// was built is still in the presence batch, which the newcomer receives
// with everyone else; a change both in the list and in the batch arrives
// twice, and joins and updates are safe to repeat.
type peopleShare struct {
	gen  uint64
	raw  []byte
	prep *fanout.Prepared
}

// peopleFrame is the "people" message (wire.People) for cards, each
// spliced in as it was encoded (compactCard).
func peopleFrame(cards [][]byte) []byte {
	body := 0
	for _, c := range cards {
		body += 1 + wire.VarintLen(uint64(len(c))) + len(c)
	}
	buf := make([]byte, 0, body+6)
	buf = wire.AppendVarint(append(buf, framePeople<<3|2), uint64(body))
	for _, c := range cards {
		buf = wire.AppendBytes(buf, 1, c)
	}
	return buf
}

// peopleLocked is the shared list, built again if a flush (or, without
// batching, any change) happened since. It includes everyone online; the
// client leaves itself out. The caller holds h.mu for writing.
func (h *Hub) peopleLocked() *peopleShare {
	if h.people != nil && h.people.gen == h.peopleGen {
		return h.people
	}
	cards := make([][]byte, 0, len(h.clients))
	for _, c := range h.clients {
		cards = append(cards, c.compact)
	}
	raw := peopleFrame(cards)
	h.people = &peopleShare{gen: h.peopleGen, raw: raw, prep: fanout.NewPrepared(raw)}
	return h.people
}

// peopleChangedLocked notes that someone joined, left or changed their
// card. With batched presence the list stays valid until the flush that
// carries the change; without batching it is rebuilt at once. The caller
// holds h.mu.
func (h *Hub) peopleChangedLocked() {
	if h.PresenceEvery <= 0 {
		h.peopleGen++
	}
}

// sendPeopleLocked sends c the people list: the shared one, or its own
// copy without the people on either side of a block with c. The caller
// holds h.mu for writing.
func (h *Hub) sendPeopleLocked(c *Client) {
	if len(c.blocked) == 0 {
		c.deliverShared(h.peopleLocked())
		return
	}
	cards := make([][]byte, 0, len(h.clients))
	for _, other := range h.clients {
		if !blockedLocked(c, other) {
			cards = append(cards, other.compact)
		}
	}
	c.deliver(peopleFrame(cards))
}

// deliverShared queues a shared message: its prepared frames on the
// fan-out path, its bytes on the goroutine path.
func (c *Client) deliverShared(p *peopleShare) {
	c.mu.Lock()
	if c.fan != nil && !c.closed.Load() {
		c.fan.SendPrepared(p.prep)
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.deliver(p.raw)
}
