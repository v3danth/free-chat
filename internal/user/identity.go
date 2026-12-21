package user

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/text"
)

// Gender words, orientation and pride flags (docs/design/gender-and-pride.md).
// The stored gender stays the filter group, so filters, knock rules and
// face colours keep working; the word is how the person describes
// themselves inside that group.

// genderWords are the words on the list behind Other, by the group each
// one puts the person in. web/core/words.js has their labels.
var genderWords = map[string]Gender{
	"woman": GenderFemale, "trans-woman": GenderFemale, "cis-woman": GenderFemale, "transfeminine": GenderFemale,
	"man": GenderMale, "trans-man": GenderMale, "cis-man": GenderMale, "transmasculine": GenderMale,
	"non-binary": GenderNonBinary, "genderqueer": GenderNonBinary, "genderfluid": GenderNonBinary, "agender": GenderNonBinary,
	"bigender": GenderNonBinary, "two-spirit": GenderNonBinary, "questioning": GenderNonBinary,
	"femboy":    GenderFemboy,
	"couple-mf": GenderCouple, "couple-ff": GenderCouple, "couple-mm": GenderCouple, "couple-other": GenderCouple,
}

// Orientations are the words a person may pick, up to maxOrientations. There
// is no write-in: what others read is then always a known word.
var Orientations = []string{
	"straight", "gay", "lesbian", "bisexual", "pansexual", "queer", "asexual", "demisexual", "bi-curious", "questioning",
}

const (
	maxOrientations = 3
	maxOwnWord      = 24
)

// Flags are the pride flags a face may wear (internal/avatar/flag.go has
// their colours).
var Flags = []string{
	"rainbow", "trans", "bi", "pan", "lesbian", "gay", "nonbinary", "ace",
	"aro", "genderqueer", "genderfluid", "agender", "bigender",
}

// riskyCountries criminalise same-sex acts (Human Dignity Trust map,
// 2026). There, orientation, a detailed gender word and a flag face could
// out someone to the police, who use dating apps to trap people (Human
// Rights Watch, 2023), so none of them is ever shown.
var riskyCountries = []string{
	"AE", "AF", "BD", "BF", "BI", "BN", "CM", "DZ", "EG", "ER", "ET", "GD", "GH", "GM", "GN", "GY",
	"ID", "IQ", "IR", "JM", "KE", "KI", "KM", "KW", "LB", "LK", "LR", "LY", "MA", "ML", "MM", "MR",
	"MV", "MW", "MY", "NE", "NG", "OM", "PG", "PK", "PS", "QA", "SA", "SB", "SD", "SL", "SN", "SO",
	"SS", "SY", "SZ", "TD", "TG", "TM", "TN", "TO", "TV", "TZ", "UG", "UZ", "VC", "WS", "YE", "ZM",
	"ZW",
}

// IsRiskyCountry reports whether country is one where being LGBTQ is a
// crime.
func IsRiskyCountry(country string) bool {
	_, ok := slices.BinarySearch(riskyCountries, country)
	return ok
}

var (
	errWord        = apperr.New(apperr.Invalid, "your own word must be 2-24 letters, spaces or dashes")
	errWordGroup   = apperr.New(apperr.Invalid, "that word belongs to another group")
	errOwnGroup    = apperr.New(apperr.Invalid, "your own word needs the group woman, man or non-binary")
	errOrientation = apperr.New(apperr.Invalid, "pick up to 3 words from the list")
	errFlag        = apperr.New(apperr.Invalid, "that flag is not on the list")
	ownWordPattern = regexp.MustCompile(`^\p{L}[\p{L}\p{M} -]*\p{L}$`)
)

// ParseWord checks a gender word against the group it is stored with. A
// word on the list must belong to that group; a person's own word may only
// go with the three open groups, so nobody writes their way into Couples.
func ParseWord(raw string, group Gender) (string, error) {
	word := text.SingleSpaced(raw)
	if word == "" {
		return "", nil
	}
	if g, ok := genderWords[strings.ToLower(word)]; ok {
		if g != group {
			return "", errWordGroup
		}
		return strings.ToLower(word), nil
	}
	if group != GenderFemale && group != GenderMale && group != GenderNonBinary && group != GenderOther {
		return "", errOwnGroup
	}
	if n := utf8.RuneCountInString(word); n < 2 || n > maxOwnWord || !ownWordPattern.MatchString(word) {
		return "", errWord
	}
	return word, nil
}

// IsListedWord reports whether word is on the list, so it is shown by its
// label rather than as the person wrote it.
func IsListedWord(word string) bool {
	_, ok := genderWords[word]
	return ok
}

// ParseOrientation keeps known words, each once, up to three.
func ParseOrientation(raw []string) ([]string, error) {
	if len(raw) > maxOrientations {
		return nil, errOrientation
	}
	out := make([]string, 0, len(raw))
	for _, w := range raw {
		if !slices.Contains(Orientations, w) {
			return nil, errOrientation
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out, nil
}

// ParseFlag accepts "" (no flag) or one of Flags.
func ParseFlag(s string) (string, error) {
	if s == "" || slices.Contains(Flags, s) {
		return s, nil
	}
	return "", errFlag
}
