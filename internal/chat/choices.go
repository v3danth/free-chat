package chat

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/rooms"
)

// roomChoice is what one person changed about the rooms the server puts
// them in: own rooms (place, tag) they left, and other rooms they joined.
// Kept in memory, so a reconnect keeps it and a restart does not; a few ids
// per person who chose, nothing for everyone else.
type roomChoice struct {
	left   []uint64
	joined []uint64
}

func (rc roomChoice) isEmpty() bool { return len(rc.left) == 0 && len(rc.joined) == 0 }

// withJoin is rc after joining rid.
func (rc roomChoice) withJoin(rid uint64) roomChoice {
	return roomChoice{left: without(rc.left, rid), joined: with(rc.joined, rid)}
}

// withLeave is rc after leaving rid.
func (rc roomChoice) withLeave(rid uint64) roomChoice {
	return roomChoice{left: with(rc.left, rid), joined: without(rc.joined, rid)}
}

func with(ids []uint64, id uint64) []uint64 {
	if slices.Contains(ids, id) {
		return ids
	}
	return append(slices.Clip(ids), id)
}

func without(ids []uint64, id uint64) []uint64 {
	return slices.DeleteFunc(slices.Clone(ids), func(x uint64) bool { return x == id })
}

// roomsFor is the rooms a connection starts in: the main room, then own
// minus the ones left, then the others joined. The main room cannot be
// left: it is where everyone can always talk.
func (rc roomChoice) roomsFor(own []uint64) []uint64 {
	ids := make([]uint64, 0, 1+len(own)+len(rc.joined))
	ids = append(ids, rooms.Main)
	for _, id := range own {
		if !slices.Contains(rc.left, id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, id := range rc.joined {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// rememberChoiceLocked records a join or leave by uid. The caller holds h.mu.
func (h *Hub) rememberChoiceLocked(uid, rid uint64, joined bool) {
	if rid == rooms.Main {
		return
	}
	rc := h.choices[uid]
	if joined {
		rc = rc.withJoin(rid)
	} else {
		rc = rc.withLeave(rid)
	}
	if rc.isEmpty() {
		delete(h.choices, uid)
		return
	}
	h.choices[uid] = rc
}

// startRoomsLocked is the rooms c starts in, its choices applied, keeping
// only rooms still open that c may pick (canPickLocked). A room joined on
// an earlier visit may not be c's any more: the city room of a place c has
// left, one c hid its city from, or the room of a tag c took off its card.
// The caller holds h.mu.
func (h *Hub) startRoomsLocked(c *Client) []uint64 {
	own := slices.Concat(c.places, tagRoomIDs(c.tagRooms))
	ids := h.choices[c.id()].roomsFor(own)
	return slices.DeleteFunc(ids, func(id uint64) bool {
		r, open := h.rooms[id]
		return !open || !canPickLocked(c, r)
	})
}

// ChoiceStore keeps room choices across restarts (rooms.ChoiceStore).
type ChoiceStore interface {
	Choices(ctx context.Context, userID uint64) (left, joined []uint64, err error)
	Save(ctx context.Context, userID, roomID uint64, joined bool) error
}

// choiceWrite bounds one save, so a slow disk never holds a command.
const choiceWrite = 2 * time.Second

// loadChoices reads uid's saved choices into memory before they connect,
// once per server run for someone who chose: after that, memory is
// current. Someone who never chose (nearly everyone) has no entry and is
// read again on each connect; that read costs 4 us
// (BenchmarkChoicesOfSomeoneWhoNeverChose), less than keeping an entry for
// every visitor. A failed read starts them with no choices, the same as
// before they chose.
func (h *Hub) loadChoices(ctx context.Context, uid uint64) {
	if h.Choices == nil {
		return
	}
	h.mu.Lock()
	_, known := h.choices[uid]
	h.mu.Unlock()
	if known {
		return
	}
	left, joined, err := h.Choices.Choices(ctx, uid)
	if err != nil {
		slog.Warn("room choices not loaded", "user", uid, "err", err)
		return
	}
	if len(left) == 0 && len(joined) == 0 {
		return
	}
	h.mu.Lock()
	if _, known := h.choices[uid]; !known {
		h.choices[uid] = roomChoice{left: left, joined: joined}
	}
	h.mu.Unlock()
}

// saveChoice writes one join or leave. The main room is never saved: it
// cannot be left. A failed write is logged; memory still has it until a
// restart.
func (h *Hub) saveChoice(uid, rid uint64, joined bool) {
	if h.Choices == nil || rid == rooms.Main {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), choiceWrite)
	defer cancel()
	if err := h.Choices.Save(ctx, uid, rid, joined); err != nil {
		slog.Warn("room choice not saved", "user", uid, "room", rid, "err", err)
	}
}
