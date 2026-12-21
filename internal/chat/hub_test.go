package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/botclient"
	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/letters"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/mediaticket"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

var testTickets = mediaticket.NewSigner(strings.Repeat("t", 32), time.Hour, time.Hour)

// --- in-memory dependencies ---

type memWriter struct {
	mu   sync.Mutex
	msgs []message.Message
}

func (w *memWriter) Enqueue(m message.Message) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.msgs = append(w.msgs, m)
	return true
}

type ownImages struct{}

// Every image id is owned by the user with the same id.
func (ownImages) Attach(_ context.Context, mediaID, owner uint64) (media.Attachment, error) {
	switch mediaID {
	case owner:
		return media.AttachmentOf(mediaID, "key", 0), nil
	case roomGIFOf(owner):
		return media.AttachmentOf(mediaID, mediapath.RoomGIFPrefix+"key", 0), nil
	case adultGIFOf(owner):
		return media.AttachmentOf(mediaID, mediapath.LibraryGIFPrefix+"key", 0), nil
	}
	return media.Attachment{}, media.ErrNotOwner
}

// In tests a person owns three files, named by their own id: a photo
// (the id itself), a GIF the library rates fit for a room, and a library
// GIF it does not.
func roomGIFOf(owner uint64) uint64  { return owner + 1<<40 }
func adultGIFOf(owner uint64) uint64 { return owner + 2<<40 }

type memBlocks struct {
	mu    sync.Mutex
	pairs map[[2]uint64]bool
}

func (b *memBlocks) Between(_ context.Context, u uint64) (map[uint64]struct{}, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	set := map[uint64]struct{}{}
	for p := range b.pairs {
		if p[0] == u {
			set[p[1]] = struct{}{}
		}
		if p[1] == u {
			set[p[0]] = struct{}{}
		}
	}
	return set, nil
}

func (b *memBlocks) Add(_ context.Context, x, y uint64) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	added := !b.pairs[[2]uint64{x, y}]
	b.pairs[[2]uint64{x, y}] = true
	return added, nil
}

func (b *memBlocks) Remove(_ context.Context, x, y uint64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pairs, [2]uint64{x, y})
	return nil
}

// memLetters keeps letters in memory and refuses a second pending one per
// pair, like the real store.
type memLetters struct {
	mu   sync.Mutex
	sent []letters.Letter
}

func (m *memLetters) Send(_ context.Context, l letters.Letter) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, old := range m.sent {
		if old.SenderID == l.SenderID && old.RecipientID == l.RecipientID {
			return letters.ErrPending
		}
	}
	m.sent = append(m.sent, l)
	return nil
}

type noBans struct{}

func (noBans) IsIPBanned(context.Context, []byte) (bool, error) { return false, nil }

// --- harness ---

type harness struct {
	t       *testing.T
	hub     *Hub
	auth    *auth.Service
	users   *usertest.Memory
	writer  *memWriter
	letters *memLetters
	wsURL   string
	// peers keeps every connected test person reachable until the test
	// ends. A peer a test no longer mentions would otherwise be garbage
	// collected, which closes its socket: the server then sees that
	// person leave mid-test (TestGracePeriodsLeakNoGoroutines flaked on
	// exactly that, about once in six full runs). The harness itself is
	// kept by its cleanup (closePeers): a test that stopped naming h once
	// lost all its peers at once (TestFirstRoomNeedsFivePeople, about one
	// run in 20 with -race).
	peers []*peer
	// guests numbers each guest's own test address, so a test with more
	// people than auth.SignupsPerWindow is not refused as one network.
	guests atomic.Uint32
}

// guestOrigin is a new address for each test guest (TEST-NET-3, then
// a counter), as real people arrive from their own networks.
func (h *harness) guestOrigin() auth.Origin {
	n := h.guests.Add(1)
	return auth.Origin{IP: "203.0." + strconv.Itoa(int(n/250)) + "." + strconv.Itoa(int(n%250+1))}
}

// testSendModes are DRIFT_TEST_SEND's values: set it to run every hub test
// on the shared sender ("ring" or "writes").
var testSendModes = map[string]fanout.Mode{"ring": fanout.Ring, "writes": fanout.Writes}

func newHarness(t *testing.T) *harness {
	return newHarnessWithGrace(t, 0)
}

// newHarnessWithGrace sets RejoinGrace, so a test can watch a grace period
// end without waiting the default.
func newHarnessWithGrace(t *testing.T, grace time.Duration) *harness {
	return newHarnessWith(t, grace, auth.Guards{})
}

// newHarnessWith also takes the sign-in guards, for the tests of what
// staff two-step holds back on the socket. Every visit is long enough to
// hold its name (NameHoldAfter), so the name tests need not wait a minute
// first; the tests of that minimum set their own (setNameHoldAfter).
func newHarnessWith(t *testing.T, grace time.Duration, guards auth.Guards) *harness {
	users := usertest.NewMemory()
	words := filter.NewLive(filter.New(100, []filter.Rule{{Word: "darn", Action: filter.Mask}, {Word: "scam", Action: filter.Block}}))
	writer := &memWriter{}
	box := &memLetters{}
	seed := message.NewRoom(1, 1, 999, "earlier", "before you came", 0)
	hub := NewHub(Deps{
		Writer: writer, IDs: &id.Generator{}, Media: ownImages{}, Users: users, Mutes: users,
		Blocks:       &memBlocks{pairs: map[[2]uint64]bool{}},
		Limiter:      ratelimit.New(ratelimit.Config{Rate: 50, Window: time.Minute}),
		KnockLimiter: ratelimit.New(ratelimit.Config{Rate: 3, Window: time.Minute}),
		Filter:       words, HistoryLimit: 20,
		Letters: box, LetterDelay: time.Hour,
		Tickets: testTickets, RejoinGrace: grace, NameHoldAfter: time.Nanosecond,
		Fanout: os.Getenv("DRIFT_TEST_SEND") != "", FanoutMode: testSendModes[os.Getenv("DRIFT_TEST_SEND")],
		EpollReads: os.Getenv("DRIFT_TEST_SEND") != "", // on Linux the shared-sender runs read through epoll
	}, []rooms.Room{{ID: rooms.Main, Slug: "main", Name: "Main Room"}},
		map[uint64][]message.Entry{1: {{Message: seed}}})
	authSvc := auth.NewService(users, auth.NewTokens("secret-secret-secret-secret-secret"), noBans{}, hub, geo.None{}, words, guards, "k")
	authSvc.Accounts = deleteInMemory{users: users, hub: hub}

	mux := http.NewServeMux()
	Routes(mux, hub, authSvc, users, httpx.NewIPResolver(false, nil))
	srv := httptest.NewServer(mux)
	h := &harness{t: t, hub: hub, auth: authSvc, users: users, writer: writer, letters: box,
		wsURL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?wire=" + wireVersionParam + "&token="}
	// Cleanups run in reverse: the server shuts down, then the peers'
	// sockets close. Naming h here keeps it reachable until the test ends.
	t.Cleanup(h.closePeers)
	t.Cleanup(func() { hub.Close(); srv.Close() })
	return h
}

// closePeers closes every peer's socket once the test is over.
func (h *harness) closePeers() {
	for _, p := range h.peers {
		_ = p.conn.Close()
	}
}

type peer struct {
	t       *testing.T
	id      uint64
	conn    *gws.Conn
	token   string
	url     string
	pending [][]byte // frames from a batched message not read yet
}

func (h *harness) join(name string) *peer {
	h.t.Helper()
	return h.joinAbout(name, "")
}

// joinTags joins a guest whose card has tags.
func (h *harness) joinTags(name string, tags []string) *peer {
	h.t.Helper()
	s, err := h.auth.CreateGuest(context.Background(), auth.GuestSignup{
		Profile: user.Profile{Name: name, Gender: user.GenderOther, Age: 22, Tags: tags}, Origin: h.guestOrigin(), Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.connect(s.User.ID, s.Token)
}

// joinAbout joins a guest whose card says about, for tests that need
// bigger cards.
func (h *harness) joinAbout(name, about string) *peer {
	h.t.Helper()
	s, err := h.auth.CreateGuest(context.Background(), auth.GuestSignup{
		Profile: user.Profile{Name: name, Gender: user.GenderOther, Age: 22, About: about}, Origin: h.guestOrigin(), Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.connect(s.User.ID, s.Token)
}

func (h *harness) connect(id uint64, token string) *peer {
	h.t.Helper()
	conn, _, err := gws.DefaultDialer.Dial(h.wsURL+token, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	p := &peer{t: h.t, id: id, conn: conn, token: token, url: h.wsURL}
	h.peers = append(h.peers, p)
	p.expect("hello")
	return p
}

// joinMember registers a member, optionally with settings, and connects.
func (h *harness) joinMember(name string, settings user.Settings) *peer {
	h.t.Helper()
	ctx := context.Background()
	email := name + "@example.com"
	u, err := h.auth.Register(ctx, auth.Registration{
		Profile: user.Profile{Name: name, Gender: user.GenderFemale, Age: 25}, Email: email, Password: "password1",
		Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	if settings.KnocksFrom == "" {
		settings.KnocksFrom = user.KnocksAnyone
	}
	if err := h.users.UpdateSettings(ctx, u.ID, settings); err != nil {
		h.t.Fatal(err)
	}
	return h.signIn(name)
}

// signIn signs in the member joinMember made as name, and connects.
func (h *harness) signIn(name string) *peer {
	h.t.Helper()
	s, err := h.auth.Login(context.Background(), auth.Credentials{Email: name + "@example.com", Password: "password1", AcceptTerms: true})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.connect(s.User.ID, s.Token)
}

// reconnect opens a second socket with the same session, as a browser does
// after a dropped connection, and returns its hello.
func (p *peer) reconnect() map[string]any {
	p.t.Helper()
	conn, _, err := gws.DefaultDialer.Dial(p.url+p.token, nil)
	if err != nil {
		p.t.Fatal(err)
	}
	p.conn, p.pending = conn, nil
	return p.expect("hello")
}

func (p *peer) send(frame map[string]any) {
	p.t.Helper()
	if err := botclient.Send(p.conn, frame); err != nil {
		p.t.Fatal(err)
	}
}

// expect skips frames until one of type typ arrives. If none comes, it
// names the frames it skipped: a flake that only said "i/o timeout" hid
// that an error, or someone's leave, had come instead (TD-3, F50).
func (p *peer) expect(typ string) map[string]any {
	p.t.Helper()
	var skipped []string
	for {
		f, err := p.read()
		if err != nil {
			p.t.Fatalf("waiting for %q, skipped %v: %v", typ, skipped, err)
		}
		if f["type"] == typ {
			return f
		}
		skipped = append(skipped, frameLabel(f))
	}
}

// next is the next frame, whatever its type; waitingFor names what the
// test is waiting for if none comes.
func (p *peer) next(waitingFor string) map[string]any {
	p.t.Helper()
	f, err := p.read()
	if err != nil {
		p.t.Fatalf("waiting for %q: %v", waitingFor, err)
	}
	return f
}

// read is the next frame, or why none came within 3 seconds.
func (p *peer) read() (map[string]any, error) {
	if len(p.pending) == 0 {
		if err := p.conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
			return nil, err
		}
		frames, err := botclient.ReadFrames(p.conn)
		if err != nil {
			return nil, err
		}
		p.pending = frames
	}
	raw := p.pending[0]
	p.pending = p.pending[1:]
	f, err := decodeFrame(raw)
	if err != nil {
		return nil, fmt.Errorf("frame %q: %w", raw, err)
	}
	return f, nil
}

// frameLabel names a skipped frame in a failure: its type, with an
// error's code ("error FORBIDDEN") or a presence notice's event
// ("presence leave").
func frameLabel(f map[string]any) string {
	switch f["type"] {
	case "error":
		return fmt.Sprint("error ", f["code"])
	case "presence":
		return fmt.Sprint("presence ", f["event"])
	}
	return fmt.Sprint(f["type"])
}

func (p *peer) expectError(code string) {
	p.t.Helper()
	if e := p.expect("error"); e["code"] != code {
		p.t.Fatalf("want error %s, got %v", code, e)
	}
}

// --- tests ---

func TestRoomPresenceAndHistory(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	if ev := asha.expect("presence"); ev["event"] != "join" || ev["user"].(map[string]any)["name"] != "ravi" {
		t.Fatalf("presence = %v", ev)
	}

	ravi.send(map[string]any{"type": "chat", "room_id": 99, "content": "hi"})
	ravi.expectError("FORBIDDEN") // only rooms you are in

	// Everyone is put in the main room on arrival; joining again sends its
	// history again.
	for _, p := range []*peer{asha, ravi} {
		p.send(map[string]any{"type": "join", "room_id": 1})
		hist := p.expect("history")["messages"].([]any)
		if len(hist) != 1 || hist[0].(map[string]any)["content"] != "before you came" {
			t.Fatalf("history served from memory: %v", hist)
		}
	}

	// A masked word asks the sender first; confirming sends it, masked.
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "darn it"})
	ravi.expectError("RECONSIDER")
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "darn it", "confirm": true})
	for _, p := range []*peer{asha, ravi} {
		if got := p.expect("chat"); got["content"] != "d*** it" || got["name"] != "ravi" || got["filtered"] != true || got["gender"] != nil {
			t.Fatalf("broadcast = %v", got)
		}
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "total scam"})
	ravi.expectError("INVALID")

	if err := ravi.conn.Close(); err != nil {
		t.Fatal(err)
	}
	if ev := asha.expect("presence"); ev["event"] != "leave" {
		t.Fatalf("leave = %v", ev)
	}
}

func TestKnockOpensDoorAndReveals(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")

	// A knock cannot carry a photo.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id})
	ravi.expectError("FORBIDDEN")

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	if got := asha.expect("dm"); got["knock"] != true || got["content"] != "hello there" {
		t.Fatalf("knock = %v", got)
	}
	ravi.expect("dm") // echo

	// No second message until she replies.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello??"})
	ravi.expectError("FORBIDDEN")

	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hi!"})
	if d := ravi.expect("door"); d["with"].(map[string]any)["name"] != "asha" {
		t.Fatalf("door for ravi = %v", d)
	}
	asha.expect("door")

	// Door open: words flow, photos wait for the reveal ladder.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id})
	ravi.expectError("FORBIDDEN")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "glad you answered"})
	asha.expect("dm")

	h.writer.mu.Lock()
	defer h.writer.mu.Unlock()
	if len(h.writer.msgs) != 3 {
		t.Fatalf("every delivered DM is logged, got %d", len(h.writer.msgs))
	}
}

func TestBlockIsMutualAndSilent(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")

	asha.send(map[string]any{"type": "block", "user_id": ravi.id})
	if ev := ravi.expect("presence"); ev["event"] != "leave" || uint64(ev["user_id"].(float64)) != asha.id {
		t.Fatalf("blocked user should see asha leave: %v", ev)
	}
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hey"})
	ravi.expectError("NOT_FOUND") // indistinguishable from offline
}

func TestModerationHooks(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	joinRoom(asha, ravi)

	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "spam spam"})
	msgID := uint64(asha.expect("chat")["id"].(float64))
	h.hub.RemoveMessage(message.Message{ID: msgID, RoomID: 1})
	if ev := asha.expect("removed"); uint64(ev["message_id"].(float64)) != msgID {
		t.Fatalf("removed = %v", ev)
	}

	h.hub.Mute(ravi.id, time.Now().Add(time.Minute))
	ravi.expect("notice")
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "hello"})
	ravi.expectError("FORBIDDEN")

	h.hub.Kick(ravi.id, "kicked", "bye", time.Time{})
	if n := ravi.expect("notice"); n["code"] != "kicked" {
		t.Fatalf("notice = %v", n)
	}
	if ev := asha.expect("presence"); ev["event"] != "leave" {
		t.Fatalf("kicked user leaves: %v", ev)
	}
}

// A moderator's short mute must not end a longer one already running on
// the socket, such as a spam mute this process has not saved yet (review
// note 20). The notice says when the mute really ends.
func TestLiveMuteKeepsTheLaterEnd(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	long := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	h.hub.Mute(ravi.id, long)
	ravi.expect("notice")

	h.hub.Mute(ravi.id, time.Now().Add(30*time.Minute))
	n := ravi.expect("notice")
	if until := int64(n["until"].(float64)); until != long.Unix() {
		t.Fatalf("notice until = %d, want the running end %d", until, long.Unix())
	}
	h.hub.mu.RLock()
	got := *h.hub.clients[ravi.id].user.MutedUntil
	h.hub.mu.RUnlock()
	if !got.Equal(long) {
		t.Fatalf("muted until %v, want %v", got, long)
	}
}

// A kicked person's socket stays open until their last frames are
// written, and a client that stops reading can stretch that to the write
// time limit. A line sent meanwhile must not reach the room (review note
// 21). The test runs the line through the server's client directly, as
// such a socket would, after the kick.
func TestKickedClientCommandsAreDropped(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	joinRoom(asha, ravi)
	h.hub.mu.RLock()
	kicked := h.hub.clients[ravi.id]
	h.hub.mu.RUnlock()

	h.hub.Kick(ravi.id, "kicked", "bye", time.Time{})
	kicked.handle(h.hub, []byte(`{"type":"chat","room_id":1,"content":"still talking after the kick"}`))

	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	for _, ev := range h.hub.rooms[1].recent {
		if ev.SenderID == ravi.id {
			t.Fatalf("a kicked client's line reached the room: %q", ev.Content)
		}
	}
}

func TestHelloRestoresDoorsAfterReconnect(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	asha.expect("dm")
	ravi.expect("dm")

	doors := ravi.reconnect()["doors"].([]any)
	if len(doors) != 1 {
		t.Fatalf("doors after reconnect = %v", doors)
	}
	d := doors[0].(map[string]any)
	if uint64(d["with"].(float64)) != asha.id || d["open"] != false || d["knocked_by_me"] != true {
		t.Fatalf("pending knock not reported: %v", d)
	}
}

// joinRoom has each peer join room 1 and drains its history.
func joinRoom(peers ...*peer) {
	for _, p := range peers {
		p.t.Helper()
		p.send(map[string]any{"type": "join", "room_id": 1})
		p.expect("history")
	}
}

// openDoor has from knock and to answer, and drains the frames it causes.
func openDoor(from, to *peer) {
	from.t.Helper()
	from.send(map[string]any{"type": "dm", "to": to.id, "content": "hi"})
	to.expect("dm")
	from.expect("dm")
	to.send(map[string]any{"type": "dm", "to": from.id, "content": "hey"})
	from.expect("door")
	to.expect("door")
}

// getCloser has a and b, whose door is open, both ask to get closer, so
// photos and other apps' names may pass between them, and drains the
// frames it causes.
func getCloser(a, b *peer) {
	a.t.Helper()
	a.send(map[string]any{"type": "closer", "user_id": b.id})
	a.expect("closer")
	b.expect("closer")
	b.send(map[string]any{"type": "closer", "user_id": a.id})
	a.expect("closer")
	b.expect("closer")
}

// One photo may go to several close people, one message each (the page's
// "Send to someone else"): it is the sender's own file each time, so it is
// neither a repeat nor a pitch, and nobody is muted for it.
func TestOnePhotoGoesToSeveralClosePeople(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	for _, name := range []string{"ravi", "maya", "kenji", "ines", "leo"} {
		friend := h.join(name)
		openDoor(friend, asha) // they knock: a person's own knocks are limited per minute
		getCloser(asha, friend)
		asha.send(map[string]any{"type": "dm", "to": friend.id, "media_id": asha.id, "view_once": true})
		got := friend.expect("dm")
		image, _ := got["image"].(map[string]any)
		if image == nil || image["once"] != true {
			t.Fatalf("%s got %v, want asha's photo, view once", name, got)
		}
		asha.expect("dm")
	}
	// Someone else's file is never theirs to send, whoever they send it to.
	maya := h.join("maya2")
	openDoor(maya, asha)
	getCloser(asha, maya)
	maya.send(map[string]any{"type": "dm", "to": asha.id, "media_id": asha.id})
	if e := maya.expect("error"); e["error"] != media.ErrNotOwner.Msg {
		t.Fatalf("sending a photo that is not mine: %v", e)
	}
}

// A reply carries the number of the message it answers, in a room, in its
// history, and in a private chat. A knock is never a reply, and a number
// that is not an earlier message is dropped.
func TestARepliedMessageCarriesItsNumber(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	joinRoom(asha, ravi)

	asha.send(map[string]any{"type": "chat", "room_id": 1, "content": "anyone up"})
	first := ravi.expect("chat")
	asha.expect("chat")
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "me", "reply_to": first["id"]})
	if got := asha.expect("chat"); got["reply_to"] != first["id"] {
		t.Fatalf("the room reply: %v, want reply_to %v", got, first["id"])
	}
	ravi.expect("chat")
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "from the future", "reply_to": float64(1 << 62)})
	if got := asha.expect("chat"); got["reply_to"] != nil {
		t.Fatalf("a number that is no earlier message was passed on: %v", got)
	}
	ravi.expect("chat")

	late := h.join("late")
	late.send(map[string]any{"type": "join", "room_id": 1})
	lines := late.expect("history")["messages"].([]any)
	// Oldest first: the reply is the line before the last.
	if got := lines[len(lines)-2].(map[string]any); got["content"] != "me" || got["reply_to"] != first["id"] {
		t.Fatalf("history lost the reply: %v", got)
	}

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello", "reply_to": first["id"]})
	if knock := asha.expect("dm"); knock["knock"] != true || knock["reply_to"] != nil {
		t.Fatalf("a knock went out as a reply: %v", knock)
	}
	ravi.expect("dm")
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hey"})
	answer := ravi.expect("dm")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "you answered", "reply_to": answer["id"]})
	asha.expect("dm") // her own "hey", echoed
	if got := asha.expect("dm"); got["content"] != "you answered" || got["reply_to"] != answer["id"] {
		t.Fatalf("the private reply: %v, want reply_to %v", got, answer["id"])
	}
}

func TestKnockPolicyIsTheRecipientsChoice(t *testing.T) {
	h := newHarness(t)
	quiet := h.joinMember("quiet", user.Settings{KnocksFrom: user.KnocksNobody})
	picky := h.joinMember("picky", user.Settings{KnocksFrom: user.KnocksMembers})
	guest := h.join("guest")
	member := h.joinMember("member", user.Settings{})

	guest.send(map[string]any{"type": "dm", "to": quiet.id, "content": "hi"})
	guest.expectError("FORBIDDEN")
	guest.send(map[string]any{"type": "dm", "to": picky.id, "content": "hi"})
	if e := guest.expect("error"); e["error"] != errMembersOnly.Msg {
		t.Fatalf("guest knocking a members-only card: %v", e)
	}
	member.send(map[string]any{"type": "dm", "to": picky.id, "content": "hi"})
	if got := picky.expect("dm"); got["knock"] != true {
		t.Fatalf("a member may knock: %v", got)
	}
}

// joinGuest joins a guest with gender g and settings s, for tests that
// need someone other than the default "other" guest.
func (h *harness) joinGuest(name string, g user.Gender, s user.Settings) *peer {
	h.t.Helper()
	ctx := context.Background()
	sess, err := h.auth.CreateGuest(ctx, auth.GuestSignup{
		Profile: user.Profile{Name: name, Gender: g, Age: 30}, Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	if s.KnocksFrom == "" {
		s.KnocksFrom = user.KnocksAnyone
	}
	if err := h.users.UpdateSettings(ctx, sess.User.ID, s); err != nil {
		h.t.Fatal(err)
	}
	return h.connect(sess.User.ID, sess.Token)
}

// "Only women" and "only men" check the knocker's stored gender: a man who
// hides his gender is still a man, and everyone else is refused under both.
func TestGenderKnockPolicies(t *testing.T) {
	h := newHarness(t)
	women := h.joinMember("women", user.Settings{KnocksFrom: user.KnocksWomen})
	men := h.joinGuest("men", user.GenderFemale, user.Settings{KnocksFrom: user.KnocksMen})
	hiddenMan := h.joinGuest("hidden", user.GenderMale, user.Settings{HideGender: true})
	woman := h.joinGuest("woman", user.GenderFemale, user.Settings{})
	couple := h.joinGuest("pair", user.GenderCouple, user.Settings{})

	hiddenMan.send(map[string]any{"type": "dm", "to": women.id, "content": "hi"})
	if e := hiddenMan.expect("error"); e["code"] != "FORBIDDEN" || e["error"] != errWomenOnly.Msg {
		t.Fatalf("a man hiding his gender knocking women-only: %v", e)
	}
	couple.send(map[string]any{"type": "dm", "to": women.id, "content": "hi"})
	couple.expectError("FORBIDDEN")
	couple.send(map[string]any{"type": "dm", "to": men.id, "content": "hi"})
	if e := couple.expect("error"); e["error"] != errMenOnly.Msg {
		t.Fatalf("a couple knocking men-only: %v", e)
	}
	woman.send(map[string]any{"type": "dm", "to": women.id, "content": "hi"})
	if got := women.expect("dm"); got["knock"] != true {
		t.Fatalf("a woman may knock women-only: %v", got)
	}
	hiddenMan.send(map[string]any{"type": "dm", "to": men.id, "content": "hi"})
	if got := men.expect("dm"); got["knock"] != true {
		t.Fatalf("a man may knock men-only, hidden gender or not: %v", got)
	}
}

// A room takes words, and one kind of file: a GIF from the GIF search
// that the library rates mild. A photo, or a library GIF rated for
// private chats, is refused before it is stored or seen.
func TestARoomTakesOnlyARoomGIF(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	maya := h.join("maya")
	for name, mediaID := range map[string]uint64{"a photo": ravi.id, "an adult library GIF": adultGIFOf(ravi.id)} {
		ravi.send(map[string]any{"type": "chat", "room_id": rooms.Main, "media_id": mediaID})
		if e := ravi.expect("error"); e["code"] != "UNSUPPORTED" || e["error"] != errRoomText.Msg {
			t.Fatalf("%s in a room: %v", name, e)
		}
	}
	ravi.send(map[string]any{"type": "chat", "room_id": rooms.Main, "media_id": roomGIFOf(ravi.id)})
	for _, c := range []*peer{ravi, maya} {
		line := c.expect("chat")
		image, _ := line["image"].(map[string]any)
		if image == nil || image["library"] != true || image["animated"] != true || line["content"] != nil {
			t.Fatalf("%d got the GIF line as %v", c.id, line)
		}
	}
	h.writer.mu.Lock()
	defer h.writer.mu.Unlock()
	for _, m := range h.writer.msgs {
		if m.MediaID != 0 && m.MediaID != roomGIFOf(ravi.id) {
			t.Fatalf("a refused file was stored: %+v", m)
		}
	}
}

// One GIF, then a wait, and never two GIF lines in a row from one person:
// a room is for talk.
func TestRoomGIFsArePaced(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	gif := map[string]any{"type": "chat", "room_id": rooms.Main, "media_id": roomGIFOf(ravi.id)}
	ravi.send(gif)
	ravi.expect("chat")
	ravi.send(gif)
	if e := ravi.expect("error"); e["code"] != "RATE_LIMITED" || e["error"] != errGIFPace.Msg {
		t.Fatalf("a second GIF at once: %v", e)
	}
	ravi.send(map[string]any{"type": "chat", "room_id": rooms.Main, "content": "words are fine"})
	ravi.expect("chat")

	h.hub.mu.Lock()
	h.hub.clients[ravi.id].lastRoomGIF = time.Now().Add(-roomGIFEvery)
	h.hub.mu.Unlock()
	ravi.send(gif)
	ravi.expect("chat")
	h.hub.mu.Lock()
	h.hub.clients[ravi.id].lastRoomGIF = time.Now().Add(-roomGIFEvery)
	h.hub.mu.Unlock()
	ravi.send(gif)
	if e := ravi.expect("error"); e["error"] != errGIFInARow.Msg {
		t.Fatalf("a GIF straight after my own GIF: %v", e)
	}
}

func TestKnocksAreRateLimitedPerSender(t *testing.T) {
	h := newHarness(t)
	sender := h.join("sender")
	others := []*peer{h.join("a1"), h.join("a2"), h.join("a3"), h.join("a4")}
	for _, p := range others[:3] {
		sender.send(map[string]any{"type": "dm", "to": p.id, "content": "hi"})
		p.expect("dm")
	}
	sender.send(map[string]any{"type": "dm", "to": others[3].id, "content": "hi"})
	sender.expectError("RATE_LIMITED")
}

func TestRevealLadderSharesPhotosOnlyWhenBothAsk(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	asha := h.joinMember("asha", user.Settings{HideGender: true})

	if p := ravi.expect("presence"); p["user"].(map[string]any)["gender"] != nil {
		t.Fatalf("a hidden gender reached a stranger: %v", p)
	}
	ravi.send(map[string]any{"type": "closer", "user_id": asha.id})
	ravi.expectError("FORBIDDEN") // no open chat yet

	openDoor(ravi, asha)
	if h.hub.PhotosShared(asha.id, ravi.id) {
		t.Fatal("an open door alone must not share photos")
	}

	ravi.send(map[string]any{"type": "closer", "user_id": asha.id})
	if got := asha.expect("closer"); got["asked_by_them"] != true || got["close"] == true || got["peer"] != nil {
		t.Fatalf("one side asking = %v", got)
	}
	ravi.expect("closer")
	asha.send(map[string]any{"type": "closer", "user_id": ravi.id})
	got := ravi.expect("closer")
	peerCard := got["peer"].(map[string]any)
	if got["close"] != true || peerCard["gender"] != "female" {
		t.Fatalf("both asking = %v", got)
	}
	if !h.hub.PhotosShared(asha.id, ravi.id) {
		t.Fatal("photos are shared once both asked")
	}
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id})
	dm := asha.expect("dm")
	img, _ := dm["image"].(map[string]any)
	if img == nil || img["thumb_url"] == nil {
		t.Fatalf("photo once close = %v", dm)
	}
	if img["media_id"] != float64(ravi.id) {
		t.Fatalf("the image must name its media id, so it can be reported: %v", img)
	}
	if tk := ticketOf(t, img["url"].(string)); !tk.Admits(asha.id) || !tk.Admits(ravi.id) || tk.Admits(asha.id+ravi.id) || tk.Once {
		t.Fatalf("a private photo's ticket must admit the two of them only: %+v", tk)
	}
	if peerCard["photo_url"] != nil {
		if tk := ticketOf(t, peerCard["photo_url"].(string)); !tk.Admits(ravi.id) || tk.Admits(asha.id) {
			t.Fatalf("a revealed photo must open for its viewer only: %+v", tk)
		}
	}

	ravi.expect("dm") // echo
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id, "view_once": true})
	once := asha.expect("dm")["image"].(map[string]any)
	if once["once"] != true || once["thumb_url"] != nil || !ticketOf(t, once["url"].(string)).Once {
		t.Fatalf("a view-once photo must be sealed, with no thumbnail: %v", once)
	}
}

// ticketOf reads the ticket out of an image URL.
func ticketOf(t *testing.T, url string) mediaticket.Ticket {
	t.Helper()
	parts := strings.Split(url, "/") // "", media, t, <ticket>, <variant>
	if len(parts) != 5 || parts[2] != "t" {
		t.Fatalf("not a ticket URL: %q", url)
	}
	tk, err := testTickets.Parse(parts[3], time.Now())
	if err != nil {
		t.Fatalf("ticket in %q: %v", url, err)
	}
	return tk
}

func TestLettersNeedMembersAndArriveLater(t *testing.T) {
	h := newHarness(t)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	guest := h.join("guest")

	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
	ravi.expectError("FORBIDDEN") // no open chat
	openDoor(guest, asha)
	guest.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
	guest.expectError("FORBIDDEN") // guests cannot write letters

	openDoor(ravi, asha)
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
	if sent := ravi.expect("letter_sent"); int64(sent["deliver_at"].(float64)) < time.Now().Add(50*time.Minute).Unix() {
		t.Fatalf("letter should take LetterDelay: %v", sent)
	}
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "another"})
	ravi.expectError("CONFLICT")

	h.letters.mu.Lock()
	l := h.letters.sent[0]
	h.letters.mu.Unlock()
	if !h.hub.DeliverLetter(l) {
		t.Fatal("an online recipient takes the letter")
	}
	if got := asha.expect("letter"); got["content"] != "dear asha" || got["name"] != "ravi" {
		t.Fatalf("letter = %v", got)
	}
}

func TestReportersAreThanked(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	h.hub.ThankReporters([]uint64{asha.id, 12345})
	if n := asha.expect("notice"); n["code"] != "report_actioned" {
		t.Fatalf("notice = %v", n)
	}
}

func TestKnockSurvivesReloadUntilDeclined(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	ravi.expect("dm")
	asha.expect("dm")

	d := asha.reconnect()["doors"].([]any)[0].(map[string]any)
	knock, _ := d["knock"].(map[string]any)
	if knock == nil || knock["content"] != "hello there" || uint64(knock["from"].(float64)) != ravi.id {
		t.Fatalf("hello must replay the waiting knock: %v", d)
	}

	ravi.send(map[string]any{"type": "decline", "user_id": asha.id})
	ravi.expectError("NOT_FOUND") // only the person knocked may decline

	asha.send(map[string]any{"type": "decline", "user_id": ravi.id})
	if ev := asha.expect("door_closed"); ev["by_me"] != true || ev["reason"] != "declined" {
		t.Fatalf("decliner: %v", ev)
	}
	if ev := ravi.expect("door_closed"); ev["by_me"] != nil || uint64(ev["with"].(float64)) != asha.id {
		t.Fatalf("knocker: %v", ev)
	}
	if doors := asha.reconnect()["doors"].([]any); len(doors) != 0 {
		t.Fatalf("a declined door must be gone: %v", doors)
	}
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "please?"})
	if e := ravi.expect("error"); e["error"] != errDeclined.Msg {
		t.Fatalf("a declined knocker must not knock again: %v", e)
	}
	// She may still knock on him.
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "actually, hi"})
	if got := ravi.expect("dm"); got["knock"] != true {
		t.Fatalf("decliner knocking: %v", got)
	}
}

func TestOpenDoorCannotBeDeclined(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(ravi, asha)
	asha.send(map[string]any{"type": "decline", "user_id": ravi.id})
	asha.expectError("NOT_FOUND")
}

// patchMe sends a card edit as p and returns the Self it answers with.
func patchMe(t *testing.T, h *harness, p *peer, body string) map[string]any {
	t.Helper()
	base := "http" + strings.TrimPrefix(strings.TrimSuffix(h.wsURL, "/ws?wire="+wireVersionParam+"&token="), "ws")
	req, err := http.NewRequest(http.MethodPatch, base+"/me", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var self map[string]any
	if err := json.NewDecoder(res.Body).Decode(&self); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me %s: %d %v", body, res.StatusCode, self)
	}
	return self
}

func TestEditingSettingsKeepsTheCardAndTheOtherWayRound(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	asha.expect("presence") // ravi arriving

	if self := patchMe(t, h, ravi, `{"knocks_from":"members"}`); self["knocks_from"] != "members" {
		t.Fatalf("setting not applied: %v", self)
	}
	if ev := asha.expect("presence"); ev["user"].(map[string]any)["knocks_from"] != "members" {
		t.Fatalf("others must see the new setting: %v", ev)
	}
	self := patchMe(t, h, ravi, `{"tags":["just talk"],"about":"hi"}`)
	if self["knocks_from"] != "members" || self["about"] != "hi" {
		t.Fatalf("a card edit must keep settings: %v", self)
	}
	u, err := h.users.GetByID(context.Background(), ravi.id)
	if err != nil || u.Settings.KnocksFrom != user.KnocksMembers || u.Profile.About != "hi" {
		t.Fatalf("stored: %+v, %v", u, err)
	}
}

// The same line a fourth time in a row is not sent, and mutes the sender
// for spamMute, saved so reconnecting does not lift it.
func TestRepeatSpamMutes(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	asha.expect("presence")
	joinRoom(asha, ravi)
	for i := range repeatLimit {
		// Case and punctuation do not make a line new.
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": []string{"buy now", "Buy now!", "BUY NOW"}[i%3]})
		asha.expect("chat")
		ravi.expect("chat")
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "buy now"})
	if n := ravi.expect("notice"); n["code"] != "muted" || n["until"] == nil {
		t.Fatalf("notice = %v", n)
	}
	ravi.expectError("FORBIDDEN")
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "something else"})
	ravi.expectError("FORBIDDEN")
	u, err := h.users.GetByID(context.Background(), ravi.id)
	if err != nil || u.MutedUntil == nil || time.Until(*u.MutedUntil) < spamMute-time.Minute {
		t.Fatalf("saved mute = %v, %v", u.MutedUntil, err)
	}
}

func TestRepeatRun(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	room := destination{room: 1}
	line := func(s string) (uint64, bool) { return lineHash(room, s), isPitch(s) }
	next := func(r repeatRun, s string, when time.Time) (repeatRun, int) {
		h, long := line(s)
		return r.next(h, long, when)
	}
	pitch := "hot singles near you message me now"
	r, _ := next(repeatRun{}, "lol", at(0))
	if _, n := next(r, "lol", at(time.Minute)); n != 2 {
		t.Fatalf("a short line again in a row: copies = %d, want 2", n)
	}
	r, _ = next(r, "ok", at(time.Second))
	if _, n := next(r, "lol", at(2*time.Second)); n != 1 {
		t.Error("a short line with another between starts a new run")
	}
	r, _ = next(repeatRun{}, pitch, at(0))
	r, _ = next(r, "lonely tonight message me now", at(time.Second))
	r, _ = next(r, "free pics for you message me now", at(2*time.Second))
	if _, n := next(r, pitch, at(3*time.Second)); n != 2 {
		t.Errorf("a long line is a copy of any recent one: copies = %d, want 2", n)
	}
	if _, n := next(r, pitch, at(repeatWindow+time.Second)); n != 1 {
		t.Error("a line long after the last copy starts a new run")
	}
	if lineHash(destination{room: 1}, pitch) == lineHash(destination{user: 1}, pitch) {
		t.Error("the same words to a room and to a person must be different lines")
	}
}

func TestLineShapeIgnoresNumbers(t *testing.T) {
	if a, b := lineShape("Lonely tonight? message me now 12"), lineShape("lonely TONIGHT, message me now 7!"); a != b {
		t.Fatalf("%q != %q", a, b)
	}
}

const (
	redHeart    = "\u2764\ufe0f" // the red heart: U+2764 and the mark U+FE0F
	victoryHand = "\u270c\ufe0f" // the victory hand, with the same mark
)

// A word needs a letter. Emoji, the marks and joiners inside them, numbers
// and punctuation are no words: they neither make a line nor tell two
// lines apart.
func TestLineShapeNeedsALetter(t *testing.T) {
	for _, s := range []string{
		"\U0001F525\U0001F525\U0001F525", "1234567", "!!!", redHeart, strings.Repeat(redHeart, 6),
		"\U0001F468\u200d\U0001F469\u200d\U0001F467", // a family: three faces joined by U+200D
		"1\ufe0f\u20e3", // the keycap 1
	} {
		if got := lineShape(s); got != "" {
			t.Errorf("lineShape(%+q) = %+q, want no shape", s, got)
		}
	}
	for _, s := range []string{"lol \U0001F602", "LOL " + redHeart, "lol " + victoryHand} {
		if got := lineShape(s); got != "lol" {
			t.Errorf("lineShape(%+q) = %+q, want \"lol\"", s, got)
		}
	}
}

// A line with words is its words, whatever picture comes with it; a line
// without words is its exact text and attachment.
func TestRepeatHash(t *testing.T) {
	room := destination{room: 1}
	line := func(s string, mediaID uint64) uint64 { return repeatHash(room, lineShape(s), s, mediaID) }
	const fire = "\U0001F525"
	if line(fire+" "+fire, 0) != line(fire+"  "+fire+" ", 0) {
		t.Error("spacing made a new line")
	}
	for _, other := range []string{fire + fire, "\U0001F602", "1234567", "!!!"} {
		if line(fire, 0) == line(other, 0) {
			t.Errorf("%+q and %+q are one line", fire, other)
		}
	}
	if line(redHeart, 0) == line(victoryHand, 0) {
		t.Error("a heart and a victory hand are one line")
	}
	photo := line("", 7)
	if again := line("", 7); again != photo {
		t.Error("the same photo twice must be the same line")
	}
	if line("", 8) == photo || line(fire, 7) == photo || line(fire, 7) == line(fire, 0) {
		t.Error("another picture, or the same one with other text, must be another line")
	}
	if line("nice", 7) != line("nice", 8) || line("nice", 7) != line("nice", 0) {
		t.Error("words decide, whatever picture comes with them")
	}
	if repeatHash(room, "", fire, 0) == repeatHash(destination{user: 1}, "", fire, 0) {
		t.Error("the same emoji to a room and to a person must be different lines")
	}
}

// Lines without words count as repeats by their exact text: different ones
// always go out (a heart and a victory hand too), and the same one a
// fourth time in a row mutes.
func TestWordlessRepeatsMute(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	joinRoom(ravi)
	say := func(content string) { ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": content}) }
	for _, s := range []string{"\U0001F602", "\U0001F525", redHeart, victoryHand, redHeart, victoryHand, "1234567", "!!!"} {
		say(s)
		ravi.expect("chat")
	}
	fire := strings.Repeat("\U0001F525", 3)
	for range repeatLimit {
		say(fire)
		ravi.expect("chat")
	}
	say(fire)
	if n := ravi.expect("notice"); n["code"] != "muted" {
		t.Fatalf("notice = %v", n)
	}
	ravi.expectError("FORBIDDEN")
}

// One picture sent over and over is spam, as one line is: a client that
// sends one upload's id again and again is muted at the fourth in a row.
// Rooms are text only, so this can happen only in a close private chat.
func TestSamePhotoOverAndOverMutes(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	asha := h.join("asha")
	ravi.expect("presence")
	openDoor(ravi, asha)
	getCloser(ravi, asha)
	photo := map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id} // ownImages: ravi owns this id
	for range repeatLimit {
		ravi.send(photo)
		asha.expect("dm")
		ravi.expect("dm")
	}
	ravi.send(photo)
	if n := ravi.expect("notice"); n["code"] != "muted" {
		t.Fatalf("notice = %v", n)
	}
	ravi.expectError("FORBIDDEN")
}

// A spammer rotating a few pitches with a changing number is muted, as a
// plain repeater is (cmd/spambot's "reworded lines").
func TestReworderPitchesMute(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	joinRoom(ravi)
	pitches := []string{"Hot singles near you, message me now", "Lonely tonight? message me now", "Free pics for you, message me now", "Bored? Lets talk, message me now", "Want some fun? message me now"}
	for i := range len(pitches) * repeatLimit {
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": fmt.Sprintf("%s %d", pitches[i%len(pitches)], i)})
		ravi.expect("chat")
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": pitches[0] + " 99"})
	if n := ravi.expect("notice"); n["code"] != "muted" {
		t.Fatalf("notice = %v", n)
	}
}

// A link is refused with a warning; the third mutes the sender.
func TestLinksWarnThenMute(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	joinRoom(ravi)
	for i := range linkStrikes - 1 {
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": fmt.Sprintf("see pics%d.com", i)})
		if e := ravi.expect("error"); e["error"] != errLink.Msg {
			t.Fatalf("link %d: %v", i, e)
		}
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "join t.me/pics"})
	if n := ravi.expect("notice"); n["code"] != "muted" {
		t.Fatalf("notice = %v", n)
	}
	ravi.expectError("FORBIDDEN")
}

// Other apps' names are hidden in the room and in private chats, until
// both people choose to get closer.
func TestAppNamesHiddenUntilClose(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	asha := h.join("asha")
	ravi.expect("presence")
	openDoor(ravi, asha)

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "add my insta"})
	if got := asha.expect("dm")["content"]; got != "add my [hidden]" {
		t.Fatalf("before close: %v", got)
	}
	ravi.expect("dm")
	getCloser(ravi, asha)

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "add my insta"})
	if got := asha.expect("dm")["content"]; got != "add my insta" {
		t.Fatalf("after close: %v", got)
	}
}

// A signed-in request from someone online is answered from the hub's live
// copy; once they leave, the table is read again.
func TestResumeUsesTheLiveCopyWhileOnline(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ctx := context.Background()
	// Write the table behind the hub's back: only Resume's source can tell.
	if err := h.users.UpdateCard(ctx, asha.id, user.Profile{About: "written to the table"}, nil); err != nil {
		t.Fatal(err)
	}
	u, err := h.auth.Resume(ctx, asha.token, auth.Origin{})
	if err != nil || u.Profile.About == "written to the table" {
		t.Fatalf("online: about = %q, %v; want the live copy", u.Profile.About, err)
	}
	if err := asha.conn.Close(); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if _, online := h.hub.OnlineUser(asha.id); !online {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if u, err := h.auth.Resume(ctx, asha.token, auth.Origin{}); err != nil || u.Profile.About != "written to the table" {
		t.Fatalf("offline: about = %q, %v; want the table's row", u.Profile.About, err)
	}
}

// The capacity monitor's counts follow what happens.
func TestCounts(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	h.join("ravi")
	joinRoom(asha)
	asha.send(map[string]any{"type": "chat", "room_id": 1, "content": "hi"})
	asha.expect("chat")
	c := h.hub.Counts()
	if c.Online != 2 || c.Connects != 2 || c.Lines != 1 || c.SlowDrops != 0 || c.StoreDrops != 0 {
		t.Fatalf("counts = %+v", c)
	}
}

// A burst past BurstLimiter is refused even under the per-minute limit,
// and hello tells the client the pace so it can hold lines back itself.
func TestBurstLimit(t *testing.T) {
	h := newHarness(t)
	h.hub.BurstLimiter = ratelimit.New(ratelimit.Config{Rate: 2, Window: time.Minute})
	ravi := h.join("ravi")
	joinRoom(ravi)
	for _, line := range []string{"first line", "second line"} {
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": line})
		ravi.expect("chat")
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "third line"})
	ravi.expectError("RATE_LIMITED")
	if pace := h.hub.paceView(); pace == nil || pace.Lines != 2 || pace.Seconds != 60 {
		t.Fatalf("pace = %+v", pace)
	}
}

func TestSpamMutesGrowLonger(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	var s spamStrikes
	var got []time.Duration
	for i := range 4 {
		s = s.next(t0.Add(time.Duration(i) * time.Hour))
		got = append(got, spamMutes[s.muteIndex()].length)
	}
	want := []time.Duration{spamMute, time.Hour, 24 * time.Hour, 24 * time.Hour}
	if !slices.Equal(got, want) {
		t.Fatalf("mutes = %v, want %v", got, want)
	}
	if s = s.next(t0.Add(3*time.Hour + spamMemory)); s.count != 1 {
		t.Errorf("a day without spam starts over: count = %d", s.count)
	}
}

// People on either side of a block never see each other's room lines,
// while everyone else does. On the shared sender this is the room log's
// skip list (docs/perf/design-room-log.md).
func TestBlockedPeopleDoNotSeeEachOthersRoomLines(t *testing.T) {
	h := newHarness(t)
	asha, ravi, mira := h.join("asha"), h.join("ravi"), h.join("mira")
	joinRoom(asha, ravi, mira)
	asha.send(map[string]any{"type": "block", "user_id": ravi.id})
	// Wait for this very notice, asha leaving ravi's view: an earlier one
	// (mira arriving) does not mean the block has happened.
	for {
		if ev := ravi.expect("presence"); ev["event"] == "leave" && ev["user_id"] == float64(asha.id) {
			break
		}
	}

	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "from ravi"})
	if ev := mira.expect("chat"); ev["content"] != "from ravi" {
		t.Fatalf("mira got %v", ev)
	}
	asha.send(map[string]any{"type": "chat", "room_id": 1, "content": "from asha"})
	if ev := mira.expect("chat"); ev["content"] != "from asha" {
		t.Fatalf("mira got %v", ev)
	}
	mira.send(map[string]any{"type": "chat", "room_id": 1, "content": "from mira"})
	// In order, each one's next line is mira's: the blocked line never came.
	for _, p := range []*peer{asha, ravi} {
		for {
			ev := p.expect("chat")
			if ev["content"] == "from mira" {
				break
			}
			if s := ev["content"]; s == "from ravi" || s == "from asha" {
				if uint64(ev["sender_id"].(float64)) != p.id {
					t.Fatalf("%v saw a blocked person's line: %v", p.id, ev)
				}
			}
		}
	}
}

// A guest who becomes a member is a member on everyone's list at once,
// without reconnecting.
func TestUpgradeShowsOnTheCardAtOnce(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	asha.expect("presence") // ravi arriving
	ctx := context.Background()
	u, ok := h.hub.OnlineUser(ravi.id)
	if !ok {
		t.Fatal("ravi is not online")
	}
	if _, err := h.auth.Upgrade(ctx, auth.IdentityOf(u), auth.Upgrade{Email: "ravi@example.com", Password: "hunter22!"}, auth.Origin{}); err != nil {
		t.Fatal(err)
	}
	ev := asha.expect("presence")
	if flags := ev["user"].(map[string]any)["flags"].(float64); int(flags)&cardMember == 0 {
		t.Fatalf("card after upgrade: %v", ev)
	}
}

// deleteInMemory switches accounts off in the test users and then ends
// them in the hub, as janitor.Accounts does with the database.
type deleteInMemory struct {
	users *usertest.Memory
	hub   *Hub
}

func (d deleteInMemory) Delete(_ context.Context, id uint64) error {
	now := time.Now()
	if err := d.users.SetDeleted(id, &now); err != nil {
		return err
	}
	d.hub.EndAccount(id)
	return nil
}

func (d deleteInMemory) Restore(_ context.Context, id uint64) error {
	return d.users.SetDeleted(id, nil)
}

// Deleting an account ends the live session: everyone sees them leave and
// the name is free at once, not after the rejoin grace (10 minutes here).
func TestDeletedAccountLeaves(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	asha.expect("presence") // ravi arriving
	u, _ := h.hub.OnlineUser(ravi.id)
	if err := h.auth.DeleteAccount(context.Background(), auth.IdentityOf(u), "RAVI"); err != nil {
		t.Fatal(err)
	}
	for {
		if ev := asha.expect("presence"); ev["event"] == "leave" && ev["user_id"] == float64(ravi.id) {
			break
		}
	}
	h.waitNameFree("ravi")
}

// An admin has no limits (user.Role.Unlimited): the owner answers many
// people at once. Four knocks pass where a guest's fourth is refused, and
// so does a burst of lines to the room far over the message limit.
func TestAnAdminHasNoLimits(t *testing.T) {
	h := newHarness(t)
	admin := h.joinStaff("boss", user.RoleAdmin)
	others := []*peer{h.join("b1"), h.join("b2"), h.join("b3"), h.join("b4")}
	for i, p := range others {
		admin.send(map[string]any{"type": "dm", "to": p.id, "content": "hi"})
		if got := p.expect("dm"); got["content"] != "hi" {
			t.Fatalf("knock %d from an admin = %v", i+1, got)
		}
	}
	lines := h.hub.Limiter.Config().Rate + 5
	for i := range lines {
		admin.send(map[string]any{"type": "chat", "room_id": 1, "content": fmt.Sprintf("notice %d", i)})
	}
	for i := range lines {
		if got := others[0].expect("chat"); got["content"] != fmt.Sprintf("notice %d", i) {
			t.Fatalf("room line %d of %d from an admin = %v", i+1, lines, got)
		}
	}
	// The same words many times are a notice, not spam, from an admin.
	for range 6 {
		admin.send(map[string]any{"type": "chat", "room_id": 1, "content": "the same notice"})
	}
	for i := range 6 {
		if got := others[0].expect("chat"); got["content"] != "the same notice" {
			t.Fatalf("repeated line %d from an admin = %v", i+1, got)
		}
	}
}

// The admin writes to people about reports and their accounts: the first
// line opens the chat at once, past a knock setting and a decline, and
// the person can answer straight away. Everyone still knocks on the admin.
func TestAnAdminNeedsNoKnock(t *testing.T) {
	h := newHarness(t)
	admin := h.joinStaff("boss", user.RoleAdmin)
	quiet := h.joinMember("quiet", user.Settings{KnocksFrom: user.KnocksNobody})
	guest := h.join("guest")

	admin.send(map[string]any{"type": "dm", "to": quiet.id, "content": "about your report"})
	if got := quiet.expect("dm"); got["knock"] == true || got["content"] != "about your report" {
		t.Fatalf("an admin's first line = %v, want a plain message", got)
	}
	quiet.expect("door")
	admin.expect("door")
	quiet.send(map[string]any{"type": "dm", "to": admin.id, "content": "thanks"})
	if got := admin.expect("dm"); got["knock"] == true || got["content"] != "thanks" {
		t.Fatalf("the answer to an admin = %v, want a plain message", got)
	}

	guest.send(map[string]any{"type": "dm", "to": admin.id, "content": "hello admin"})
	if got := admin.expect("dm"); got["knock"] != true {
		t.Fatalf("a guest's first line to an admin = %v, want a knock", got)
	}
}

// A moderator knocks like anyone else: only the admin opens chats.
func TestAModeratorStillKnocks(t *testing.T) {
	h := newHarness(t)
	mod := h.joinStaff("mod", user.RoleModerator)
	quiet := h.joinMember("quiet", user.Settings{KnocksFrom: user.KnocksNobody})
	open := h.join("open")
	mod.send(map[string]any{"type": "dm", "to": quiet.id, "content": "hi"})
	mod.expectError("FORBIDDEN")
	mod.send(map[string]any{"type": "dm", "to": open.id, "content": "hi"})
	if got := open.expect("dm"); got["knock"] != true {
		t.Fatalf("a moderator's first line = %v, want a knock", got)
	}
}

// A moderator keeps the limits: only the admin role is without them.
func TestAModeratorKeepsTheLimits(t *testing.T) {
	h := newHarness(t)
	mod := h.joinStaff("mod", user.RoleModerator)
	others := []*peer{h.join("c1"), h.join("c2"), h.join("c3"), h.join("c4")}
	for _, p := range others[:3] {
		mod.send(map[string]any{"type": "dm", "to": p.id, "content": "hi"})
		p.expect("dm")
	}
	mod.send(map[string]any{"type": "dm", "to": others[3].id, "content": "hi"})
	mod.expectError("RATE_LIMITED")
}
