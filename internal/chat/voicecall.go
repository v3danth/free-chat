package chat

import (
	"log/slog"

	"github.com/v3danth/free-chat/internal/apperr"
)

// Voice calls are peer to peer: the browsers send the audio to each
// other, and the hub only passes the setup steps between two people who
// both chose to get closer. It reads none of them and keeps no call state;
// leaving, blocking or going away already reach both pages, which hang up.

// callSteps are the steps a page may send, and whether each one must carry
// a browser signal (an offer, an answer or an ICE candidate).
var callSteps = map[string]bool{
	"ring":    true,  // the caller's offer
	"answer":  true,  // the callee's answer
	"ice":     true,  // one network candidate, either side
	"decline": false, // the callee said no
	// One ICE restart when the first try does not connect: browsers on the
	// same Wi-Fi share their address under a .local name, and the first
	// look-up of a new name often fails (seen: the first call always
	// failed, later ones worked).
	"retry":    false, // the callee asks the caller to restart
	"restart":  true,  // the caller's new offer
	"reanswer": true,  // the callee's answer to it
	"end":      false, // either side hung up, or the caller gave up
	// The outcome, so the log can count how often peer to peer connects
	// before a relay is chosen (docs/todo.md).
	"connected": false,
	"failed":    false,
}

// maxSignalBytes bounds one step. A voice-only offer is 2-4 KB; a frame
// is capped at 16 KB anyway.
const maxSignalBytes = 8 << 10

var (
	errCallsOff  = apperr.New(apperr.Unsupported, "voice calls are not on")
	errCallStep  = apperr.New(apperr.Invalid, "unknown call step")
	errSignal    = apperr.New(apperr.Invalid, "a call step is missing its signal or is too long")
	errNotCloser = apperr.New(apperr.Forbidden, "calls open once you both choose to get closer")
	errNoCalls   = apperr.New(apperr.Forbidden, "they do not take calls")
	errMyCalls   = apperr.New(apperr.Forbidden, "turn on voice calls on your card to call")
)

// ICEServer is one entry of the page's RTCPeerConnection iceServers:
// a STUN server, or a TURN relay with its sign-in.
type ICEServer struct {
	URLs       string `json:"urls"`
	Username   string `json:"username,omitempty"`
	Credential string `json:"credential,omitempty"`
}

type callCmd struct {
	to     uint64
	step   string
	signal string
}

func (callCmd) isCommand() {}

func parseCall(in inbound) (command, error) {
	needsSignal, ok := callSteps[in.Call]
	switch {
	case in.To == 0:
		return nil, errTarget
	case !ok:
		return nil, errCallStep
	case needsSignal != (in.Signal != ""), len(in.Signal) > maxSignalBytes:
		return nil, errSignal
	}
	return callCmd{to: in.To, step: in.Call, signal: in.Signal}, nil
}

type callEvent struct {
	Type   string `json:"type"`
	From   uint64 `json:"from"`
	Call   string `json:"call"`
	Signal string `json:"signal,omitempty"`
}

// relayCall passes one call step from c to the person it names, if calls
// are on and the two are close in an open chat.
func (h *Hub) relayCall(c *Client, cmd callCmd) error {
	if len(h.CallICE) == 0 {
		return errCallsOff
	}
	if !h.CallStepLimiter.Allow(c.id()) || cmd.step == "ring" && !h.RingLimiter.Allow(c.id()) {
		return errRateLimited
	}
	h.mu.Lock()
	peer, d, err := h.openPeerLocked(c, cmd.to)
	switch {
	case err != nil:
	case !d.isClose():
		err = errNotCloser
	case cmd.step == "ring" && c.user.Settings.NoCalls:
		err = errMyCalls
	case cmd.step == "ring" && peer.user.Settings.NoCalls:
		err = errNoCalls
	}
	h.mu.Unlock()
	if err != nil {
		return err
	}
	if cmd.step == "connected" || cmd.step == "failed" {
		slog.Info("voice call", "result", cmd.step)
	}
	peer.deliver(encode(callEvent{Type: "call", From: c.id(), Call: cmd.step, Signal: cmd.signal}))
	return nil
}
