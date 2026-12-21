package user

import (
	"slices"
	"testing"
	"time"
)

// The country list is searched by halves, so it must stay sorted, and
// each country must be in it once.
func TestRiskyCountriesAreSorted(t *testing.T) {
	if !slices.IsSorted(riskyCountries) || len(slices.Compact(slices.Clone(riskyCountries))) != len(riskyCountries) {
		t.Fatal("riskyCountries must be sorted and without repeats")
	}
	if len(riskyCountries) != 65 {
		t.Errorf("%d countries, the Human Dignity Trust map lists 65", len(riskyCountries))
	}
	for _, c := range []string{"NG", "SA", "AE", "JM"} {
		if !IsRiskyCountry(c) {
			t.Errorf("%s is not risky", c)
		}
	}
	for _, c := range []string{"IN", "GB", "", "US"} {
		if IsRiskyCountry(c) {
			t.Errorf("%q is risky", c)
		}
	}
}

func proudUser(country string) User {
	return User{
		ID:      1,
		Country: country,
		Profile: Profile{Name: "maya", Gender: GenderFemale, Age: 27, Word: "trans-woman"},
		Settings: Settings{
			KnocksFrom: KnocksAnyone, Orientation: []string{"lesbian"}, ShowOrientation: true, Flag: "trans",
		},
	}
}

// Privacy first: in a country where being LGBTQ is a crime nothing that
// could out a person leaves the server, even to people they talk to.
func TestRiskyCountryShowsNothing(t *testing.T) {
	u := proudUser("NG")
	for name, c := range map[string]Card{
		"card":  ToCard(u, time.Time{}),
		"known": ToKnown(u, time.Time{}).Card,
	} {
		if c.Word != "" || c.Orientation != nil || c.Flag != "" {
			t.Errorf("%s shows %q %v %q", name, c.Word, c.Orientation, c.Flag)
		}
		if c.Gender != GenderFemale && name == "known" {
			t.Errorf("%s lost the gender group", name)
		}
	}
	self := ToSelf(u)
	if !self.Risky || self.Word != "trans-woman" || self.Flag != "trans" {
		t.Errorf("the person's own view must keep their choices and say why they are hidden: %+v", self)
	}
}

// Orientation is on the card only when switched on; the word goes with a
// hidden gender; the flag is on whenever chosen.
func TestCardShowsOnlyWhatIsSwitchedOn(t *testing.T) {
	u := proudUser("IN")
	c := ToCard(u, time.Time{})
	if c.Word != "trans-woman" || !slices.Equal(c.Orientation, []string{"lesbian"}) || c.Flag != "trans" {
		t.Fatalf("card = %+v", c)
	}
	u.Settings.ShowOrientation = false
	if c := ToCard(u, time.Time{}); c.Orientation != nil {
		t.Errorf("orientation shown while switched off: %v", c.Orientation)
	}
	u.Settings.HideGender = true
	if c := ToCard(u, time.Time{}); c.Word != "" || c.Gender != "" {
		t.Errorf("a hidden gender still shows its word: %q %q", c.Gender, c.Word)
	}
	if c := ToKnown(u, time.Time{}); c.Word != "trans-woman" {
		t.Errorf("an open chat sees the gender, and so its word: %q", c.Word)
	}
}

func TestParseWord(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		group Gender
		want  string
		ok    bool
	}{
		{"", GenderMale, "", true},
		{"Trans-Woman", GenderFemale, "trans-woman", true},
		{"trans-woman", GenderMale, "", false}, // a listed word keeps its group
		{"couple-ff", GenderCouple, "couple-ff", true},
		{"  demi  girl ", GenderFemale, "demi girl", true},
		{"demi girl", GenderCouple, "", false}, // own words only in the open groups
		{"x", GenderNonBinary, "", false},
		{"call 555 1234", GenderNonBinary, "", false},
		{"maverique", GenderOther, "maverique", true},
		{"abcdefghijklmnopqrstuvwxy", GenderNonBinary, "", false},
	} {
		got, err := ParseWord(tc.raw, tc.group)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("ParseWord(%q, %s) = %q, %v; want %q, ok %v", tc.raw, tc.group, got, err, tc.want, tc.ok)
		}
	}
}

func TestParseOrientationAndFlag(t *testing.T) {
	if got, err := ParseOrientation([]string{"gay", "queer", "gay"}); err != nil || !slices.Equal(got, []string{"gay", "queer"}) {
		t.Errorf("repeats are kept once: %v %v", got, err)
	}
	if _, err := ParseOrientation([]string{"gay", "queer", "asexual", "lesbian"}); err == nil {
		t.Error("four words taken")
	}
	if _, err := ParseOrientation([]string{"anything"}); err == nil {
		t.Error("a word off the list taken")
	}
	if _, err := ParseFlag("trans"); err != nil {
		t.Error(err)
	}
	if _, err := ParseFlag("pirate"); err == nil {
		t.Error("a flag off the list taken")
	}
}
