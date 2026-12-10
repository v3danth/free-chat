package chat

import (
	"testing"

	"github.com/v3danth/free-chat/internal/user"
)

func callFrame(to *peer, step, signal string) map[string]any {
	f := map[string]any{"type": "call", "to": to.id, "call": step}
	if signal != "" {
		f["signal"] = signal
	}
	return f
}

// Calls show each side the other's address, so the hub passes a call only
// when they are switched on, and only between two people in an open chat
// who both chose to get closer.
func TestCallsPassOnlyBetweenClosePeople(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)

	asha.send(callFrame(ravi, "ring", "offer"))
	asha.expectError("UNSUPPORTED")

	h.hub.CallICE = []ICEServer{{URLs: "stun:stun.example:3478"}}
	asha.send(callFrame(ravi, "ring", "offer"))
	if e := asha.expect("error"); e["error"] != errNotCloser.Msg {
		t.Fatalf("a call before getting closer: %v", e)
	}

	getCloser(asha, ravi)
	asha.send(callFrame(ravi, "ring", "v=0 offer"))
	got := ravi.expect("call")
	if got["call"] != "ring" || got["signal"] != "v=0 offer" || uint64(got["from"].(float64)) != asha.id {
		t.Fatalf("ravi got %v; want asha's ring with her offer", got)
	}
	ravi.send(callFrame(asha, "end", ""))
	if got := asha.expect("call"); got["call"] != "end" {
		t.Fatalf("asha got %v; want end", got)
	}
}

// A step is checked at the door: an unknown step, a ring with no offer, or
// an end that carries one never reaches the other side.
func TestBadCallStepsAreRefused(t *testing.T) {
	h := newHarness(t)
	h.hub.CallICE = []ICEServer{{URLs: "stun:stun.example:3478"}}
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	getCloser(asha, ravi)
	for _, f := range []map[string]any{
		callFrame(ravi, "video", "x"),
		callFrame(ravi, "ring", ""),
		callFrame(ravi, "end", "x"),
		{"type": "call", "call": "ring", "signal": "x"},
	} {
		asha.send(f)
		asha.expectError("INVALID")
	}
}

// The page shows a call button only when hello lists ICE servers.
func TestHelloListsICEServersOnlyWhenCallsAreOn(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	if hello := asha.reconnect(); hello["call_ice"] != nil {
		t.Fatalf("calls off, hello has call_ice %v", hello["call_ice"])
	}
	h.hub.CallICE = []ICEServer{{URLs: "stun:stun.example:3478"}}
	hello := asha.reconnect()
	ice, _ := hello["call_ice"].([]any)
	if len(ice) != 1 || ice[0].(map[string]any)["urls"] != "stun:stun.example:3478" {
		t.Fatalf("call_ice = %v", hello["call_ice"])
	}
}

// A person with calls off cannot be rung, and cannot ring anyone.
func TestCallsOffRefusesRings(t *testing.T) {
	h := newHarness(t)
	h.hub.CallICE = []ICEServer{{URLs: "stun:stun.example:3478"}}
	quiet := h.joinMember("quiet", user.Settings{NoCalls: true})
	ravi := h.join("ravi")
	openDoor(ravi, quiet)
	getCloser(ravi, quiet)
	ravi.send(callFrame(quiet, "ring", "offer"))
	if e := ravi.expect("error"); e["error"] != errNoCalls.Msg || e["command"] != "call" || uint64(e["to"].(float64)) != quiet.id {
		t.Fatalf("ringing someone with calls off: %v", e)
	}
	quiet.send(callFrame(ravi, "ring", "offer"))
	if e := quiet.expect("error"); e["error"] != errMyCalls.Msg {
		t.Fatalf("ringing with my own calls off: %v", e)
	}
}

// A phone's call setup is one ring and a burst of ICE candidates (an
// iPhone lists 15-25: Wi-Fi, mobile, IPv4 and IPv6), right after getting
// closer used some of the command allowance. Every one must arrive, or
// the call cannot connect (the owner's first calls always failed).
func TestCallSetupBurstIsNotRateLimited(t *testing.T) {
	h := newHarness(t)
	h.hub.CallICE = []ICEServer{{URLs: "stun:stun.example:3478"}}
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	getCloser(asha, ravi)
	asha.send(callFrame(ravi, "ring", "offer"))
	const candidates = 30
	for range candidates {
		asha.send(callFrame(ravi, "ice", `{"candidate":"c"}`))
	}
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "after the burst"})
	got := 0
	for {
		f := ravi.next("call steps")
		if f["type"] == "dm" {
			break
		}
		if f["type"] == "call" {
			got++
		}
	}
	if got != candidates+1 {
		t.Fatalf("ravi got %d call steps, want %d (ring and every candidate)", got, candidates+1)
	}
}

// Rings have their own small limit: calling back after a miss is fine,
// ringing someone over and over is not.
func TestRingsAreLimited(t *testing.T) {
	h := newHarness(t)
	h.hub.CallICE = []ICEServer{{URLs: "stun:stun.example:3478"}}
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	getCloser(asha, ravi)
	for range defaultRingRate.Rate {
		asha.send(callFrame(ravi, "ring", "offer"))
		ravi.expect("call")
	}
	asha.send(callFrame(ravi, "ring", "offer"))
	asha.expectError("RATE_LIMITED")
}
