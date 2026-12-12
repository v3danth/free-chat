package chat

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/text"
	"github.com/v3danth/free-chat/internal/user"
)

// Place rooms: everyone is in the main room, their country's room, their
// city's room and a room for each tag on their card at once, and the rooms
// open by themselves when the first person from there, or with that tag,
// arrives. Places come from the address a socket connects from (geo) and
// are never stored with the person; tags are already public on the card.
// A tag room's key is "#" and the tag in lower case, so "Music" and
// "music" share one.

// PlaceRooms opens and closes place rooms in the database (rooms.SQLiteStore).
type PlaceRooms interface {
	OpenPlace(ctx context.Context, place, name string) (rooms.Room, error)
	ClosePlace(ctx context.Context, id uint64) error
}

const (
	// placeShowFrom is how many people a place room needs before it is the
	// room a person sees first. A lone person shown an empty city room sees
	// nobody; with fewer here, they see the next room out (country, then
	// main) and are still in this one as it fills.
	placeShowFrom = 5
	// placeIdle is how long a place room stays open with nobody in it. A
	// reload or a dropped phone comes back well within it.
	placeIdle = 10 * time.Minute
	// maxRoomName is the room name's limit in the database.
	maxRoomName = 64
)

// placeOf is where a socket connecting from ip is, or nowhere when the
// server has no place lookup.
func (h *Hub) placeOf(ip string) geo.Place {
	if h.Place == nil {
		return geo.Place{}
	}
	return h.Place(ip)
}

// placedBy is where a person at p is placed: in the city they picked
// while it is in the country their address is in, else where the address
// says. The country always comes from the address, so a picked city can
// move someone inside their country and never out of it.
func placedBy(p geo.Place, s user.Settings) geo.Place {
	if holdsPickedCity(p, s) {
		p.City = s.City
	}
	return p
}

// holdsPickedCity reports whether the city in s is in force for someone
// whose address is at p.
func holdsPickedCity(p geo.Place, s user.Settings) bool {
	return s.City != "" && p.Country != "" && s.CityCountry == p.Country
}

// cityRoomName is the name of the city room for p, "" when p has no city
// room. The card shows it as the city, so a card and the city entry in
// that person's hello.places always say the same thing.
func cityRoomName(p geo.Place) string {
	if p.Country == "" || p.City == "" {
		return ""
	}
	return text.Truncate(p.City, maxRoomName)
}

// placeRoomsFor is the place rooms for someone at p, the most specific
// first (city, then country), opened if need be, and the city's among
// them (0: none). hideCity leaves the city room out: a person who hides
// their city is placed by country only. It reads the database only for a
// place with no open room, outside the hub lock.
func (h *Hub) placeRoomsFor(ctx context.Context, p geo.Place, hideCity bool) (ids []uint64, cityRoom uint64) {
	if h.PlaceRooms == nil || p.Country == "" {
		return nil, 0
	}
	ids = make([]uint64, 0, 2)
	if city := cityRoomName(p); city != "" && !hideCity {
		if id, ok := h.placeRoom(ctx, cityPlace(p), city); ok {
			ids, cityRoom = append(ids, id), id
		}
	}
	if id, ok := h.placeRoom(ctx, p.Country, cmp.Or(p.CountryName, p.Country)); ok {
		ids = append(ids, id)
	}
	return ids, cityRoom
}

// cityPlace is the place key of p's city room ("IN/Mumbai"); a country's
// key is its code alone ("IN") and a tag's starts with "#" (tagPlace).
func cityPlace(p geo.Place) string { return p.Country + "/" + p.City }

// tagPlace is the place key of tag's room: "#" and the tag in lower case,
// so "Music" and "music" share one.
func tagPlace(tag string) string { return "#" + strings.ToLower(tag) }

// tagRoom is the room for one tag on a person's card, with its place key
// (tagPlace). The key says which tag the room is for even while the room
// is closed, and so not in Hub.rooms: it opens again with the same id.
type tagRoom struct {
	id  uint64
	key string
}

// tagRoomIDs is the ids of own, in order.
func tagRoomIDs(own []tagRoom) []uint64 {
	ids := make([]uint64, len(own))
	for i, t := range own {
		ids[i] = t.id
	}
	return ids
}

// leaveCityRoomLocked takes c out of its city's room once it hides its
// city, and reports whether c had one. A hidden city places a person by
// country only (placeRoomsFor). Staying in the room only people from that
// city share would go on showing the city, through room_people, to
// everyone in it until the next connect. The room stops being one c may
// pick, so a join cannot bring it back, even when the room is closed now
// and opens again later. The caller holds h.mu for writing.
func (h *Hub) leaveCityRoomLocked(c *Client) bool {
	if c.cityRoom == 0 {
		return false
	}
	h.leaveLocked(c, c.cityRoom)
	c.places = without(c.places, c.cityRoom)
	c.cityRoom = 0
	return true
}

// leaveDroppedTagRoomsLocked takes c out of the room of each tag taken off
// its card since it connected, and reports whether there was one. Staying
// in it would go on showing the tag, through room_people, to everyone
// there. The room stops being one c may pick, as with the city. A tag put
// on the card gets its room at the next connect: opening a room may read
// the database, which must not happen under h.mu. The caller holds h.mu
// for writing.
func (h *Hub) leaveDroppedTagRoomsLocked(c *Client) bool {
	keys := make([]string, 0, len(c.user.Profile.Tags))
	for _, tag := range c.user.Profile.Tags {
		keys = append(keys, tagPlace(tag))
	}
	dropped := func(t tagRoom) bool { return !slices.Contains(keys, t.key) }
	if !slices.ContainsFunc(c.tagRooms, dropped) {
		return false
	}
	for _, t := range c.tagRooms {
		if dropped(t) {
			h.leaveLocked(c, t.id)
		}
	}
	c.tagRooms = slices.DeleteFunc(slices.Clone(c.tagRooms), dropped)
	return true
}

// placesFrameLocked is the message that tells c its own rooms after they
// changed during the visit: its places and its tag rooms, each list whole,
// also the rooms the sweep has closed since, which are still c's. The
// caller holds h.mu.
func placesFrameLocked(c *Client) []byte {
	return encode(placesEvent{
		Type:     "places",
		Places:   c.ownRoomViews(c.places),
		TagRooms: c.ownRoomViews(tagRoomIDs(c.tagRooms)),
	})
}

// placeRoom is the open room for place, opening it in the database first
// when there is none.
func (h *Hub) placeRoom(ctx context.Context, place, name string) (uint64, bool) {
	h.mu.RLock()
	id, ok := h.placeRooms[place]
	h.mu.RUnlock()
	if ok {
		return id, true
	}
	r, err := h.PlaceRooms.OpenPlace(ctx, place, text.Truncate(name, maxRoomName))
	if err != nil {
		slog.Warn("open place room", "err", err)
		return 0, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if id, ok := h.placeRooms[place]; ok { // someone else from there was quicker
		return id, true
	}
	h.addRoomLocked(r)
	return r.ID, true
}

// addRoomLocked makes r live in memory. The caller holds h.mu.
func (h *Hub) addRoomLocked(r rooms.Room) {
	rm := h.newRoom(r)
	rm.emptySince = time.Now()
	h.rooms[r.ID] = rm
	at, _ := slices.BinarySearch(h.order, r.ID)
	h.order = slices.Insert(h.order, at, r.ID)
	if r.Place != "" {
		h.placeRooms[r.Place] = r.ID
	}
}

// firstRoomLocked is the room c sees first: the most specific of its place
// rooms with placeShowFrom people in it, or the main room. The caller holds
// h.mu.
func (h *Hub) firstRoomLocked(places []uint64) uint64 {
	for _, id := range places {
		if r, ok := h.rooms[id]; ok && len(r.members) >= placeShowFrom {
			return id
		}
	}
	return rooms.Main
}

// ownRoomNamesLocked names c's place and tag rooms that are open, as c
// registers, for Client.ownNames. The caller holds h.mu.
func (h *Hub) ownRoomNamesLocked(c *Client) map[uint64]string {
	names := make(map[uint64]string, len(c.places)+len(c.tagRooms))
	for _, id := range slices.Concat(c.places, tagRoomIDs(c.tagRooms)) {
		if r, ok := h.rooms[id]; ok {
			names[id] = r.name
		}
	}
	return names
}

// ownRoomViews names ids, rooms of c's own, for hello and the places
// frame, whether or not each is open now. A room that was not open when c
// registered has no name and is left out: c was not put in it either.
func (c *Client) ownRoomViews(ids []uint64) []roomView {
	views := make([]roomView, 0, len(ids))
	for _, id := range ids {
		if name, ok := c.ownNames[id]; ok {
			views = append(views, roomView{ID: id, Name: name})
		}
	}
	return views
}

// tagRoomsFor is the room for each of tags, opened if need be. A card has
// at most three tags (user.ParseTags), so a person is in six rooms at most.
func (h *Hub) tagRoomsFor(ctx context.Context, tags []string) []tagRoom {
	if h.PlaceRooms == nil {
		return nil
	}
	own := make([]tagRoom, 0, len(tags))
	for _, tag := range tags {
		key := tagPlace(tag)
		if id, ok := h.placeRoom(ctx, key, "#"+tag); ok {
			own = append(own, tagRoom{id: id, key: key})
		}
	}
	return own
}

// joinOwnRooms puts c in the main room, its place rooms and its tag rooms,
// right after hello, so it hears all of them; each sends its history. A
// room the person left stays left, and one they joined is joined again
// (choices.go): hello told the page the same list.
func (h *Hub) joinOwnRooms(c *Client) {
	h.mu.Lock()
	start := h.startRoomsLocked(c)
	h.mu.Unlock()
	for _, id := range start {
		if err := h.join(c, id); err != nil {
			slog.Debug("join own room", "room", id, "err", err)
		}
	}
}

// RunPlaceSweep closes place rooms that have been empty for placeIdle, so
// rooms for places nobody is from today do not pile up.
func (h *Hub) RunPlaceSweep(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			for _, id := range h.idlePlaceRooms(now) {
				if err := h.withDB(func(ctx context.Context) error { return h.PlaceRooms.ClosePlace(ctx, id) }); err != nil {
					slog.Warn("close place room", "room", id, "err", err)
				}
			}
		}
	}
}

// idlePlaceRooms takes place rooms empty since before now-placeIdle out of
// memory and returns their ids, to close in the database.
func (h *Hub) idlePlaceRooms(now time.Time) []uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	var idle []uint64
	for id, r := range h.rooms {
		if r.place == "" || len(r.members) > 0 || now.Sub(r.emptySince) < placeIdle {
			continue
		}
		delete(h.rooms, id)
		delete(h.placeRooms, r.place)
		h.order = slices.DeleteFunc(h.order, func(rid uint64) bool { return rid == id })
		idle = append(idle, id)
	}
	return idle
}
