package chat

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/user"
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
		{`{"type":"media","room_id":1,"media_id":9}`, roomSendCmd{room: 1, mediaID: 9}, nil},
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
		{`not json`, nil, errFrame},
	}
	for _, tt := range tests {
		got, err := parseCommand([]byte(tt.raw))
		if got != tt.want || err != tt.err {
			t.Errorf("parseCommand(%s) = (%#v, %v), want (%#v, %v)", tt.raw, got, err, tt.want, tt.err)
		}
	}
}

// TestCompactCard pins the short card form, which the web client reads
// back (web/core/cards.js): the fixed order, the flags, and empty fields at
// the end left off.
func TestCompactCard(t *testing.T) {
	full := user.Card{ID: 7, Kind: user.KindMember, Role: user.RoleModerator, Name: "Asha", Gender: user.GenderFemale,
		Age: 25, Tags: []string{"music"}, About: "hi", Location: "Pune", Country: "IN", HasPhoto: true,
		OnlineSince: 1700000000, KnocksFrom: user.KnocksMembers}
	want := `[7,"Asha","female",25,1700000000,7,["music"],"hi","Pune","IN","members"]`
	if got := string(compactCard(full)); got != want {
		t.Errorf("full card\n got %s\nwant %s", got, want)
	}

	plain := user.Card{ID: 8, Kind: user.KindGuest, Role: user.RoleUser, Name: "kit", Age: 30}
	if got, want := string(compactCard(plain)), `[8,"kit","",30,0,0]`; got != want {
		t.Errorf("plain card\n got %s\nwant %s", got, want)
	}

	admin := plain
	admin.Role, admin.Location = user.RoleAdmin, "Goa"
	if got, want := string(compactCard(admin)), `[8,"kit","",30,0,8,null,"","Goa"]`; got != want {
		t.Errorf("a field after empty ones keeps its place\n got %s\nwant %s", got, want)
	}

	city := plain
	city.City = "Mumbai"
	if got, want := string(compactCard(city)), `[8,"kit","",30,0,0,null,"","","","","Mumbai"]`; got != want {
		t.Errorf("the city comes last, after an empty knocks_from\n got %s\nwant %s", got, want)
	}

	if full, short := len(encode(full)), len(compactCard(full)); short*2 > full {
		t.Errorf("compact card is %d bytes, full %d; want under half", short, full)
	}
}

// TestRoomLineFrame pins the short room line, which the web client reads
// back (web/core/lines.js): the fixed order, and empty fields at the end
// left off.
func TestRoomLineFrame(t *testing.T) {
	text := chatEvent{Type: "chat", ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: "ravi", Content: "hi there", Timestamp: 1}
	if got, want := string(roomLineFrame(text)), `["c",412345678901999,1,41234,"ravi","hi there"]`; got != want {
		t.Errorf("text line\n got %s\nwant %s", got, want)
	}
	photo := text
	photo.Content, photo.Image, photo.Filtered = "", &imageView{MediaID: 9, URL: "/media/t/x/full"}, true
	if got, want := string(roomLineFrame(photo)), `["c",412345678901999,1,41234,"ravi","",{"media_id":9,"url":"/media/t/x/full"},true]`; got != want {
		t.Errorf("photo line\n got %s\nwant %s", got, want)
	}
	call := text
	call.Content, call.Call = "@any who is up?", callAny
	if got, want := string(roomLineFrame(call)), `["c",412345678901999,1,41234,"ravi","@any who is up?",null,false,"any"]`; got != want {
		t.Errorf("a marked line keeps the empty fields before its call\n got %s\nwant %s", got, want)
	}
	reply := text
	reply.ReplyTo = 412345678900001
	if got, want := string(roomLineFrame(reply)), `["c",412345678901999,1,41234,"ravi","hi there",null,false,"",412345678900001]`; got != want {
		t.Errorf("a reply keeps the empty fields before its number\n got %s\nwant %s", got, want)
	}
	if long, short := len(encode(text)), len(roomLineFrame(text)); short*10 > long*7 {
		t.Errorf("short line is %d bytes, the object %d; want at least 30%% less", short, long)
	}
}

// A refused join or leave names its command and room, so the page puts
// that room back and takes no other refusal for it; any other refusal
// names neither (review note 71, F128).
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
		if got := string(errorFrame(errRateLimited, tc.cmd, 0)); got != tc.want {
			t.Errorf("errorFrame for %T = %s, want %s", tc.cmd, got, tc.want)
		}
	}
}

// A sender who is going too fast is told how long to wait, rounded up
// to whole seconds, so the page can say when they may send again (F134).
func TestRateLimitedSaysHowLongToWait(t *testing.T) {
	got := string(errorFrame(errRateLimited, roomSendCmd{room: 7}, 41200*time.Millisecond))
	if want := `{"type":"error","error":"slow down, you are sending too fast","code":"RATE_LIMITED","retry_in":42}`; got != want {
		t.Fatalf("errorFrame = %s, want %s", got, want)
	}
}

// A GIF from the GIF library is flagged in the chat frame, so the page
// plays it openly; a gallery GIF is not (F134).
func TestImageViewFlagsLibraryGIFs(t *testing.T) {
	lib := imageOf(media.Attachment{ID: 1, Animated: true, Library: true}, "tk", false)
	own := imageOf(media.Attachment{ID: 2, Animated: true}, "tk", false)
	if !lib.Library || own.Library {
		t.Fatalf("library = %v, gallery = %v; want only the library GIF flagged", lib.Library, own.Library)
	}
	if got := string(encode(lib)); !strings.Contains(got, `"library":true`) {
		t.Fatalf("library GIF frame %s has no library flag", got)
	}
}

// marshalledRoomLine is roomLineFrame as it was written through
// json.Marshal: the reference the hand-written one must match byte for byte.
func marshalledRoomLine(ev chatEvent) []byte {
	fields := []any{"c", ev.ID, ev.RoomID, ev.SenderID, ev.Name, ev.Content, ev.Image, ev.Filtered}
	if ev.Call != "" || ev.ReplyTo != 0 {
		fields = append(fields, string(ev.Call))
	}
	if ev.ReplyTo != 0 {
		fields = append(fields, ev.ReplyTo)
	}
	last := len(fields)
	for last > 5 && isEmptyField(fields[last-1]) {
		last--
	}
	return encode(fields[:last])
}

var awkwardStrings = []string{
	"", "hi", `say "hi" \ back`, "tab\tnew\nline\rreturn", "bell\x07 null\x00 esc\x1b del\x7f", "\b\f",
	"<script>alert(1)</script> & more", "हाय सब लोग", "emoji \U0001F600 here", "line\u2028sep\u2029para",
	"bad \xff utf8 \xc3", "\xed\xa0\x80 surrogate", "mixed <\u2028\"\\>\xfe&", strings.Repeat("long ", 300),
}

func TestRoomLineFrameMatchesMarshal(t *testing.T) {
	image := &imageView{}
	for _, name := range awkwardStrings {
		for _, content := range awkwardStrings {
			for _, ev := range []chatEvent{
				{ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: name, Content: content},
				{ID: math.MaxUint64, RoomID: 0, SenderID: 7, Name: name, Content: content, Filtered: true},
				{ID: 1, RoomID: 2, SenderID: 3, Name: name, Content: content, Image: image},
				{ID: 1, RoomID: 2, SenderID: 3, Name: name, Content: content, Call: callAll},
				{ID: 1, RoomID: 2, SenderID: 3, Name: name, Content: content, Image: image, Filtered: true, Call: callAny},
				{ID: 9, RoomID: 2, SenderID: 3, Name: name, Content: content, ReplyTo: 4},
				{ID: math.MaxUint64, RoomID: 2, SenderID: 3, Name: name, Content: content, Call: callAny, ReplyTo: math.MaxUint64 - 1},
			} {
				if got, want := roomLineFrame(ev), marshalledRoomLine(ev); !bytes.Equal(got, want) {
					t.Fatalf("room line differs from json.Marshal\n got %s\nwant %s", got, want)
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

func FuzzAppendJSONString(f *testing.F) {
	for _, s := range awkwardStrings {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := appendJSONString(nil, s), encode(s); !bytes.Equal(got, want) {
			t.Fatalf("appendJSONString(%q) = %s, json.Marshal gives %s", s, got, want)
		}
	})
}

// A plain room line is built in one buffer (finding F157).
func TestRoomLineFrameAllocatesOnce(t *testing.T) {
	ev := chatEvent{ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: "ravi", Content: "hey everyone, anyone else up this late?"}
	if allocs := testing.AllocsPerRun(100, func() { roomLineFrame(ev) }); allocs != 1 {
		t.Fatalf("a plain room line takes %v allocations, want 1", allocs)
	}
}

// BenchmarkRoomLineFrame is the JSON side of the protobuf comparison in
// tools/protobench: the same three lines, written by hand as the server
// does, and through json.Marshal as it did.
func BenchmarkRoomLineFrame(b *testing.B) {
	lines := []chatEvent{
		{ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: "night_owl", Content: "hey everyone, anyone else up this late? can't sleep again lol"},
		{ID: 412345678902017, RoomID: 7, SenderID: 9120, Name: "ravi", Content: `she said "no way" & left <3`, Filtered: true},
		{ID: 412345678902101, RoomID: 1, SenderID: 77001, Name: "meera", Content: "हाय सब लोग, कैसे हो? कोई बात करना चाहता है?"},
	}
	for name, frame := range map[string]func(chatEvent) []byte{"json-by-hand": roomLineFrame, "json-library": marshalledRoomLine} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				frame(lines[i%len(lines)])
			}
		})
	}
}
