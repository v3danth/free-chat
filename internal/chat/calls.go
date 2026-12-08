package chat

import (
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/user"
)

// Room calls (docs/room-calls.md). "@any" asks everyone in a room to look
// at a line: it is highlighted for them, quietly. "@all", for staff only
// (with STAFF_TWO_STEP, once their second step is on), pings everyone in
// the room: the mention chime, the red @ badge and a toast. The server
// decides what each line gets and marks it
// (chatEvent.Call), so a modified client can neither fake a highlight or a
// ping nor get past the limits; the page draws from the mark, never from
// the words (web/ui/mentions.js). Private chats have no calls.

// roomCall is the mark on a room line; empty for a plain line.
type roomCall string

const (
	callAny roomCall = "any"
	callAll roomCall = "all"
)

// The @any limits. Staff have none. They are kept in memory only, so a
// restart starts them afresh.
var (
	// anyRate is each person's: one @any in 10 minutes, so nobody can make
	// all their lines stand out.
	anyRate = ratelimit.Config{Rate: 1, Window: 10 * time.Minute}
	// roomCallRate is each room's: one highlighted line a minute, so a
	// crowd taking turns cannot either.
	roomCallRate = ratelimit.Config{Rate: 1, Window: time.Minute}
)

// anyTooSoon and roomCalledLately are the notices for an @any that went
// out as a plain line, by the limit that held it back.
const (
	anyTooSoon       = "Sent without the highlight. You can use @any once every 10 minutes."
	roomCalledLately = "Sent without the highlight. This room had one less than a minute ago."
)

// asked is the calls a line's words make, before the server decides what
// the line gets.
type asked uint8

const (
	asksAny asked = 1 << iota
	asksAll
)

// callsIn is the calls text makes: "@any" or "@all", in any case, as a
// word of its own. It runs on every room line, so a line without "@" costs
// one search, and nothing is allocated.
func callsIn(text string) asked {
	var calls asked
	for i := strings.IndexByte(text, '@'); i >= 0; i = nextAt(text, i) {
		if !startsWord(text, i) {
			continue
		}
		switch callAt(text, i+1) {
		case callAny:
			calls |= asksAny
		case callAll:
			calls |= asksAll
		}
	}
	return calls
}

// nextAt is the index of the next "@" after the one at text[i], or -1.
func nextAt(text string, i int) int {
	if j := strings.IndexByte(text[i+1:], '@'); j >= 0 {
		return i + 1 + j
	}
	return -1
}

// callAt is the call word that starts at text[i], just after an "@", or
// "" for none.
func callAt(text string, i int) roomCall {
	for _, call := range [...]roomCall{callAny, callAll} {
		end := i + len(call)
		if end <= len(text) && strings.EqualFold(text[i:end], string(call)) && endsName(text, end) {
			return call
		}
	}
	return ""
}

// startsWord reports whether the "@" at text[i] starts a word, as the page
// reads a mention (isWordChar in web/ui/mentions.js): "me@all" calls
// nobody.
func startsWord(text string, i int) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	return !isWordRune(r)
}

// endsName reports whether a word ending at text[end] ends there rather
// than going on into a name. Names may hold "." and "-" (user.ParseName),
// so "@all.night" is someone's name, while "@all." ending a sentence is a
// call.
func endsName(text string, end int) bool {
	rest := strings.TrimLeft(text[end:], ".-")
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !isWordRune(r)
}

// isWordRune reports whether r goes on a word: a letter, a number or "_".
func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

// markCall is the mark a line from c in room rid gets for calls, and the
// notice to send c when its @any goes out plain (nil otherwise). Staff
// whose socket may use staff powers (Client.staffReady) get what they ask
// for, @all before @any, with no limit. Anyone else, staff whose second
// step is not on included, gets @any within its limits, and nothing for
// @all. A staff call counts for the room too, so nobody's @any follows it
// within the minute.
func (h *Hub) markCall(c *Client, rid uint64, calls asked) (roomCall, []byte) {
	h.mu.RLock()
	staff := c.staffReady && c.user.Role.AtLeast(user.RoleModerator)
	h.mu.RUnlock()
	if staff {
		h.RoomCallLimiter.Allow(rid)
		if calls&asksAll != 0 {
			slog.Info("room called", "room", rid, "by", c.id())
			return callAll, nil
		}
		return callAny, nil
	}
	if calls&asksAny == 0 {
		return "", nil
	}
	why, wait := h.spendAny(c.id(), rid)
	if why != "" {
		return "", noticeFrame("any_plain", why, time.Now().Add(wait))
	}
	return callAny, nil
}

// spendAny spends an @any from uid in room rid when both limits allow
// it. Otherwise it says why not, and how long until the limit that held it
// back opens. Both are checked and spent under callMu, so two tabs of one
// person cannot both get one, and an @any held back by its room does not
// cost its writer their 10 minutes.
func (h *Hub) spendAny(uid, rid uint64) (why string, wait time.Duration) {
	h.callMu.Lock()
	defer h.callMu.Unlock()
	if h.AnyLimiter.Remaining(uid) == 0 {
		return anyTooSoon, h.AnyLimiter.ResetIn(uid)
	}
	if !h.RoomCallLimiter.Allow(rid) {
		return roomCalledLately, h.RoomCallLimiter.ResetIn(rid)
	}
	h.AnyLimiter.Allow(uid)
	return "", 0
}
