package chat

import "testing"

func linkFrame(to *peer, step, signal string) map[string]any {
	f := map[string]any{"type": "link", "to": to.id, "call": step}
	if signal != "" {
		f["signal"] = signal
	}
	return f
}

// Direct mode goes on above the limit and off only under nine tenths of
// it, so a crowd at the limit does not flip every page back and forth.
func TestDirectModeAfter(t *testing.T) {
	cases := []struct {
		was           bool
		online, limit int
		want          bool
	}{
		{false, 5000, 0, false}, // no limit: never
		{true, 5000, 0, false},
		{false, 100, 100, false}, // at the limit is not over it
		{false, 101, 100, true},
		{true, 100, 100, true}, // stays on while near the limit
		{true, 90, 100, true},
		{true, 89, 100, false},
		{false, 95, 100, false}, // and does not come back on the way up
		{false, 2, 1, true},
		{true, 1, 1, true},
		{true, 0, 1, false},
	}
	for _, c := range cases {
		if got := directModeAfter(c.was, c.online, c.limit); got != c.want {
			t.Errorf("directModeAfter(%v, %d, %d) = %v, want %v", c.was, c.online, c.limit, got, c.want)
		}
	}
}

// Every page learns the mode: a newcomer from hello, the others from a
// frame at the moment it changes.
func TestDirectModeReachesEveryPage(t *testing.T) {
	h := newHarness(t)
	h.hub.DirectOver = 2
	asha, ravi := h.join("asha"), h.join("ravi")
	if hello := asha.reconnect(); hello["direct"] != nil {
		t.Fatalf("two online with a limit of 2: hello says direct %v", hello["direct"])
	}

	mina := h.join("mina")
	for _, p := range []*peer{asha, ravi} {
		if f := p.expect("direct"); f["on"] != true {
			t.Fatalf("person %d got %v; want direct on", p.id, f)
		}
	}
	if hello := mina.reconnect(); hello["direct"] != true {
		t.Fatalf("the third person's hello: direct = %v, want true", hello["direct"])
	}
}

// A link shows each side the other's address, so its steps pass under the
// calls' rule, and a new link only while the server is over its limit.
func TestLinkStepsPassOnlyWhenDirectAndClose(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)

	asha.send(linkFrame(ravi, "offer", "v=0 offer"))
	asha.expectError("UNSUPPORTED") // calls are off

	h.hub.CallICE = []ICEServer{{URLs: "stun:stun.example:3478"}}
	asha.send(linkFrame(ravi, "offer", "v=0 offer"))
	if e := asha.expect("error"); e["error"] != errNotCloser.Msg {
		t.Fatalf("a link before getting closer: %v", e)
	}

	getCloser(asha, ravi)
	asha.send(linkFrame(ravi, "offer", "v=0 offer"))
	if e := asha.expect("error"); e["error"] != errDirectOff.Msg || e["command"] != "link" {
		t.Fatalf("a link while the server has room: %v", e)
	}

	h.hub.mu.Lock()
	h.hub.direct = true
	h.hub.mu.Unlock()
	asha.send(linkFrame(ravi, "offer", "v=0 offer"))
	got := ravi.expect("link")
	if got["call"] != "offer" || got["signal"] != "v=0 offer" || uint64(got["from"].(float64)) != asha.id {
		t.Fatalf("ravi got %v; want asha's offer", got)
	}
	ravi.send(linkFrame(asha, "answer", "v=0 answer"))
	if got := asha.expect("link"); got["call"] != "answer" {
		t.Fatalf("asha got %v; want the answer", got)
	}

	// The mode goes off: no new link, but an end still closes the old one.
	h.hub.mu.Lock()
	h.hub.direct = false
	h.hub.mu.Unlock()
	asha.send(linkFrame(ravi, "ice", "candidate"))
	asha.expectError("UNSUPPORTED")
	asha.send(linkFrame(ravi, "end", ""))
	if got := ravi.expect("link"); got["call"] != "end" {
		t.Fatalf("ravi got %v; want end", got)
	}
}

// A step is checked at the door, like a call's.
func TestBadLinkStepsAreRefused(t *testing.T) {
	h := newHarness(t)
	h.hub.CallICE = []ICEServer{{URLs: "stun:stun.example:3478"}}
	asha, ravi := h.join("asha"), h.join("ravi")
	for _, f := range []map[string]any{
		linkFrame(ravi, "ring", "offer"),                 // a call's step, not a link's
		linkFrame(ravi, "offer", ""),                     // no signal
		linkFrame(ravi, "end", "extra"),                  // a signal where none belongs
		{"type": "link", "call": "offer", "signal": "x"}, // nobody named
	} {
		asha.send(f)
		asha.expectError("INVALID")
	}
}
