package chat

import (
	"bytes"
	"strings"
	"testing"
)

// FuzzParseCommand feeds the socket's only untrusted input, a client frame,
// through the parser. Whatever arrives, it must not panic, and a frame it
// accepts must carry the ids and body its command needs, because the hub
// trusts parsed commands without checking them again.
func FuzzParseCommand(f *testing.F) {
	for _, seed := range []string{
		`{"type":"join","room_id":1}`,
		`{"type":"leave","room_id":1}`,
		`{"type":"chat","room_id":1,"content":"hi"}`,
		`{"type":"chat","room_id":1,"media_id":7,"view_once":true}`,
		`{"type":"dm","to":2,"content":"hello","confirm":true}`,
		`{"type":"letter","to":2,"content":"dear you"}`,
		`{"type":"block","user_id":3}`,
		`{"type":"closer","user_id":3}`,
		`{"type":"decline"}`,
		`{"type":"chat","room_id":1,"view_once":true,"content":"x"}`,
		`{"type":"join","room_id":18446744073709551615}`,
		`{"type":"nothing like this"}`,
		`{}`,
	} {
		f.Add(wireCommand(f, seed))
	}
	for _, seed := range [][]byte{nil, {0x32, 0x02, 0xff, 0xfe}, {0x08, 0x80}, bytes.Repeat([]byte{0x0a, 0x7f}, 100)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		cmd, err := parseCommand(raw)
		if err != nil {
			if cmd != nil {
				t.Fatalf("error %v with a command %#v", err, cmd)
			}
			return
		}
		switch c := cmd.(type) {
		case joinCmd:
			nonZero(t, "room", c.room)
		case leaveCmd:
			nonZero(t, "room", c.room)
		case roomSendCmd:
			nonZero(t, "room", c.room)
			hasBody(t, c.content, c.mediaID, false)
			if c.mediaID != 0 && strings.TrimSpace(c.content) != "" {
				t.Fatalf("a room line with a GIF and words: %+v", c)
			}
		case dmCmd:
			nonZero(t, "to", c.to)
			hasBody(t, c.content, c.mediaID, c.once)
		case letterCmd:
			nonZero(t, "to", c.to)
			if strings.TrimSpace(c.content) == "" {
				t.Fatal("a letter without words was accepted")
			}
		case blockCmd:
			nonZero(t, "user", c.user)
		case unblockCmd:
			nonZero(t, "user", c.user)
		case closerCmd:
			nonZero(t, "user", c.user)
		case declineCmd:
			nonZero(t, "user", c.user)
		default:
			t.Fatalf("unknown command %T", cmd)
		}
	})
}

func nonZero(t *testing.T, field string, v uint64) {
	t.Helper()
	if v == 0 {
		t.Fatalf("accepted a command with %s 0", field)
	}
}

// hasBody is the rule every message obeys: some text or an image, and
// view-once only with an image.
func hasBody(t *testing.T, content string, mediaID uint64, once bool) {
	t.Helper()
	if strings.TrimSpace(content) == "" && mediaID == 0 {
		t.Fatal("accepted an empty message")
	}
	if once && mediaID == 0 {
		t.Fatal("accepted view-once without an image")
	}
}
