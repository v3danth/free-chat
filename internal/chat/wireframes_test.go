package chat

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/wire"
)

// sampleFrames is one of each frame struct, some empty and some full, so
// every field goes over the wire at least once.
func sampleFrames() []any {
	email := "a@example.org"
	blank := ""
	card := user.Card{ID: 181234567890123, Kind: user.KindMember, Role: user.RoleModerator, Name: "Maya", Gender: "female",
		Age: 27, Tags: []string{"night owl", "chai"}, About: "hi", Location: "Pune", Country: "IN", HasPhoto: true,
		OnlineSince: 1797700000, KnocksFrom: user.KnocksMembers, City: "Pune",
		Word: "trans-woman", Orientation: []string{"lesbian", "queer"}, Flag: "trans"}
	shown := user.Revealed{Card: card, Photo: "/media/t/abc", PhotoID: 77}
	bare := user.Revealed{Card: user.Card{ID: 5, Kind: user.KindGuest, Role: user.RoleUser, Name: "bo", Age: 18}}
	image := &imageView{MediaID: 9, URL: "/media/t/x", ThumbURL: "/media/t/x?thumb", Animated: true, Library: true}
	voice := &imageView{MediaID: 10, URL: "/media/t/v", Voice: true, DurationMS: 4200, Once: true}
	return []any{
		helloEvent{Type: "hello", Wire: WireVersion, You: user.Self{Revealed: bare, KnocksFrom: user.KnocksAnyone}},
		helloEvent{Type: "hello", Wire: WireVersion,
			You:   user.Self{Revealed: shown, Email: &email, KnocksFrom: user.KnocksWomen, HideGender: true, HideCity: true, ReadReceipts: true, Calls: true, CityPicked: true, CityWas: "Goa", CityCountry: "IN"},
			Rooms: []roomView{{1, "Lounge"}, {2, "Night"}}, RateLimit: rateLimitView{Limit: 30, Window: 60, Remaining: 29, ResetIn: 12},
			Pace: &paceView{Lines: 5, Seconds: 10},
			Doors: []doorView{
				{With: 5, Open: true, ladderView: ladderView{AskedByMe: true, AskedByThem: true, Close: true}, Peer: &shown},
				{With: 6, KnockedByMe: true, Knock: &knockView{ID: 4, From: 6, Content: "hey", Timestamp: 1797700001}, Away: true},
				{With: 7},
			},
			Places: []roomView{{11, "Pune"}}, TagRooms: []roomView{{12, "chai"}}, In: []uint64{1, 11, 181234567890123}, FirstRoom: 11,
			LetterTo: []letterToView{{ID: 8, Name: "zed", Until: 1797790000}}, Busy: &busyView{PlaceID: 11, FromUTC: 16, ToUTC: 2},
			StaffReady: true, KeepDeletedDays: 365, CallICE: []ICEServer{{URLs: "stun:stun.example.org"}, {URLs: "turn:t.example.org", Username: "u", Credential: "c"}},
			Direct: true},
		helloEvent{Type: "hello", You: user.Self{Revealed: bare, Email: &blank}, Pace: &paceView{}, Busy: &busyView{}},
		roomsEvent{Type: "rooms"},
		roomsEvent{Type: "rooms", Rooms: []roomView{{1, "Lounge"}}},
		placesEvent{Type: "places", Places: []roomView{{11, "Pune"}}},
		placesEvent{Type: "places", TagRooms: []roomView{{12, "chai"}, {13, "tea"}}},
		dmEvent{Type: "dm", ID: 181234567890124, From: 5, To: 6, Content: "hello <b> \u2028 \"there\"", Timestamp: 1797700002},
		dmEvent{Type: "dm", ID: 181234567890125, From: 5, To: 6, Image: image, Timestamp: 1797700003, Knock: true, Filtered: true, ReplyTo: 181234567890124},
		dmEvent{Type: "dm", ID: 1, From: 5, To: 6, Image: voice},
		doorEvent{Type: "door", With: shown},
		doorEvent{Type: "door", With: bare},
		doorClosedEvent{Type: "door_closed", With: 5, Reason: "left"},
		doorClosedEvent{Type: "door_closed", With: 5, Reason: "declined", ByMe: true, LetterUntil: 1797790000},
		closerEvent{Type: "closer", With: 5},
		closerEvent{Type: "closer", With: 5, ladderView: ladderView{AskedByMe: true, AskedByThem: true, Close: true}, Peer: &shown},
		callEvent{Type: "call", From: 5, Call: "ring", Signal: `{"sdp":"v=0"}`},
		callEvent{Type: "link", From: 5, Call: "end"},
		directModeEvent{Type: "direct", On: true},
		directModeEvent{Type: "direct"},
		seenEvent{Type: "seen", From: 5, MessageID: 181234567890124, Timestamp: 1797700004},
		letterEvent{Type: "letter", ID: 3, Name: "zed", Content: "see you", SentAt: 1797700005},
		letterSentEvent{Type: "letter_sent", DeliverAt: 1797720000},
		viewedEvent{Type: "viewed", MessageID: 181234567890125, By: 6},
		viewedEvent{Type: "captured", MessageID: 181234567890125, By: 6},
		removedEvent{Type: "removed", MessageID: 181234567890124},
		noticeEvent{Type: "notice", Code: "MUTED", Text: "quiet for a while", Until: 1797700900},
		noticeEvent{Type: "notice", Code: "KICKED", Text: "bye"},
		errorEvent{Type: "error", Error: "internal server error", Code: "INTERNAL"},
		errorEvent{Type: "error", Error: "slow down", Code: "RATE_LIMITED", Command: "join", RoomID: 11, To: 5, RetryIn: 7},
	}
}

// What a reader builds from a frame in the socket's format must be what
// it built from the JSON the server sent before: the page's handlers
// were written against those objects and did not change.
func TestWireFramesReadBackAsTheirJSON(t *testing.T) {
	for _, v := range sampleFrames() {
		want := jsonObject(t, v)
		got := decodeBatchOfOne(t, encode(v))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%T:\n got %v\nwant %v", v, got, want)
		}
	}
}

// jsonObject is v as a JSON reader sees it, with the lists that
// encoding/json writes as null made empty: protobuf cannot tell the two
// apart, and the page treats them alike.
func jsonObject(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return emptyForNull(out).(map[string]any)
}

// nullLists are the fields encoding/json writes as null when the slice is nil.
var nullLists = map[string]bool{"rooms": true, "doors": true, "in": true, "tags": true, "places": true, "tag_rooms": true, "messages": true, "people": true}

func emptyForNull(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, inner := range v {
			if inner == nil && nullLists[k] {
				v[k] = []any{}
				continue
			}
			v[k] = emptyForNull(inner)
		}
	case []any:
		for k := range v {
			v[k] = emptyForNull(v[k])
		}
	}
	return v
}

// wireFixturePath is read by the page's own test
// (tools/e2e/unit/wire.test.mjs), so both readers are held to one file.
const wireFixturePath = "testdata/wire_frames.json"

// wireFixture is one frame as the server writes it, and what a reader
// must find in it.
type wireFixture struct {
	Hex   string         `json:"hex"`
	Frame map[string]any `json:"frame"`
}

// fixtureFrames is every frame the server writes: the ones built from a
// struct and the ones written by hand for speed.
func fixtureFrames() [][]byte {
	maya := compactCard(user.Card{ID: 181234567890123, Kind: user.KindMember, Role: user.RoleAdmin, Name: "Maya", Gender: "female",
		Age: 27, Tags: []string{"night owl", "chai"}, About: "hi", Location: "Pune", Country: "IN", HasPhoto: true,
		OnlineSince: 1797700000, KnocksFrom: user.KnocksMembers, City: "Pune",
		Word: "trans-woman", Orientation: []string{"lesbian", "queer"}, Flag: "trans"})
	bo := compactCard(user.Card{ID: 5, Kind: user.KindGuest, Role: user.RoleUser, Name: "bo", Age: 18})
	line := chatEvent{ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: "ravi", Content: "hi \"there\"   <b>"}
	gif := chatEvent{ID: 412345678902000, RoomID: 1, SenderID: 5, Name: "bo", Filtered: true, ReplyTo: 412345678901999,
		Image: &imageView{MediaID: 9, URL: "/media/t/x", ThumbURL: "/media/t/x?thumb", Animated: true, Library: true}}
	frames := [][]byte{
		roomLineFrame(line), roomLineFrame(gif),
		presenceFrame("join", 181234567890123, maya), presenceFrame("join", 5, bo), presenceFrame("leave", 5, nil),
		peopleFrame(nil), peopleFrame([][]byte{maya, bo}),
		historyFrame(1, nil), historyFrame(1, []chatEvent{line, gif}),
		roomPeopleFrame(7, nil), roomPeopleFrame(7, []uint64{1, 300, 181234567890123}),
		roomChangesFrame(7, []uint64{11}, nil), roomChangesFrame(7, nil, []uint64{10, 181234567890123}),
		awakeFrame,
	}
	for _, v := range sampleFrames() {
		frames = append(frames, encode(v))
	}
	return frames
}

// rawFrame is frame's fields as they are on the wire, before any reader
// reshapes them.
func rawFrame(t *testing.T, frame []byte) map[string]any {
	t.Helper()
	var read map[string]any
	err := wire.Each(frame, func(num int, _ uint64, body []byte) error {
		if read != nil {
			t.Fatalf("more than one frame in %x", frame)
		}
		decoded, ok, err := wire.DecodeFrame(num, body)
		if err == nil && !ok {
			t.Fatalf("frame number %d is not in the schema", num)
		}
		read = decoded
		return err
	})
	if err != nil || read == nil {
		t.Fatalf("frame %x: %v", frame, err)
	}
	// Through JSON, so numbers compare as the file's do.
	raw, err := json.Marshal(read)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The page has its own reader (web/core/proto.js). Both readers are
// checked against one file of the server's real bytes, so a change to a
// frame that only one side follows fails a test. After a wanted change:
//
//	UPDATE_WIRE_FIXTURE=1 go test ./internal/chat -run TestWireFixtureIsCurrent
func TestWireFixtureIsCurrent(t *testing.T) {
	var current []wireFixture
	for _, frame := range fixtureFrames() {
		current = append(current, wireFixture{Hex: hex.EncodeToString(frame), Frame: rawFrame(t, frame)})
	}
	if os.Getenv("UPDATE_WIRE_FIXTURE") != "" {
		raw, err := json.MarshalIndent(current, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wireFixturePath, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(wireFixturePath)
	if err != nil {
		t.Fatal(err)
	}
	var saved []wireFixture
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved) != len(current) {
		t.Fatalf("%s holds %d frames, the server writes %d: update it (see this test's comment)", wireFixturePath, len(saved), len(current))
	}
	for i := range current {
		if saved[i].Hex != current[i].Hex || !reflect.DeepEqual(saved[i].Frame, current[i].Frame) {
			t.Errorf("frame %d changed:\n file %s %v\n  now %s %v", i, saved[i].Hex, saved[i].Frame, current[i].Hex, current[i].Frame)
		}
	}
}
