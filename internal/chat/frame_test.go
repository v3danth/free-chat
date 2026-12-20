package chat

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/v3danth/free-chat/internal/botclient"
)

// decodeFrame reads a frame as the tests check it: an object with the
// names SPEC.md gives (botclient.Frames made it from the wire's bytes).
func decodeFrame(raw []byte) (map[string]any, error) {
	var f map[string]any
	err := json.Unmarshal(raw, &f)
	return f, err
}

// decodeBatchOfOne reads bytes that must hold exactly one frame, as a
// test client sees its object.
func decodeBatchOfOne(t testing.TB, batch []byte) map[string]any {
	t.Helper()
	frames, err := botclient.Frames(batch)
	if err != nil || len(frames) != 1 {
		t.Fatalf("batch of one: %d frames, err %v", len(frames), err)
	}
	f, err := decodeFrame(frames[0])
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// wantFrame checks that frame reads as the object wantJSON spells out.
func wantFrame(t *testing.T, frame []byte, wantJSON string) {
	t.Helper()
	var want map[string]any
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Fatalf("want %s: %v", wantJSON, err)
	}
	if got := decodeBatchOfOne(t, frame); !reflect.DeepEqual(got, want) {
		t.Errorf("frame reads as\n got %v\nwant %v", got, want)
	}
}

// wireCommand is the bytes a client sends for the command spelt as JSON,
// so a test reads as SPEC.md does.
func wireCommand(t testing.TB, commandJSON string) []byte {
	t.Helper()
	var command map[string]any
	if err := json.Unmarshal([]byte(commandJSON), &command); err != nil {
		t.Fatalf("command %s: %v", commandJSON, err)
	}
	raw, err := botclient.Command(command)
	if err != nil {
		t.Fatalf("command %s: %v", commandJSON, err)
	}
	return raw
}
