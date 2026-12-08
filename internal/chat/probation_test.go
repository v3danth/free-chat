package chat

import (
	"context"
	"testing"
)

// A new account made on a network a ban came from lately cannot knock or
// send photos for its first ProbationFor; text in a chat someone opened
// for it still goes (finding F123).
func TestANewAccountFromAWatchedNetworkWaitsToKnockAndSendPhotos(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	h.hub.Watched = func(context.Context, []byte) bool { return true }
	fresh := h.join("fresh")

	fresh.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	if e := fresh.expect("error"); e["code"] != "FORBIDDEN" || e["error"] != errProbation.Error() {
		t.Fatalf("a knock on probation: %v", e)
	}
	asha.send(map[string]any{"type": "dm", "to": fresh.id, "content": "hi, new here?"})
	fresh.expect("dm")
	asha.expect("dm") // echo
	fresh.send(map[string]any{"type": "dm", "to": asha.id, "content": "yes"})
	if got := asha.expect("dm"); got["content"] != "yes" {
		t.Fatalf("a reply on probation: %v", got)
	}
	fresh.expect("dm") // echo
	asha.expect("door")
	fresh.expect("door")
	getCloser(asha, fresh)
	fresh.send(map[string]any{"type": "dm", "to": asha.id, "media_id": fresh.id})
	if e := fresh.expect("error"); e["error"] != errProbation.Error() {
		t.Fatalf("a photo on probation, in a close chat: %v", e)
	}
}

// An account from a network no ban came from waits for nothing.
func TestProbationEndsAndNeedsAWatchedNetwork(t *testing.T) {
	h := newHarness(t)
	lookups := 0
	h.hub.Watched = func(context.Context, []byte) bool { lookups++; return false }
	asha := h.join("asha")
	other := h.join("other")
	other.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	asha.expect("dm")
	if lookups == 0 {
		t.Fatal("a new account was not looked up")
	}
}
