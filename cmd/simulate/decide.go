package main

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/botclient"
)

// This file is the bots' minds, kept pure: each function takes a bot's view
// of the world, one event and a dice roll, and returns the new view and the
// moves to make. The runner in bot.go does all I/O, timing and randomness,
// so every choice here can be tested without a server.

// chat mirrors the web client's CHAT machine from the bot's side.
type chat struct {
	Phase   string // outgoing, incoming, open
	Said    int    // messages this bot sent in the chat
	Heard   int    // messages it received
	Asked   bool   // it asked to get closer
	Invited bool   // the other side asked
	Close   bool   // both asked: photos may be sent
	// The rest is kept only by a bot whose lines a model writes (voiced.go).
	Talk      []turn // what was said, oldest first, at most talkKept
	Composing bool   // the model is writing this bot's next line
	Pending   bool   // more was heard while it wrote; write again after
}

type world struct {
	Me uint64
	// Name is this bot's own name, so it knows when a room line calls it.
	Name string
	// Room is the latest lines of the room, oldest first, at most
	// roomKept; kept only by a bot whose lines a model writes.
	Room   []turn
	Online map[uint64]string // id -> name
	Chats  map[uint64]chat
	// Seen is the latest room line from someone else: the thing a bot can
	// report, as a person can only report what they saw.
	Seen roomLine
	// MutedUntil is when a mute the server told this bot about ends. A
	// person who is muted reads the note and waits; a bot that kept
	// talking was refused 89 times in five minutes on a live server.
	MutedUntil time.Time
	// Passed are the people who turned this bot's knock down. The server
	// refuses a second knock on them, so a bot does not try one.
	Passed map[uint64]bool
	// Recent are the last lines this bot said, newest last. It does not
	// say one of them again: the server mutes whoever repeats a line.
	Recent []string
}

// recentKept is how many of its own lines a bot remembers. The server
// mutes at the third copy of a line within two minutes, among the
// sender's last 60 lines; never repeating one of the last eight stays
// far from that at any pace.
const recentKept = 8

func (w world) muted(now time.Time) bool { return now.Before(w.MutedUntil) }

// unsaid picks a line from lines that this bot has not said lately,
// starting at roll, and returns the world that remembers it. When every
// line was said lately it takes the one at roll.
func unsaid(w world, lines []string, roll int) (world, string) {
	line := lines[roll%len(lines)]
	for i := range lines {
		if candidate := lines[(roll+i)%len(lines)]; !slices.Contains(w.Recent, candidate) {
			line = candidate
			break
		}
	}
	return remember(w, line), line
}

// remember returns the world where line is this bot's newest own line.
func remember(w world, line string) world {
	w.Recent = append(slices.Clone(w.Recent), line)
	if len(w.Recent) > recentKept {
		w.Recent = w.Recent[len(w.Recent)-recentKept:]
	}
	return w
}

type roomLine struct{ ID, Sender uint64 }

// move is one thing a bot does, after Delay. Frame goes to the server;
// Picture is uploaded first; Reload and Leave act on the connection itself;
// Compose asks the model for the next line to that person, and Draft for
// the words of a message that answers nobody.
type move struct {
	Delay   time.Duration
	Frame   map[string]any
	Picture *picture
	Compose uint64
	Draft   *draft
	Report  *botclient.Report
	Reload  bool
	Leave   bool
	Tally   string
}

// frame is an inbound server frame, decoded loosely: bots only read the
// fields they act on.
type frame map[string]any

func (f frame) str(k string) string { s, _ := f[k].(string); return s }
func (f frame) id(k string) uint64  { n, _ := f[k].(float64); return uint64(n) }
func (f frame) flag(k string) bool  { b, _ := f[k].(bool); return b }
func (f frame) obj(k string) frame  { m, _ := f[k].(map[string]any); return m }

// withChat returns a copy of w where peer's chat is c.
func withChat(w world, peer uint64, c chat) world {
	w.Chats = maps.Clone(w.Chats)
	w.Chats[peer] = c
	return w
}

func withoutChat(w world, peer uint64) world {
	w.Chats = maps.Clone(w.Chats)
	delete(w.Chats, peer)
	return w
}

// fromHello is the world a fresh connection starts from: who is here and
// which doors survived the reconnect.
func fromHello(f frame) world {
	w := world{Me: f.obj("you").id("id"), Name: f.obj("you").str("name"), Online: map[uint64]string{}, Chats: map[uint64]chat{}}
	for _, c := range asList(f["online"]) { // older servers
		w.Online[c.id("id")] = c.str("name")
	}
	for id, name := range peopleOf(f) { // servers that put the list in hello
		w.Online[id] = name
	}
	for _, d := range asList(f["doors"]) {
		phase := "incoming"
		switch {
		case d.flag("open"):
			phase = "open"
		case d.flag("knocked_by_me"):
			phase = "outgoing"
		}
		w.Chats[d.id("with")] = chat{Phase: phase, Asked: d.flag("asked_by_me"), Invited: d.flag("asked_by_them"), Close: d.flag("close")}
	}
	return w
}

// peopleOf reads a people frame's list: a card for each person, of which
// a bot needs the id and the name.
func peopleOf(f frame) map[uint64]string {
	list, _ := f["people"].([]any)
	out := make(map[uint64]string, len(list))
	for _, p := range list {
		if card, ok := p.(map[string]any); ok {
			id, _ := card["id"].(float64)
			name, _ := card["name"].(string)
			out[uint64(id)] = name
		}
	}
	return out
}

func asList(v any) []frame {
	raw, _ := v.([]any)
	out := make([]frame, 0, len(raw))
	for _, r := range raw {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// react is how a bot answers one server frame. roll is 0-99. now is the
// clock, passed in so the decisions stay pure.
func react(w world, f frame, roll int, now time.Time) (world, []move) {
	switch f.str("type") {
	case "people": // just before hello: everyone online
		w.Online = peopleOf(f)
		return w, nil
	case "hello":
		next := fromHello(f)
		if len(next.Online) == 0 { // the list came in the people frame
			next.Online = maps.Clone(w.Online)
			delete(next.Online, next.Me)
		}
		// What the bot learned about itself outlives a reload, as a
		// person's memory does.
		next.MutedUntil, next.Passed, next.Recent = w.MutedUntil, w.Passed, w.Recent
		return next, []move{{Frame: map[string]any{"type": "join", "room_id": 1}}}
	case "presence":
		return onPresence(w, f), nil
	case "chat":
		if sender := f.id("sender_id"); sender != w.Me {
			w.Seen = roomLine{ID: f.id("id"), Sender: sender}
		}
		return w, nil
	case "dm":
		return onDM(w, f, roll, now)
	case "door":
		peer := f.obj("with").id("id")
		c := w.Chats[peer]
		c.Phase = "open"
		return withChat(w, peer, c), nil
	case "door_closed":
		peer := f.id("with")
		if f.str("reason") == "declined" && !f.flag("by_me") {
			w.Passed = maps.Clone(w.Passed)
			if w.Passed == nil {
				w.Passed = map[uint64]bool{}
			}
			w.Passed[peer] = true
		}
		return withoutChat(w, peer), []move{{Tally: "door closed: " + f.str("reason")}}
	case "notice":
		return onNotice(w, f, now), nil
	case "closer":
		return onCloser(w, f, roll)
	case "error":
		// A refusal for being muted with no notice seen (the mute began
		// before a reload): stay quiet a while before trying again.
		if strings.Contains(f.str("error"), "muted") && !w.muted(now) {
			w.MutedUntil = now.Add(mutedBackoff)
		}
		return w, []move{{Tally: "refused: " + f.str("code") + ": " + f.str("error")}}
	}
	return w, nil
}

// mutedBackoff is how long a bot stays quiet after a refusal that says it
// is muted, when it does not know when the mute ends.
const mutedBackoff = 2 * time.Minute

// onNotice follows the server's word on a mute: when it ends, or that it
// was lifted.
func onNotice(w world, f frame, now time.Time) world {
	switch f.str("code") {
	case "muted":
		w.MutedUntil = now.Add(mutedBackoff)
		if until := int64(f.id("until")); until > 0 {
			w.MutedUntil = time.Unix(until, 0)
		}
	case "unmuted":
		w.MutedUntil = time.Time{}
	}
	return w
}

func onPresence(w world, f frame) world {
	who := f.id("user_id")
	w.Online = maps.Clone(w.Online)
	if f.str("event") == "leave" {
		delete(w.Online, who)
		return withoutChat(w, who)
	}
	if card, ok := f["user"].(map[string]any); ok {
		w.Online[who], _ = card["name"].(string)
	}
	return w
}

func onDM(w world, f frame, roll int, now time.Time) (world, []move) {
	mine := f.id("from") == w.Me
	peer := f.id("from")
	if mine {
		peer = f.id("to")
	}
	c := w.Chats[peer]
	switch {
	case f.flag("knock") && mine:
		return withChat(w, peer, chat{Phase: "outgoing", Said: 1}), nil
	case f.flag("knock"):
		return answerKnock(withChat(w, peer, chat{Phase: "incoming", Heard: 1}), peer, roll, now)
	case mine:
		c.Phase, c.Said = "open", c.Said+1
		return withChat(w, peer, c), nil
	}
	c.Phase, c.Heard = "open", c.Heard+1
	w = withChat(w, peer, c)
	if w.muted(now) {
		return w, nil
	}
	if c.Said >= maxRepliesInChat {
		// A talk that has run its course ends: half the time the bot
		// leaves the chat (nobody is blocked), so the person testing sees
		// that too, and both are free to knock again.
		if roll < leaveChatPct {
			return w, []move{{Delay: thinkingTime(roll), Frame: map[string]any{"type": "leave_chat", "user_id": peer}, Tally: "leave chat"}}
		}
		return w, nil
	}
	w, line := unsaid(w, replies, roll)
	reply := say(peer, line, thinkingTime(roll))
	if c.Close && roll%dmPictureEvery == 0 {
		reply = show(pictureOf(peer, roll), thinkingTime(roll))
	}
	moves := []move{reply}
	if !c.Asked && c.Said >= askCloserAfter && c.Heard >= askCloserAfter {
		moves = append(moves, askCloser(peer, thinkingTime(roll)+2*time.Second))
	}
	return w, moves
}

// answerKnock replies, declines or leaves the knock waiting, so the person
// testing sees all three from the knocking side.
func answerKnock(w world, peer uint64, roll int, now time.Time) (world, []move) {
	switch {
	case w.muted(now): // a muted person cannot answer; the knock waits
		return w, []move{{Tally: "knock ignored"}}
	case roll < replyToKnockPct:
		w, line := unsaid(w, replies, roll)
		return w, []move{say(peer, line, thinkingTime(roll))}
	case roll < replyToKnockPct+declinePct:
		return w, []move{{Delay: thinkingTime(roll), Frame: map[string]any{"type": "decline", "user_id": peer}, Tally: "decline"}}
	}
	return w, []move{{Tally: "knock ignored"}}
}

func onCloser(w world, f frame, roll int) (world, []move) {
	peer := f.id("with")
	c, ok := w.Chats[peer]
	if !ok {
		return w, nil
	}
	c.Asked, c.Invited, c.Close = f.flag("asked_by_me"), f.flag("asked_by_them"), f.flag("close")
	w = withChat(w, peer, c)
	if c.Invited && !c.Asked && roll < acceptCloserPct {
		return w, []move{askCloser(peer, thinkingTime(roll))}
	}
	return w, nil
}

// initiative is a bot's own move when nothing is asking it to answer:
// talk to the room, knock on the person testing or another bot, reload
// the page, or leave for a while.
func initiative(w world, target string, roll int, now time.Time) (world, []move) {
	switch {
	case roll < reloadPct:
		return w, []move{{Reload: true, Tally: "reload"}}
	case roll < reloadPct+leavePct:
		return w, []move{{Leave: true, Tally: "leave and return"}}
	}
	if r, ok := reportable(w, roll); ok {
		return w, []move{{Report: &r, Tally: "report " + r.TargetType}}
	}
	if w.muted(now) { // nothing a muted person writes goes through
		return w, []move{{Tally: "quiet while muted"}}
	}
	if peer, ok := knockable(w, target); ok && roll < 35 {
		w, line := unsaid(w, knocks, roll)
		return w, []move{{Frame: map[string]any{"type": "dm", "to": peer, "content": line}, Tally: "knock"}}
	}
	w, line := unsaid(w, roomLines, roll)
	// With nobody named to test with, there is nobody to mention: an
	// empty name wrote "@ evening all" into a live room.
	if target != "" && roll < 45 && slices.Contains(slices.Collect(maps.Values(w.Online)), target) {
		return w, []move{{Frame: map[string]any{"type": "chat", "room_id": 1, "content": "@" + target + " " + line}, Tally: "mention"}}
	}
	return w, []move{{Frame: map[string]any{"type": "chat", "room_id": 1, "content": line}, Tally: "room line"}}
}

// reportable is the report a bot files on the last room line it saw, now
// and then, so the moderators' queue fills with real reports. Mostly the
// line itself; the top roll reports its sender instead.
func reportable(w world, roll int) (botclient.Report, bool) {
	if w.Seen.ID == 0 || roll < 100-reportPct {
		return botclient.Report{}, false
	}
	reason := reportReasons[roll%len(reportReasons)]
	if roll == 99 {
		return botclient.Report{TargetType: "user", TargetID: w.Seen.Sender, Reason: reason, Note: "keeps bothering people"}, true
	}
	return botclient.Report{TargetType: "message", TargetID: w.Seen.ID, Reason: reason}, true
}

// knockable picks someone to knock: the person testing first, then anyone
// this bot has no chat with yet and who has not turned it down.
func knockable(w world, target string) (uint64, bool) {
	var fallback uint64
	for id, name := range w.Online {
		if _, busy := w.Chats[id]; busy || id == w.Me || w.Passed[id] {
			continue
		}
		if target != "" && name == target {
			return id, true
		}
		if fallback == 0 || id < fallback {
			fallback = id
		}
	}
	return fallback, fallback != 0
}

func say(peer uint64, text string, delay time.Duration) move {
	return move{Delay: delay, Frame: map[string]any{"type": "dm", "to": peer, "content": text}, Tally: "dm"}
}

func askCloser(peer uint64, delay time.Duration) move {
	return move{Delay: delay, Frame: map[string]any{"type": "closer", "user_id": peer}, Tally: "closer"}
}

// picture is an image a bot sends in a close private chat instead of
// words; the rooms are text only. A bad one is a file the server must
// refuse, sent now and then to check that it does.
type picture struct {
	To   uint64
	Once bool
	Bad  bool
}

// pictureOf mixes view-once and bad files into a bot's pictures using
// different digits of the roll, so each kind turns up on its own.
func pictureOf(to uint64, roll int) picture {
	return picture{To: to, Once: roll%onceEvery == 1, Bad: roll%badEvery == 3}
}

func show(p picture, delay time.Duration) move {
	kind := "dm image"
	switch {
	case p.Bad:
		kind = "dm bad image"
	case p.Once:
		kind = "dm view-once image"
	}
	return move{Delay: delay, Picture: &p, Tally: kind}
}

// pictureFrame is the message that sends an uploaded image to p.To.
func pictureFrame(p picture, mediaID uint64) map[string]any {
	return map[string]any{"type": "dm", "to": p.To, "media_id": mediaID, "view_once": p.Once}
}

// reconnectDelay is how long a bot waits before its next try to reconnect,
// as the web client does: doubling from half a second up to 15 seconds,
// with jitter so bots dropped together do not all return in the same
// instant. attempt counts from zero; roll is 0-99.
func reconnectDelay(attempt, roll int) time.Duration {
	const first, ceiling = 500 * time.Millisecond, 15 * time.Second
	d := ceiling
	if attempt < 5 { // 0.5 s << 5 is past the ceiling
		d = min(ceiling, first<<attempt)
	}
	return d/2 + d*time.Duration(roll)/200
}

// thinkingTime is how long a reply takes: people type, bots should too.
func thinkingTime(roll int) time.Duration {
	return time.Duration(1500+roll*40) * time.Millisecond
}
