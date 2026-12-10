package chat

import (
	"testing"

	"github.com/v3danth/free-chat/internal/user"
)

func seenFrame(to *peer, id uint64) map[string]any {
	return map[string]any{"type": "seen", "to": to.id, "message_id": id}
}

// expectNoSeen waits for the next frame of typ and fails on any "seen"
// before it, as p.expect would skip one.
func expectNoSeen(p *peer, typ string) map[string]any {
	p.t.Helper()
	for {
		f := p.next(typ)
		switch f["type"] {
		case "seen":
			p.t.Fatalf("a seen reached %d while waiting for %q: %v", p.id, typ, f)
		case typ:
			return f
		}
	}
}

// A "seen" passes only between close people, never on a knock or an open
// chat that is not close, and it is dropped silently so the reader cannot
// tell why.
func TestSeenPassesOnlyBetweenClosePeople(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hi"})
	asha.expect("dm")
	ravi.expect("dm")
	asha.send(seenFrame(ravi, 1)) // on a knock
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hey"})
	expectNoSeen(ravi, "door")
	asha.expect("door")
	asha.send(seenFrame(ravi, 2)) // open, not close
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "you there?"})
	expectNoSeen(ravi, "dm")
	asha.expect("dm")

	getCloser(asha, ravi)
	asha.send(seenFrame(ravi, 3))
	got := ravi.expect("seen")
	if got["message_id"] != float64(3) || uint64(got["from"].(float64)) != asha.id {
		t.Fatalf("ravi got %v; want only the seen sent once close (3)", got)
	}
}

// Read receipts work both ways: with them off you send none and get none.
func TestReceiptsOffStopBothWays(t *testing.T) {
	h := newHarness(t)
	quiet := h.joinMember("quiet", user.Settings{NoReceipts: true})
	ravi := h.join("ravi")
	openDoor(ravi, quiet)
	getCloser(ravi, quiet)

	quiet.send(seenFrame(ravi, 5))
	ravi.send(seenFrame(quiet, 6))
	// A message after both: if either seen had passed, it would arrive first.
	ravi.send(map[string]any{"type": "dm", "to": quiet.id, "content": "still here"})
	if got := expectNoSeen(quiet, "dm"); got["content"] != "still here" {
		t.Fatalf("quiet got %v", got)
	}
	ravi.expect("dm")
	quiet.send(map[string]any{"type": "dm", "to": ravi.id, "content": "me too"})
	if got := expectNoSeen(ravi, "dm"); got["content"] != "me too" {
		t.Fatalf("ravi got %v; no seen should have reached him", got)
	}
}

// The switch reads the right way up, and PATCH /me flips the stored value.
func TestReadReceiptsSwitch(t *testing.T) {
	h := newHarness(t)
	ravi := h.joinMember("ravi", user.Settings{})
	if self := patchMe(t, h, ravi, `{"read_receipts":false}`); self["read_receipts"] != false {
		t.Fatalf("after turning off: %v", self["read_receipts"])
	}
	if self := patchMe(t, h, ravi, `{"read_receipts":true}`); self["read_receipts"] != true {
		t.Fatalf("after turning on: %v", self["read_receipts"])
	}
	if self := patchMe(t, h, ravi, `{"calls":false}`); self["calls"] != false || self["read_receipts"] != true {
		t.Fatalf("after turning calls off: %v", self)
	}
}
