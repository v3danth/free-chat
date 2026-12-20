package chat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/wire"
)

func TestParseCommand(t *testing.T) {
	tests := []struct {
		raw  string
		want command
		err  error
	}{
		{`{"type":"join","room_id":1}`, joinCmd{room: 1}, nil},
		{`{"type":"leave","room_id":2}`, leaveCmd{room: 2}, nil},
		{`{"type":"chat","room_id":1,"content":"hi"}`, roomSendCmd{room: 1, content: "hi"}, nil},
		{`{"type":"chat","room_id":1,"media_id":9}`, roomSendCmd{room: 1, mediaID: 9}, nil},
		{`{"type":"chat","room_id":1,"media_id":9,"reply_to":7}`, roomSendCmd{room: 1, mediaID: 9, replyTo: 7}, nil},
		{`{"type":"dm","to":5,"content":"hey"}`, dmCmd{to: 5, content: "hey"}, nil},
		{`{"type":"chat","room_id":1,"content":"hi","reply_to":77}`, roomSendCmd{room: 1, content: "hi", replyTo: 77}, nil},
		{`{"type":"dm","to":5,"content":"hey","reply_to":77}`, dmCmd{to: 5, content: "hey", replyTo: 77}, nil},
		{`{"type":"block","user_id":5}`, blockCmd{user: 5}, nil},
		{`{"type":"unblock","user_id":5}`, unblockCmd{user: 5}, nil},
		{`{"type":"block","user_id":5,"undo":true}`, blockCmd{user: 5, undo: true}, nil},
		{`{"type":"unblock","user_id":5,"undo":true}`, unblockCmd{user: 5, undo: true}, nil},
		{`{"type":"unblock","undo":true}`, nil, errTarget},
		{`{"type":"chat","room_id":1,"content":"   "}`, nil, errEmpty},
		{`{"type":"dm","content":"hey"}`, nil, errTarget},
		{`{"type":"dm","to":5}`, nil, errEmpty},
		{`{"type":"dm","to":5,"media_id":9,"view_once":true}`, dmCmd{to: 5, mediaID: 9, once: true}, nil},
		{`{"type":"chat","room_id":1,"media_id":9,"view_once":true}`, nil, errRoomText},
		{`{"type":"chat","room_id":1,"content":"look","media_id":9}`, nil, errGIFAlone},
		{`{"type":"dm","to":5,"content":"hi","view_once":true}`, nil, errOnce},
		{`{"type":"join"}`, nil, errRoom},
		{`{"type":"block"}`, nil, errTarget},
		{`{"type":"dance","room_id":1}`, nil, errUnknown},
		// No client sends "tomorrow" since the Tonight design, so the server
		// no longer takes it (review note 68).
		{`{"type":"tomorrow","user_id":2}`, nil, errUnknown},
	}
	for _, tt := range tests {
		got, err := parseCommand(wireCommand(t, tt.raw))
		if got != tt.want || err != tt.err {
			t.Errorf("parseCommand(%s) = (%#v, %v), want (%#v, %v)", tt.raw, got, err, tt.want, tt.err)
		}
	}
}

// Bytes that are not a command are refused as a bad frame, and so is
// text that is not UTF-8: JSON could not carry it, and the filters and
// the database trust that it is.
func TestParseCommandRefusesBadBytes(t *testing.T) {
	chat := wireCommand(t, `{"type":"chat","room_id":1}`)
	for name, raw := range map[string][]byte{
		"a length that runs past the end": {0x32, 0x09, 'h', 'i'},
		"a number cut short":              {0x18, 0x80},
		"words that are not UTF-8":        wire.AppendString(chat, 6, "hi \xff there"),
		"a call step that is not UTF-8":   wire.AppendString(chat, 11, "\xc3\x28"),
	} {
		if cmd, err := parseCommand(raw); cmd != nil || err != errFrame {
			t.Errorf("%s: got (%#v, %v), want a bad frame", name, cmd, err)
		}
	}
	// A field from a newer page is skipped, not refused.
	newer := wire.AppendString(wireCommand(t, `{"type":"join","room_id":4}`), 99, "later")
	if cmd, err := parseCommand(newer); cmd != (joinCmd{room: 4}) || err != nil {
		t.Errorf("a command with an unknown field: (%#v, %v)", cmd, err)
	}
}

// cardObject reads a card's bytes back as its fields.
func cardObject(t *testing.T, card []byte) map[string]any {
	t.Helper()
	fields, err := wire.Decode(wire.Card, card)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(fields)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// TestCompactCard pins the card the people list carries, which the web
// client reads back (web/core/cards.js): the flags, and empty fields
// left out.
func TestCompactCard(t *testing.T) {
	full := user.Card{ID: 7, Kind: user.KindMember, Role: user.RoleModerator, Name: "Asha", Gender: user.GenderFemale,
		Age: 25, Tags: []string{"music"}, About: "hi", Location: "Pune", Country: "IN", HasPhoto: true,
		OnlineSince: 1700000000, KnocksFrom: user.KnocksMembers, City: "Pune"}
	kit := user.Card{ID: 8, Kind: user.KindGuest, Role: user.RoleUser, Name: "kit", Age: 30}
	admin := kit
	admin.Role, admin.Location = user.RoleAdmin, "Goa"
	for name, tc := range map[string]struct {
		card user.Card
		want string
	}{
		"every field": {full, `{"id":7,"name":"Asha","gender":"female","age":25,"online_since":1700000000,"flags":7,
			"tags":["music"],"about":"hi","location":"Pune","country":"IN","knocks_from":"members","city":"Pune"}`},
		"a guest with nothing else": {kit, `{"id":8,"name":"kit","age":30,"flags":0}`},
		"an admin with a place":     {admin, `{"id":8,"name":"kit","age":30,"flags":8,"location":"Goa"}`},
	} {
		var want map[string]any
		if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
			t.Fatal(err)
		}
		if got := cardObject(t, compactCard(tc.card)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", name, got, want)
		}
	}
	// Smaller than the JSON card it replaced, which was itself half the
	// size of the card with field names.
	asJSON, _ := json.Marshal(full)
	if short := len(compactCard(full)); short*2 > len(asJSON) {
		t.Errorf("the card is %d bytes, more than half of its %d as JSON", short, len(asJSON))
	}
}

// TestRoomLineFrame pins what a room line carries: no time (the id holds
// it) and no empty field.
func TestRoomLineFrame(t *testing.T) {
	text := chatEvent{Type: "chat", ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: "ravi", Content: "hi there", Timestamp: 1700000000}
	wantFrame(t, roomLineFrame(text), `{"type":"chat","id":412345678901999,"room_id":1,"sender_id":41234,"name":"ravi","content":"hi there"}`)
	photo := text
	photo.Content, photo.Image, photo.Filtered = "", &imageView{MediaID: 9, URL: "/media/t/x/full"}, true
	wantFrame(t, roomLineFrame(photo), `{"type":"chat","id":412345678901999,"room_id":1,"sender_id":41234,"name":"ravi","image":{"media_id":9,"url":"/media/t/x/full"},"filtered":true}`)
	call := text
	call.Content, call.Call = "@any who is up?", callAny
	wantFrame(t, roomLineFrame(call), `{"type":"chat","id":412345678901999,"room_id":1,"sender_id":41234,"name":"ravi","content":"@any who is up?","call":"any"}`)
	reply := text
	reply.ReplyTo = 412345678900001
	wantFrame(t, roomLineFrame(reply), `{"type":"chat","id":412345678901999,"room_id":1,"sender_id":41234,"name":"ravi","content":"hi there","reply_to":412345678900001}`)
	asJSON, _ := json.Marshal(text)
	if short := len(roomLineFrame(text)); short*2 > len(asJSON) {
		t.Errorf("a room line is %d bytes, more than half of its %d as a JSON object", short, len(asJSON))
	}
}

func TestErrorFrameNamesARefusedRoomStep(t *testing.T) {
	cases := []struct {
		cmd  command
		want string
	}{
		{joinCmd{room: 7}, `{"type":"error","error":"slow down, you are sending too fast","code":"RATE_LIMITED","command":"join","room_id":7}`},
		{leaveCmd{room: 9}, `{"type":"error","error":"slow down, you are sending too fast","code":"RATE_LIMITED","command":"leave","room_id":9}`},
		{roomSendCmd{room: 7}, `{"type":"error","error":"slow down, you are sending too fast","code":"RATE_LIMITED"}`},
		{nil, `{"type":"error","error":"slow down, you are sending too fast","code":"RATE_LIMITED"}`},
	}
	for _, tc := range cases {
		wantFrame(t, errorFrame(errRateLimited, tc.cmd, 0), tc.want)
	}
}

// A sender who is going too fast is told how long to wait, rounded up
// to whole seconds, so the page can say when they may send again (F134).
func TestRateLimitedSaysHowLongToWait(t *testing.T) {
	wantFrame(t, errorFrame(errRateLimited, roomSendCmd{room: 7}, 41200*time.Millisecond),
		`{"type":"error","error":"slow down, you are sending too fast","code":"RATE_LIMITED","retry_in":42}`)
}

// A GIF from the GIF library is flagged in the chat frame, so the page
// plays it openly; a gallery GIF is not (F134).
func TestImageViewFlagsLibraryGIFs(t *testing.T) {
	lib := imageOf(media.Attachment{ID: 1, Animated: true, Library: true}, "tk", false)
	own := imageOf(media.Attachment{ID: 2, Animated: true}, "tk", false)
	if !lib.Library || own.Library {
		t.Fatalf("library = %v, gallery = %v; want only the library GIF flagged", lib.Library, own.Library)
	}
	line := decodeBatchOfOne(t, roomLineFrame(chatEvent{ID: 5, RoomID: 1, SenderID: 2, Name: "ravi", Image: lib}))
	if image, _ := line["image"].(map[string]any); image["library"] != true {
		t.Fatalf("library GIF line %v has no library flag", line)
	}
}

// awkwardStrings are names and lines that have tripped encoders: empty,
// quotes, control bytes, other scripts, bytes that are not UTF-8, and
// one long enough that its length needs two bytes.
var awkwardStrings = []string{
	"", "hi", `say "hi" \ back`, "tab\tnew\nline\rreturn", "bell\x07 null\x00 esc\x1b del\x7f",
	"<script>alert(1)</script> & more", "\u0939\u093e\u092f \u0938\u092c", "line\u2028sep\u2029para",
	"bad \xff utf8 \xc3", strings.Repeat("long ", 300),
}

// The frames written by hand must be, byte for byte, what the schema's
// plan writes from the same struct: the plan is the reference every
// other reader and writer is held to (internal/wire).
func TestHandWrittenFramesMatchTheirPlans(t *testing.T) {
	images := []*imageView{nil, {}, {MediaID: 9, URL: "/media/t/x", ThumbURL: "/media/t/x?t", Once: true, Animated: true, Library: true, Voice: true, DurationMS: 900}}
	for _, name := range awkwardStrings {
		for _, content := range awkwardStrings {
			for _, image := range images {
				for _, ev := range []chatEvent{
					{ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: name, Content: content, Image: image},
					{ID: math.MaxUint64, RoomID: 0, SenderID: 7, Name: name, Content: content, Filtered: true, Image: image},
					{ID: 1, RoomID: 2, SenderID: 3, Name: name, Content: content, Image: image, Filtered: true, Call: callAny},
					{ID: 9, RoomID: 2, SenderID: 3, Name: name, Content: content, Call: callAll, ReplyTo: 4},
					{ID: math.MaxUint64, RoomID: 2, SenderID: 3, Name: name, Content: content, ReplyTo: math.MaxUint64 - 1},
				} {
					ev.Type, ev.Timestamp = "chat", 1797700000
					if got, want := roomLineFrame(ev), encode(ev); !bytes.Equal(got, want) {
						t.Fatalf("room line differs from its plan\n got %x\nwant %x", got, want)
					}
				}
			}
		}
	}
}

// A reply names an earlier message; anything else is sent as a plain line.
func TestAnsweredIDIsAnEarlierMessage(t *testing.T) {
	for _, tc := range []struct{ replyTo, id, want uint64 }{
		{0, 100, 0},
		{99, 100, 99},
		{100, 100, 0}, // itself
		{101, 100, 0}, // a message that does not exist yet
	} {
		if got := answeredID(tc.replyTo, tc.id); got != tc.want {
			t.Errorf("answeredID(%d, %d) = %d, want %d", tc.replyTo, tc.id, got, tc.want)
		}
	}
}

// A plain room line is built in one buffer (finding F157).
func TestRoomLineFrameAllocatesOnce(t *testing.T) {
	ev := chatEvent{ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: "ravi", Content: "hey everyone, anyone else up this late?"}
	if allocs := testing.AllocsPerRun(100, func() { roomLineFrame(ev) }); allocs != 1 {
		t.Fatalf("a plain room line takes %v allocations, want 1", allocs)
	}
}

// BenchmarkRoomLineFrame is one room line written for the whole room: by
// hand, as the server does, and through the schema's plan. As JSON by
// hand it was 178 ns and 197 bytes of buffer (2026-12-20, Apple M1).
func BenchmarkRoomLineFrame(b *testing.B) {
	lines := []chatEvent{
		{Type: "chat", ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: "night_owl", Content: "hey everyone, anyone else up this late? can't sleep again lol"},
		{Type: "chat", ID: 412345678902017, RoomID: 7, SenderID: 9120, Name: "ravi", Content: `she said "no way" & left <3`, Filtered: true},
		{Type: "chat", ID: 412345678902101, RoomID: 1, SenderID: 77001, Name: "meera", Content: "हाय सब लोग, कैसे हो? कोई बात करना चाहता है?"},
	}
	for name, frame := range map[string]func(chatEvent) []byte{"by-hand": roomLineFrame, "plan": func(ev chatEvent) []byte { return encode(ev) }} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				frame(lines[i%len(lines)])
			}
		})
	}
}

// benchCard is a newcomer's card as compactCard writes it.
var benchCard = compactCard(user.Card{ID: 181234567890123, Kind: user.KindGuest, Role: user.RoleUser, Name: "Nova_12", Gender: user.GenderFemale,
	Age: 25, OnlineSince: 1797700000, HasPhoto: true, Tags: []string{"music", "films"}, About: "here for a chat", Country: "IN"})

// benchHistory is a room's last 20 lines, as a join gets them.
func benchHistory() []chatEvent {
	lines := make([]chatEvent, 20)
	for i := range lines {
		lines[i] = chatEvent{Type: "chat", ID: 181234567890123 + uint64(i)*4096000, RoomID: 1, SenderID: 181234500000000 + uint64(i%7),
			Name: "Nova_12", Content: "anyone else up this late and bored out of their mind", Timestamp: 1797700000 + int64(i)}
	}
	lines[7].ReplyTo = lines[3].ID
	return lines
}

// BenchmarkPresenceFrame is one presence change as everyone online gets
// it: a join (the card) and a leave. A join storm sends one for each
// arrival, so this runs once per person who joins.
func BenchmarkPresenceFrame(b *testing.B) {
	b.Run("join", func(b *testing.B) {
		b.ReportAllocs()
		size := 0
		for b.Loop() {
			size = len(presenceFrame("join", 181234567890123, benchCard))
		}
		b.ReportMetric(float64(size), "bytes")
	})
	b.Run("leave", func(b *testing.B) {
		b.ReportAllocs()
		size := 0
		for b.Loop() {
			size = len(presenceFrame("leave", 181234567890123, nil))
		}
		b.ReportMetric(float64(size), "bytes")
	})
}

// BenchmarkHistoryFrame is the last 20 lines of a room, sent to each
// person for each room they join.
func BenchmarkHistoryFrame(b *testing.B) {
	lines := benchHistory()
	b.ReportAllocs()
	size := 0
	for b.Loop() {
		size = len(historyFrame(1, lines))
	}
	b.ReportMetric(float64(size), "bytes")
}

// A join and a card change carry the card; a leave carries only the id.
func TestPresenceFrameShapes(t *testing.T) {
	card := compactCard(user.Card{ID: 7, Name: "asha", Gender: user.GenderFemale, Age: 25, OnlineSince: 1797700000})
	joined := `{"type":"presence","event":"join","user_id":7,"user":{"id":7,"name":"asha","gender":"female","age":25,"online_since":1797700000,"flags":0}}`
	left := `{"type":"presence","event":"leave","user_id":7}`
	for _, tc := range []struct {
		event string
		card  []byte
		want  string
	}{
		{"join", card, joined},
		{"update", card, joined},
		{"leave", nil, left},
		{"leave", card, left},
	} {
		wantFrame(t, presenceFrame(tc.event, 7, tc.card), tc.want)
	}
}

// History is the live lines, oldest first, so one reader on the page
// serves both.
func TestHistoryFrameHoldsLiveLinesOldestFirst(t *testing.T) {
	lines := benchHistory()
	got := decodeBatchOfOne(t, historyFrame(9, lines))
	messages, _ := got["messages"].([]any)
	if got["type"] != "history" || got["room_id"] != float64(9) || len(messages) != len(lines) {
		t.Fatalf("history = %v room %v with %d lines, want history, 9, %d", got["type"], got["room_id"], len(messages), len(lines))
	}
	for i, m := range messages {
		if want := decodeBatchOfOne(t, roomLineFrame(lines[i])); !reflect.DeepEqual(m, want) {
			t.Errorf("line %d = %v, want %v", i, m, want)
		}
	}
	wantFrame(t, historyFrame(9, nil), `{"type":"history","room_id":9,"messages":[]}`)
}

// The page carries the same number in its own code (web/core/wire.js). A
// server ahead of it makes every open page load itself again at each
// connect, so the two must change together.
func TestWireVersionMatchesThePage(t *testing.T) {
	js, err := os.ReadFile("../../web/core/wire.js")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("export const WIRE = %d;", WireVersion)
	if !bytes.Contains(js, []byte(want)) {
		t.Fatalf("web/core/wire.js lacks %q: change WIRE there and WireVersion here together", want)
	}
}

// A page loaded before the socket format changed cannot read one frame
// of it. It is sent the one thing it can read, a notice to reload, and
// never joins: no hello, no place in the people list.
func TestAnOldPageIsToldToReload(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	current := asha.url + asha.token
	for name, addr := range map[string]string{
		"an older version":  strings.Replace(current, "wire="+wireVersionParam, "wire=2", 1),
		"no version at all": strings.Replace(current, "wire="+wireVersionParam+"&", "", 1),
	} {
		conn, _, err := gws.DefaultDialer.Dial(addr, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		kind, msg, err := conn.ReadMessage()
		if err != nil || kind != gws.TextMessage || !strings.Contains(string(msg), `"type":"notice"`) || !strings.Contains(string(msg), "Reload") {
			t.Fatalf("%s: got kind %d %q, err %v; want a JSON notice to reload", name, kind, msg, err)
		}
		if _, _, err := conn.ReadMessage(); err == nil {
			t.Fatalf("%s: the socket stayed open", name)
		}
		_ = conn.Close()
	}
}
