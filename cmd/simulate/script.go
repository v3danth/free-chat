package main

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/v3danth/free-chat/internal/botclient"
)

// persona is a bot's card. Prompt is who a model is told to be when it
// writes this bot's lines; empty means "the person on the card"
// (modelPrompt). Examples are turns shown to the model before the real
// talk, for a model that was not tuned on the persona.
type persona struct {
	botclient.Guest
	Prompt   string
	Examples []turn
}

func card(name, gender string, age int, tags []string, about, location string) persona {
	return persona{Guest: botclient.Guest{Name: name, Gender: gender, Age: age, Tags: tags, About: about, Location: location}}
}

// castOf is the personas a run uses, as indexes: the named ones first, in
// order, then others from shuffled until there are n. Naming matters
// because a member's name stays taken after its run ends.
func castOf(named []string, n int, shuffled []int) ([]int, error) {
	picks := make([]int, 0, n)
	for _, name := range named {
		i := slices.IndexFunc(personas, func(p persona) bool { return strings.EqualFold(p.Name, strings.TrimSpace(name)) })
		if i < 0 {
			return nil, fmt.Errorf("no persona named %q", name)
		}
		if !slices.Contains(picks, i) {
			picks = append(picks, i)
		}
	}
	for _, i := range shuffled {
		if !slices.Contains(picks, i) {
			picks = append(picks, i)
		}
	}
	return picks[:min(n, len(picks))], nil
}

// memberEmail is a bot member's sign-in address: its name, a tag unique to
// the run, and a domain that can never deliver mail.
func memberEmail(name, runTag string) string {
	local := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
	return local + ".bot." + runTag + "@localhost.test"
}

// personas cover every gender the card offers, so each kind of card and
// halo shows up on screen.
var personas = []persona{
	card("Mira", "female", 27, []string{"just talk"}, "Night owl, bad at sleeping", "Lisbon"),
	card("Theo", "male", 31, []string{"dom", "roleplay"}, "Ask me about trains", "Leeds"),
	card("Juno", "non-binary", 24, []string{"switch"}, "Here for the banter", ""),
	card("Kai", "femboy", 22, []string{"sub", "kink curious"}, "", "Osaka"),
	card("Sam_and_Alex", "couple", 34, []string{"just talk"}, "Two of us, one card", "Austin"),
	card("Rowan", "other", 29, []string{"roleplay"}, "Writer, mostly", "Dublin"),
	card("Lena", "female", 38, []string{"switch", "just talk"}, "Cooking something", "Berlin"),
	card("Ravi", "male", 26, []string{"kink curious"}, "First time here", "Pune"),
	card("Noor", "female", 30, []string{"sub"}, "", "Amman"),
	card("Ezra", "male", 45, []string{"dom"}, "Slow replies, good ones", "Toronto"),
	card("Ivy", "female", 21, []string{"just talk"}, "Studying, avoiding it", "Melbourne"),
	card("Pax", "non-binary", 33, []string{"roleplay", "switch"}, "", "Oslo"),
}

// The lists are long enough that a bot which never repeats one of its
// last recentKept lines always has a fresh one to say.
var roomLines = []string{
	"evening all", "anyone else awake?", "this room is quiet tonight",
	"what is everyone drinking", "hi hi", "who is up for a chat",
	"rain here, again", "just got in", "what music are you on tonight",
	"long day, glad to sit down", "is it always this calm in here?",
	"tea or coffee at this hour?", "someone tell me something good",
	"first time in the lounge", "what are you all watching these days",
	"cannot sleep, so here I am", "hello from a very small kitchen",
	"who else is hiding from work", "weekend plans, anyone?",
	"it is far too hot here tonight", "the cat just walked over my keys",
	"any night owls around?", "back again, missed this place",
	"what did everyone have for dinner",
}

var knocks = []string{
	"hey, your card made me smile", "hi, how is your night going?",
	"hello from across the room", "you seem fun, want to talk?",
	"hi, I liked your one line", "evening, up for a chat?",
	"hello, what brings you here tonight?", "hey, fancy talking for a bit?",
	"hi there, how has your day been?", "your tags caught my eye, hello",
}

// reportReasons are the reasons bots pick; the rest of the list exists but
// these are the common ones in a chat room.
var reportReasons = []string{"spam", "harassment", "scam", "other"}

var replies = []string{
	"haha yes", "tell me more", "that is fair", "oh nice", "same here honestly",
	"what made you come here tonight?", "ok you got me", "mm, go on",
	"really? I would not have guessed", "ha, I know that feeling",
	"where are you writing from?", "what do you do when you are not here?",
	"that made me laugh", "fair enough", "I was about to say the same",
	"so what happened next?", "you are easy to talk to", "good question, let me think",
	"no way", "I like how you put that",
}

// Odds, in percent, for each choice a bot makes.
const (
	replyToKnockPct  = 60 // otherwise decline (declinePct) or ignore
	declinePct       = 25
	acceptCloserPct  = 70
	askCloserAfter   = 3 // messages each way before a bot asks
	maxRepliesInChat = 12
	leaveChatPct     = 50 // leave a chat that has run its course, otherwise let it rest
	reportPct        = 4  // per move, once the bot has seen a room line
	reloadPct        = 3  // per move
	leavePct         = 2  // per move
	dmPictureEvery   = 4  // one reply in four, once a chat is close
	onceEvery        = 3  // one picture in three is view-once
	badEvery         = 10 // one picture in ten is a file the server must refuse
)

// tally counts what happened across all bots, for the summary at the end.
type tally struct {
	mu     sync.Mutex
	counts map[string]int
}

func newTally() *tally { return &tally{counts: map[string]int{}} }

func (t *tally) add(what string) {
	t.mu.Lock()
	t.counts[what]++
	t.mu.Unlock()
}

func (t *tally) log() {
	t.mu.Lock()
	defer t.mu.Unlock()
	args := make([]any, 0, 2*len(t.counts))
	for _, k := range slices.Sorted(maps.Keys(t.counts)) {
		args = append(args, k, t.counts[k])
	}
	slog.Info("simulation summary", args...)
}
