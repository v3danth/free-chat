package user

import (
	"strings"
	"testing"
	"time"
)

func TestProfileInputParse(t *testing.T) {
	valid := ProfileInput{Name: "cool_guest1", Gender: "female", Age: 25, About: "hi", Location: "Mumbai"}
	with := func(edit func(*ProfileInput)) ProfileInput {
		in := valid
		edit(&in)
		return in
	}

	tests := []struct {
		name string
		in   ProfileInput
		ok   bool
	}{
		{"valid", valid, true},
		{"dots and dashes", with(func(in *ProfileInput) { in.Name = "ravi.k-99" }), true},
		{"hindi name", with(func(in *ProfileInput) { in.Name = "राहुल" }), false},
		{"tamil name", with(func(in *ProfileInput) { in.Name = "கார்த்திக்" }), false},
		{"inner space", with(func(in *ProfileInput) { in.Name = "Ravi K" }), false},
		{"spaces around are dropped", with(func(in *ProfileInput) { in.Name = "  ravi_k " }), true},
		{"no tags", with(func(in *ProfileInput) { in.Tags = nil }), true},
		{"free-form tags in any script", with(func(in *ProfileInput) { in.Tags = []string{"night owl", "K-pop", "क्रिकेट"} }), true},
		{"location with punctuation", with(func(in *ProfileInput) { in.Location = "St. John's, NL" }), true},
		{"empty location", with(func(in *ProfileInput) { in.Location = "" }), true},
		{"name too short", with(func(in *ProfileInput) { in.Name = "a" }), false},
		{"name too long", with(func(in *ProfileInput) { in.Name = strings.Repeat("a", 33) }), false},
		{"name symbols", with(func(in *ProfileInput) { in.Name = "bad<name>" }), false},
		{"reserved name", with(func(in *ProfileInput) { in.Name = "Real_Admin" }), false},
		{"reserved with Cyrillic a", with(func(in *ProfileInput) { in.Name = "\u0430dmin" }), false},
		{"reserved full-width", with(func(in *ProfileInput) { in.Name = "\uff41dmin" }), false},
		{"reserved with accent", with(func(in *ProfileInput) { in.Name = "adm\u0301in" }), false},
		{"reserved with digit", with(func(in *ProfileInput) { in.Name = "adm1n" }), false},
		{"calls the room: any", with(func(in *ProfileInput) { in.Name = "any" }), false},
		{"calls the room: ALL", with(func(in *ProfileInput) { in.Name = "ALL" }), false},
		{"calls the room: everyone", with(func(in *ProfileInput) { in.Name = "Everyone" }), false},
		{"calls the room: here", with(func(in *ProfileInput) { in.Name = "here" }), false},
		{"calls the room with signs", with(func(in *ProfileInput) { in.Name = "every.one_" }), false},
		{"calls the room with a look-alike digit", with(func(in *ProfileInput) { in.Name = "4ll" }), false},
		// A capital I, a lower-case l and a 1 look alike in the app's font.
		{"calls the room with I for l", with(func(in *ProfileInput) { in.Name = "AII" }), false},
		{"a call word with I for l", with(func(in *ProfileInput) { in.Name = "channeI" }), false},
		{"reserved with I for l", with(func(in *ProfileInput) { in.Name = "OfficiaI" }), false},
		{"reserved with 1 for l", with(func(in *ProfileInput) { in.Name = "Officia1" }), false},
		{"reserved with l for I", with(func(in *ProfileInput) { in.Name = "ADMlN" }), false},
		// Each stroke is read on its own, as an i or an l, so one name can
		// use them both ways.
		{"reserved with 1 for i and I for l", with(func(in *ProfileInput) { in.Name = "Offic1aI" }), false},
		{"reserved with 1 for i and for l", with(func(in *ProfileInput) { in.Name = "Off1cia1" }), false},
		{"reserved with I for i and for l", with(func(in *ProfileInput) { in.Name = "OffIciaI" }), false},
		{"reserved with I for i and for l inside a name", with(func(in *ProfileInput) { in.Name = "Drift_OffIciaI" }), false},
		{"reserved with l for i", with(func(in *ProfileInput) { in.Name = "Offlcial" }), false},
		{"a capital L is not a stroke", with(func(in *ProfileInput) { in.Name = "admLn" }), true},
		{"a capital I reads as l, so ALI is ALl", with(func(in *ProfileInput) { in.Name = "ALI" }), false},
		{"a dotted i is not an l", with(func(in *ProfileInput) { in.Name = "Ali" }), true},
		{"a 1 inside a name", with(func(in *ProfileInput) { in.Name = "Al1ce" }), true},
		{"a name that only starts like a call", with(func(in *ProfileInput) { in.Name = "anya" }), true},
		{"a name with a call inside", with(func(in *ProfileInput) { in.Name = "Sally" }), true},
		{"a name that ends like a call", with(func(in *ProfileInput) { in.Name = "there" }), true},
		{"a call word and more", with(func(in *ProfileInput) { in.Name = "all.night" }), true},
		{"stacked marks", with(func(in *ProfileInput) { in.Name = "a\u0301\u0302\u0303\u0304b" }), false},
		{"name of only marks", with(func(in *ProfileInput) { in.Name = "a" + strings.Repeat("\u0301", 30) }), false},
		{"Vietnamese marks", with(func(in *ProfileInput) { in.Name = "Nguye\u0302\u0303n" }), false},
		{"Russian name", with(func(in *ProfileInput) { in.Name = "\u0410\u043d\u043d\u0430" }), false},
		{"other signs", with(func(in *ProfileInput) { in.Name = "ravi@home" }), false},
		{"under 18", with(func(in *ProfileInput) { in.Age = 17 }), false},
		{"over 99", with(func(in *ProfileInput) { in.Age = 120 }), false},
		{"unknown gender", with(func(in *ProfileInput) { in.Gender = "robot" }), false},
		{"four tags", with(func(in *ProfileInput) { in.Tags = []string{"a", "b", "c", "d"} }), false},
		{"tag too long", with(func(in *ProfileInput) { in.Tags = []string{strings.Repeat("a", 21)} }), false},
		{"tag markup", with(func(in *ProfileInput) { in.Tags = []string{"<b>hi</b>"} }), false},
		{"about too long", with(func(in *ProfileInput) { in.About = strings.Repeat("é", 141) }), false},
		{"location too long", with(func(in *ProfileInput) { in.Location = strings.Repeat("a", 41) }), false},
		{"location markup", with(func(in *ProfileInput) { in.Location = "<script>" }), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := tt.in.Parse()
			if (err == nil) != tt.ok {
				t.Fatalf("ok = %v, err = %v", tt.ok, err)
			}
			if tt.ok && p.Tags == nil {
				t.Fatal("tags must never be nil, so they encode as []")
			}
		})
	}
}

func TestParseAboutDropsControls(t *testing.T) {
	got, err := ParseAbout("hi \u202etxt.exe\x00 \U0001F468\u200d\U0001F469")
	if want := "hi txt.exe \U0001F468\u200d\U0001F469"; err != nil || got != want {
		t.Fatalf("ParseAbout = %q, %v; want %q", got, err, want)
	}
}

func TestNameKey(t *testing.T) {
	same := [][2]string{{"sec2oju86", "s\u00e9c2oju86"}, {"Rene", "ren\u00e9"}, {"ravi", "RAVI"}}
	for _, p := range same {
		if NameKey(p[0]) != NameKey(p[1]) {
			t.Errorf("%q and %q must be one name", p[0], p[1])
		}
	}
	different := [][2]string{{"ravi", "ravi1"}, {"asha", "\u0430sha"}, {"rene", "renee"}}
	for _, p := range different {
		if NameKey(p[0]) == NameKey(p[1]) {
			t.Errorf("%q and %q must be different names", p[0], p[1])
		}
	}
}

func TestScreened(t *testing.T) {
	screen := func(s string) (string, bool, bool) {
		switch {
		case strings.Contains(s, "scam"):
			return s, false, true
		case strings.Contains(s, "darn"):
			return strings.ReplaceAll(s, "darn", "d***"), true, false
		}
		return s, false, false
	}
	p := Profile{Name: "ravi", About: "darn good", Location: "Pune"}

	got, err := p.Screened(screen)
	if err != nil || got.About != "d*** good" {
		t.Fatalf("masked about: %+v, %v", got, err)
	}
	if _, err := (Profile{Name: "darnit"}).Screened(screen); err == nil {
		t.Fatal("a name that trips the filter must be rejected, not masked")
	}
	if _, err := (Profile{Name: "ok", Location: "scam city"}).Screened(screen); err == nil {
		t.Fatal("a blocked word in location must be rejected")
	}
}

func TestRoleLadder(t *testing.T) {
	if !RoleAdmin.Outranks(RoleModerator) || RoleModerator.Outranks(RoleModerator) || RoleUser.Outranks(RoleUser) {
		t.Fatal("outrank must be strict")
	}
	if !RoleModerator.AtLeast(RoleModerator) || RoleUser.AtLeast(RoleModerator) {
		t.Fatal("AtLeast is inclusive")
	}
}

func TestParseTags(t *testing.T) {
	got, err := ParseTags([]string{"  night   owl ", "Night Owl", "", "music"})
	if err != nil || strings.Join(got, "|") != "night owl|music" {
		t.Fatalf("got %q, %v; want spaces collapsed, blanks and case-duplicates dropped", got, err)
	}
	// Duplicates do not count towards the limit.
	if _, err := ParseTags([]string{"a", "A", "b", "c"}); err != nil {
		t.Fatalf("three distinct tags must pass: %v", err)
	}
	// Hashtags as people type them (seen on a phone: "#drift_forever" refused
	// the whole card): the # goes, _ stays.
	got, err = ParseTags([]string{"#drift_forever", "##life_forever", " #rahul"})
	if err != nil || strings.Join(got, "|") != "drift_forever|life_forever|rahul" {
		t.Fatalf("hashtags: %q, %v", got, err)
	}
	if _, err := ParseTags([]string{"bad!tag"}); err == nil {
		t.Fatal("a tag with ! must be refused")
	}
}

// A new mute never ends before the one already running (review note 20).
func TestMuteEndKeepsTheLaterEnd(t *testing.T) {
	now := time.Now()
	later, sooner := now.Add(time.Hour), now.Add(time.Minute)
	for _, tc := range []struct {
		name    string
		running *time.Time
		given   time.Time
		want    time.Time
	}{
		{"no mute running", nil, sooner, sooner},
		{"a longer mute running", &later, sooner, later},
		{"a shorter mute running", &sooner, later, later},
	} {
		if got := (User{MutedUntil: tc.running}).MuteEnd(tc.given); !got.Equal(tc.want) {
			t.Errorf("%s: MuteEnd = %v, want %v", tc.name, got, tc.want)
		}
	}
}
