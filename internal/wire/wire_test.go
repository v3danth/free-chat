package wire

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The proto file, the page's table and the page's reader are written
// from the schema. A schema change without `go generate ./internal/wire`
// would leave the page reading with old code.
func TestGeneratedFilesMatchTheSchema(t *testing.T) {
	for path, want := range map[string]string{
		"../../proto/drift.proto":       ProtoFile(),
		"../../web/core/wire_schema.js": SchemaJS(),
		"../../web/core/wire_reader.js": ReaderJS(),
	} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s is stale: run `go generate ./internal/wire`", path)
		}
	}
}

// Numbers are for ever, so two fields must never share one, and the
// frame list must be in number order with no gaps (FrameByNum indexes it).
func TestSchemaNumbersAreUnique(t *testing.T) {
	for _, msg := range Messages {
		nums, names := map[int]bool{}, map[string]bool{}
		for _, f := range msg.Fields {
			if f.Num < 1 || nums[f.Num] || names[f.Name] {
				t.Errorf("%s: field %d %q repeats a number or a name", msg.Name, f.Num, f.Name)
			}
			nums[f.Num], names[f.Name] = true, true
			if (f.Kind == Message) != (f.Msg != nil) {
				t.Errorf("%s.%s: a message field needs its message, and no other does", msg.Name, f.Name)
			}
		}
	}
	listed := map[*Msg]bool{}
	for _, msg := range Messages {
		listed[msg] = true
	}
	for k, f := range Frames {
		if f.Num != k+1 {
			t.Errorf("frame %q has number %d at place %d", f.Type, f.Num, k+1)
		}
		if !listed[f.Msg] {
			t.Errorf("frame %q uses a message that Messages does not list", f.Type)
		}
	}
}

type inner struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type outer struct {
	Type  string   `json:"type"`
	Rooms []inner  `json:"rooms"`
	Extra *inner   `json:"extra,omitempty"`
	In    []uint64 `json:"in"`
	Left  int64    `json:"left,omitempty"`
	Tags  []string `json:"tags"`
	Card  []byte   `json:"card,omitempty"`
}

var (
	innerMsg = &Msg{Name: "Inner", Fields: always(u(1, "id"), s(2, "name"))}
	outerMsg = &Msg{Name: "Outer", Fields: fields(
		always(list(m(1, "rooms", innerMsg))),
		opt(m(2, "extra", innerMsg)),
		always(list(u(3, "in"))),
		opt(i(4, "left")),
		always(list(s(5, "tags"))),
		opt(m(6, "card", innerMsg)),
	)}
)

// A struct written through its plan and read back must be the object
// encoding/json would have made, with empty lists for the lists JSON
// writes as null.
func TestPlanRoundTripMatchesJSON(t *testing.T) {
	plan, err := Bind(outerMsg, outer{})
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 300) // a nested message of more than 127 bytes
	card := AppendString(AppendUint(nil, 1, 9), 2, "raw")
	cases := []outer{
		{},
		{Rooms: []inner{{1, "a"}, {}, {3, long}}, Extra: &inner{}, In: []uint64{1, 300, 1 << 50}, Left: -5, Tags: []string{"", "b"}, Card: card},
		{Extra: &inner{7, long}, Left: 1 << 40},
	}
	for _, c := range cases {
		got, err := Decode(outerMsg, plan.Append(nil, reflect.ValueOf(c)))
		if err != nil {
			t.Fatal(err)
		}
		if c.Card != nil {
			if !reflect.DeepEqual(got["card"], map[string]any{"id": uint64(9), "name": "raw"}) {
				t.Errorf("raw card read back as %v", got["card"])
			}
			delete(got, "card")
			c.Card = nil
		}
		if want := viaJSON(t, c); !reflect.DeepEqual(normal(got), want) {
			t.Errorf("round trip:\n got %v\nwant %v", normal(got), want)
		}
	}
}

// viaJSON is v as encoding/json and a JSON reader make it, with the
// "type" word dropped (the frame number carries it) and null lists empty.
func viaJSON(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	delete(out, "type")
	for _, list := range []string{"rooms", "in", "tags"} {
		if out[list] == nil {
			out[list] = []any{}
		}
	}
	return out
}

// normal passes a decoded object through JSON, so its numbers compare as
// a JSON reader's do.
func normal(v any) any {
	raw, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(raw, &out)
	return out
}

func TestBindRefusesAMismatch(t *testing.T) {
	type extra struct {
		ID    uint64 `json:"id"`
		Name  string `json:"name"`
		Other string `json:"other"`
	}
	type missing struct {
		ID uint64 `json:"id"`
	}
	type wrongKind struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	for name, sample := range map[string]any{"a field the schema lacks": extra{}, "a schema field the struct lacks": missing{}, "the wrong kind": wrongKind{}} {
		if _, err := Bind(innerMsg, sample); err == nil {
			t.Errorf("%s: Bind accepted it", name)
		}
	}
	if _, err := Bind(innerMsg, extra{}, "other"); err != nil {
		t.Errorf("a skipped field: %v", err)
	}
}

func TestEncodeIsDecodesMirror(t *testing.T) {
	cmd := map[string]any{"type": "dm", "to": float64(1 << 50), "content": "hi", "confirm": true, "reply_to": uint64(7)}
	raw, err := Encode(Command, cmd)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(Command, raw)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"type": "dm", "to": uint64(1 << 50), "content": "hi", "confirm": true, "reply_to": uint64(7)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, err := Encode(Command, map[string]any{"nope": 1}); err == nil {
		t.Error("Encode took a field the schema lacks")
	}
}

func TestZigzagAndVarint(t *testing.T) {
	for _, n := range []int64{0, 1, -1, 63, -64, 1 << 40, -(1 << 40), 1<<63 - 1, -1 << 63} {
		raw := AppendInt(nil, 1, n)
		v, size := Varint(raw[1:])
		if size != len(raw)-1 || Zigzag(v) != n {
			t.Errorf("%d read back as %d", n, Zigzag(v))
		}
	}
	if _, size := Varint(bytes.Repeat([]byte{0xff}, 11)); size != 0 {
		t.Error("a varint past 64 bits was accepted")
	}
}

func TestMalformedBytesAreRefused(t *testing.T) {
	for name, raw := range map[string][]byte{
		"a tag cut short":             {0x80},
		"a length past the end":       {0x0a, 0x05, 'a'},
		"a varint cut short":          {0x08, 0x80},
		"a group, which nobody sends": {0x0b},
	} {
		if _, err := Decode(innerMsg, raw); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Text where a number belongs.
	if _, err := Decode(innerMsg, AppendString(nil, 1, "x")); err == nil {
		t.Error("text in a number field was accepted")
	}
	deep := []byte{}
	for range maxDepth + 2 {
		deep = AppendBytes(nil, 1, deep)
	}
	loop := &Msg{Name: "Loop"}
	loop.Fields = []Field{m(1, "next", loop)}
	if _, err := Decode(loop, deep); err == nil {
		t.Error("a message nested past the limit was accepted")
	}
}

// Whatever the bytes, the decoder returns: no panic, no endless loop.
func FuzzDecode(f *testing.F) {
	f.Add(AppendString(AppendUint(nil, 1, 5), 4, "name"))
	f.Add([]byte{0x0a, 0xff, 0xff, 0xff, 0xff, 0x0f})
	f.Fuzz(func(t *testing.T, raw []byte) {
		for _, msg := range []*Msg{Hello, Chat, Command, People} {
			_, _ = Decode(msg, raw)
		}
	})
}
