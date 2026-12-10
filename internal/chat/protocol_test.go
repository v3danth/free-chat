package chat

import (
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
		{`{"type":"media","room_id":1,"media_id":9}`, nil, errRoomText},
		{`{"type":"dm","to":5,"content":"hey"}`, dmCmd{to: 5, content: "hey"}, nil},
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
		{`{"type":"chat","room_id":1,"content":"look","media_id":9}`, nil, errRoomText},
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
