package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/user"
)

var dubai = geo.Place{Country: "AE", CountryName: "United Arab Emirates", City: "Dubai"}

// askAs sends one signed-in request for p and returns the status and the
// JSON answer.
func askAs(t *testing.T, h *harness, p *peer, method, path, body string) (int, map[string]any) {
	t.Helper()
	base := "http" + strings.TrimPrefix(strings.TrimSuffix(h.wsURL, "/ws?wire="+wireVersionParam+"&token="), "ws")
	req, err := http.NewRequest(method, base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var answer map[string]any
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		t.Fatalf("%s %s: %d, %v", method, path, res.StatusCode, err)
	}
	return res.StatusCode, answer
}

func TestPlacedBy(t *testing.T) {
	pune := user.Settings{City: "Pune", CityCountry: "IN"}
	for _, tc := range []struct {
		name     string
		at       geo.Place
		settings user.Settings
		want     string
	}{
		{"no choice: the guess", mumbai, user.Settings{}, "Mumbai"},
		{"a choice in my country", mumbai, pune, "Pune"},
		{"a choice, and no guess at all", geo.Place{Country: "IN", CountryName: "India"}, pune, "Pune"},
		{"in another country: the guess", dubai, pune, "Dubai"},
		{"nowhere: nothing", geo.Place{}, pune, ""},
	} {
		got := placedBy(tc.at, tc.settings)
		if got.City != tc.want || got.Country != tc.at.Country {
			t.Errorf("%s: placed at %+v, want city %q in %q", tc.name, got, tc.want, tc.at.Country)
		}
	}
}

// The whole path: search, pick, and the next connect is in the picked
// city's room, with the card saying so.
func TestAPickedCityPlacesTheNextConnect(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	ravi := h.join("ravi")

	status, found := askAs(t, h, ravi, http.MethodGet, "/cities?q=pu", "")
	names, _ := found["cities"].([]any)
	if status != http.StatusOK || found["country_name"] != "India" || len(names) == 0 || names[0] != "Pune" {
		t.Fatalf("GET /cities?q=pu = %d %v, want India's cities with Pune first", status, found)
	}

	patchMe(t, h, ravi, `{"city":"Pune"}`)
	u, err := h.users.GetByID(context.Background(), ravi.id)
	if err != nil || u.Settings.City != "Pune" || u.Settings.CityCountry != "IN" {
		t.Fatalf("stored settings %+v, %v", u.Settings, err)
	}

	hello := helloOf(ravi)
	you := hello["you"].(map[string]any)
	if you["city"] != "Pune" || you["city_picked"] != true || you["city_country"] != "IN" {
		t.Fatalf("hello.you = %v, want Pune, picked, in IN", you)
	}
	if places := roomViewsOf(hello["places"]); len(places) != 2 || places[0].Name != "Pune" || places[0].ID != store.opened["IN/Pune"] {
		t.Fatalf("places = %+v, want the Pune room first", places)
	}
	// Asha has heard of Ravi three times: he joined, he saved (both still
	// in Mumbai), and he came back in Pune.
	var seen any
	for range 3 {
		seen = cardIn(t, asha, ravi.id)["city"]
	}
	if seen != "Pune" {
		t.Fatalf("others see city %v after the reconnect, want Pune", seen)
	}

	// "" goes back to the guess.
	patchMe(t, h, ravi, `{"city":""}`)
	you = helloOf(ravi)["you"].(map[string]any)
	if you["city"] != "Mumbai" || you["city_picked"] == true {
		t.Fatalf("after clearing, hello.you = %v, want the guess", you)
	}
}

func TestACityAbroadIsRefused(t *testing.T) {
	h, where, _ := placeHarness(t)
	*where = mumbai
	ravi := h.join("ravi")
	for _, body := range []string{`{"city":"London"}`, `{"city":"pune"}`, `{"city":"Dubai"}`} {
		if status, answer := askAs(t, h, ravi, http.MethodPatch, "/me", body); status != http.StatusBadRequest {
			t.Errorf("PATCH /me %s = %d %v, want 400", body, status, answer)
		}
	}
	if _, found := askAs(t, h, ravi, http.MethodGet, "/cities?q=london", ""); len(found["cities"].([]any)) != 0 {
		t.Errorf("a search for London in India found %v", found["cities"])
	}
	// Someone the server cannot place has no country to pick in.
	*where = geo.Place{}
	if status, _ := askAs(t, h, ravi, http.MethodPatch, "/me", `{"city":"Pune"}`); status != http.StatusBadRequest {
		t.Errorf("a city was taken from someone with no country: %d", status)
	}
	if _, found := askAs(t, h, ravi, http.MethodGet, "/cities?q=pu", ""); found["country_name"] != "" || len(found["cities"].([]any)) != 0 {
		t.Errorf("with no country, GET /cities = %v, want nothing", found)
	}
}

// A picked city holds only in its own country: abroad the person is where
// their address says, and is told what their city was.
func TestAPickedCityDoesNotFollowAbroad(t *testing.T) {
	h, where, _ := placeHarness(t)
	*where = mumbai
	ravi := h.join("ravi")
	patchMe(t, h, ravi, `{"city":"Pune"}`)

	*where = dubai
	you := helloOf(ravi)["you"].(map[string]any)
	if you["city"] != "Dubai" || you["city_picked"] == true || you["city_was"] != "Pune" || you["city_country"] != "AE" {
		t.Fatalf("abroad, hello.you = %v, want Dubai, not picked, was Pune", you)
	}

	*where = mumbai
	you = helloOf(ravi)["you"].(map[string]any)
	if you["city"] != "Pune" || you["city_picked"] != true || you["city_was"] != nil {
		t.Fatalf("back home, hello.you = %v, want Pune again", you)
	}
}
