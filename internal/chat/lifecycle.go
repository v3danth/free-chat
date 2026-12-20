package chat

import (
	"time"

	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/user"
)

func (h *Hub) register(c *Client) {
	h.stats.connects.Add(1)
	h.mu.Lock()
	if old, ok := h.clients[c.id()]; ok {
		h.creditTimeLocked(old) // it will not count as current when it unregisters
		h.detachLocked(old)     // a reconnect replaces the old socket; doors survive
		c.spam = old.spam
		c.visitFrom, c.heldUntil = old.visitFrom, old.heldUntil // they never left: the same visit goes on
	}
	h.welcomeBackLocked(c)
	h.takeBackNameLocked(c)
	h.clients[c.id()] = c
	h.stats.online.Store(int64(len(h.clients)))
	h.noteOnlineLocked(c)

	h.peopleChangedLocked()
	// The people list goes first, so the client has it when hello arrives.
	h.sendPeopleLocked(c)
	doors := []doorView{}
	for p, d := range h.doors {
		if other, ok := p.other(c.id()); ok {
			doors = append(doors, h.doorViewLocked(d, c.id(), other))
		}
	}
	card := c.compact
	c.ownNames = h.ownRoomNamesLocked(c)
	// hello goes out before the lock is released, so nothing sent to this
	// client (a DM, someone else's join) can arrive ahead of it.
	c.deliver(encode(helloEvent{
		Type:  "hello",
		Wire:  WireVersion,
		You:   selfOfClient(c.user, c),
		Rooms: h.roomList,
		RateLimit: rateLimitView{
			Limit:     h.Limiter.Config().Rate,
			Window:    int64(h.Limiter.Config().Window / time.Second),
			Remaining: h.Limiter.Remaining(c.id()),
			ResetIn:   ceilSeconds(h.Limiter.ResetIn(c.id())),
		},
		Pace:            h.paceView(),
		Doors:           doors,
		Places:          c.ownRoomViews(c.places),
		TagRooms:        c.ownRoomViews(tagRoomIDs(c.tagRooms)),
		In:              h.startRoomsLocked(c),
		FirstRoom:       h.firstRoomLocked(c.places),
		LetterTo:        h.letterToLocked(c, time.Now()),
		Busy:            h.busyLocked(c.places),
		StaffReady:      c.staffReady,
		KeepDeletedDays: int(h.KeepDeleted / (24 * time.Hour)),
		CallICE:         h.CallICE,
		Direct:          h.direct,
	}))
	h.mu.Unlock()

	h.announce(c, "join", card)
	h.touch(c.id())
}

// doorViewLocked is door d as viewer sees it in hello. A peer who is away
// is sent with their card, because viewer's list of who is online no
// longer has them. The caller holds h.mu.
func (h *Hub) doorViewLocked(d *door, viewer, other uint64) doorView {
	v := doorView{With: other, Open: d.open, KnockedByMe: !d.open && d.knocker == viewer,
		Knock: d.knock, ladderView: d.ladder(viewer, other)}
	peer, online := h.clients[other]
	if !online {
		a, away := h.absent[other]
		if !away {
			return v
		}
		peer, v.Away, v.Card = a.last, true, a.last.compact
	}
	if d.isClose() {
		revealed := user.ToRevealed(peer.shownUser(), peer.since, h.photoFor(peer.user, viewer))
		v.Peer = &revealed
	}
	return v
}

func (h *Hub) unregister(c *Client) {
	var closed []closedDoor
	h.mu.Lock()
	h.detachLocked(c)
	current := h.clients[c.id()] == c
	if current {
		h.creditTimeLocked(c)
		delete(h.clients, c.id())
		h.peopleChangedLocked()
		h.stats.online.Store(int64(len(h.clients)))
		h.noteOnlineLocked(nil)
		// A chat begun after the server ended this visit (a knock in the
		// moment before the socket closed) ends as the visit's did.
		if c.farewell != chatsWait {
			closed = h.endChatsNowLocked(c, c.id(), c.farewell, time.Now())
		}
		h.holdChatsLocked(c)
		h.holdNameLocked(c)
	}
	h.mu.Unlock()

	if current {
		tellChatsEnded(c.id(), closed)
		h.announce(c, "leave", nil)
		h.touch(c.id())
	}
}

// holdChatsLocked starts c's grace period when c leaves anything worth
// keeping: a door, a declined knock, or a run of repeated lines. Their
// peers see them leave the room at once, but the chats wait RejoinGrace
// for them to reconnect. The caller holds h.mu.
func (h *Hub) holdChatsLocked(c *Client) {
	if h.closed {
		return
	}
	uid := c.id()
	repeating := c.spam.lines.isRecent(time.Now())
	if !repeating && !h.hasChatsLocked(uid) {
		return
	}
	a := &absence{last: c}
	a.timer = time.AfterFunc(h.RejoinGrace, func() { h.endAbsence(uid, a) })
	h.absent[uid] = a
}

// hasChatsLocked reports whether uid is in a door or a declined pair. The
// caller holds h.mu.
func (h *Hub) hasChatsLocked(uid uint64) bool {
	for p := range h.doors {
		if p.lo == uid || p.hi == uid {
			return true
		}
	}
	for p := range h.declined {
		if p.lo == uid || p.hi == uid {
			return true
		}
	}
	return false
}

// welcomeBackLocked ends c's grace period when they reconnect in time, so
// their chats go on and their run of repeated lines still counts. The
// caller holds h.mu.
func (h *Hub) welcomeBackLocked(c *Client) {
	if a := h.takeAbsenceLocked(c.id()); a != nil {
		c.spam = a.last.spam
	}
}

// takeAbsenceLocked ends uid's grace period, if they are in one, and
// returns it, or nil. Its timer is stopped, so the chats it held are the
// caller's to keep or end. The caller holds h.mu.
func (h *Hub) takeAbsenceLocked(uid uint64) *absence {
	a, ok := h.absent[uid]
	if !ok {
		return nil
	}
	a.timer.Stop()
	delete(h.absent, uid)
	return a
}

// endAbsence runs when a's grace period is over: the person did not come
// back, so their chats end as if they had just left. A timer that fires
// as they reconnect finds a gone from absent and does nothing.
func (h *Hub) endAbsence(uid uint64, a *absence) {
	h.mu.Lock()
	if h.absent[uid] != a {
		h.mu.Unlock()
		return
	}
	delete(h.absent, uid)
	closed := h.endChatsLocked(a.last, time.Now())
	h.mu.Unlock()
	tellChatsEnded(uid, closed)
}

// farewell is how the end of a visit treats the person's chats: whether
// they wait for a return, and whether a letter may follow them.
type farewell uint8

const (
	// chatsWait: a dropped socket, a reconnect elsewhere, or a new
	// password, whose tab comes straight back. Chats wait RejoinGrace.
	chatsWait farewell = iota
	// chatsEndWithLetters: Leave or a kick. Nobody is coming back to these
	// chats, so they end at once, and a letter may follow an open chat
	// between members, as when a grace period runs out (review note 23).
	chatsEndWithLetters
	// chatsEndQuietly: a ban, or a deleted account. The chats end at once,
	// no letter may follow, and a letter either side could still write
	// the other is off too: a ban for harassing someone must not end in a
	// letter to them (review note 22).
	chatsEndQuietly
)

// endChatsNowLocked ends every chat of uid at once, whether they are
// connected or in their grace period after a drop, as how says, and
// returns the online peers to tell. leaver is uid's connection, or the
// last one while away (presentLocked); nil when they are gone, and then
// no letter can be noted. A run of repeated lines held for them while
// away still counts for the grace after Leave or a kick, as it does when
// the socket closes after them: otherwise leaving, with the socket closed
// first, would wipe the count (finding F105). The caller holds h.mu.
func (h *Hub) endChatsNowLocked(leaver *Client, uid uint64, how farewell, now time.Time) []closedDoor {
	away := h.takeAbsenceLocked(uid)
	if how == chatsEndQuietly {
		h.forgetAllEndedLocked(uid)
		return h.closedQuietlyLocked(h.removeChatsLocked(uid))
	}
	if leaver == nil {
		return nil
	}
	closed := h.endChatsLocked(leaver, now)
	if away != nil {
		h.holdChatsLocked(away.last)
	}
	return closed
}

// closedQuietlyLocked is the peers to tell about chats that ended with no
// letter: the online ones among chats, keyed by the other person. The
// caller holds h.mu.
func (h *Hub) closedQuietlyLocked(chats map[uint64]*door) []closedDoor {
	closed := make([]closedDoor, 0, len(chats))
	for other := range chats {
		if peer, online := h.clients[other]; online {
			closed = append(closed, closedDoor{peer: peer})
		}
	}
	return closed
}

// tellChatsEnded tells each peer in closed that their chat with uid has
// ended, and until when they may write uid a letter. With no letter the
// frame is the same as a real leave's (leftFrame), which keeps a ban and
// a block silent.
func tellChatsEnded(uid uint64, closed []closedDoor) {
	for _, cd := range closed {
		cd.peer.deliver(encode(doorClosedEvent{Type: "door_closed", With: uid, Reason: "left", LetterUntil: cd.letterUntil}))
	}
}

// endVisitLocked ends the chats of uid, whose visit the server just ended
// on purpose, at once as how says, and marks their connection c (nil when
// offline) so a chat begun before it closes ends the same way. It returns
// the peers to tell. The caller holds h.mu.
func (h *Hub) endVisitLocked(c *Client, uid uint64, how farewell) []closedDoor {
	if c != nil {
		c.farewell = how
	}
	return h.endChatsNowLocked(h.presentLocked(uid), uid, how, time.Now())
}

// holdNameLocked keeps c's name for RejoinGrace after their last socket
// closes. A reload, a lost signal or a locked phone must not let a
// stranger sign up as them meanwhile: the sign-up would end their session
// (auth's claimName), and the stranger would wear their face, which comes
// from the name. A hold is unseen, so only a visit of NameHoldAfter earns
// one; a shorter visit that began during a hold brings that hold back
// until its old end, never later. So a reload keeps the name safe, but
// connecting for a moment again and again cannot keep it for good. The
// caller holds h.mu.
func (h *Hub) holdNameLocked(c *Client) {
	if h.closed || c.sentAway {
		return
	}
	now := time.Now()
	until := c.heldUntil
	if now.Sub(c.visitFrom) >= h.NameHoldAfter {
		until = now.Add(h.RejoinGrace)
	}
	if !until.After(now) {
		return
	}
	uid := c.id()
	h.releaseNameLocked(uid)
	hold := &nameHold{name: c.user.Profile.Name, until: until}
	hold.timer = time.AfterFunc(until.Sub(now), func() { h.endNameHold(uid, hold) })
	h.heldNames[uid] = hold
}

// takeBackNameLocked ends the hold on c's name now that c is back, and
// keeps on c when it would have ended, for holdNameLocked: if this visit
// is too short to earn a hold of its own, its end brings that one back.
// The caller holds h.mu.
func (h *Hub) takeBackNameLocked(c *Client) {
	if hold, ok := h.heldNames[c.id()]; ok {
		c.heldUntil = hold.until
		h.releaseNameLocked(c.id())
	}
}

// releaseNameLocked frees uid's name hold, if there is one: they came
// back, or the server sent them away. The caller holds h.mu.
func (h *Hub) releaseNameLocked(uid uint64) {
	hold, ok := h.heldNames[uid]
	if !ok {
		return
	}
	hold.timer.Stop()
	delete(h.heldNames, uid)
}

// endNameHold runs when hold's grace period is over: the person did not
// come back, so their name may go to someone new. A timer that fires as
// they reconnect finds hold gone and does nothing.
func (h *Hub) endNameHold(uid uint64, hold *nameHold) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.heldNames[uid] == hold {
		delete(h.heldNames, uid)
	}
}

// dismissLocked marks uid's visit as ended by the server on purpose, so
// their name does not wait for a return that will not come, and returns
// their live connection (nil when offline) for the caller to close. It
// frees a hold left by an earlier drop too: the browser's Leave can close
// its socket before its logout request arrives. The caller holds h.mu.
func (h *Hub) dismissLocked(uid uint64) *Client {
	c := h.clients[uid]
	if c != nil {
		c.sentAway = true
	}
	h.releaseNameLocked(uid)
	return c
}

// closedDoor is a peer to tell that their chat with someone who left has
// ended, and until when they may still write them a letter (0: no letter).
type closedDoor struct {
	peer        *Client
	letterUntil int64
}

// endChatsLocked removes every door and declined pair of leaver, noting
// each open chat between members so a letter may follow it, and returns
// the online peers whose door closed, who must be told. The caller holds
// h.mu.
func (h *Hub) endChatsLocked(leaver *Client, now time.Time) []closedDoor {
	var closed []closedDoor
	for other, d := range h.removeChatsLocked(leaver.id()) {
		var until int64
		if peer := h.presentLocked(other); d.open && peer != nil {
			until = h.recordEndedLocked(leaver, peer, now)
		}
		if peer, online := h.clients[other]; online {
			closed = append(closed, closedDoor{peer: peer, letterUntil: until})
		}
	}
	return closed
}

// removeChatsLocked deletes every door (an open chat or a knock) and
// declined pair uid is in, and returns the doors, keyed by the other
// person; nil when there were none. The caller holds h.mu.
func (h *Hub) removeChatsLocked(uid uint64) map[uint64]*door {
	var removed map[uint64]*door
	for p, d := range h.doors {
		other, ok := p.other(uid)
		if !ok {
			continue
		}
		delete(h.doors, p)
		if removed == nil {
			removed = make(map[uint64]*door)
		}
		removed[other] = d
	}
	for p := range h.declined {
		if p.lo == uid || p.hi == uid {
			delete(h.declined, p)
		}
	}
	return removed
}

// presentLocked is uid's live connection, or the last one while they are
// in their grace period; nil when they are gone. The caller holds h.mu.
func (h *Hub) presentLocked(uid uint64) *Client {
	if c, online := h.clients[uid]; online {
		return c
	}
	if a, away := h.absent[uid]; away {
		return a.last
	}
	return nil
}

// Close disconnects everyone; used on server shutdown.
func (h *Hub) Close() {
	if h.reader != nil {
		defer h.reader.Close() // last: the sender removes its sockets first
	}
	if h.sender != nil {
		defer h.sender.Close() // after the close frames are queued
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, c := range h.clients {
		h.detachLocked(c)
	}
	for uid := range h.absent {
		h.takeAbsenceLocked(uid)
	}
	for k := range h.held {
		h.takeHoldLocked(k)
	}
	for uid := range h.heldNames {
		h.releaseNameLocked(uid)
	}
}

func (h *Hub) detachLocked(c *Client) {
	for rid := range c.rooms {
		h.leaveLocked(c, rid)
	}
	c.close()
}

// leaveLocked takes c out of room rid, tells the room's people with the
// next flush, and reports whether c was in it. A leave for a room c is not
// in changes nothing: it once moved an empty room's emptySince, so a
// script could keep any place room open by leaving it again and again.
// The caller holds h.mu for writing.
func (h *Hub) leaveLocked(c *Client, rid uint64) bool {
	delete(c.rooms, rid)
	r, ok := h.rooms[rid]
	if !ok {
		return false
	}
	if _, in := r.members[c]; !in {
		return false
	}
	delete(r.members, c)
	delete(r.plain, c)
	if len(r.members) == 0 {
		r.emptySince = time.Now()
	}
	if r.topic != nil && c.fan != nil {
		r.topic.Unsubscribe(c.fan)
	}
	h.noteRoomChangeLocked(r, c, false)
	return true
}

// paceView is the burst limit for hello, or nil when there is none.
// sendWait is how long until uid may send again after errRateLimited:
// the end of whichever limit, burst or minute, is used up.
func (h *Hub) sendWait(uid uint64) time.Duration {
	var wait time.Duration
	if h.BurstLimiter != nil && h.BurstLimiter.Remaining(uid) == 0 {
		wait = h.BurstLimiter.ResetIn(uid)
	}
	if h.Limiter.Remaining(uid) == 0 {
		wait = max(wait, h.Limiter.ResetIn(uid))
	}
	return wait
}

func (h *Hub) paceView() *paceView {
	if h.BurstLimiter == nil {
		return nil
	}
	cfg := h.BurstLimiter.Config()
	return &paceView{Lines: cfg.Rate, Seconds: int64(cfg.Window / time.Second)}
}

// defaultKarmaTimeUnit is the time in the room worth one karma.TimeOnline.
const defaultKarmaTimeUnit = 10 * time.Minute

// creditTimeLocked gives karma for c's time online, one event per
// KarmaTimeUnit (karma caps them per day). The caller holds h.mu.
func (h *Hub) creditTimeLocked(c *Client) {
	unit := h.KarmaTimeUnit
	if unit <= 0 {
		unit = defaultKarmaTimeUnit
	}
	for range int(time.Since(c.since) / unit) {
		h.karma(c.id(), karma.TimeOnline)
	}
}
