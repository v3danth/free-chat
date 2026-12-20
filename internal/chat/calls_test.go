package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
)

func TestCallsIn(t *testing.T) {
	tests := []struct {
		text string
		want asked
	}{
		{"no call here", 0},
		{"@any who is up?", asksAny},
		{"who is up @ANY", asksAny},
		{"evening @All.", asksAll},
		{"(@all) hello", asksAll},
		{"@any... anyone", asksAny},
		{"@all and @any", asksAny | asksAll},
		{"@@all", asksAll},
		{"@all…", asksAll}, // an ellipsis is no letter
		{"@anya hi", 0},    // a name that starts like a call
		{"@all.night is here", 0},
		{"@all-star", 0},
		{"@any_one", 0},
		{"@all2", 0},
		{"me@all", 0},
		{"é@all", 0},
		{"@allé", 0},
		{"@ any", 0},
		{"@an", 0},
		{"@", 0},
		{"@asha hi", 0},
	}
	for _, tt := range tests {
		if got := callsIn(tt.text); got != tt.want {
			t.Errorf("callsIn(%q) = %b, want %b", tt.text, got, tt.want)
		}
	}
}

// Every room line goes through callsIn, so it must allocate nothing.
func TestCallsInAllocatesNothing(t *testing.T) {
	for _, text := range []string{"anyone else awake tonight?", "@asha @ravi hi", "@any who is up?"} {
		if n := testing.AllocsPerRun(100, func() { callsIn(text) }); n != 0 {
			t.Errorf("callsIn(%q) allocates %.0f times", text, n)
		}
	}
}

// joinStaff makes a staff account, as the admin does
// (auth.Service.CreateStaff), and connects it after signing in with the
// password alone.
func (h *harness) joinStaff(name string, role user.Role) *peer {
	h.t.Helper()
	ctx := context.Background()
	reg := auth.Registration{Profile: user.Profile{Name: name, Gender: user.GenderFemale, Age: 30},
		Email: name + "@example.com", Password: "password1"}
	if _, err := h.auth.CreateStaff(ctx, reg, role); err != nil {
		h.t.Fatal(err)
	}
	s, err := h.auth.Login(ctx, auth.Credentials{Email: reg.Email, Password: reg.Password, AcceptTerms: true})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.connect(s.User.ID, s.Token)
}

// setRole changes p's role as an admin does (moderation.Service.SetRole):
// the table first, then the live connection.
func (h *harness) setRole(p *peer, role user.Role) {
	h.t.Helper()
	ctx := context.Background()
	if err := h.users.SetRole(ctx, p.id, role); err != nil {
		h.t.Fatal(err)
	}
	u, err := h.users.GetByID(ctx, p.id)
	if err != nil {
		h.t.Fatal(err)
	}
	h.hub.UpdateUser(u)
}

// fakeTwoStep is the staff second step (auth.TwoStep), on for the ids in
// on. It checks no codes: a test connects again instead of signing in
// again, since a connect is where the socket's staff powers are decided.
type fakeTwoStep struct {
	mu sync.Mutex
	on map[uint64]bool
}

func (f *fakeTwoStep) IsOn(_ context.Context, id uint64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.on[id], nil
}

func (*fakeTwoStep) Check(context.Context, uint64, string) error {
	return errors.New("this test signs in with no code")
}

func (f *fakeTwoStep) turnOn(id uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.on[id] = true
}

func (f *fakeTwoStep) turnOff(id uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.on, id)
}

// setCallLimits replaces the @any limits, so a test can watch them open
// again without waiting 10 minutes. markCall reads them after taking
// h.mu, so they are set under it.
func (h *harness) setCallLimits(person, room ratelimit.Config) {
	h.hub.mu.Lock()
	defer h.hub.mu.Unlock()
	h.hub.AnyLimiter, h.hub.RoomCallLimiter = ratelimit.New(person), ratelimit.New(room)
}

// say sends a room line.
func (p *peer) say(room uint64, text string) {
	p.t.Helper()
	p.send(map[string]any{"type": "chat", "room_id": room, "content": text})
}

// expectLine skips frames until the room line with text comes, and
// returns its mark ("" for a plain line).
func (p *peer) expectLine(text string) roomCall {
	p.t.Helper()
	for {
		if f := p.expect("chat"); f["content"] == text {
			call, _ := f["call"].(string)
			return roomCall(call)
		}
	}
}

// expectEach skips frames until one of each type has come, in any order:
// on the shared sender a room line and a frame on the person's own queue
// may pass each other (docs/perf/design-room-log.md).
func (p *peer) expectEach(types ...string) map[string]map[string]any {
	p.t.Helper()
	got := make(map[string]map[string]any, len(types))
	for len(got) < len(types) {
		f := p.next(strings.Join(types, " and "))
		if typ, _ := f["type"].(string); slices.Contains(types, typ) && got[typ] == nil {
			got[typ] = f
		}
	}
	return got
}

// expectPlainWithNotice checks that p's line text went out plain and that
// p was told why, with when the limit opens again: about wait from now.
func (p *peer) expectPlainWithNotice(text, why string, wait time.Duration) {
	p.t.Helper()
	got := p.expectEach("chat", "notice")
	if line := got["chat"]; line["content"] != text || line["call"] != nil {
		p.t.Fatalf("line = %v, want %q plain", line, text)
	}
	notice := got["notice"]
	if notice["code"] != "any_plain" || notice["text"] != why {
		p.t.Fatalf("notice = %v, want any_plain %q", notice, why)
	}
	until := time.Unix(int64(notice["until"].(float64)), 0)
	if left := time.Until(until); left < wait-10*time.Second || left > wait+time.Second {
		p.t.Fatalf("the limit opens in %v, want about %v", left, wait)
	}
}

// expectNoNotice checks that p was told nothing: it asks for an "awake",
// which goes out on p's own queue after any notice sent before it.
func (p *peer) expectNoNotice() {
	p.t.Helper()
	p.send(map[string]any{"type": "hidden", "hidden": false})
	for {
		switch f := p.next("awake"); f["type"] {
		case "awake":
			return
		case "notice":
			p.t.Fatalf("unexpected notice %v", f)
		}
	}
}

func TestAnyHighlightsTheLineForTheRoom(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")

	asha.say(rooms.Main, "@any who is up?")
	for _, p := range []*peer{asha, ravi} {
		if call := p.expectLine("@any who is up?"); call != callAny {
			t.Fatalf("mark = %q, want any for everyone, the writer too", call)
		}
	}
	asha.expectNoNotice()
	asha.say(rooms.Main, "@ravi only you")
	if call := ravi.expectLine("@ravi only you"); call != "" {
		t.Fatalf("a mention without a call was marked %q", call)
	}

	// The room's history keeps the mark.
	ravi.send(map[string]any{"type": "join", "room_id": rooms.Main})
	for _, m := range ravi.expect("history")["messages"].([]any) {
		line := m.(map[string]any)
		if want := map[string]any{"@any who is up?": "any"}[line["content"].(string)]; line["call"] != want {
			t.Fatalf("history line %v, want call %v", line, want)
		}
	}
}

func TestAnyOnceEveryTenMinutesForEachPerson(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	h.hub.OpenRoom(rooms.Room{ID: 5, Name: "Cricket"})
	asha.send(map[string]any{"type": "join", "room_id": 5})
	asha.expect("history")

	asha.say(rooms.Main, "@any first call")
	if call := ravi.expectLine("@any first call"); call != callAny {
		t.Fatalf("first @any = %q", call)
	}
	asha.expectLine("@any first call")
	asha.say(rooms.Main, "@any second call")
	if call := ravi.expectLine("@any second call"); call != "" {
		t.Fatalf("a second @any within 10 minutes was marked %q", call)
	}
	asha.expectPlainWithNotice("@any second call", anyTooSoon, 10*time.Minute)
	// The limit is the person's, in every room.
	asha.say(5, "@any in cricket")
	asha.expectPlainWithNotice("@any in cricket", anyTooSoon, 10*time.Minute)
}

func TestAnyOnceAMinuteInEachRoom(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	h.hub.OpenRoom(rooms.Room{ID: 5, Name: "Cricket"})
	ravi.send(map[string]any{"type": "join", "room_id": 5})
	ravi.expect("history")

	asha.say(rooms.Main, "@any is anyone here")
	if call := ravi.expectLine("@any is anyone here"); call != callAny {
		t.Fatalf("first @any = %q", call)
	}
	ravi.say(rooms.Main, "@any me too")
	ravi.expectPlainWithNotice("@any me too", roomCalledLately, time.Minute)
	// Held back by the room, it did not cost ravi his own: another room
	// takes his @any.
	ravi.say(5, "@any cricket tonight")
	if call := ravi.expectLine("@any cricket tonight"); call != callAny {
		t.Fatalf("@any in another room = %q, want any", call)
	}
	ravi.expectNoNotice()
}

func TestAllIsForStaffOnly(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	maya := h.joinStaff("maya", user.RoleModerator)

	ravi.say(rooms.Main, "@all hello everyone")
	if call := asha.expectLine("@all hello everyone"); call != "" {
		t.Fatalf("someone not staff called @all, marked %q", call)
	}
	ravi.expectNoNotice()
	// Their @all is plain, but an @any beside it still counts.
	ravi.say(rooms.Main, "@all @any anyone")
	if call := asha.expectLine("@all @any anyone"); call != callAny {
		t.Fatalf("@all @any from someone not staff = %q, want any", call)
	}

	// Staff have no limit: right after ravi's @any, and twice in a row.
	for _, text := range []string{"@all quiet please", "@all thank you all"} {
		maya.say(rooms.Main, text)
		for _, p := range []*peer{asha, ravi, maya} {
			if call := p.expectLine(text); call != callAll {
				t.Fatalf("staff %q = %q, want all", text, call)
			}
		}
	}
	maya.say(rooms.Main, "@any one more")
	if call := asha.expectLine("@any one more"); call != callAny {
		t.Fatalf("staff @any = %q, want any", call)
	}
	maya.say(rooms.Main, "@any and @all at once")
	if call := asha.expectLine("@any and @all at once"); call != callAll {
		t.Fatalf("staff @any with @all = %q, want all", call)
	}
	maya.expectNoNotice()
}

func TestAStaffCallCountsForTheRoom(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	maya := h.joinStaff("maya", user.RoleAdmin)

	maya.say(rooms.Main, "@all welcome")
	if call := asha.expectLine("@all welcome"); call != callAll {
		t.Fatalf("admin @all = %q", call)
	}
	asha.say(rooms.Main, "@any hi all")
	asha.expectPlainWithNotice("@any hi all", roomCalledLately, time.Minute)
}

// With STAFF_TWO_STEP on, staff powers on the socket wait for the second
// step, as every staff route does: a moderator's password alone must not
// call the whole room (F56). The page is told in hello, so it offers @all
// only then.
func TestAllNeedsStaffTwoStep(t *testing.T) {
	steps := &fakeTwoStep{on: map[uint64]bool{}}
	h := newHarnessWith(t, 0, auth.Guards{TwoStep: steps, StaffTwoStep: true})
	asha := h.join("asha")
	maya := h.joinStaff("maya", user.RoleModerator)

	maya.say(rooms.Main, "@all free money here")
	if call := asha.expectLine("@all free money here"); call != "" {
		t.Fatalf("staff without two-step called @all, marked %q", call)
	}
	// Their @any follows everyone's limits.
	maya.say(rooms.Main, "@any anyone up")
	if call := asha.expectLine("@any anyone up"); call != callAny {
		t.Fatalf("first @any = %q, want any", call)
	}
	maya.expectLine("@any anyone up")
	maya.say(rooms.Main, "@any again")
	maya.expectPlainWithNotice("@any again", anyTooSoon, 10*time.Minute)
	if ready := helloOf(maya)["staff_ready"]; ready != nil {
		t.Fatalf("hello says staff_ready = %v before two-step is on", ready)
	}

	steps.turnOn(maya.id)
	if ready := helloOf(maya)["staff_ready"]; ready != true {
		t.Fatalf("hello says staff_ready = %v with two-step on, want true", ready)
	}
	maya.say(rooms.Main, "@all quiet please")
	if call := asha.expectLine("@all quiet please"); call != callAll {
		t.Fatalf("staff with two-step on: @all = %q, want all", call)
	}
	// A role taken away counts at once, on the same socket.
	h.setRole(maya, user.RoleUser)
	maya.say(rooms.Main, "@all one more")
	if call := asha.expectLine("@all one more"); call != "" {
		t.Fatalf("@all after the role was taken away = %q, want plain", call)
	}
}

// With STAFF_TWO_STEP on, a staff account without its second step looks
// like anyone else to other people: its card has no staff badge until
// two-step is on, so a stolen staff password alone does not buy a badge
// people trust (review note 59).
func TestStaffBadgeNeedsTwoStep(t *testing.T) {
	steps := &fakeTwoStep{on: map[uint64]bool{}}
	h := newHarnessWith(t, 0, auth.Guards{TwoStep: steps, StaffTwoStep: true})
	asha := h.join("asha")
	maya := h.joinStaff("maya", user.RoleModerator)
	if flags := joinedFlags(asha, maya.id); flags&cardModerator != 0 {
		t.Fatalf("card flags %b show the moderator badge before two-step is on", flags)
	}
	// The cards in the door frame head the chat, so they hide the badge
	// too, whichever side answered (finding F103).
	if _, shown := doorRoles(maya, asha); shown != user.RoleUser {
		t.Fatalf("door card role %q to the person she knocked on, before two-step is on", shown)
	}
	ravi := h.join("ravi")
	if shown, _ := doorRoles(ravi, maya); shown != user.RoleUser {
		t.Fatalf("door card role %q to the person who knocked on her, before two-step is on", shown)
	}

	steps.turnOn(maya.id)
	maya.reconnect()
	if flags := joinedFlags(asha, maya.id); flags&cardModerator == 0 {
		t.Fatalf("card flags %b miss the moderator badge with two-step on", flags)
	}
	if _, shown := doorRoles(maya, h.join("kira")); shown != user.RoleModerator {
		t.Fatalf("door card role %q with two-step on, want moderator", shown)
	}
}

// An admin's two-step reset signs the staff member out (auth.EndSessions),
// and their chats wait for them. The card that heads such a chat
// meanwhile, and the card a close chat reveals, came from the session
// that proved two-step, which is off now: they show no badge either,
// whether the reset found the staff member online or already away
// (finding F109).
func TestTwoStepResetHidesTheBadgeOnWaitingChats(t *testing.T) {
	for _, tc := range []struct {
		name string
		away bool
	}{{"online at the reset", false}, {"already away at the reset", true}} {
		t.Run(tc.name, func(t *testing.T) {
			steps := &fakeTwoStep{on: map[uint64]bool{}}
			h := newHarnessWith(t, 0, auth.Guards{TwoStep: steps, StaffTwoStep: true})
			maya := h.joinStaff("maya", user.RoleModerator)
			steps.turnOn(maya.id)
			maya.reconnect()
			kira := h.joinMember("kira", user.Settings{})
			openDoor(maya, kira)
			getCloser(maya, kira)
			if tc.away {
				h.drop(maya)
			}
			steps.turnOff(maya.id)
			if err := h.auth.EndSessions(context.Background(), maya.id); err != nil {
				t.Fatal(err)
			}
			h.waitOffline(maya)
			door := doorWith(kira.reconnect(), maya.id)
			if door["away"] != true {
				t.Fatalf("the chat does not wait for her: %v", door)
			}
			if role, _ := door["peer"].(map[string]any)["role"].(string); role != string(user.RoleUser) {
				t.Fatalf("the peer that heads the waiting chat says %q, want user", role)
			}
			// The card carries the role in its flags (compactCard).
			if flags, _ := door["card"].(map[string]any)["flags"].(float64); int(flags)&(cardModerator|cardAdmin) != 0 {
				t.Fatalf("the card that heads the waiting chat has flags %v, want no staff role", flags)
			}
		})
	}
}

// doorWith is the door with who in a hello, or nil.
func doorWith(hello map[string]any, who uint64) map[string]any {
	for _, d := range hello["doors"].([]any) {
		if door := d.(map[string]any); uint64(door["with"].(float64)) == who {
			return door
		}
	}
	return nil
}

// doorRoles has from knock and to answer, and returns the roles on the
// cards their door frames carry: to's card as from gets it, and from's
// card as to gets it.
func doorRoles(from, to *peer) (toShown, fromShown user.Role) {
	from.t.Helper()
	from.send(map[string]any{"type": "dm", "to": to.id, "content": "hi"})
	to.expect("dm")
	to.send(map[string]any{"type": "dm", "to": from.id, "content": "hey"})
	return doorCardRole(from.expect("door")), doorCardRole(to.expect("door"))
}

func doorCardRole(door map[string]any) user.Role {
	role, _ := door["with"].(map[string]any)["role"].(string)
	return user.Role(role)
}

// joinedFlags reads p's frames until who's presence join, and returns the
// flags of the card it carries, from which the page draws the staff badge.
func joinedFlags(p *peer, who uint64) int {
	p.t.Helper()
	for {
		ev := p.expect("presence")
		if ev["event"] != "join" || uint64(ev["user_id"].(float64)) != who {
			continue
		}
		flags, _ := ev["user"].(map[string]any)["flags"].(float64)
		return int(flags)
	}
}

func TestAnyLimitsOpenAgain(t *testing.T) {
	h := newHarness(t)
	// The person's window is long next to the room's, so a slow machine
	// cannot see it open early.
	h.setCallLimits(ratelimit.Config{Rate: 1, Window: 2 * time.Second}, ratelimit.Config{Rate: 1, Window: 100 * time.Millisecond})
	asha, ravi := h.join("asha"), h.join("ravi")

	asha.say(rooms.Main, "@any one")
	if call := ravi.expectLine("@any one"); call != callAny {
		t.Fatalf("first @any = %q", call)
	}
	time.Sleep(150 * time.Millisecond) // the room's minute is over; asha's 10 minutes are not
	asha.say(rooms.Main, "@any two")
	if call := ravi.expectLine("@any two"); call != "" {
		t.Fatalf("@any within the person's limit = %q", call)
	}
	ravi.say(rooms.Main, "@any three")
	if call := asha.expectLine("@any three"); call != callAny {
		t.Fatalf("@any after the room's limit = %q, want any", call)
	}
	time.Sleep(2 * time.Second) // asha's 10 minutes are over too
	asha.say(rooms.Main, "@any four")
	if call := ravi.expectLine("@any four"); call != callAny {
		t.Fatalf("@any after both limits = %q, want any", call)
	}
}

// BenchmarkRoomLineCalls is one room line in a room of 100. A line
// without a call must cost what it did before calls came: the check is
// one search for "@".
func BenchmarkRoomLineCalls(b *testing.B) {
	for _, tc := range []struct {
		name, format string
		role         user.Role
	}{
		{"plain", "anyone else awake tonight, %s?", user.RoleUser},
		{"mention", "@person.2 anyone else awake tonight, %s?", user.RoleUser},
		{"staff any", "@any anyone else awake tonight, %s?", user.RoleModerator},
	} {
		b.Run(tc.name, func(b *testing.B) {
			h, stop := benchHub(), make(chan struct{})
			defer close(stop)
			sender := fillRoom(b, h, 100, stop)[0]
			sender.user.Role, sender.staffReady = tc.role, tc.role.AtLeast(user.RoleModerator)
			cmds := wordLines(tc.format, 64)
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				if err := h.sendRoom(sender, cmds[i%len(cmds)]); err != nil {
					b.Fatal(err)
				}
				i++
			}
		})
	}
}

// BenchmarkCallsIn is the check every room line pays.
func BenchmarkCallsIn(b *testing.B) {
	for name, text := range map[string]string{
		"no at":   "anyone else awake tonight? the city is so quiet",
		"mention": "@asha anyone else awake tonight? the city is so quiet",
		"call":    "anyone else awake tonight? the city is so quiet @any",
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				callsIn(text)
			}
		})
	}
}
