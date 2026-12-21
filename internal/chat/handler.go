package chat

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/cities"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/user"
)

// CheckOrigin is left nil: gorilla then rejects cross-origin browser
// handshakes, while non-browser clients (no Origin header) are allowed.
var upgrader = websocket.Upgrader{
	ReadBufferSize: 1024,
	// A hello carries everyone's card (240 KB at 1000 online): a 16 KB
	// buffer writes it in 15 syscalls rather than 240. Buffers are borrowed
	// from the pool only while a frame is written, so idle sockets hold none.
	WriteBufferSize:   16 << 10,
	WriteBufferPool:   &sync.Pool{},
	EnableCompression: true,
}

type Profiles interface {
	GetByID(ctx context.Context, id uint64) (user.User, error)
	UpdateCard(ctx context.Context, id uint64, p user.Profile, photoID *uint64) error
	UpdateSettings(ctx context.Context, id uint64, s user.Settings) error
}

func Routes(mux *http.ServeMux, hub *Hub, authSvc *auth.Service, profiles Profiles, ipOf httpx.IPResolver) {
	h := handler{hub: hub, auth: authSvc, profiles: profiles, ipOf: ipOf}
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) { h.serveWS(w, r, ipOf) })
	mux.Handle("GET /me", authSvc.RequireBearer(ipOf, h.me))
	mux.Handle("PATCH /me", authSvc.RequireBearer(ipOf, h.updateMe))
	mux.Handle("GET /cities", authSvc.RequireBearer(ipOf, h.searchCities))
}

type handler struct {
	ipOf     httpx.IPResolver
	hub      *Hub
	auth     *auth.Service
	profiles Profiles
}

// serveWS authenticates before upgrading, so a bad token gets a normal HTTP
// error. Browsers cannot set headers on a WebSocket, hence ?token=.
//
// The page says which socket format it reads (wire=3). A page that does
// not say, or names another, is one loaded before the format changed: it
// could not read a single frame, so it is told to reload and let go.
func (h handler) serveWS(w http.ResponseWriter, r *http.Request, ipOf httpx.IPResolver) {
	if h.hub.busy() {
		// Before any work: a crowd retrying must cost as little as possible.
		// The wait is random, so they do not all come back together.
		h.hub.stats.busyRefusals.Add(1)
		w.Header().Set("Retry-After", strconv.Itoa(2+rand.IntN(5)))
		httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"error": "the room is busy; trying again in a moment"})
		return
	}
	u, err := h.auth.Resume(r.Context(), r.URL.Query().Get("token"), auth.Origin{IP: ipOf(r)})
	if err != nil {
		httpx.Error(w, err)
		return
	}
	if r.URL.Query().Get("wire") != wireVersionParam {
		h.tellToReload(w, r)
		return
	}
	blocked, err := h.hub.Blocks.Between(r.Context(), u.ID)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	if check := h.hub.CheckDevice; check != nil {
		q := r.URL.Query()
		if check(r.Context(), u, q.Get("device"), q.Get("print"), q.Get("parts")) {
			httpx.Error(w, auth.ErrBanned) // a banned browser, back as a new account
			return
		}
	}
	staffReady, err := h.auth.IsStaffReady(r.Context(), u)
	if err != nil {
		httpx.Error(w, err)
		return
	}

	found := h.hub.placeOf(ipOf(r))
	place := placedBy(found, u.Settings)
	places, cityRoom := h.hub.placeRoomsFor(r.Context(), place, u.Settings.HideCity)
	tagRooms := h.hub.tagRoomsFor(r.Context(), u.Profile.Tags)
	h.hub.loadChoices(r.Context(), u.ID)

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		// Upgrade has already written the HTTP error. Only a proper
		// handshake from Drift's own page that still failed is the
		// server's fault; a cross-origin page or a plain GET is the
		// caller's, and counting it raised false capacity alerts.
		if isOwnHandshake(r) {
			h.hub.stats.upgradeFailures.Add(1)
		}
		return
	}
	if err := h.hub.Sockets.apply(conn.UnderlyingConn()); err != nil {
		slog.Warn("socket tuning not applied", "err", err)
	}
	c := newClient(u, blocked, conn, &h.hub.stats, cityRoomName(place))
	c.cityCountry, c.cityPicked = found.Country, holdsPickedCity(found, u.Settings)
	c.places, c.cityRoom, c.tagRooms, c.staffReady = places, cityRoom, tagRooms, staffReady
	c.probationUntil = h.hub.probationEnd(r.Context(), u, time.Now())
	c.refreshCardLocked() // the staff badge shows only now that staffReady is known
	fanned := c.attachFanout(h.hub.sender, conn, r)
	if !fanned {
		c.queueOwnFrames()
	}
	h.hub.register(c)
	h.hub.joinOwnRooms(c)

	if !fanned {
		go c.writePump()
	}
	// With EPOLL_READS on (Linux only, off by default), the shared sender's
	// sockets are read from one epoll loop (docs/perf/design-epoll-reads.md);
	// otherwise each socket has a reader goroutine.
	if fanned && h.hub.reader != nil && h.hub.reader.Add(c.fan, epollClient{h: h.hub, c: c}) == nil {
		return
	}
	go c.readPump(h.hub)
}

// isOwnHandshake reports whether r is a WebSocket handshake the upgrader
// would accept on origin: no Origin header (not a browser) or the same
// host, the same rule gorilla applies when CheckOrigin is nil.
func isOwnHandshake(r *http.Request) bool {
	if !websocket.IsWebSocketUpgrade(r) {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

// me answers from the row the bearer check just read: reading it again was
// a third of GET /me's database round trips.
func (h handler) me(w http.ResponseWriter, _ *http.Request, id auth.Identity) {
	httpx.JSON(w, http.StatusOK, h.hub.selfOf(id.User))
}

// cardUpdate is a partial update: an absent field keeps its value. PhotoID
// stays raw to tell "absent" (keep) from null (clear).
type cardUpdate struct {
	Tags       *[]string       `json:"tags"`
	About      *string         `json:"about"`
	Location   *string         `json:"location"`
	PhotoID    json.RawMessage `json:"photo_id"`
	KnocksFrom *string         `json:"knocks_from"`
	HideGender *bool           `json:"hide_gender"`
	HideCity   *bool           `json:"hide_city"`
	// ReadReceipts is the switch's side of Settings.NoReceipts.
	ReadReceipts *bool `json:"read_receipts"`
	Calls        *bool `json:"calls"`
	// City is a city picked from GET /cities, or "" to go back to the
	// one guessed from the address.
	City *string `json:"city"`
	// Word is the gender word, inside the gender group already stored.
	// Orientation, ShowOrientation and Flag are settings (user.Settings).
	Word            *string   `json:"word"`
	Orientation     *[]string `json:"orientation"`
	ShowOrientation *bool     `json:"show_orientation"`
	Flag            *string   `json:"flag"`
}

// changesCard reports whether the update touches the card itself, so
// switching a setting costs no rewrite of the card.
func (req cardUpdate) changesCard() bool {
	return req.Tags != nil || req.About != nil || req.Location != nil || req.Word != nil || len(req.PhotoID) > 0
}

// changesSettings reports whether the update touches any setting, so a
// plain card edit costs no extra write.
func (req cardUpdate) changesSettings() bool {
	return req.KnocksFrom != nil || req.HideGender != nil || req.HideCity != nil || req.ReadReceipts != nil || req.Calls != nil ||
		req.City != nil || req.Orientation != nil || req.ShowOrientation != nil || req.Flag != nil
}

// citySearch is the answer to GET /cities: the caller's country, by
// name, and its cities that match. CountryName is "" when the server
// cannot place the caller, and then there is nothing to pick.
type citySearch struct {
	CountryName string   `json:"country_name"`
	Cities      []string `json:"cities"`
}

const (
	// maxCityQuery is longer than any city's name.
	maxCityQuery = 64
	// citiesShown fits the card's sheet on a phone without a scroll.
	citiesShown = 6
)

// searchCities lists cities whose name starts with ?q=, only from the
// country the caller's address is in. The picker on My card asks it as
// the person types, so nobody is ever shown a city they may not pick.
func (h handler) searchCities(w http.ResponseWriter, r *http.Request, _ auth.Identity) {
	place := h.hub.placeOf(h.ipOf(r))
	found := []string{}
	if query := r.URL.Query().Get("q"); len(query) <= maxCityQuery {
		found = cities.Search(place.Country, query, citiesShown)
	}
	httpx.JSON(w, http.StatusOK, citySearch{
		CountryName: cmp.Or(place.CountryName, place.Country),
		Cities:      found,
	})
}

// errCityAbroad refuses a city that is not in the caller's country, or any
// city when the server cannot tell which country that is.
var errCityAbroad = apperr.New(apperr.Invalid, "pick a city in the country you are in")

// applySettings merges the update into the current settings, parsing each
// field it sets. country is where the caller's address is: a picked city
// must be one of its cities (internal/cities).
func (req cardUpdate) applySettings(s user.Settings, country string) (user.Settings, error) {
	var err error
	if req.KnocksFrom != nil {
		if s.KnocksFrom, err = user.ParseKnockPolicy(*req.KnocksFrom); err != nil {
			return s, err
		}
	}
	if req.HideGender != nil {
		s.HideGender = *req.HideGender
	}
	if req.HideCity != nil {
		s.HideCity = *req.HideCity
	}
	if req.ReadReceipts != nil {
		s.NoReceipts = !*req.ReadReceipts
	}
	if req.Calls != nil {
		s.NoCalls = !*req.Calls
	}
	if s, err = req.applyPride(s); err != nil {
		return s, err
	}
	if req.City != nil {
		switch city := *req.City; {
		case city == "":
			s.City, s.CityCountry = "", ""
		case cities.Has(country, city):
			s.City, s.CityCountry = city, country
		default:
			return s, errCityAbroad
		}
	}
	return s, nil
}

// applyPride merges orientation, its switch and the flag. In a country
// where being LGBTQ is a crime the page offers none of them; a request
// that sets them anyway is held to the same rule by the card, which never
// shows them there (user.Card.Shielded).
func (req cardUpdate) applyPride(s user.Settings) (user.Settings, error) {
	var err error
	if req.Orientation != nil {
		if s.Orientation, err = user.ParseOrientation(*req.Orientation); err != nil {
			return s, err
		}
	}
	if req.ShowOrientation != nil {
		s.ShowOrientation = *req.ShowOrientation
	}
	if req.Flag != nil {
		if s.Flag, err = user.ParseFlag(*req.Flag); err != nil {
			return s, err
		}
	}
	return s, nil
}

var (
	errPhotoID    = apperr.New(apperr.Invalid, "photo_id must be an image id or null")
	errGuestPhoto = apperr.New(apperr.Forbidden, "create an account to add a profile photo")
)

// apply merges the update into the current card, parsing each field it sets.
func (req cardUpdate) apply(u user.User) (user.Profile, *uint64, error) {
	p := u.Profile
	var err error
	if req.Tags != nil {
		if p.Tags, err = user.ParseTags(*req.Tags); err != nil {
			return p, nil, err
		}
	}
	if req.About != nil {
		if p.About, err = user.ParseAbout(*req.About); err != nil {
			return p, nil, err
		}
	}
	if req.Location != nil {
		if p.Location, err = user.ParseLocation(*req.Location); err != nil {
			return p, nil, err
		}
	}
	if req.Word != nil {
		if p.Word, err = user.ParseWord(*req.Word, p.Gender); err != nil {
			return p, nil, err
		}
	}

	photo := u.PhotoID
	if u.PhotoKey == nil {
		photo = nil // a photo a moderator removed is not kept
	}
	if len(req.PhotoID) > 0 {
		photo = nil
		if string(req.PhotoID) != "null" {
			var id uint64
			if json.Unmarshal(req.PhotoID, &id) != nil || id == 0 {
				return p, nil, errPhotoID
			}
			if u.Kind != user.KindMember {
				return p, nil, errGuestPhoto // guests are their face; photos are for members
			}
			photo = &id
		}
	}
	return p, photo, nil
}

// updated is the user after an edit, built from what is already known.
// Only a new photo needs a read, for the file key that names its URL.
func (h handler) updated(ctx context.Context, current user.User, p user.Profile, photo *uint64, s user.Settings) (user.User, error) {
	if photo != nil && (current.PhotoID == nil || *photo != *current.PhotoID || current.PhotoKey == nil) {
		return h.profiles.GetByID(ctx, current.ID)
	}
	fresh := current
	fresh.Profile, fresh.Settings = p, s
	if photo == nil {
		fresh.PhotoID, fresh.PhotoKey = nil, nil
	}
	return fresh, nil
}

// updateMe edits the card fields others see. Name, age and gender are fixed
// for the visit: changing them mid-chat would make impersonation trivial.
func (h handler) updateMe(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	req, err := httpx.DecodeJSON[cardUpdate](w, r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	current, err := h.profiles.GetByID(r.Context(), id.UserID)
	if err != nil {
		httpx.Error(w, err)
		return
	}

	p, photo, err := req.apply(current)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	if p, err = p.Screened(h.hub.Filter.Load().Screen); err != nil {
		httpx.Error(w, err)
		return
	}
	found := h.hub.placeOf(h.ipOf(r))
	settings, err := req.applySettings(current.Settings, found.Country)
	if err != nil {
		httpx.Error(w, err)
		return
	}

	if req.changesCard() {
		if err := h.profiles.UpdateCard(r.Context(), id.UserID, p, photo); err != nil {
			httpx.Error(w, err)
			return
		}
		if photo != nil && (current.PhotoID == nil || *current.PhotoID != *photo) {
			h.hub.karma(id.UserID, karma.PhotoSet)
		}
	}
	if req.changesSettings() {
		if err := h.profiles.UpdateSettings(r.Context(), id.UserID, settings); err != nil {
			httpx.Error(w, err)
			return
		}
	}
	fresh, err := h.updated(r.Context(), current, p, photo, settings)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	h.hub.UpdateUser(fresh)
	if req.City != nil {
		// The page reconnects to be placed in the new city; until then
		// its socket still has the old one.
		httpx.JSON(w, http.StatusOK, selfAt(fresh, found))
		return
	}
	httpx.JSON(w, http.StatusOK, h.hub.selfOf(fresh))
}

// wireVersionParam is the wire value a page of this build sends.
var wireVersionParam = strconv.Itoa(WireVersion)

// reloadNotice is what a page from before the socket format changed is
// sent, as JSON text: the one frame every such page can read. It shows
// the words as a notice.
const reloadNotice = `{"type":"notice","code":"reload","text":"Drift was updated. Reload this page to keep chatting."}`

// tellToReload answers a page that reads an older socket format: one
// notice it can read, then the socket closes. Nothing of the hub is
// touched, so an old tab trying again costs one handshake.
func (handler) tellToReload(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade has already answered
	}
	defer func() { _ = conn.Close() }() // the page is gone either way
	if err := conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
		return
	}
	if err := conn.WriteMessage(websocket.TextMessage, []byte(reloadNotice)); err != nil {
		return
	}
	_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "reload"))
}
