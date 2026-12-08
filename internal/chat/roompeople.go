package chat

import (
	"strconv"

	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/rooms"
)

// Who is in each room. The @ list and the mention highlight must offer
// only the people in the room a line is in, and before this the server
// told nobody who that was (docs/room-people.md). Now each person in a
// room is told who else is in it, and nobody outside it is: the full list
// when they join, then who came in and who went out, batched with presence
// and published to that room's log alone. The main room has no list:
// everyone online is in it, and the people list already says who.
//
// The message is "room_people", not "members": members are paid accounts.

// roomChange is the latest change about one person in one room since the
// last flush: in (joined) or out (left). A later change replaces an
// earlier one, so a reconnect within one batch is a single "in".
type roomChange struct {
	who *Client
	in  bool
}

// roomPeopleHead is the start of every "room_people" message, before the
// room id.
const roomPeopleHead = `{"type":"room_people","room_id":`

// roomPeopleFrame is the full list of who is in room rid: ids.
func roomPeopleFrame(rid uint64, ids []uint64) []byte {
	buf := make([]byte, 0, len(roomPeopleHead)+decimalLen(rid)+idListLen(`,"ids":`, ids)+1)
	buf = strconv.AppendUint(append(buf, roomPeopleHead...), rid, 10)
	buf = appendIDList(buf, `,"ids":`, ids)
	return append(buf, '}')
}

// roomChangesFrame says who came into room rid and who went out; an empty
// side is left off.
func roomChangesFrame(rid uint64, in, out []uint64) []byte {
	size := len(roomPeopleHead) + decimalLen(rid) + 1
	if len(in) > 0 {
		size += idListLen(`,"in":`, in)
	}
	if len(out) > 0 {
		size += idListLen(`,"out":`, out)
	}
	buf := strconv.AppendUint(append(make([]byte, 0, size), roomPeopleHead...), rid, 10)
	if len(in) > 0 {
		buf = appendIDList(buf, `,"in":`, in)
	}
	if len(out) > 0 {
		buf = appendIDList(buf, `,"out":`, out)
	}
	return append(buf, '}')
}

// appendIDList appends key and ids as a JSON array.
func appendIDList(buf []byte, key string, ids []uint64) []byte {
	buf = append(append(buf, key...), '[')
	for i, id := range ids {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = strconv.AppendUint(buf, id, 10)
	}
	return append(buf, ']')
}

// idListLen is how many bytes appendIDList writes, so a message is
// allocated once at its final size: the country room's list is tens of
// kilobytes.
func idListLen(key string, ids []uint64) int {
	n := len(key) + 2 + max(len(ids)-1, 0)
	for _, id := range ids {
		n += decimalLen(id)
	}
	return n
}

// decimalLen is how many digits id has in base 10.
func decimalLen(id uint64) int {
	n := 1
	for id >= 10 {
		id /= 10
		n++
	}
	return n
}

// roomPeopleFrameLocked lists everyone in r, less anyone on either side of
// a block with viewer (nil: no one is left out). The caller holds h.mu for
// writing: the ids go through h.idScratch.
func (h *Hub) roomPeopleFrameLocked(r *room, viewer *Client) []byte {
	ids := h.idScratch[:0]
	for m := range r.members {
		if viewer == nil || !blockedLocked(viewer, m) {
			ids = append(ids, m.uid)
		}
	}
	frame := roomPeopleFrame(r.id, ids)
	h.idScratch = ids[:0]
	return frame
}

// sendRoomPeopleLocked sends c, who just joined r, the list of who is in
// it. Someone who blocks nobody gets the shared list, built once and
// reused by every joiner until r's next changes go out. Reusing it until
// then is exact: a change since it was built is still waiting for the next
// flush, which c now hears with everyone in r. Someone with blocks gets
// their own copy without the people on either side of them. The caller
// holds h.mu for writing.
func (h *Hub) sendRoomPeopleLocked(c *Client, r *room) {
	if r.id == rooms.Main {
		return
	}
	if len(c.blocked) > 0 {
		c.deliver(h.roomPeopleFrameLocked(r, c))
		return
	}
	if r.people == nil {
		raw := h.roomPeopleFrameLocked(r, nil)
		r.people = &peopleShare{raw: raw, prep: fanout.NewPrepared(raw)}
	}
	c.deliverShared(r.people)
}

// noteRoomChangeLocked records that c came into r (in) or went out, for
// the next flush; without batching it goes out at once. The main room
// keeps no list. The caller holds h.mu for writing.
func (h *Hub) noteRoomChangeLocked(r *room, c *Client, in bool) {
	if r.id == rooms.Main {
		return
	}
	if r.changes == nil {
		r.changes = make(map[uint64]roomChange)
	}
	if len(r.changes) == 0 {
		h.changedRooms = append(h.changedRooms, r)
	}
	r.changes[c.id()] = roomChange{who: c, in: in}
	if h.PresenceEvery <= 0 {
		h.flushRoomPeopleLocked()
	}
}

// flushRoomPeople tells each room whose people changed since the last
// flush who came in and who went out, in one message published to that
// room alone. RunPresence calls it right after each presence flush, so
// a newcomer's card reaches a listener before their arrival in a room.
// It holds h.mu for writing throughout. On the shared sender each room's
// message is one publish, so that is short; on the goroutine path it
// queues the message on every member, 2.9 ms a second at 8,900 people
// (docs/perf/README.md).
func (h *Hub) flushRoomPeople() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.flushRoomPeopleLocked()
}

// flushRoomPeopleLocked is flushRoomPeople with h.mu held for writing.
func (h *Hub) flushRoomPeopleLocked() {
	for i, r := range h.changedRooms {
		if h.rooms[r.id] == r { // a room closed since has nobody to tell
			r.people = nil // it missed these changes
			h.publishRoomChangesLocked(r)
		}
		clear(r.changes)
		h.changedRooms[i] = nil // a closed room can go
	}
	h.changedRooms = h.changedRooms[:0]
}

// publishRoomChangesLocked sends r's waiting changes to everyone in r.
// The changes about people who block nobody go in one message for the
// whole room. A change about someone with blocks goes in its own message,
// which skips everyone on either side of their blocks, as their room lines
// do. The caller holds h.mu for writing.
func (h *Hub) publishRoomChangesLocked(r *room) {
	ids := h.idScratch[:0]
	for uid, ch := range r.changes {
		switch {
		case len(ch.who.blocked) > 0:
			h.broadcastRoomLocked(r, oneChangeFrame(r.id, uid, ch.in), ch.who)
		case ch.in:
			ids = append(ids, uid)
		}
	}
	ins := len(ids)
	for uid, ch := range r.changes {
		if !ch.in && len(ch.who.blocked) == 0 {
			ids = append(ids, uid)
		}
	}
	if len(ids) > 0 {
		h.broadcastRoomLocked(r, roomChangesFrame(r.id, ids[:ins], ids[ins:]), nil)
	}
	h.idScratch = ids[:0]
}

// oneChangeFrame says that uid came into room rid (in) or went out.
func oneChangeFrame(rid, uid uint64, in bool) []byte {
	one := [1]uint64{uid}
	if in {
		return roomChangesFrame(rid, one[:], nil)
	}
	return roomChangesFrame(rid, nil, one[:])
}

// sharedRoomsLocked is the rooms a and b are both in, the main room left
// out. The caller holds h.mu.
func sharedRoomsLocked(a, b *Client) []uint64 {
	var shared []uint64
	for rid := range a.rooms {
		if _, both := b.rooms[rid]; both && rid != rooms.Main {
			shared = append(shared, rid)
		}
	}
	return shared
}
