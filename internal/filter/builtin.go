package filter

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/text"
)

// Built-in rules. Moderators' own words (the banned_words table) are added
// on top and win where they name the same word.

// playful swaps common insults for something silly, so a heated line lands
// as a joke instead of a wound, and nobody is told off for it.
var playful = map[string]string{
	"bitch": "biscuit", "bitches": "biscuits", "bitchy": "bubbly",
	"slut": "sweet pea", "sluts": "sweet peas", "slutty": "sparkly",
	"whore": "waffle", "whores": "waffles",
	"hoe": "hobbit", "hoes": "hobbits",
	"skank": "sunflower", "skanks": "sunflowers",
	"cunt": "cupcake", "cunts": "cupcakes",
	"bastard": "bean", "bastards": "beans",
	"asshole": "noodle", "assholes": "noodles",
	"dickhead": "duckling", "dickheads": "ducklings",
	"douchebag": "dumpling", "douchebags": "dumplings",
	"motherfucker": "marshmallow", "motherfuckers": "marshmallows",
	"twat": "teapot", "twats": "teapots",
	"wanker": "wombat", "wankers": "wombats",
	"prick": "pickle", "pricks": "pickles",
}

// slurs attack who someone is, not what they said; a silly swap would still
// carry them, so the message is refused instead.
//
// Mostly words with no ordinary meaning are here: a refused message cannot
// be argued with, so "coon" (a cat), "chinaman" (a ball in cricket) and
// "dyke" (a word a group uses for itself) are left to moderators' own
// rules. The owner chose to refuse "nigga", "fag" and "paki" all the same
// (2026-12-16): on Drift they are far more often an attack.
var slurs = []string{
	"nigger", "niggers", "faggot", "faggots", "tranny", "trannies",
	"retard", "retards", "retarded", "chink", "chinks", "kike", "kikes",
	"spic", "spics", "wetback", "wetbacks", "gook", "gooks",
	"sandnigger", "sandniggers", "porchmonkey", "porchmonkeys",
	"jigaboo", "jigaboos", "towelhead", "towelheads", "raghead", "ragheads",
	"beaner", "beaners", "zipperhead", "zipperheads", "darkie", "darkies",
	"golliwog", "golliwogs", "chinki", "chinkies",
	"kyke", "kykes", "heeb", "heebs",
	"mongoloid", "mongoloids", "troon", "troons",
	// From Wikipedia's "List of ethnic slurs", keeping only the terms that
	// the words/cuss list also rates as surely offensive (2 of 2) and that
	// have no other use. Left out on purpose: "sambo" (a sport), "wop"
	// (doo-wop), "spick" (spick and span), "redskin", "squaw" and "kaffir"
	// (names of teams, places and a lime), "yid" (football fans' own word).
	"burrhead", "burrheads", "chinky", "darkey", "darkeys", "darky",
	"dothead", "dotheads", "jewboy", "jewboys", "niglet", "niglets",
	"pickaninny", "pickaninnies", "slopehead", "slopeheads",
	"spearchucker", "spearchuckers", "wigger", "wiggers", "whigger",
	"whiggers", "wigga", "wiggas", "injun", "injuns", "groid", "groids",
	"bootlip", "bootlips", "thicklips", "spik", "spiks",
	"nigga", "niggas", "fag", "fags", "paki", "pakis",
}

// slurPhrases are slurs written as two words, from the same two lists.
var slurPhrases = []string{
	"camel jockey", "camel jockeys", "ching chong", "dune coon", "dune coons",
	"jungle bunny", "jungle bunnies", "porch monkey", "porch monkeys",
	"towel head", "towel heads", "rag head", "rag heads", "burr head",
}

// forcedSexWords name rape and incest. The owner chose to refuse them
// everywhere (2026-12-16): as a threat they wound, and as play they are
// not what Drift is for.
var forcedSexWords = []string{
	"rape", "rapes", "raped", "raping", "rapist", "rapists",
	"incest", "incestuous",
}

// minorWords name sex with children. Drift is for adults only, so no line
// with one of them is ever right here, in a room or a close chat: the
// message is refused. Cuss words and sex words are not in any list; adults
// may use them.
var minorWords = []string{
	"pedo", "pedos", "paedo", "paedos", "pedophile", "pedophiles",
	"paedophile", "paedophiles", "pedophilia", "paedophilia",
	"jailbait", "loli", "lolis", "lolicon", "shota", "shotacon",
	"underage", "underaged", "preteen", "preteens", "prepubescent",
	"childporn", "kiddieporn", "kidporn",
}

// minorPhrases are the same, written as more than one word.
var minorPhrases = []string{"child porn", "kiddie porn", "kid porn", "under age"}

// contactApps are other apps people use to take a chat elsewhere. Drift
// hides them until two people choose to get closer (ApplyClose), so the
// room is not a funnel to someone else's DMs. Matching is on skeleton
// letters with repeats squeezed, so "sn@p", "1nsta", "s n a p", "snaaap",
// "what's app", full-width and Cyrillic look-alikes are caught too, plus a
// few common misspellings. Whole words only: "snapshot" and "instant" are
// ordinary words and stay.
var contactApps = squeezedSet(
	"instagram", "insta", "snapchat", "snap", "discord", "telegram",
	"whatsapp", "watsapp", "whatapp", "kik", "wickr", "skype", "tiktok",
	"onlyfans", "fansly", "viber", "wechat", "threema", "facebook", "fb",
	"twitter", "tinder", "bumble", "grindr",
	"imessage", "facetime", "linktree",
	// misspellings
	"telegrm", "telgram", "instagrm", "instgram", "snapchap", "snpchat", "whtsapp", "discrd",
)

// appStarts marks the letters an app name can start with.
var appStarts = func() (t [256]bool) {
	for name := range contactApps {
		t[name[0]] = true
	}
	return t
}()

// Hidden replaces an app name.
const Hidden = "[hidden]"

// maxAppLetters is the longest squeezed name in contactApps; longer runs
// cannot match.
const maxAppLetters = 9

// maxAppTokens bounds how many pieces one name may be split into.
const maxAppTokens = 12

func squeezedSet(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[string(text.AppendSqueezed(nil, []byte(w)))] = true
	}
	return m
}

func isTokenRune(r rune) bool { return !notWord(r) || r == '@' || r == '$' }

// span is a token's byte range in the message.
type span struct{ start, end int }

// tokenSpans appends the runs of word runes (and look-alike symbols) in s
// to dst. Callers pass a stack array's slice, so short messages allocate
// nothing.
func tokenSpans(dst []span, s string) []span {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !isTokenRune(r) {
			i += size
			continue
		}
		start := i
		for i < len(s) {
			r, size = utf8.DecodeRuneInString(s[i:])
			if !isTokenRune(r) {
				break
			}
			i += size
		}
		dst = append(dst, span{start, i})
	}
	return dst
}

// shortGap reports whether two tokens are close enough to be one name
// split up, as in "snap chat", "what's app" or "s - n - a - p".
func shortGap(from, to int) bool { return to-from <= maxLetterGap }

// appEnd is the index of the last token of the longest app name that
// starts at byte from in token i, or -1. A name may be split over a few
// tokens with short gaps between them, and may be followed by digits in
// its last token ("snap123"). Its letters are folded into a fixed buffer,
// so the lookup allocates nothing.
func appEnd(s string, toks []span, i, from int) int {
	var joined [maxAppLetters]byte
	n, best := 0, -1
	for j := i; j < len(toks) && j < i+maxAppTokens; j++ {
		start := from
		if j > i {
			if !shortGap(toks[j-1].end, toks[j].start) {
				break
			}
			start = toks[j].start
		}
		for k := start; k < toks[j].end; {
			if k > start && isASCIIDigit(rune(s[k])) && isAllDigits(s[k:toks[j].end]) {
				if contactApps[string(joined[:n])] {
					return j
				}
				return best
			}
			_, size := utf8.DecodeRuneInString(s[k:])
			var skelBuf [16 * utf8.UTFMax]byte
			for _, b := range text.AppendSkeleton(skelBuf[:0], s[k:k+size]) {
				switch {
				case b < 'a' || b > 'z':
					return best
				case n > 0 && joined[n-1] == b:
					continue // "snaaap"
				case n == 0 && !appStarts[b]:
					return -1 // most words cannot begin an app name
				case n == maxAppLetters:
					return best
				}
				joined[n] = b
				n++
			}
			k += size
		}
		if contactApps[string(joined[:n])] {
			best = j
		}
	}
	return best
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isASCIIDigit(rune(s[i])) {
			return false
		}
	}
	return true
}

// hideContacts replaces every app name in s with Hidden. A leading '@'
// ("@snapchat") and a leading "my" ("mysnap") are part of what is hidden.
func hideContacts(s string) (string, bool) {
	var stack [64]span
	toks := tokenSpans(stack[:0], s)
	var out []byte // made on the first hit
	prev := 0
	for i := 0; i < len(toks); i++ {
		tok := s[toks[i].start:toks[i].end]
		from := toks[i].end - len(strings.TrimLeft(tok, "@"))
		j := appEnd(s, toks, i, from)
		if j < 0 && len(tok) > 2 && strings.EqualFold(tok[:2], "my") {
			j = appEnd(s, toks, i, toks[i].start+2)
		}
		if j < 0 {
			continue
		}
		if out == nil {
			out = make([]byte, 0, len(s)+len(Hidden))
		}
		out = append(out, s[prev:toks[i].start]...)
		out = append(out, Hidden...)
		prev, i = toks[j].end, j
	}
	if out == nil {
		return s, false
	}
	return string(append(out, s[prev:]...)), true
}

// matchCase gives a replacement the shape of the word it replaces:
// "BITCH" -> "BISCUIT", "Bitch" -> "Biscuit".
func matchCase(word, repl string) string {
	switch {
	case strings.ToUpper(word) == word && strings.ToLower(word) != word:
		return strings.ToUpper(repl)
	case unicode.IsUpper([]rune(word)[0]):
		r := []rune(repl)
		r[0] = unicode.ToUpper(r[0])
		return string(r)
	}
	return repl
}
