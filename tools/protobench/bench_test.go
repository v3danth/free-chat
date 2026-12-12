package protobench

import (
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"github.com/v3danth/free-chat/tools/protobench/linepb"
)

// lines are the room lines of internal/filter's benchmark: plain English,
// one with punctuation, and Hindi.
var lines = []*linepb.RoomLine{
	{Id: 412345678901999, RoomId: 1, SenderId: 41234, Name: "night_owl", Content: "hey everyone, anyone else up this late? can't sleep again lol"},
	{Id: 412345678902017, RoomId: 7, SenderId: 9120, Name: "ravi", Content: `she said "no way" & left <3`, Filtered: true},
	{Id: 412345678902101, RoomId: 1, SenderId: 77001, Name: "meera", Content: "हाय सब लोग, कैसे हो? कोई बात करना चाहता है?"},
}

var sink []byte

// jsonArray is the room line as the server sends it today, written through
// encoding/json. The server now writes the same bytes by hand
// (chat.roomLineFrame, benchmarked in internal/chat).
func jsonArray(l *linepb.RoomLine) []byte {
	fields := []any{"c", l.Id, l.RoomId, l.SenderId, l.Name, l.Content}
	if l.Filtered {
		fields = append(fields, nil, true)
	}
	data, _ := json.Marshal(fields)
	return data
}

// handProto writes the same bytes proto.Marshal does, field by field, with
// no reflection: the best protobuf can do.
func handProto(buf []byte, l *linepb.RoomLine) []byte {
	buf = protowire.AppendVarint(protowire.AppendTag(buf, 1, protowire.VarintType), l.Id)
	buf = protowire.AppendVarint(protowire.AppendTag(buf, 2, protowire.VarintType), l.RoomId)
	buf = protowire.AppendVarint(protowire.AppendTag(buf, 3, protowire.VarintType), l.SenderId)
	buf = protowire.AppendString(protowire.AppendTag(buf, 4, protowire.BytesType), l.Name)
	if l.Content != "" {
		buf = protowire.AppendString(protowire.AppendTag(buf, 5, protowire.BytesType), l.Content)
	}
	if l.Filtered {
		buf = protowire.AppendVarint(protowire.AppendTag(buf, 6, protowire.VarintType), 1)
	}
	if l.Call != "" {
		buf = protowire.AppendString(protowire.AppendTag(buf, 7, protowire.BytesType), l.Call)
	}
	return buf
}

func TestHandProtoMatchesTheLibrary(t *testing.T) {
	for _, l := range lines {
		want, err := proto.MarshalOptions{Deterministic: true}.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		if got := handProto(nil, l); string(got) != string(want) {
			t.Errorf("hand-written bytes differ for %q\n got %x\nwant %x", l.Name, got, want)
		}
	}
}

// TestWireSizes prints what each form costs on the wire.
func TestWireSizes(t *testing.T) {
	for _, l := range lines {
		t.Logf("%-10s text %3d bytes: JSON %3d, protobuf %3d", l.Name, len(l.Content), len(jsonArray(l)), len(handProto(nil, l)))
	}
}

func BenchmarkEncodeRoomLine(b *testing.B) {
	b.Run("json-library", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			sink = jsonArray(lines[i%len(lines)])
		}
	})
	b.Run("protobuf-library", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			sink, _ = proto.Marshal(lines[i%len(lines)])
		}
	})
	b.Run("protobuf-library-reused-buffer", func(b *testing.B) {
		b.ReportAllocs()
		buf := make([]byte, 0, 256)
		for i := 0; b.Loop(); i++ {
			buf, _ = proto.MarshalOptions{}.MarshalAppend(buf[:0], lines[i%len(lines)])
		}
		sink = buf
	})
	// One buffer for each message, as a frame that many sockets share needs.
	b.Run("protobuf-by-hand", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			l := lines[i%len(lines)]
			sink = handProto(make([]byte, 0, 40+len(l.Name)+len(l.Content)), l)
		}
	})
}

type chatCommand struct {
	Type    string `json:"type"`
	RoomID  uint64 `json:"room_id"`
	Content string `json:"content"`
}

var (
	sinkRoom    uint64
	sinkContent string
)

func BenchmarkDecodeChatCommand(b *testing.B) {
	content := lines[0].Content
	asJSON, _ := json.Marshal(chatCommand{Type: "chat", RoomID: 1, Content: content})
	asProto, _ := proto.Marshal(&linepb.Chat{RoomId: 1, Content: content})
	b.Run("json-library", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var cmd chatCommand
			if err := json.Unmarshal(asJSON, &cmd); err != nil {
				b.Fatal(err)
			}
			sinkRoom, sinkContent = cmd.RoomID, cmd.Content
		}
	})
	b.Run("protobuf-library", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var cmd linepb.Chat
			if err := proto.Unmarshal(asProto, &cmd); err != nil {
				b.Fatal(err)
			}
			sinkRoom, sinkContent = cmd.RoomId, cmd.Content
		}
	})
	b.Run("protobuf-by-hand", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			room, text, ok := handChat(asProto)
			if !ok {
				b.Fatal("bad message")
			}
			sinkRoom, sinkContent = room, text
		}
	})
}

// handChat reads a Chat with no reflection.
func handChat(buf []byte) (room uint64, content string, ok bool) {
	for len(buf) > 0 {
		num, typ, n := protowire.ConsumeTag(buf)
		if n < 0 {
			return 0, "", false
		}
		buf = buf[n:]
		switch {
		case num == 1 && typ == protowire.VarintType:
			room, n = protowire.ConsumeVarint(buf)
		case num == 2 && typ == protowire.BytesType:
			var text []byte
			text, n = protowire.ConsumeBytes(buf)
			content = string(text)
		default:
			n = protowire.ConsumeFieldValue(num, typ, buf)
		}
		if n < 0 {
			return 0, "", false
		}
		buf = buf[n:]
	}
	return room, content, true
}
