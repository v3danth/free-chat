package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/botclient"
	"github.com/v3danth/free-chat/internal/wire"
)

// at is the clock the decisions are given in tests.
var at = time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)

func knockFrom(from, to uint64) frame {
	return frame{"type": "dm", "from": float64(from), "to": float64(to), "content": "hi", "knock": true}
}

func TestAnswerKnockCoversEveryOutcome(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{}}
	for _, tc := range []struct {
		roll int
		want string
	}{{0, "dm"}, {replyToKnockPct, "decline"}, {99, "knock ignored"}} {
		got, moves := react(w, knockFrom(2, 1), tc.roll, at)
		if got.Chats[2].Phase != "incoming" || len(moves) != 1 || moves[0].Tally != tc.want {
			t.Errorf("roll %d: phase %q moves %+v, want %s", tc.roll, got.Chats[2].Phase, moves, tc.want)
		}
	}
	if len(w.Chats) != 0 {
		t.Fatal("react must not change the world it was given")
	}
}

func TestBotAsksCloserOnceTheChatHasGoneBackAndForth(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Said: askCloserAfter, Heard: askCloserAfter - 1}}}
	_, moves := react(w, frame{"type": "dm", "from": float64(2), "to": float64(1), "content": "hey"}, 10, at)
	if len(moves) != 2 || moves[1].Tally != "closer" {
		t.Fatalf("want a reply then a closer request, got %+v", moves)
	}
}

func TestHelloRestoresDoors(t *testing.T) {
	w, moves := react(world{}, frame{
		"type": "hello", "you": map[string]any{"id": float64(1)},
		"people": []any{map[string]any{"id": float64(2), "name": "Asha"}},
		"doors":  []any{map[string]any{"with": float64(2), "knocked_by_me": true}},
	}, 0, at)
	if w.Me != 1 || w.Online[2] != "Asha" || w.Chats[2].Phase != "outgoing" {
		t.Fatalf("world from hello: %+v", w)
	}
	if len(moves) != 1 || moves[0].Frame["type"] != "join" {
		t.Fatalf("hello must join the room: %+v", moves)
	}
}

func TestKnockablePrefersThePersonTesting(t *testing.T) {
	w := world{Me: 1, Online: map[uint64]string{2: "Bot", 3: "Vedant"}, Chats: map[uint64]chat{}}
	if id, ok := knockable(w, "Vedant"); !ok || id != 3 {
		t.Fatalf("got %d %v, want the target", id, ok)
	}
	w.Chats = map[uint64]chat{3: {Phase: "outgoing"}}
	if id, _ := knockable(w, "Vedant"); id != 2 {
		t.Fatalf("already knocking the target: got %d, want another person", id)
	}
}

func TestBotsMentionThePersonTestingInTheRoom(t *testing.T) {
	// Everyone the bot could knock is busy, so its move is a room line.
	w := world{Me: 1, Online: map[uint64]string{3: "Vedant"}, Chats: map[uint64]chat{3: {Phase: "open"}}}
	_, moves := initiative(w, "Vedant", 40, at)
	if len(moves) != 1 || moves[0].Tally != "mention" {
		t.Fatalf("want a mention, got %+v", moves)
	}
	if text, _ := moves[0].Frame["content"].(string); text[:7] != "@Vedant" {
		t.Fatalf("mention text: %q", text)
	}
}

func TestBotsReportOnlyWhatTheySaw(t *testing.T) {
	seen := world{Me: 1, Seen: roomLine{ID: 50, Sender: 2}}
	for _, tc := range []struct {
		name   string
		w      world
		roll   int
		want   string // target type, or "" for no report
		target uint64
	}{
		{"nothing seen yet", world{Me: 1}, 99, "", 0},
		{"below the odds", seen, 99 - reportPct, "", 0},
		{"reports the line", seen, 100 - reportPct, "message", 50},
		{"top roll reports the sender", seen, 99, "user", 2},
	} {
		r, ok := reportable(tc.w, tc.roll)
		if ok != (tc.want != "") || r.TargetType != tc.want || r.TargetID != tc.target {
			t.Errorf("%s: got %+v ok=%v, want %q %d", tc.name, r, ok, tc.want, tc.target)
		}
	}
}

func TestOwnRoomLinesAreNotReportable(t *testing.T) {
	w := world{Me: 1}
	w, _ = react(w, frame{"type": "chat", "id": float64(7), "sender_id": float64(1)}, 0, at)
	if w.Seen.ID != 0 {
		t.Fatalf("a bot's own line was kept to report: %+v", w.Seen)
	}
	w, _ = react(w, frame{"type": "chat", "id": float64(8), "sender_id": float64(3)}, 0, at)
	if w.Seen != (roomLine{ID: 8, Sender: 3}) {
		t.Fatalf("seen = %+v, want line 8 from 3", w.Seen)
	}
}

// The rooms are text only, so a bot never posts a picture there.
func TestBotsKeepTheRoomToWords(t *testing.T) {
	for roll := reloadPct + leavePct; roll < 100-reportPct; roll++ {
		_, moves := initiative(world{Me: 1}, "", roll, at)
		for _, m := range moves {
			if m.Picture != nil {
				t.Errorf("roll %d: a picture in the room: %+v", roll, m)
			}
		}
	}
}

func TestPicturesInPrivateOnlyOnceClose(t *testing.T) {
	msg := frame{"type": "dm", "from": float64(2), "to": float64(1), "content": "hey"}
	for _, tc := range []struct {
		name  string
		close bool
		roll  int
		want  string
	}{
		{"not close yet", false, 0, "dm"},
		{"close, picture roll", true, 0, "dm image"},
		{"close, view-once roll", true, 4, "dm view-once image"},
		{"close, words roll", true, 1, "dm"},
	} {
		w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Close: tc.close}}}
		_, moves := react(w, msg, tc.roll, at)
		if len(moves) == 0 || moves[0].Tally != tc.want {
			t.Errorf("%s: got %+v, want %s", tc.name, moves, tc.want)
		}
		if p := moves[0].Picture; p != nil && p.To != 2 {
			t.Errorf("%s: picture goes to %d, want 2", tc.name, p.To)
		}
	}
}

func TestCloserEventOpensPhotos(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Asked: true}}}
	w, _ = react(w, frame{"type": "closer", "with": float64(2), "asked_by_me": true, "asked_by_them": true, "close": true}, 99, at)
	if !w.Chats[2].Close {
		t.Fatalf("chat after both asked: %+v", w.Chats[2])
	}
}

func TestPictureFrameNamesItsPlace(t *testing.T) {
	once := pictureFrame(picture{To: 4, Once: true}, 9)
	if once["type"] != "dm" || once["media_id"] != uint64(9) || once["view_once"] != true {
		t.Errorf("view-once frame: %v", once)
	}
	dm := pictureFrame(picture{To: 4}, 9)
	if dm["type"] != "dm" || dm["to"] != uint64(4) || dm["view_once"] != false {
		t.Errorf("dm frame: %v", dm)
	}
}

func TestReconnectDelayGrowsToACeilingWithJitter(t *testing.T) {
	for _, tc := range []struct {
		attempt, roll int
		want          time.Duration
	}{
		{0, 0, 250 * time.Millisecond},
		{0, 99, 497500 * time.Microsecond},
		{1, 0, 500 * time.Millisecond},
		{4, 0, 4 * time.Second},
		{5, 0, 7500 * time.Millisecond},
		{60, 99, 14925 * time.Millisecond},
	} {
		if got := reconnectDelay(tc.attempt, tc.roll); got != tc.want {
			t.Errorf("attempt %d roll %d: got %v, want %v", tc.attempt, tc.roll, got, tc.want)
		}
	}
}

func TestMemberEmailIsPlainAndPerRun(t *testing.T) {
	if got := memberEmail("Sam and Alex", "ab12"); got != "samandalex.bot.ab12@localhost.test" {
		t.Fatalf("got %q", got)
	}
}

func TestCastPutsNamedPersonasFirst(t *testing.T) {
	got, err := castOf([]string{"theo", "Mira"}, 3, []int{1, 5, 0, 7})
	if err != nil || len(got) != 3 || personas[got[0]].Name != "Theo" || personas[got[1]].Name != "Mira" || got[2] != 5 {
		t.Fatalf("got %v %v, want Theo, Mira, then the first unused shuffled", got, err)
	}
	if _, err := castOf([]string{"Nobody"}, 1, nil); err == nil {
		t.Fatal("an unknown name must be an error")
	}
}

// TestPeopleFrameBeforeHello checks a bot keeps the list that arrives in
// the people frame when hello follows without one.
func TestPeopleFrameBeforeHello(t *testing.T) {
	w, _ := react(world{}, frame{"type": "people", "people": []any{map[string]any{"id": float64(1), "name": "Me"}, map[string]any{"id": float64(2), "name": "Asha"}}}, 0, at)
	w, _ = react(w, frame{"type": "hello", "you": map[string]any{"id": float64(1)}}, 0, at)
	if w.Me != 1 || w.Online[2] != "Asha" || len(w.Online) != 1 {
		t.Fatalf("world after people then hello: %+v", w)
	}
}

// A muted person reads the note and waits. On a live server five bots
// that kept talking were refused 89 times in five minutes.
func TestAMutedBotStaysQuietUntilTheMuteEnds(t *testing.T) {
	w := world{Me: 1, Online: map[uint64]string{2: "Asha"}, Chats: map[uint64]chat{2: {Phase: "open"}}}
	until := at.Add(10 * time.Minute)
	w, _ = react(w, frame{"type": "notice", "code": "muted", "until": float64(until.Unix())}, 0, at)
	for roll := reloadPct + leavePct; roll < 100-reportPct; roll++ {
		if _, moves := initiative(w, "", roll, at); len(moves) != 1 || moves[0].Frame != nil {
			t.Fatalf("roll %d: a muted bot wrote %v", roll, moves)
		}
	}
	if _, moves := react(w, frame{"type": "dm", "from": float64(2), "to": float64(1), "content": "hey"}, 10, at); len(moves) != 0 {
		t.Fatalf("a muted bot answered a message: %v", moves)
	}
	if _, moves := react(withoutChat(w, 2), knockFrom(2, 1), 10, at); len(moves) != 1 || moves[0].Frame != nil {
		t.Fatalf("a muted bot answered a knock: %v", moves)
	}
	if _, moves := initiative(w, "", 60, until.Add(time.Second)); len(moves) != 1 || moves[0].Frame == nil {
		t.Fatalf("after the mute ended the bot stayed quiet: %v", moves)
	}
	lifted, _ := react(w, frame{"type": "notice", "code": "unmuted"}, 0, at)
	if lifted.muted(at) {
		t.Fatal("a lifted mute still holds")
	}
}

// A refusal that says "muted" with no notice seen (the mute began before a
// reload) quiets the bot for a while, and a reload does not forget a mute.
func TestAMuteOutlivesAReloadAndARefusalStartsOne(t *testing.T) {
	w, _ := react(world{Me: 1}, frame{"type": "error", "code": "FORBIDDEN", "error": "you are muted for now"}, 0, at)
	if !w.muted(at.Add(time.Minute)) || w.muted(at.Add(mutedBackoff+time.Second)) {
		t.Fatalf("a muted refusal set the quiet time to %v", w.MutedUntil)
	}
	w, _ = react(w, frame{"type": "hello", "you": map[string]any{"id": float64(1)}}, 0, at)
	if !w.muted(at.Add(time.Minute)) {
		t.Fatal("a reload forgot the mute")
	}
}

// The server mutes whoever repeats a line, so a bot never says one of its
// last recentKept lines again, in the room or in a chat.
func TestABotDoesNotRepeatItsRecentLines(t *testing.T) {
	w := world{Me: 1}
	var said []string
	for range 40 {
		var moves []move
		w, moves = initiative(w, "", 60, at) // the same roll every time: the worst case
		said = append(said, moves[0].Frame["content"].(string))
	}
	for i, line := range said {
		for j := max(0, i-recentKept+1); j < i; j++ {
			if said[j] == line {
				t.Fatalf("line %d %q repeats line %d", i, line, j)
			}
		}
	}
	for _, list := range [][]string{roomLines, knocks, replies} {
		if len(list) <= recentKept {
			t.Fatalf("a list of %d lines cannot avoid the last %d", len(list), recentKept)
		}
	}
}

// The server refuses a second knock on someone who passed, so a bot does
// not try one, also after a reload.
func TestABotDoesNotKnockAgainOnSomeoneWhoPassed(t *testing.T) {
	w := world{Me: 1, Online: map[uint64]string{2: "Asha"}, Chats: map[uint64]chat{2: {Phase: "outgoing"}}}
	w, _ = react(w, frame{"type": "door_closed", "with": float64(2), "reason": "declined"}, 0, at)
	if id, ok := knockable(w, ""); ok {
		t.Fatalf("the bot would knock again on %d, who passed", id)
	}
	w.Online[3] = "Ravi"
	if id, _ := knockable(w, ""); id != 3 {
		t.Fatalf("knockable = %d, want the one who has not passed", id)
	}
	// The bot's own decline is not a pass on it.
	mine, _ := react(world{Me: 1, Online: map[uint64]string{2: "Asha"}}, frame{"type": "door_closed", "with": float64(2), "reason": "declined", "by_me": true}, 0, at)
	if _, ok := knockable(mine, ""); !ok {
		t.Fatal("a knock the bot itself declined stops it knocking on them")
	}
}

// With nobody named to test with there is nobody to mention: an empty name
// wrote "@ evening all" into a live room.
func TestNoMentionWithoutSomeoneToTestWith(t *testing.T) {
	w := world{Me: 1, Online: map[uint64]string{2: ""}} // a card whose name did not parse
	for roll := range 100 {
		_, moves := initiative(w, "", roll, at)
		for _, m := range moves {
			if m.Tally == "mention" {
				t.Fatalf("roll %d: a mention with no target: %v", roll, m.Frame)
			}
		}
	}
}

// A chat that has run its course ends with Leave chat half the time, which
// blocks nobody; the server's word then frees both to knock again.
func TestABotLeavesAChatThatHasRunItsCourse(t *testing.T) {
	w := world{Me: 1, Online: map[uint64]string{2: "Asha"}, Chats: map[uint64]chat{2: {Phase: "open", Said: maxRepliesInChat}}}
	msg := frame{"type": "dm", "from": float64(2), "to": float64(1), "content": "still there?"}
	_, moves := react(w, msg, 0, at)
	if len(moves) != 1 || moves[0].Frame["type"] != "leave_chat" || moves[0].Frame["user_id"] != uint64(2) {
		t.Fatalf("a low roll in a finished chat = %v, want leave_chat", moves)
	}
	if _, moves := react(w, msg, leaveChatPct, at); len(moves) != 0 {
		t.Fatalf("a high roll in a finished chat = %v, want nothing", moves)
	}
	left, _ := react(w, frame{"type": "door_closed", "with": float64(2), "reason": "left", "by_me": true}, 0, at)
	if id, ok := knockable(left, ""); !ok || id != 2 {
		t.Fatal("after Leave chat the bot cannot knock on them again")
	}
}

// A bot learns who is here from presence notices as the server sends
// them: frames in the wire's format, opened by botclient.Frames. The
// name was read from the wrong shape of card once, so every newcomer was
// recorded with no name.
func TestPresenceFramesAsTheServerSendsThem(t *testing.T) {
	card := func(id uint64, name string) []byte {
		return wire.AppendUint(wire.AppendString(wire.AppendUint(nil, 1, id), 2, name), 4, 25)
	}
	var batch []byte
	batch = wire.AppendBytes(batch, 2, wire.AppendBytes(nil, 1, card(2, "Asha")))
	batch = wire.AppendBytes(batch, 2, wire.AppendBytes(nil, 1, card(3, "Ravi")))
	batch = wire.AppendBytes(batch, 2, wire.AppendUint(nil, 2, 2))
	frames, err := botclient.Frames(batch)
	if err != nil || len(frames) != 3 {
		t.Fatalf("%d frames, err %v", len(frames), err)
	}
	w := world{Me: 1, Online: map[uint64]string{}, Chats: map[uint64]chat{}}
	for _, raw := range frames {
		var f frame
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("frame %s: %v", raw, err)
		}
		w, _ = react(w, f, 0, at)
	}
	if len(w.Online) != 1 || w.Online[3] != "Ravi" {
		t.Fatalf("online after two joins and a leave: %v, want only 3: Ravi", w.Online)
	}
}
