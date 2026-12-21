package chat

import (
	"slices"

	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/user"
)

// OnlineIDs lists everyone connected right now.
func (h *Hub) OnlineIDs() []uint64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	ids := make([]uint64, 0, len(h.clients))
	for uid := range h.clients {
		ids = append(ids, uid)
	}
	return ids
}

// OnlineUser is a connected user's live row (see auth.Presence).
func (h *Hub) OnlineUser(uid uint64) (user.User, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c, ok := h.clients[uid]
	if !ok {
		return user.User{}, false
	}
	return c.user, true
}

// selfWithCity is what u sees about themselves: their own city too, even
// when they hide it from others, so the settings screen can name what is
// hidden.
func selfWithCity(u user.User, city string) user.Self {
	self := user.ToSelf(u)
	self.City = city
	return self
}

// selfAt is what u will see about themselves on their next connect from
// found: the answer to a save that changes their city, which the socket
// they have now does not show until it reconnects.
func selfAt(u user.User, found geo.Place) user.Self {
	self := selfWithCity(u, cityRoomName(placedBy(found, u.Settings)))
	self.CityCountry, self.CityPicked = found.Country, holdsPickedCity(found, u.Settings)
	self.Risky = self.Risky || user.IsRiskyCountry(found.Country)
	return self
}

// selfOfClient is what c's person sees about themselves on this socket:
// their city, whether they picked it, and a picked city that does not
// hold here because the socket is in another country. The caller holds
// h.mu, or owns c before it is registered.
func selfOfClient(u user.User, c *Client) user.Self {
	self := selfWithCity(u, c.city)
	self.CityCountry, self.CityPicked = c.cityCountry, c.cityPicked
	self.Risky = self.Risky || user.IsRiskyCountry(c.cityCountry)
	if !c.cityPicked && c.cityCountry != "" {
		self.CityWas = u.Settings.City
	}
	return self
}

// selfOf is u's Self with the city of their live socket. The city is
// never stored, so only the hub knows it; offline, there is none.
func (h *Hub) selfOf(u user.User) user.Self {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if c, ok := h.clients[u.ID]; ok {
		return selfOfClient(u, c)
	}
	return selfWithCity(u, "")
}

// IsNameInUse reports whether name belongs to someone here: connected, or
// dropped off after a real visit (NameHoldAfter) less than RejoinGrace ago
// and may still come back. Sign-up
// asks before handing out a name, and then takes the name over in the
// users table, so both must agree on when two names are the same
// (user.NameKey: case, accents and look-alike letters ignored). Otherwise
// "BiII" could sign up while "Bill" is online and pass as them.
func (h *Hub) IsNameInUse(name string) bool {
	key := user.NameKey(name)
	for _, taken := range h.namesInUse() {
		if user.NameKey(taken) == key {
			return true
		}
	}
	return false
}

// namesInUse copies the names of everyone connected and every held name,
// so they can be folded without holding the lock.
func (h *Hub) namesInUse() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	names := make([]string, 0, len(h.clients)+len(h.heldNames))
	for _, c := range h.clients {
		names = append(names, c.user.Profile.Name)
	}
	for _, hold := range h.heldNames {
		names = append(names, hold.name)
	}
	return names
}

// Forget drops room history the database no longer has: messages older
// than beforeID (retention) and anything sent by the given deleted users.
func (h *Hub) Forget(beforeID uint64, senders []uint64) {
	gone := make(map[uint64]bool, len(senders))
	for _, id := range senders {
		gone[id] = true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.rooms {
		r.recent = slices.DeleteFunc(r.recent, func(ev chatEvent) bool { return ev.ID < beforeID || gone[ev.SenderID] })
	}
}

// PhotosShared reports whether a and b both chose to get closer, so each
// sees the other's profile photo.
func (h *Hub) PhotosShared(a, b uint64) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	d, ok := h.doors[pairOf(a, b)]
	return ok && d.isClose()
}
