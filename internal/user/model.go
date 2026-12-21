package user

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/text"
)

type Kind string

const (
	KindGuest  Kind = "guest"
	KindMember Kind = "member"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleModerator Role = "moderator"
	RoleAdmin     Role = "admin"
)

func (r Role) rank() int {
	switch r {
	case RoleAdmin:
		return 2
	case RoleModerator:
		return 1
	}
	return 0
}

// AtLeast reports whether r has min's privileges.
func (r Role) AtLeast(min Role) bool { return r.rank() >= min.rank() }

// Unlimited says whether the rate limits skip this role. The owner runs
// Drift as the admin and must be able to answer many people at once,
// upload and test without being told to slow down (owner, 2026-12-12).
// Moderators keep the limits: an account that is taken over must not be
// able to flood.
func (r Role) Unlimited() bool { return r == RoleAdmin }

// OpensChats says whether this role's first private message opens the
// chat at once, with no knock to answer. The owner runs Drift as the
// admin and writes to people about reports and their accounts; such a
// line must not wait behind a knock, a knock setting or a decline (owner,
// 2026-12-13). Everyone, staff too, still knocks on the admin.
func (r Role) OpensChats() bool { return r == RoleAdmin }

// Outranks reports whether r may moderate someone holding other.
func (r Role) Outranks(other Role) bool { return r.rank() > other.rank() }

func ParseRole(s string) (Role, bool) {
	switch r := Role(s); r {
	case RoleUser, RoleModerator, RoleAdmin:
		return r, true
	}
	return "", false
}

type Gender string

const (
	GenderMale      Gender = "male"
	GenderFemale    Gender = "female"
	GenderNonBinary Gender = "non-binary"
	GenderFemboy    Gender = "femboy"
	GenderOther     Gender = "other"
	GenderCouple    Gender = "couple"
)

// Profile is the public card. A Profile value only exists once ParseProfile
// has accepted it.
type Profile struct {
	Name     string
	Gender   Gender
	Age      uint8
	Tags     []string // what they are here for, in their own words
	About    string
	Location string
	// Word is how they describe their gender inside the Gender group: a
	// word from the list (identity.go) or their own; "" for none.
	Word string
}

type User struct {
	ID       uint64
	Kind     Kind
	Role     Role
	Profile  Profile
	Settings Settings
	// Country is set server-side from GeoIP; "" when unknown.
	Country string
	PhotoID *uint64
	// PhotoKey is the file key of PhotoID while that photo is not removed.
	PhotoKey     *string
	Email        *string
	PasswordHash *string
	TokenVersion uint32
	BannedUntil  *time.Time
	MutedUntil   *time.Time
	// DeletedAt is when the owner deleted the account; nil while it is in
	// use. A deleted account is switched off but kept, so its owner can
	// sign in to bring it back (internal/janitor/accounts.go).
	DeletedAt *time.Time
	IPHash    []byte
	// NetHash is the network the account was made on (schema.sql).
	NetHash []byte
	// TermsVersion is the terms of use the user last agreed to; "" if none.
	TermsVersion string
	LastSeenAt   time.Time
	CreatedAt    time.Time
}

// TermsVersion is the current terms of use (web/terms.html). Change it
// when the terms change, so everyone is asked to agree again.
const TermsVersion = "2026-11-19"

func (u User) BannedAt(now time.Time) bool { return u.BannedUntil != nil && now.Before(*u.BannedUntil) }

// MuteEnd is when a new mute ending at until really ends: never before the
// mute already running. A moderator's 30 minutes on someone the spam guard
// muted for 24 hours must not let them write sooner; Unmute is the way to
// end a mute early (review note 20).
func (u User) MuteEnd(until time.Time) time.Time {
	if u.MutedUntil != nil && u.MutedUntil.After(until) {
		return *u.MutedUntil
	}
	return until
}

// IsDeleted reports whether the owner deleted the account and has not
// brought it back.
func (u User) IsDeleted() bool { return u.DeletedAt != nil }

// Limits mirror the column checks in internal/database/schema.sql.
const (
	minAge      = 18
	maxAge      = 99
	maxName     = 32
	maxAbout    = 140
	maxLocation = 40
	maxTags     = 3
	maxTag      = 20
)

// Names are plain ASCII letters, digits, dots, underscores and hyphens,
// with no spaces: easy to type into an @mention, impossible to dress up
// as someone else with look-alike letters. web/session/entrycheck.js
// holds the same rule.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Locations also allow common punctuation: "Delhi NCR", "St. John's, NL".
var locationPattern = regexp.MustCompile(`^[\p{L}\p{M}\p{N} .,'()-]*$`)

// reserved stops anyone but staff from looking like staff.
var reserved = []string{"admin", "moderator", "official", "staff", "support", "system"}

// callWords are the words that call a whole room: Drift's own, "@any" and
// staff's "@all" (internal/chat/calls.go), and the ones people know from
// other apps or would write for the same. A person with one of them as a
// name would look like a call in the @ list and in every line naming
// them. Only the whole name counts: "Sally" and "Danny" stay free.
var callWords = []string{"all", "any", "anybody", "anyone", "channel", "everybody", "everyone", "here", "room"}

var (
	errName     = apperr.New(apperr.Invalid, "name must be 2-32 letters, numbers, dots, dashes or underscores, with no spaces")
	errReserved = apperr.New(apperr.Invalid, "that name is reserved")
	errGender   = apperr.New(apperr.Invalid, "gender must be one of male, female, non-binary, femboy, other, couple")
	errAge      = apperr.New(apperr.Invalid, "you must be 18 or older")
	errTags     = apperr.New(apperr.Invalid, "add up to 3 tags of 1-20 letters or numbers each")
	errAbout    = apperr.New(apperr.Invalid, "bio must be at most 140 characters")
	errLocation = apperr.New(apperr.Invalid, "location must be at most 40 letters")
)

// ParseName validates a display name. Spaces around it are a slip of the
// keyboard and are dropped; a space inside is refused.
func ParseName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := len(name); n < 2 || n > maxName || !namePattern.MatchString(name) {
		return "", errName
	}
	if isReserved(name) {
		return "", errReserved
	}
	return name, nil
}

// isReserved reports whether name spells a staff word anywhere in it, or
// is a word that calls a room, compared by skeleton so look-alikes such as
// "\u0430dmin" (Cyrillic a), "\uff41dmin" (full-width a), "adm\u0301in",
// "adm1n", "4ll" or "every.one" count too. In the app's font a capital I
// and a lower-case l are the same upright stroke, and a 1 is close to
// them, so each of them may stand for an i or an l, in each place on its
// own: "AII", "ADMlN" and "Offic1aI" (1 for i, I for l) are refused. A
// lower-case i has its dot and a capital L its foot, so neither is a
// stroke: "Ali" and "admLn" stay free, while "ALI" reads as "ALl", which
// is "all".
func isReserved(name string) bool {
	letters := strokeLetters(name)
	for _, word := range reserved {
		for at := 0; at+len(word) <= len(letters); at++ {
			if readsAs(letters[at:at+len(word)], word) {
				return true
			}
		}
	}
	return slices.ContainsFunc(callWords, func(word string) bool { return readsAs(letters, word) })
}

// stroke marks an I, l or 1 in strokeLetters. namePattern never lets a
// "|" into a name, and the skeleton keeps it as it is.
const stroke = '|'

// strokeLetters is the letters of name's skeleton, each I, l and 1 marked
// as a stroke first. The skeleton alone reads I and 1 as i and keeps l as
// l, so it would lose which letters could be read the other way.
func strokeLetters(name string) string {
	marked := strings.Map(func(r rune) rune {
		if r == 'I' || r == 'l' || r == '1' {
			return stroke
		}
		return r
	}, name)
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || r == stroke {
			return r
		}
		return -1
	}, string(text.AppendSkeleton(nil, marked)))
}

// readsAs reports whether letters, from strokeLetters, spell word, each
// stroke read as an i or an l, whichever word has in its place.
func readsAs(letters, word string) bool {
	if len(letters) != len(word) {
		return false
	}
	for i := range len(word) {
		c, w := letters[i], word[i]
		if c != w && (c != stroke || (w != 'i' && w != 'l')) {
			return false
		}
	}
	return true
}

// NameKey is the form in which two names are the same name: case and
// accents ignored, and names that look alike count as one, so nobody can
// pass as someone else ("Bill" and "BiII", "Nova" and "N0va"; see
// text.NameLook). The users table stores it in name_key.
func NameKey(name string) string { return text.NameLook(name) }

func ParseGender(s string) (Gender, error) {
	switch g := Gender(s); g {
	case GenderMale, GenderFemale, GenderNonBinary, GenderFemboy, GenderOther, GenderCouple:
		return g, nil
	}
	return "", errGender
}

var tagPattern = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_ -]+$`)

// ParseTags cleans free-form "here to" tags: spaces collapsed, empty ones
// dropped, duplicates (ignoring case) removed, at most maxTags kept.
func ParseTags(raw []string) ([]string, error) {
	tags := []string{}
	seen := map[string]bool{}
	for _, r := range raw {
		// People write tags as hashtags; the # is not part of the tag.
		tag := text.SingleSpaced(strings.TrimLeft(strings.TrimSpace(r), "#"))
		if tag == "" || seen[strings.ToLower(tag)] {
			continue
		}
		if utf8.RuneCountInString(tag) > maxTag || !tagPattern.MatchString(tag) || len(tags) == maxTags {
			return nil, errTags
		}
		seen[strings.ToLower(tag)] = true
		tags = append(tags, tag)
	}
	return tags, nil
}

// ParseAbout drops control and invisible format characters (see
// text.Clean), so a card cannot reorder or hide its own text.
func ParseAbout(s string) (string, error) {
	about := strings.TrimSpace(text.Clean(s))
	if utf8.RuneCountInString(about) > maxAbout {
		return "", errAbout
	}
	return about, nil
}

func ParseLocation(s string) (string, error) {
	loc := text.SingleSpaced(s)
	if utf8.RuneCountInString(loc) > maxLocation || !locationPattern.MatchString(loc) {
		return "", errLocation
	}
	return loc, nil
}

// Screen checks one piece of user text against the word filter: the
// cleaned text, whether anything was masked, and whether it must be rejected.
type Screen func(string) (cleaned string, masked, blocked bool)

var (
	errNameWords = apperr.New(apperr.Invalid, "that name is not allowed")
	errTextWords = apperr.New(apperr.Invalid, "your profile contains words that are not allowed")
	errTagWords  = apperr.New(apperr.Invalid, "a tag contains words that are not allowed")
	errWordWords = apperr.New(apperr.Invalid, "that gender word is not allowed")
)

// Screened applies the word filter to everything others will read. A name
// or tag is rejected outright if it trips the filter; about and location
// keep the masked text unless a word is blocked.
func (p Profile) Screened(screen Screen) (Profile, error) {
	if _, masked, blocked := screen(p.Name); masked || blocked {
		return Profile{}, errNameWords
	}
	for _, tag := range p.Tags {
		if _, masked, blocked := screen(tag); masked || blocked {
			return Profile{}, errTagWords
		}
	}
	if _, masked, blocked := screen(p.Word); masked || blocked {
		return Profile{}, errWordWords
	}
	about, _, aboutBlocked := screen(p.About)
	location, _, locBlocked := screen(p.Location)
	if aboutBlocked || locBlocked {
		return Profile{}, errTextWords
	}
	p.About, p.Location = about, location
	return p, nil
}

// ProfileInput is the untrusted shape every boundary decodes into.
type ProfileInput struct {
	Name     string   `json:"name"`
	Gender   string   `json:"gender"`
	Age      int      `json:"age"`
	Tags     []string `json:"tags"`
	About    string   `json:"about"`
	Location string   `json:"location"`
	Word     string   `json:"word"`
}

func (in ProfileInput) Parse() (Profile, error) {
	name, err := ParseName(in.Name)
	if err != nil {
		return Profile{}, err
	}
	gender, err := ParseGender(in.Gender)
	if err != nil {
		return Profile{}, err
	}
	if in.Age < minAge || in.Age > maxAge {
		return Profile{}, errAge
	}
	tags, err := ParseTags(in.Tags)
	if err != nil {
		return Profile{}, err
	}
	about, err := ParseAbout(in.About)
	if err != nil {
		return Profile{}, err
	}
	location, err := ParseLocation(in.Location)
	if err != nil {
		return Profile{}, err
	}
	word, err := ParseWord(in.Word, gender)
	if err != nil {
		return Profile{}, err
	}
	return Profile{Name: name, Gender: gender, Age: uint8(in.Age), Tags: tags, About: about, Location: location, Word: word}, nil
}
