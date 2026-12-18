package chat

import (
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/rooms"
)

type room struct {
	id      uint64
	name    string
	members map[*Client]struct{}
	recent  []chatEvent // oldest first, at most HistoryLimit
	// topic is the room's log on the shared sender (nil without one):
	// a line is published once and every member on the sender reads it
	// from there (docs/perf/design-room-log.md). plain are the members
	// the sender could not take, who still get each line queued.
	topic *fanout.Topic
	plain map[*Client]struct{}
	// place is a place room's location ("IN", "IN/Mumbai"); empty for the
	// main room and admins' rooms. emptySince is when its last member
	// left, for RunPlaceSweep.
	place      string
	emptySince time.Time
	// people is the list of who is in the room, as joiners who block
	// nobody get it, built once and shared until the room's next changes go
	// out; nil when out of date. changes are who came in or went out since
	// the last flush, by user id (roompeople.go).
	people  *peopleShare
	changes map[uint64]roomChange
}

func (r *room) push(ev chatEvent, limit int) {
	if limit <= 0 {
		return
	}
	if len(r.recent) == limit {
		r.recent = slices.Delete(r.recent, 0, 1)
	}
	r.recent = append(r.recent, ev)
}

// join puts c in room rid and sends, on a first join, the list of who is
// in it, then its history. A room c may not pick answers as if it did not
// exist, so a made-up join learns nothing about the room. So does a socket
// the person has replaced since: its joins can still be on their way
// (joinOwnRooms), and once in a room it would never leave it, so its
// unregister would tell the room the person went out while their live
// socket is in it.
func (h *Hub) join(c *Client, rid uint64) error {
	h.mu.Lock()
	r, ok := h.rooms[rid]
	if !ok || h.clients[c.id()] != c || !canPickLocked(c, r) {
		h.mu.Unlock()
		return errNoRoom
	}
	_, already := r.members[c]
	r.members[c] = struct{}{}
	c.rooms[rid] = struct{}{}
	if !already {
		// The list comes before the history, so the page knows who is in
		// the room when it draws the history's mentions.
		h.sendRoomPeopleLocked(c, r)
	}
	history := make([]chatEvent, 0, len(r.recent))
	for _, ev := range r.recent {
		if _, hidden := c.blocked[ev.SenderID]; !hidden {
			history = append(history, ev)
		}
	}
	// History (and the list) is queued before c reads the room's log,
	// under the same lock as the snapshot, so no line or change is missed
	// or sent twice, and they come first.
	c.deliver(historyFrame(rid, history))
	// Joining a room one is already in (the server puts everyone in their
	// own rooms on arrival) only sends the history again: subscribing anew
	// would move c's place in the room's log to now and skip lines in
	// flight.
	if already {
		h.mu.Unlock()
		return nil
	}
	if r.topic != nil && c.fan != nil {
		r.topic.Subscribe(c.fan)
	} else {
		r.plain[c] = struct{}{}
	}
	h.noteRoomChangeLocked(r, c, true)
	h.mu.Unlock()
	return nil
}

// canPickLocked reports whether c may be in r: the main room and admins'
// rooms are for everyone; a place or tag room only for the people from
// there or with that tag, as hello offers them. Room ids are small
// counting numbers, so without this check a made-up join could read any
// city's room and, with room_people, see who is in it. The caller holds
// h.mu.
func canPickLocked(c *Client, r *room) bool {
	isThisRoom := func(t tagRoom) bool { return t.id == r.id }
	return r.place == "" || slices.Contains(c.places, r.id) || slices.ContainsFunc(c.tagRooms, isThisRoom)
}

func (h *Hub) sendRoom(c *Client, cmd roomSendCmd) error {
	h.mu.RLock()
	_, member := c.rooms[cmd.room]
	h.mu.RUnlock()
	if !member {
		return errNotInRoom
	}
	if cmd.mediaID != 0 {
		if err := h.gifPaceIn(c, cmd.room, time.Now()); err != nil {
			return err
		}
	}

	out, err := h.prepare(c, cmd.content, cmd.mediaID, cmd.confirm, destination{room: cmd.room})
	if err != nil {
		return err
	}
	if cmd.mediaID != 0 && !out.att.RoomGIF {
		return errRoomText
	}
	m := message.NewRoom(h.IDs.Next(), cmd.room, c.id(), out.name, out.body, cmd.mediaID)
	ev := roomEvent(m, h.roomImage(m, out.att), out.filtered)
	ev.ReplyTo = answeredID(cmd.replyTo, m.ID)
	var notice []byte
	if calls := callsIn(out.body); calls != 0 {
		ev.Call, notice = h.markCall(c, cmd.room, calls)
	}
	frame := roomLineFrame(ev)

	h.mu.Lock()
	if r, ok := h.rooms[cmd.room]; ok {
		if cmd.mediaID != 0 {
			c.lastRoomGIF = time.Now()
		}
		r.push(ev, h.HistoryLimit)
		h.introduceRoomLocked(c, r)
		h.broadcastRoomLocked(r, frame, c)
	}
	h.mu.Unlock()
	if notice != nil {
		c.deliver(notice) // after the line, which went out plain
	}
	h.store(m)
	return nil
}

// roomGIFEvery is how long a person waits between GIFs in rooms. A room
// is for talk: GIFs are an aside, and a wall of them pushes the talk off
// a phone's screen.
const roomGIFEvery = 30 * time.Second

// gifPaceIn says whether c may post a GIF to room rid at now: one every
// roomGIFEvery across rooms, and never straight after their own GIF in
// that room, however long ago, so a quiet room cannot fill with one
// person's GIFs. Staff with no limits are held to neither.
func (h *Hub) gifPaceIn(c *Client, rid uint64, now time.Time) error {
	if c.user.Role.Unlimited() {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if now.Sub(c.lastRoomGIF) < roomGIFEvery {
		return errGIFPace
	}
	if r, ok := h.rooms[rid]; ok && len(r.recent) != 0 {
		if last := r.recent[len(r.recent)-1]; last.SenderID == c.id() && last.mediaID != 0 {
			return errGIFInARow
		}
	}
	return nil
}

// newRoom is an empty live room, with its log when there is a sender.
func (h *Hub) newRoom(r rooms.Room) *room {
	rm := &room{id: r.ID, name: r.Name, place: r.Place, members: make(map[*Client]struct{}), plain: make(map[*Client]struct{})}
	if h.sender != nil {
		rm.topic = h.sender.NewTopic()
	}
	return rm
}

// broadcastRoomLocked sends frame to everyone in r, except anyone on
// either side of a block with from (nil: no one is skipped). On the
// shared sender this is one publish, whatever the room's size; the skip
// list comes from from's own block set, which holds both directions
// (block and unblock update both people), so it costs the blocks, not the
// room. The caller holds h.mu.
func (h *Hub) broadcastRoomLocked(r *room, frame []byte, from *Client) {
	if r.topic != nil {
		var skip []*fanout.Conn
		if from != nil {
			for uid := range from.blocked {
				if m := h.clients[uid]; m != nil && m.fan != nil {
					if _, in := r.members[m]; in {
						skip = append(skip, m.fan)
					}
				}
			}
		}
		r.topic.Publish(frame, skip)
	}
	members := r.members
	if r.topic != nil {
		members = r.plain
	}
	for m := range members {
		if from == nil || !blockedLocked(m, from) {
			m.deliver(frame)
		}
	}
}

// OpenRoom shows an admin's new or reopened room to everyone at once, so
// no restart is needed. Opening a room that is already live renames it.
func (h *Hub) OpenRoom(r rooms.Room) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rm, ok := h.rooms[r.ID]; ok {
		rm.name = r.Name
	} else {
		h.rooms[r.ID] = h.newRoom(r)
		// Ids grow with age, so a reopened room goes back to its old place.
		at, _ := slices.BinarySearch(h.order, r.ID)
		h.order = slices.Insert(h.order, at, r.ID)
	}
	h.broadcastRoomsLocked()
}

// RenameRoom shows a room's new name to everyone. A room that is not live
// is left alone.
func (h *Hub) RenameRoom(id uint64, name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rm, ok := h.rooms[id]
	if !ok {
		return
	}
	rm.name = name
	h.broadcastRoomsLocked()
}

// CloseRoom takes a room away from everyone. Its members stop getting its
// lines at once; their clients see it gone from the list and move to the
// main room. It returns the name the room had, for the audit log.
func (h *Hub) CloseRoom(id uint64) (name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rm, ok := h.rooms[id]
	if !ok {
		return ""
	}
	for member := range rm.members {
		delete(member.rooms, id)
		if rm.topic != nil && member.fan != nil {
			rm.topic.Unsubscribe(member.fan)
		}
	}
	delete(h.rooms, id)
	delete(h.placeRooms, rm.place)
	h.order = slices.DeleteFunc(h.order, func(rid uint64) bool { return rid == id })
	h.broadcastRoomsLocked()
	return rm.name
}

// RoomSizes counts who is in each live room, for the desk.
func (h *Hub) RoomSizes() map[uint64]int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	sizes := make(map[uint64]int, len(h.rooms))
	for id, rm := range h.rooms {
		sizes[id] = len(rm.members)
	}
	return sizes
}

// broadcastRoomsLocked rebuilds the room list and sends it to everyone.
// The frame is encoded once and the same bytes go to every socket; room
// changes are rare admin actions, so one pass over clients is fine. The
// caller holds h.mu.
func (h *Hub) broadcastRoomsLocked() {
	h.roomList = h.roomListLocked()
	frame := encode(roomsEvent{Type: "rooms", Rooms: h.roomList})
	for _, c := range h.clients {
		c.deliver(frame)
	}
}

// roomListLocked is the live rooms everyone may pick, in the order people
// see them: the main room and admins' rooms. Place rooms are not in it;
// each person gets their own in hello. It is a fresh slice each time, so
// hello can share the cached one without a copy. The caller holds h.mu.
func (h *Hub) roomListLocked() []roomView {
	list := make([]roomView, 0, len(h.order))
	for _, rid := range h.order {
		if r := h.rooms[rid]; r.place == "" {
			list = append(list, roomView{ID: rid, Name: r.name})
		}
	}
	return list
}
