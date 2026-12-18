package main

import (
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// This file is the minds of the bots whose private lines a model writes,
// kept pure like decide.go. Sneha (voiced) waits to be knocked on and
// answers every private message. The scripted bots can talk the same way
// (talking): they choose as before, and the model writes their lines.

// sneha is the voiced bot's card. It matches the persona the model was
// tuned on (20, female, Karnataka), so what she says agrees with it. She is
// not in personas: a scripted run never picks her.
var sneha = persona{Guest: card("Sneha", "female", 20, []string{"just talk"}, "", "Karnataka").Guest, Prompt: prompts.Sneha}

// snehaByRules is the same person played by a larger model that was not
// tuned on her. The name differs so both can be online and compared.
var snehaByRules = persona{Guest: card("Sneha_H", "female", 20, []string{"just talk"}, "", "Karnataka").Guest, Prompt: prompts.SnehaRules, Examples: turnsOf(prompts.SnehaExamples)}

var (
	voiced  = mind{react: reactVoiced, initiative: waits}
	talking = mind{react: reactTalking, initiative: initiativeTalking}
)

// turn is one line of a private chat as the model reads it: Role is "user"
// for the other person and "assistant" for the bot.
type turn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// composed is the model's answer to a Compose or Draft move: the line for
// to, or the words of draft; no line when the model failed.
type composed struct {
	to    uint64
	draft *draft
	line  string
}

// draft is a message whose words the model is still to write: a line to
// the room or a first knock. Ask is what the model is asked for, and
// Before is put in front of what it writes (a mention).
type draft struct {
	Frame  map[string]any
	Ask    string
	Before string
	Tally  string
	// Talk, when set, is what the model reads in place of Ask alone: the
	// room's latest lines, for a reply to them.
	Talk []turn
}

// talk is what the model reads to write d.
func (d draft) talk() []turn {
	if len(d.Talk) > 0 {
		return d.Talk
	}
	return []turn{{Role: "user", Content: d.Ask}}
}

const (
	// talkKept is how many turns of a chat the model is shown: 12 each way,
	// as the persona's own chat script keeps.
	talkKept = 24
	// roomKept is how many of the room's lines a bot has in mind when it
	// answers there.
	roomKept = 8
	// roomReplyPct is how often a bot answers a room line that does not
	// name it. With a handful of bots each answer draws less than one
	// more, so the room does not run away with itself.
	roomReplyPct = 10
	// ignoredPct is how many private messages a bot reads and leaves
	// unanswered, as people do.
	ignoredPct = 5
	// farewell is what a bot says when a chat has filled the talk the
	// model is shown. From there it would forget how the chat began and
	// ask things it was already told, so it leaves, as people do.
	farewell = "gotta go ttyl bye"
	// readingTime is the wait before the model is asked, so a burst of
	// short messages is answered once, with all of them read.
	readingTime = 700 * time.Millisecond
	// A model answers in about a second, and nobody types that fast. Her
	// line goes out after the time a person would take to type it.
	typingStart   = 3 * time.Second
	typingPerRune = 200 * time.Millisecond
	typingLongest = 20 * time.Second
	// copiesAllowed is how often a bot may say one line among its recent
	// ones. Sneha's set answers repeat by design, and the server mutes
	// whoever sends a third copy of a line.
	copiesAllowed = 2
)

func reactVoiced(w world, f frame, roll int, now time.Time) (world, []move) {
	if f.str("type") != "dm" {
		return react(w, f, roll, now)
	}
	return hearDM(w, f, roll, now)
}

// ignores reports whether this roll is one of the messages left unread.
func ignores(roll int) bool { return roll >= 100-ignoredPct }

// waits is the initiative of a bot that never starts anything.
func waits(w world, _ string, _ int, _ time.Time) (world, []move) {
	return w, nil
}

// reactTalking chooses as a scripted bot does, then has the model write
// each line the script would have said to someone. Where the script would
// send a picture the bot says a line too: a talking bot sends none.
// Everything else the script decided (decline, get closer, leaving)
// stands. It also answers in the room, which a scripted bot never does.
func reactTalking(w world, f frame, roll int, now time.Time) (world, []move) {
	next, scriptedMoves := react(w, f, roll, now)
	switch f.str("type") {
	case "chat":
		return hearRoom(next, f, roll, now)
	case "dm":
	default:
		return next, scriptedMoves
	}
	next, peer, _ := noteDM(next, f)
	moves := make([]move, 0, len(scriptedMoves))
	for _, m := range scriptedMoves {
		if !isLine(m) {
			moves = append(moves, m)
			continue
		}
		next.Recent = w.Recent // the script's line is never said
		if ignores(roll) {
			moves = append(moves, move{Tally: "message ignored"})
			continue
		}
		var ask []move
		next, ask = askModel(next, peer)
		moves = append(moves, ask...)
	}
	return next, moves
}

// hearRoom adds a room line to what the bot has in mind of the room, and
// answers it there when the line names the bot, or now and then anyway.
func hearRoom(w world, f frame, roll int, now time.Time) (world, []move) {
	said := f.str("content")
	if said == "" { // a call or a picture: nothing to read
		return w, nil
	}
	mine := f.id("sender_id") == w.Me
	line := turn{Role: "user", Content: f.str("name") + ": " + said}
	if mine {
		line = turn{Role: "assistant", Content: said}
	}
	w.Room = append(slices.Clone(w.Room), line)
	if len(w.Room) > roomKept {
		w.Room = w.Room[len(w.Room)-roomKept:]
	}
	named := w.Name != "" && strings.Contains(strings.ToLower(said), strings.ToLower(w.Name))
	if mine || w.muted(now) || !named && roll >= roomReplyPct {
		return w, nil
	}
	d := draft{
		Frame: map[string]any{"type": "chat", "room_id": f["room_id"], "content": ""},
		Talk:  append(slices.Clone(w.Room), turn{Role: "user", Content: "(Answer in the public chat room with one short message.)"}),
		Tally: "room reply",
	}
	return w, []move{{Delay: readingTime, Draft: &d, Tally: "model asked"}}
}

// initiativeTalking chooses as a scripted bot does, then has the model
// write the words of what the script would have said: a line to the room,
// a mention, a knock.
func initiativeTalking(w world, target string, roll int, now time.Time) (world, []move) {
	next, moves := initiative(w, target, roll, now)
	for i, m := range moves {
		said, isText := m.Frame["content"].(string)
		if !isText {
			continue
		}
		next.Recent = w.Recent // the script's line is never said
		d := draft{Frame: m.Frame, Tally: m.Tally, Ask: "(Write one short message to everyone in the public chat room.)"}
		switch {
		case m.Frame["type"] == "dm":
			peer, _ := m.Frame["to"].(uint64)
			d.Ask = "(You want to start a private chat with " + w.Online[peer] + ". Write your first message to them.)"
			// The knock goes out only once it is written and typed. Until
			// then the bot must already count it, or its next move knocks
			// on the same person again and the server refuses the second.
			next = withChat(next, peer, chat{Phase: "outgoing"})
		case strings.HasPrefix(said, "@"+target+" "):
			d.Before = "@" + target + " "
			d.Ask = "(Write one short message to " + target + " in the public chat room.)"
		}
		moves[i] = move{Draft: &d, Tally: "model asked"}
	}
	return next, moves
}

// sendComposed puts a line the model wrote where it was asked for.
func sendComposed(w world, got composed, now time.Time) (world, []move) {
	if got.draft == nil {
		return sayComposed(w, got, now)
	}
	if got.line == "" || w.muted(now) || copies(w.Recent, got.line) >= copiesAllowed {
		if peer, isKnock := got.draft.Frame["to"].(uint64); isKnock {
			w = withoutChat(w, peer) // never sent: they can be knocked on later
		}
		return w, nil
	}
	frame := maps.Clone(got.draft.Frame)
	frame["content"] = got.draft.Before + got.line
	return remember(w, got.line), []move{{Delay: typingTime(got.line), Frame: frame, Tally: got.draft.Tally}}
}

// isLine reports whether m sends someone words or a picture in private.
func isLine(m move) bool {
	_, hasWords := m.Frame["content"]
	return m.Picture != nil || hasWords && m.Frame["type"] == "dm"
}

// hearDM adds a private message to its chat's talk and, when the other
// person wrote it, asks the model for an answer, unless this is one of
// the messages she leaves unanswered.
func hearDM(w world, f frame, roll int, now time.Time) (world, []move) {
	w, peer, mine := noteDM(w, f)
	c := w.Chats[peer]
	if c.Phase == "" {
		c.Phase = "incoming"
	}
	if mine {
		c.Said++
		return withChat(w, peer, c), nil
	}
	c.Heard++
	w = withChat(w, peer, c)
	if w.muted(now) {
		return w, nil
	}
	if ignores(roll) {
		return w, []move{{Tally: "message ignored"}}
	}
	return askModel(w, peer)
}

// noteDM adds a private message to the talk of its chat and says whose
// chat that is and whether this bot wrote the message. A bot's own lines
// come back from the server too, and are kept as the server delivered
// them.
func noteDM(w world, f frame) (next world, peer uint64, mine bool) {
	mine = f.id("from") == w.Me
	peer, role := f.id("from"), "user"
	if mine {
		peer, role = f.id("to"), "assistant"
	}
	text := f.str("content")
	if text == "" { // a picture: the model reads words only
		text = "(sent a photo)"
	}
	c := w.Chats[peer]
	c.Talk = append(slices.Clone(c.Talk), turn{Role: role, Content: text})
	if len(c.Talk) > talkKept {
		c.Talk = c.Talk[len(c.Talk)-talkKept:]
	}
	return withChat(w, peer, c), peer, mine
}

// askModel has the model write the next line to peer, once: while it is
// writing, anything more that is heard waits for the line after. A chat
// whose talk is full gets the farewell, and then the bot leaves it.
func askModel(w world, peer uint64) (world, []move) {
	c := w.Chats[peer]
	if c.Composing {
		c.Pending = true
		return withChat(w, peer, c), nil
	}
	c.Composing = true // also keeps a second farewell from going out
	w = withChat(w, peer, c)
	if len(c.Talk) >= talkKept {
		typing := typingTime(farewell)
		return w, []move{
			say(peer, farewell, typing),
			{Delay: typing + time.Second, Frame: map[string]any{"type": "leave_chat", "user_id": peer}, Tally: "leave chat"},
		}
	}
	return w, []move{{Delay: readingTime, Compose: peer, Tally: "model asked"}}
}

// sayComposed sends the line the model wrote, unless the chat ended while
// it wrote, the bot is muted, or the line would be one copy too many. If more
// was heard meanwhile, the model is asked again once the line has gone
// out, come back and joined the talk.
func sayComposed(w world, got composed, now time.Time) (world, []move) {
	c, ok := w.Chats[got.to]
	if !ok || !c.Composing {
		return w, nil
	}
	again := c.Pending
	c.Composing, c.Pending = again, false
	w = withChat(w, got.to, c)
	var moves []move
	var typing time.Duration
	switch {
	case got.line == "" || w.muted(now):
	case copies(w.Recent, got.line) >= copiesAllowed:
		moves = append(moves, move{Tally: "repeat held back"})
	default:
		w = remember(w, got.line)
		typing = typingTime(got.line)
		moves = append(moves, say(got.to, got.line, typing))
	}
	if again {
		moves = append(moves, move{Delay: typing + readingTime, Compose: got.to, Tally: "model asked"})
	}
	return w, moves
}

// typingTime is how long a person takes to type line on a phone.
func typingTime(line string) time.Duration {
	return min(typingLongest, typingStart+time.Duration(utf8.RuneCountInString(line))*typingPerRune)
}

func copies(lines []string, line string) int {
	n := 0
	for _, l := range lines {
		if l == line {
			n++
		}
	}
	return n
}
