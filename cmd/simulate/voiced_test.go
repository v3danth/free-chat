package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func dmFrom(from, to uint64, text string) frame {
	return frame{"type": "dm", "from": float64(from), "to": float64(to), "content": text}
}

func TestAKnockOnSnehaAsksTheModel(t *testing.T) {
	start := world{Me: 1, Chats: map[uint64]chat{}}
	w, moves := reactVoiced(start, knockFrom(2, 1), 50, at)
	c := w.Chats[2]
	if len(moves) != 1 || moves[0].Compose != 2 || !c.Composing {
		t.Fatalf("want the model asked for peer 2, got %+v chat %+v", moves, c)
	}
	if len(c.Talk) != 1 || c.Talk[0] != (turn{Role: "user", Content: "hi"}) {
		t.Fatalf("talk: %+v", c.Talk)
	}
	if len(start.Chats) != 0 {
		t.Fatal("reactVoiced must not change the world it was given")
	}
}

// Two quick messages must not start two answers: the second waits, and the
// model is asked again only after the first line went out.
func TestMessagesHeardWhileTheModelWritesAreAnsweredAfter(t *testing.T) {
	w, _ := reactVoiced(world{Me: 1, Chats: map[uint64]chat{}}, knockFrom(2, 1), 0, at)
	w, moves := reactVoiced(w, dmFrom(2, 1, "you there?"), 0, at)
	if len(moves) != 0 || !w.Chats[2].Pending {
		t.Fatalf("second message while composing: moves %+v chat %+v", moves, w.Chats[2])
	}
	w, moves = sayComposed(w, composed{to: 2, line: "hey"}, at)
	if len(moves) != 2 || moves[0].Frame["content"] != "hey" || moves[1].Compose != 2 || moves[1].Delay <= moves[0].Delay {
		t.Fatalf("want the line, then the model asked again after it went out: %+v", moves)
	}
	if c := w.Chats[2]; !c.Composing || c.Pending {
		t.Fatalf("chat after the first line: %+v", c)
	}
}

func TestSnehaKeepsHerOwnLinesAsTheServerDeliveredThem(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open"}}}
	w, moves := reactVoiced(w, dmFrom(1, 2, "hey ***"), 0, at)
	c := w.Chats[2]
	if len(moves) != 0 || c.Said != 1 || c.Talk[0] != (turn{Role: "assistant", Content: "hey ***"}) {
		t.Fatalf("own line: moves %+v chat %+v", moves, c)
	}
}

// Her set answers repeat by design ("sorry i only know english"), and the
// server mutes whoever sends a third copy of a line.
func TestSnehaHoldsBackAThirdCopyOfALine(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open"}}}
	for i, want := range []string{"dm", "dm", "repeat held back"} {
		c := w.Chats[2]
		c.Composing = true
		w = withChat(w, 2, c)
		var moves []move
		w, moves = sayComposed(w, composed{to: 2, line: "sorry i only know english"}, at)
		if len(moves) != 1 || moves[0].Tally != want {
			t.Fatalf("copy %d: got %+v, want %s", i+1, moves, want)
		}
	}
}

func TestSnehaStaysQuietWhenThereIsNothingToSay(t *testing.T) {
	composing := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Composing: true}}}
	for name, tc := range map[string]struct {
		w    world
		line string
	}{
		"the model failed":      {composing, ""},
		"the chat ended":        {world{Me: 1, Chats: map[uint64]chat{}}, "hey"},
		"she is muted":          {world{Me: 1, Chats: composing.Chats, MutedUntil: at.Add(time.Minute)}, "hey"},
		"nothing was asked for": {world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open"}}}, "hey"},
	} {
		w, moves := sayComposed(tc.w, composed{to: 2, line: tc.line}, at)
		if len(moves) != 0 || w.Chats[2].Composing {
			t.Errorf("%s: moves %+v chat %+v", name, moves, w.Chats[2])
		}
	}
}

func TestAMutedSnehaDoesNotAskTheModel(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{}, MutedUntil: at.Add(time.Minute)}
	w, moves := reactVoiced(w, knockFrom(2, 1), 0, at)
	if len(moves) != 0 || w.Chats[2].Composing || w.Chats[2].Heard != 1 {
		t.Fatalf("muted: moves %+v chat %+v", moves, w.Chats[2])
	}
}

func TestTalkKeepsOnlyTheNewestTurns(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{}}
	for range talkKept + 5 {
		w, _ = reactVoiced(w, dmFrom(2, 1, "old"), 0, at)
	}
	w, _ = reactVoiced(w, dmFrom(2, 1, "newest"), 0, at)
	talk := w.Chats[2].Talk
	if len(talk) != talkKept || talk[talkKept-1].Content != "newest" {
		t.Fatalf("talk has %d turns, last %+v", len(talk), talk[len(talk)-1])
	}
}

// Past a full talk the model no longer sees how the chat began. The bot
// says goodbye once and leaves, and does not ask the model again.
func TestABotSaysGoodbyeAndLeavesWhenTheTalkIsFull(t *testing.T) {
	full := make([]turn, talkKept-1)
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Talk: full}}}
	w, moves := reactVoiced(w, dmFrom(2, 1, "one more"), 0, at)
	if len(moves) != 2 || moves[0].Frame["content"] != farewell || moves[1].Frame["type"] != "leave_chat" || moves[1].Delay <= moves[0].Delay {
		t.Fatalf("want the farewell, then leaving the chat: %+v", moves)
	}
	if _, moves = reactVoiced(w, dmFrom(2, 1, "wait"), 0, at); len(moves) != 0 {
		t.Fatalf("a second goodbye or a model line went out: %+v", moves)
	}
}

func TestVoiceSendsThePromptThenTheTalkAndReturnsOneLine(t *testing.T) {
	var asked struct {
		Messages  []turn `json:"messages"`
		MaxTokens int    `json:"max_tokens"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %q", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":" hey\nwhats up \n"}}]}`))
	}))
	defer srv.Close()

	got, err := newVoice(srv.URL+"/").reply(context.Background(), []turn{{Role: "system", Content: "be brief"}}, []turn{{Role: "user", Content: "hi"}})
	if err != nil || got != "hey whats up" {
		t.Fatalf("reply %q, err %v", got, err)
	}
	if len(asked.Messages) != 2 || asked.Messages[0] != (turn{Role: "system", Content: "be brief"}) || asked.Messages[1].Content != "hi" || asked.MaxTokens != replyTokens {
		t.Fatalf("asked: %+v", asked)
	}
}

func TestVoiceReportsAModelServerThatFails(t *testing.T) {
	for name, answer := range map[string]http.HandlerFunc{
		"an error status": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"no choices":      func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"choices":[]}`)) },
		"not JSON":        func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`oops`)) },
	} {
		srv := httptest.NewServer(answer)
		if got, err := newVoice(srv.URL).reply(context.Background(), nil, nil); err == nil {
			t.Errorf("%s: got %q and no error", name, got)
		}
		srv.Close()
	}
}

// With -model a scripted bot still decides by the dice; only its words
// change. A knock is answered, declined or left waiting as before.
func TestATalkingBotKeepsTheScriptsChoicesAndAsksTheModelForWords(t *testing.T) {
	start := world{Me: 1, Chats: map[uint64]chat{}, Recent: []string{"earlier"}}
	for _, tc := range []struct {
		roll        int
		wantCompose bool
		wantTally   string
	}{{0, true, "model asked"}, {replyToKnockPct, false, "decline"}, {99, false, "knock ignored"}} {
		w, moves := reactTalking(start, knockFrom(2, 1), tc.roll, at)
		if len(moves) != 1 || moves[0].Tally != tc.wantTally || (moves[0].Compose == 2) != tc.wantCompose {
			t.Errorf("roll %d: moves %+v, want %s", tc.roll, moves, tc.wantTally)
		}
		if c := w.Chats[2]; len(c.Talk) != 1 || c.Composing != tc.wantCompose {
			t.Errorf("roll %d: chat %+v", tc.roll, c)
		}
		if tc.wantCompose && len(w.Recent) != 1 {
			t.Errorf("roll %d: the script's unsaid line was remembered: %v", tc.roll, w.Recent)
		}
	}
}

func TestATalkingBotStillAsksToGetCloser(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Said: askCloserAfter, Heard: askCloserAfter - 1}}}
	_, moves := reactTalking(w, dmFrom(2, 1, "hey"), 10, at)
	if len(moves) != 2 || moves[0].Compose != 2 || moves[1].Tally != "closer" {
		t.Fatalf("want the model asked, then a closer request: %+v", moves)
	}
}

// A model answers in a second; a line that arrives that fast does not read
// like a person wrote it.
func TestAModelLineIsSentAfterTheTimeToTypeIt(t *testing.T) {
	short, long := typingTime("hi"), typingTime("sorry idk you that well and i am not comfortable sharing it yet")
	if short < typingStart || long <= short || typingTime(string(make([]byte, 1000))) != typingLongest {
		t.Fatalf("typing times: short %v long %v", short, long)
	}
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Composing: true}}}
	if _, moves := sayComposed(w, composed{to: 2, line: "hi"}, at); len(moves) != 1 || moves[0].Delay != short {
		t.Fatalf("moves %+v, want the line after %v", moves, short)
	}
}

func TestChatLineDropsThinkingAndEmojis(t *testing.T) {
	for answer, want := range map[string]string{
		"<think>she asked my age</think>\n20, female, karnataka": "20, female, karnataka",
		"haha ok \U0001F602\u2764\uFE0F sure":                    "haha ok sure",
		"ok \u2014 sure\u2014why not":                            "ok, sure, why not",
		"plain":                                                  "plain",
	} {
		if got := chatLine(answer); got != want {
			t.Errorf("chatLine(%q) = %q, want %q", answer, got, want)
		}
	}
}

func TestHasMarkupCatchesAPromptWrittenBack(t *testing.T) {
	for line, want := range map[string]bool{
		"<#name>Ezra</#name> <#age>45</#age> <#": true,
		"<|im_start|>assistant":                  true,
		"<bot> Hey, we're Sam and Alex.>":        true,
		"ok <3 see you":                          false,
		"2 < 3, right?":                          false,
	} {
		if got := hasMarkup(line); got != want {
			t.Errorf("hasMarkup(%q) = %v, want %v", line, got, want)
		}
	}
}

func TestHasStutterCatchesAModelStuckOnOneWord(t *testing.T) {
	for line, want := range map[string]bool{
		"not sure what to expect well well well well well": true,
		"no no no, not that one":                           false,
		"haha yeah":                                        false,
	} {
		if got := hasStutter(line); got != want {
			t.Errorf("hasStutter(%q) = %v, want %v", line, got, want)
		}
	}
}

func TestModelLeadIsThePromptThenTheExamples(t *testing.T) {
	lead := modelLead(snehaByRules)
	if len(lead) != 1+2*len(prompts.SnehaExamples) || lead[0] != (turn{Role: "system", Content: prompts.SnehaRules}) {
		t.Fatalf("lead: %+v", lead)
	}
	if lead[1] != (turn{Role: "user", Content: "uff baby"}) || lead[2] != (turn{Role: "assistant", Content: "umm why call me baby?"}) {
		t.Fatalf("the first example: %+v", lead[1:3])
	}
	if lead := modelLead(sneha); len(lead) != 1 {
		t.Fatalf("the tuned Sneha needs no examples: %+v", lead)
	}
	if lead := modelLead(card("Mira", "female", 27, nil, "", "")); len(lead) != 1+2*len(prompts.Examples) {
		t.Fatalf("a card bot reads the shared examples: %d turns", len(lead))
	}
}

// The adapter was tuned with exactly these words; a change in
// prompts.yaml would quietly weaken it.
func TestTheTunedSnehaPromptIsUnchanged(t *testing.T) {
	want := "You are Sneha, 20, from Karnataka. Reply in short casual English texts. " +
		"If someone writes in any non-English language, reply: sorry i only know english"
	if prompts.Sneha != want {
		t.Fatalf("got  %q\nwant %q", prompts.Sneha, want)
	}
	if !strings.HasSuffix(prompts.SnehaRules, "\n6. bby/baby/cutie -> push back like 'umm why call me bby?'. Never share pics, calls, or meet up.") {
		t.Fatalf("the rules lost their lines: %q", prompts.SnehaRules)
	}
}

func TestModelPromptComesFromTheCardUnlessOneWasWritten(t *testing.T) {
	if got := modelPrompt(sneha); got != prompts.Sneha {
		t.Fatalf("Sneha's prompt: %q", got)
	}
	got := modelPrompt(card("Mira", "female", 27, nil, "Night owl", "Lisbon"))
	for _, part := range []string{"Mira, 27, female, from Lisbon,", "so say: 27, female, Lisbon.", " Your card says: Night owl.", prompts.People["Mira"], prompts.Style} {
		if !strings.Contains(got, part) {
			t.Errorf("the prompt lacks %q:\n%s", part, got)
		}
	}
	if bare := modelPrompt(card("Nobody", "female", 27, nil, "", "")); strings.Contains(bare, "{") || strings.Contains(bare, "Your card says") || !strings.Contains(bare, "Nobody, 27, female,") {
		t.Errorf("a card with no about line: %q", bare)
	}
}

func TestReadPromptsRefusesAMissingPart(t *testing.T) {
	for name, file := range map[string]string{
		"not YAML":           "card: [",
		"no style":           "card: a\nsneha: b\nsneha_rules: c\n",
		"half of an example": "card: a\nstyle: s\nsneha: b\nsneha_rules: c\nexamples:\n  - them: hey\n",
	} {
		if _, err := readPrompts([]byte(file)); err == nil {
			t.Errorf("%s: read without an error", name)
		}
	}
}

func TestChatLineEndsLikeAText(t *testing.T) {
	for answer, want := range map[string]string{
		"Just got home.":   "Just got home",
		"Long day. You?":   "Long day. You?",
		"Hmm, not sure...": "Hmm, not sure...",
	} {
		if got := chatLine(answer); got != want {
			t.Errorf("chatLine(%q) = %q, want %q", answer, got, want)
		}
	}
}

// With -model nothing a bot says is a fixed line: the room line, the
// mention and the knock are each asked of the model, and sent with the
// words it wrote.
func TestATalkingBotAsksTheModelForItsOwnLinesToo(t *testing.T) {
	w := world{Me: 1, Online: map[uint64]string{2: "Vedant"}, Chats: map[uint64]chat{}}
	for name, tc := range map[string]struct {
		roll     int
		wantType string
		wantSent string
	}{
		"knock":     {10, "dm", "hey there"},
		"mention":   {40, "chat", "@Vedant hey there"},
		"room line": {60, "chat", "hey there"},
	} {
		next, moves := initiativeTalking(w, "Vedant", tc.roll, at)
		if len(moves) != 1 || moves[0].Draft == nil || moves[0].Frame != nil || len(next.Recent) != 0 {
			t.Fatalf("%s: want one draft and no fixed line: %+v recent %v", name, moves, next.Recent)
		}
		d := moves[0].Draft
		if name == "knock" && !strings.Contains(d.Ask, "Vedant") {
			t.Errorf("knock: the model is not told who it writes to: %q", d.Ask)
		}
		_, sent := sendComposed(next, composed{draft: d, line: "hey there"}, at)
		if len(sent) != 1 || sent[0].Frame["type"] != tc.wantType || sent[0].Frame["content"] != tc.wantSent || sent[0].Delay == 0 {
			t.Errorf("%s: sent %+v, want %q", name, sent, tc.wantSent)
		}
	}
}

// A model-written knock goes out seconds after it was decided. A bot that
// did not count it until then knocked twice on one person, and the server
// refused the second ("wait for them to reply before sending more").
func TestATalkingBotDoesNotKnockAgainWhileItsKnockIsBeingWritten(t *testing.T) {
	w := world{Me: 1, Online: map[uint64]string{2: "Vedant"}, Chats: map[uint64]chat{}}
	w, moves := initiativeTalking(w, "Vedant", 10, at)
	if w.Chats[2].Phase != "outgoing" {
		t.Fatalf("the knock being written is not counted: %+v", w.Chats)
	}
	if _, again := initiativeTalking(w, "Vedant", 10, at); len(again) == 1 && again[0].Draft != nil && again[0].Draft.Frame["type"] == "dm" {
		t.Fatalf("a second knock on the same person: %+v", again)
	}
	if w, _ = sendComposed(w, composed{draft: moves[0].Draft}, at); len(w.Chats) != 0 {
		t.Fatalf("a knock the model could not write still counts: %+v", w.Chats)
	}
}

func TestADraftTheModelCouldNotWriteIsNotSent(t *testing.T) {
	d := &draft{Frame: map[string]any{"type": "chat", "room_id": 1, "content": "fixed"}}
	if _, moves := sendComposed(world{Me: 1}, composed{draft: d}, at); len(moves) != 0 {
		t.Fatalf("moves %+v", moves)
	}
}

func TestVoicesOfReadsACommaSeparatedList(t *testing.T) {
	got := voicesOf(" http://a:1 ,http://b:2/,")
	if len(got) != 2 || got[0].name() != "http://a:1/v1/chat/completions" || got[1].name() != "http://b:2/v1/chat/completions" {
		t.Fatalf("voices: %+v", got)
	}
	if len(voicesOf("")) != 0 {
		t.Fatal("no servers must mean no voices")
	}
}

func roomLineFrom(sender uint64, name, text string) frame {
	return frame{"type": "chat", "id": float64(9), "room_id": float64(1), "sender_id": float64(sender), "name": name, "content": text}
}

// A bot with a model answers in the room when a line names it, and only
// now and then otherwise, or the bots would answer each other without end.
func TestATalkingBotAnswersInTheRoomWhenNamed(t *testing.T) {
	w := world{Me: 1, Name: "Mira", Chats: map[uint64]chat{}}
	for name, tc := range map[string]struct {
		f       frame
		roll    int
		answers bool
	}{
		"named":              {roomLineFrom(2, "Vedant", "hey mira you around?"), 99, true},
		"not named, lucky":   {roomLineFrom(2, "Vedant", "anyone here?"), roomReplyPct - 1, true},
		"not named":          {roomLineFrom(2, "Vedant", "anyone here?"), roomReplyPct, false},
		"her own line":       {roomLineFrom(1, "Mira", "Mira here"), 0, false},
		"a picture, no text": {roomLineFrom(2, "Vedant", ""), 0, false},
	} {
		next, moves := reactTalking(w, tc.f, tc.roll, at)
		if (len(moves) == 1) != tc.answers {
			t.Errorf("%s: moves %+v", name, moves)
			continue
		}
		if !tc.answers {
			continue
		}
		d := moves[0].Draft
		if d == nil || d.Frame["type"] != "chat" || d.Frame["room_id"] != float64(1) || d.talk()[0].Content != "Vedant: "+tc.f.str("content") {
			t.Errorf("%s: draft %+v", name, d)
		}
		if len(next.Room) != 1 {
			t.Errorf("%s: room in mind %+v", name, next.Room)
		}
	}
}

// People leave some messages unanswered; a bot that answers every one
// within seconds does not read like one.
func TestBotsLeaveAFewPrivateMessagesUnanswered(t *testing.T) {
	open := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open"}}}
	for name, mind := range map[string]mind{"Sneha": voiced, "a card bot": talking} {
		w, moves := mind.react(open, dmFrom(2, 1, "hello?"), 100-ignoredPct, at)
		if len(moves) != 1 || moves[0].Tally != "message ignored" || w.Chats[2].Composing || len(w.Chats[2].Talk) != 1 {
			t.Errorf("%s: moves %+v chat %+v", name, moves, w.Chats[2])
		}
		if _, moves = mind.react(open, dmFrom(2, 1, "hello?"), 100-ignoredPct-1, at); len(moves) != 1 || moves[0].Compose != 2 {
			t.Errorf("%s: an ordinary message was not answered: %+v", name, moves)
		}
	}
}

// The script sends a picture in one close-chat reply in four. A talking
// bot says a line there: random pictures in a model-written talk made no
// sense.
func TestATalkingBotSendsNoPictures(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Close: true, Asked: true}}}
	for roll := range 100 - ignoredPct {
		_, moves := reactTalking(w, dmFrom(2, 1, "show me"), roll, at)
		for _, m := range moves {
			if m.Picture != nil {
				t.Fatalf("roll %d: a picture: %+v", roll, moves)
			}
		}
		if len(moves) == 0 || moves[0].Compose != 2 {
			t.Fatalf("roll %d: want the model asked: %+v", roll, moves)
		}
	}
}
