package chat

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
)

// memPlaces is an in-memory PlaceRooms.
type memPlaces struct {
	mu     sync.Mutex
	next   uint64
	opened map[string]uint64
	closed []uint64
}

func (m *memPlaces) OpenPlace(_ context.Context, place, name string) (rooms.Room, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.opened == nil {
		m.opened, m.next = map[string]uint64{}, 100
	}
	id, ok := m.opened[place]
	if !ok {
		m.next++
		id = m.next
		m.opened[place] = id
	}
	return rooms.Room{ID: id, Name: name, Place: place}, nil
}

func (m *memPlaces) ClosePlace(_ context.Context, id uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = append(m.closed, id)
	return nil
}

// placeHarness is a harness whose next arrival comes from *where.
func placeHarness(t *testing.T) (*harness, *geo.Place, *memPlaces) {
	h := newHarness(t)
	where := &geo.Place{}
	store := &memPlaces{}
	h.hub.Place = func(string) geo.Place { return *where }
	h.hub.PlaceRooms = store
	return h, where, store
}

var mumbai = geo.Place{Country: "IN", CountryName: "India", City: "Mumbai"}

// helloOf is the hello a fresh socket for p gets.
func helloOf(p *peer) map[string]any { return p.reconnect() }

func viewIDs(views any) []uint64 {
	var ids []uint64
	for _, v := range views.([]any) {
		ids = append(ids, uint64(v.(map[string]any)["id"].(float64)))
	}
	return ids
}

// roomViewsOf is a list of rooms from a frame, with their names.
func roomViewsOf(views any) []roomView {
	var out []roomView
	for _, v := range views.([]any) {
		r := v.(map[string]any)
		out = append(out, roomView{ID: uint64(r["id"].(float64)), Name: r["name"].(string)})
	}
	return out
}

func TestArrivalJoinsMainCountryAndCity(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	hello := helloOf(asha)
	places := viewIDs(hello["places"])
	if len(places) != 2 || places[0] != store.opened["IN/Mumbai"] || places[1] != store.opened["IN"] {
		t.Fatalf("places = %v, opened %v", places, store.opened)
	}
	if got := uint64(hello["first_room"].(float64)); got != rooms.Main {
		t.Errorf("first room = %d with one person there, want the main room", got)
	}
	for _, r := range viewIDs(hello["rooms"]) {
		if r != rooms.Main {
			t.Errorf("a place room %d is in everyone's room list", r)
		}
	}
	seen := map[uint64]bool{}
	for range 3 {
		seen[uint64(asha.expect("history")["room_id"].(float64))] = true
	}
	if !seen[rooms.Main] || !seen[places[0]] || !seen[places[1]] {
		t.Fatalf("histories from %v, want main, city and country", seen)
	}
}

func TestFirstRoomNeedsFivePeople(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	for _, name := range []string{"p1", "p2", "p3", "p4", "p5"} {
		p := h.join(name)
		// The server puts a newcomer in their rooms just after hello; the
		// three histories (main, city, country) say it is done. Without
		// this wait the sixth could arrive first under load.
		for range 3 {
			p.expect("history")
		}
	}
	sixth := h.join("p6")
	if got, want := uint64(helloOf(sixth)["first_room"].(float64)), store.opened["IN/Mumbai"]; got != want {
		t.Fatalf("first room = %d with five already in Mumbai, want the city room %d", got, want)
	}
}

func TestPlaceLinesStayInPlace(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	*where = geo.Place{Country: "IN", CountryName: "India", City: "Delhi"}
	ravi := h.join("ravi")
	city := store.opened["IN/Mumbai"]
	asha.send(map[string]any{"type": "chat", "room_id": city, "content": "anyone in Bandra?"})
	if got := asha.expect("chat"); got["content"] != "anyone in Bandra?" {
		t.Fatalf("echo = %v", got)
	}
	ravi.send(map[string]any{"type": "chat", "room_id": city, "content": "sneaking in"})
	ravi.expectError("FORBIDDEN") // not his city
	asha.send(map[string]any{"type": "chat", "room_id": store.opened["IN"], "content": "hello India"})
	if got := ravi.expect("chat"); got["content"] != "hello India" {
		t.Fatalf("ravi got %v; the country room is shared, the city room's line is not", got)
	}
}

func TestEmptyPlaceRoomsClose(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	city := store.opened["IN/Mumbai"]
	h.drop(asha)
	if idle := h.hub.idlePlaceRooms(time.Now()); len(idle) != 0 {
		t.Fatalf("closed %v at once; a reload must find its room", idle)
	}
	idle := h.hub.idlePlaceRooms(time.Now().Add(placeIdle + time.Minute))
	if len(idle) != 2 {
		t.Fatalf("closed %v after the idle time, want the city and country rooms", idle)
	}
	h.hub.mu.RLock()
	_, cityLive := h.hub.rooms[city]
	_, mainLive := h.hub.rooms[rooms.Main]
	h.hub.mu.RUnlock()
	if cityLive || !mainLive {
		t.Fatalf("city live %v, main live %v", cityLive, mainLive)
	}
	*where = mumbai
	ravi := h.join("ravi") // the next person from Mumbai opens it again
	if places := viewIDs(helloOf(ravi)["places"]); len(places) != 2 {
		t.Fatalf("places after reopening: %v", places)
	}
}

// A room for each tag, shared whatever the case, and never the room shown
// first: location comes first.
func TestTagRooms(t *testing.T) {
	h, _, store := placeHarness(t)
	asha := h.joinTags("asha", []string{"Music", "cricket"})
	ravi := h.joinTags("ravi", []string{"music"})
	if got := viewIDs(helloOf(asha)["tag_rooms"]); len(got) != 2 || got[0] != store.opened["#music"] || got[1] != store.opened["#cricket"] {
		t.Fatalf("asha's tag rooms = %v, opened %v", got, store.opened)
	}
	music := store.opened["#music"]
	asha.send(map[string]any{"type": "chat", "room_id": music, "content": "who likes jazz?"})
	if got := ravi.expect("chat"); got["content"] != "who likes jazz?" || got["room_id"] != float64(music) {
		t.Fatalf("ravi got %v", got)
	}
	ravi.send(map[string]any{"type": "chat", "room_id": store.opened["#cricket"], "content": "hi"})
	ravi.expectError("FORBIDDEN") // not his tag
}

// leaveRoom sends p's leave of room id and waits until the hub has
// handled it: the history of a join sent right after it comes back. Read
// the histories of p's own rooms first, or one of them answers instead.
func leaveRoom(p *peer, id uint64) {
	p.t.Helper()
	p.send(map[string]any{"type": "leave", "room_id": id})
	p.send(map[string]any{"type": "join", "room_id": rooms.Main})
	p.expect("history")
}

// sweepRoom closes place room id as RunPlaceSweep does once it has been
// empty for placeIdle. No other room may close with it.
func sweepRoom(t *testing.T, h *harness, id uint64) {
	t.Helper()
	h.hub.mu.Lock()
	h.hub.rooms[id].emptySince = time.Now().Add(-time.Hour)
	h.hub.mu.Unlock()
	if swept := h.hub.idlePlaceRooms(time.Now()); !slices.Equal(swept, []uint64{id}) {
		t.Fatalf("the sweep closed %v, want room %d alone", swept, id)
	}
}

// isLive reports whether room id is open on h's hub.
func isLive(h *harness, id uint64) bool {
	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	_, open := h.hub.rooms[id]
	return open
}

// Taking a tag off the card takes the person out of its room at once:
// staying in it would go on telling everyone there, through room_people,
// that they have the tag. Their page gets its tag rooms without it, and
// the room cannot be joined back, even one that was closed at the time
// and opens again later with the same id. A tag added to the card gets
// its room at the next connect.
func TestRemovingATagLeavesItsRoom(t *testing.T) {
	h, _, store := placeHarness(t)
	asha := h.joinTags("asha", []string{"married", "Music", "chess"})
	for range 4 {
		asha.expect("history") // main and her three tag rooms
	}
	married, music, chess := store.opened["#married"], store.opened["#music"], store.opened["#chess"]
	leaveRoom(asha, chess) // nobody else plays chess, so the sweep closes it
	sweepRoom(t, h, chess)
	ravi := h.joinTags("ravi", []string{"married"})
	if got := fullListOf(ravi, married); !slices.Contains(got, asha.id) {
		t.Fatalf("ravi's list of #married = %v, want asha on it", got)
	}

	patchMe(t, h, asha, `{"tags":["music","jazz"]}`)
	awaitRoomChange(ravi, married, "out", asha.id)
	if got := viewIDs(asha.expect("places")["tag_rooms"]); !slices.Equal(got, []uint64{music}) {
		t.Fatalf("tag rooms after taking married and chess off = %v, want only #music %d", got, music)
	}
	asha.send(map[string]any{"type": "join", "room_id": married})
	asha.expectError("NOT_FOUND")
	h.joinTags("mira", []string{"chess"})
	if !isLive(h, chess) {
		t.Fatal("#chess did not open again for mira")
	}
	asha.send(map[string]any{"type": "join", "room_id": chess})
	asha.expectError("NOT_FOUND")
	if got := viewIDs(helloOf(asha)["tag_rooms"]); !slices.Equal(got, []uint64{music, store.opened["#jazz"]}) {
		t.Fatalf("tag rooms at the next connect = %v, want #music and #jazz", got)
	}
}

// The places frame lists every room that is still the person's own, also
// one the sweep has closed: it opens again with the same id, and they may
// join it then. Leaving the country room out made the page take the city
// for the whole country, and a closed tag room left the Rooms sheet until
// the next connect.
func TestPlacesFrameKeepsClosedOwnRooms(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.joinTags("asha", []string{"Music", "chess"})
	for range 5 {
		asha.expect("history") // main, Mumbai, India and her two tag rooms
	}
	city, country, chess := store.opened["IN/Mumbai"], store.opened["IN"], store.opened["#chess"]
	for _, id := range []uint64{country, chess} {
		leaveRoom(asha, id) // nobody else is there, so the sweep closes it
		sweepRoom(t, h, id)
	}

	patchMe(t, h, asha, `{"tags":["chess"]}`)
	frame := asha.expect("places")
	if got, want := roomViewsOf(frame["places"]), []roomView{{ID: city, Name: "Mumbai"}, {ID: country, Name: "India"}}; !slices.Equal(got, want) {
		t.Errorf("places = %v, want %v", got, want)
	}
	if got, want := roomViewsOf(frame["tag_rooms"]), []roomView{{ID: chess, Name: "#chess"}}; !slices.Equal(got, want) {
		t.Errorf("tag rooms = %v, want %v", got, want)
	}
}

// cardIn is the card about uid in a presence notice or the people list.
func cardIn(t *testing.T, p *peer, uid uint64) map[string]any {
	t.Helper()
	for {
		ev := p.expect("presence")
		if ev["user_id"] == float64(uid) && ev["user"] != nil {
			return ev["user"].(map[string]any)
		}
	}
}

// The card names the city room's name, the same as the city entry in
// hello.places, so the client can show who is in the same city.
func TestCardShowsTheCity(t *testing.T) {
	h, where, _ := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	ravi := h.join("ravi")
	if got := cardIn(t, asha, ravi.id)["city"]; got != "Mumbai" {
		t.Fatalf("ravi's card city = %v, want Mumbai", got)
	}
	hello := helloOf(ravi)
	if city := hello["places"].([]any)[0].(map[string]any)["name"]; city != "Mumbai" {
		t.Fatalf("hello's city room = %v", city)
	}
	if you := hello["you"].(map[string]any); you["city"] != "Mumbai" || you["hide_city"] != false {
		t.Fatalf("Self = %v, want the city and hide_city false", you)
	}
}

// Hiding the city leaves it off the card and places the person by country
// only; they still see their own city in Self.
func TestHiddenCityPlacesByCountryOnly(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	quiet := h.joinMember("quiet", user.Settings{HideCity: true})
	if _, has := cardIn(t, asha, quiet.id)["city"]; has {
		t.Fatal("a hidden city is on the card")
	}
	hello := helloOf(quiet)
	if places := viewIDs(hello["places"]); len(places) != 1 || places[0] != store.opened["IN"] {
		t.Fatalf("places = %v, want the country room only", places)
	}
	if you := hello["you"].(map[string]any); you["city"] != "Mumbai" || you["hide_city"] != true {
		t.Fatalf("Self = %v", you)
	}
	quiet.send(map[string]any{"type": "chat", "room_id": store.opened["IN/Mumbai"], "content": "hi"})
	quiet.expectError("FORBIDDEN") // not in the city room
}

// Turning the setting on takes the city off the card at once, and it is
// stored for the next visit.
func TestHidingTheCityUpdatesTheCard(t *testing.T) {
	h, where, _ := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	ravi := h.join("ravi")
	cardIn(t, asha, ravi.id)
	if self := patchMe(t, h, ravi, `{"hide_city":true}`); self["hide_city"] != true || self["city"] != "Mumbai" {
		t.Fatalf("PATCH /me answered %v", self)
	}
	if _, has := cardIn(t, asha, ravi.id)["city"]; has {
		t.Fatal("the city stayed on the card after hiding it")
	}
	u, err := h.users.GetByID(context.Background(), ravi.id)
	if err != nil || !u.Settings.HideCity {
		t.Fatalf("stored settings %+v, %v", u.Settings, err)
	}
}

// Turning the setting on also takes the person out of their city's room
// at once: staying in it would go on telling everyone there, through
// room_people, that they are from that city. Their page gets its places
// without the room, and the room cannot be joined back, even when it was
// closed at the time and opens again later.
func TestHidingTheCityLeavesTheCityRoom(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	ravi := h.join("ravi")
	city, country := store.opened["IN/Mumbai"], store.opened["IN"]
	awaitRoomChange(asha, city, "in", ravi.id)

	patchMe(t, h, ravi, `{"hide_city":true}`)
	awaitRoomChange(asha, city, "out", ravi.id)
	if places := viewIDs(ravi.expect("places")["places"]); len(places) != 1 || places[0] != country {
		t.Fatalf("places after hiding the city = %v, want the country room only", places)
	}
	ravi.send(map[string]any{"type": "chat", "room_id": city, "content": "still here?"})
	ravi.expectError("FORBIDDEN")
	ravi.send(map[string]any{"type": "join", "room_id": city})
	ravi.expectError("NOT_FOUND")

	// Mira left the Delhi room, and nobody else from Delhi is here, so the
	// sweep closed it. The next person from Delhi opens it again, with the
	// same id.
	*where = delhi
	mira := h.join("mira")
	for range 3 {
		mira.expect("history") // main, Delhi and India
	}
	delhiRoom := store.opened["IN/Delhi"]
	leaveRoom(mira, delhiRoom)
	sweepRoom(t, h, delhiRoom)
	patchMe(t, h, mira, `{"hide_city":true}`)
	if places := viewIDs(mira.expect("places")["places"]); len(places) != 1 || places[0] != country {
		t.Fatalf("places after hiding a closed city room = %v, want the country room only", places)
	}
	h.join("kiran")
	if !isLive(h, delhiRoom) {
		t.Fatal("the Delhi room did not open again for kiran")
	}
	mira.send(map[string]any{"type": "join", "room_id": delhiRoom})
	mira.expectError("NOT_FOUND")
}
