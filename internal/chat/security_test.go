package chat

import (
	"bytes"
	"testing"
	"time"
)

// Regression tests from the security review (November 2026). Tests that
// pin a bug not fixed yet are skipped with the reason; remove the skip
// together with the fix.

// Answering a knock opens the door, but the chat is not close yet, so the
// answer must not carry a photo: before the fix, the person knocked on
// could send an unasked-for image as their first reply.
func TestKnockAnswerCannotCarryAPhoto(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	asha.expect("dm")
	ravi.expect("dm") // echo

	asha.send(map[string]any{"type": "dm", "to": ravi.id, "media_id": asha.id})
	asha.expectError("FORBIDDEN")
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "media_id": asha.id, "view_once": true})
	asha.expectError("FORBIDDEN")

	// The refused photo did not open the door: a text answer still does.
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hi!"})
	if got := ravi.expect("dm"); got["image"] != nil || got["content"] != "hi!" {
		t.Fatalf("ravi got %v", got)
	}
	ravi.expect("door")
}

// The users table compares names by their folded key, which ignores
// accents as well as case. A guest named "René" therefore claims the name
// "rene" and revokes the session of the "rene" who is online or about to
// come back, so the hub must fold the same way, held names included
// (strings.EqualFold alone let the sign-up through).
func TestAccentVariantOfANameInUseIsTaken(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	rene := h.join("rene")
	if !h.hub.IsNameInUse("Ren\u00e9") {
		t.Fatal(`"René" must read as in use while "rene" is connected`)
	}
	h.drop(rene)
	if !h.hub.IsNameInUse("Ren\u00e9") {
		t.Fatal(`"René" must read as in use while "rene" may still come back`)
	}
}

// Names count as the same when they match ignoring case, accents and
// look-alike letters, the rule the users table applies, and as different
// otherwise.
func TestIsNameInUseMatchesLikeTheUsersTable(t *testing.T) {
	h := newHarness(t)
	h.join("sec2oju86")
	h.join("Zo\u00eb")
	h.join("Bill")
	tests := []struct {
		name   string
		online bool
	}{
		{"sec2oju86", true},
		{"SEC2OJU86", true},
		{"s\u00e9c2oju86", true},
		{"se\u0301c2oju86", true},
		{"\uff53ec2oju86", true}, // full-width s
		{"zoe", true},
		{"ZO\u00cb", true},
		{"sec2oju87", false},
		{"sec2oju8", false},
		{"\u0455ec2oju86", false}, // Cyrillic s: the users table keeps it apart too
		{"zoey", false},
		{"BiII", true}, // capital I's: the same strokes as "Bill"
		{"b.ill", true},
		{"Bi11", false}, // digits stay digits
		{"Will", false},
	}
	for _, tt := range tests {
		if got := h.hub.IsNameInUse(tt.name); got != tt.online {
			t.Errorf("IsNameInUse(%q) = %v, want %v", tt.name, got, tt.online)
		}
	}
}

// Bidi overrides and control bytes would let a message show text in an
// order it was not written in; they are dropped before anyone sees it.
func TestMessagesDropControlCharacters(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	ravi.send(map[string]any{"type": "join", "room_id": 1})
	ravi.expect("history")

	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "hi \u202etxt.exe\u0000"})
	if got := ravi.expect("chat"); got["content"] != "hi txt.exe" {
		t.Fatalf("content = %q", got["content"])
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "\u202e\u2066"})
	ravi.expectError("INVALID")
}

// Commands that reach another person without the message rate limit
// (closer, block and unblock) let one client flood a peer with frames and
// the database with writes, so they spend the command limit.
func TestPeerCommandsAreRateLimited(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello"})
	asha.expect("dm")
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hi"})
	ravi.expect("door")

	for range 200 {
		asha.send(map[string]any{"type": "closer", "user_id": ravi.id})
	}
	if err := ravi.conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	got := 0
	for {
		_, msg, err := ravi.conn.ReadMessage()
		if err != nil {
			break // the deadline: everything sent has arrived
		}
		got += bytes.Count(msg, []byte(`"type":"closer"`))
	}
	if got > 50 {
		t.Fatalf("ravi received %d closer frames from one sender", got)
	}
}
