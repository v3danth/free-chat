package chat

import (
	"log/slog"

	"github.com/v3danth/free-chat/internal/apperr"
)

// Direct chats (docs/design-direct-chats.md): while more people are
// online than the owner's limit, two close people's pages may open a
// link to each other and send their private chat over it, so the server
// carries only the rooms. The hub's part is small: it says when the mode
// is on, and passes the link's setup steps. It never sees a direct
// message.

// linkSteps are the steps a page may send to set up a direct link, and
// whether each one must carry a browser signal.
var linkSteps = map[string]bool{
	"offer":  true,  // from the person with the lower id
	"answer": true,  // from the other
	"ice":    true,  // one network candidate, either side
	"end":    false, // either side closed the link
}

var errDirectOff = apperr.New(apperr.Unsupported, "direct chats are not on")

// defaultLinkStepRate matches a call's setup (an offer or answer and up to
// about 25 candidates), for a few chats linking at once when the mode
// turns on.
var defaultLinkStepRate = defaultCallStepRate

type linkCmd struct {
	to     uint64
	step   string
	signal string
}

func (linkCmd) isCommand() {}

// parseLink reads a link step. It rides in the same two fields as a call
// step, since both are a named step and a signal passed on unread.
func parseLink(in inbound) (command, error) {
	needsSignal, ok := linkSteps[in.Call]
	switch {
	case in.To == 0:
		return nil, errTarget
	case !ok:
		return nil, errCallStep
	case needsSignal != (in.Signal != ""), len(in.Signal) > maxSignalBytes:
		return nil, errSignal
	}
	return linkCmd{to: in.To, step: in.Call, signal: in.Signal}, nil
}

// relayLink passes one link step from c to the person it names, under the
// rule calls use (a link shows each side the other's address): calls on,
// an open chat, both close. A new link also needs direct mode; an end
// always passes, so a link made before the mode went off closes on both
// sides.
func (h *Hub) relayLink(c *Client, cmd linkCmd) error {
	if len(h.CallICE) == 0 {
		return errCallsOff
	}
	if !h.LinkStepLimiter.Allow(c.id()) {
		return errRateLimited
	}
	h.mu.Lock()
	peer, d, err := h.openPeerLocked(c, cmd.to)
	switch {
	case err != nil:
	case !d.isClose():
		err = errNotCloser
	case !h.direct && cmd.step != "end":
		err = errDirectOff
	}
	h.mu.Unlock()
	if err != nil {
		return err
	}
	peer.deliver(encode(callEvent{Type: "link", From: c.id(), Call: cmd.step, Signal: cmd.signal}))
	return nil
}

// directModeAfter is whether direct mode is on once online people are
// here, given whether it was on. It goes on above the limit and off only
// under nine tenths of it, so a crowd hovering at the limit does not flip
// every page back and forth. A limit of 0 means never.
func directModeAfter(on bool, online, limit int) bool {
	if limit <= 0 {
		return false
	}
	if on {
		return online*10 >= limit*9
	}
	return online > limit
}

type directModeEvent struct {
	Type string `json:"type"`
	On   bool   `json:"on"`
}

// noteOnlineLocked turns direct mode on or off as people come and go, and
// tells every page when it changes. newcomer is left out: its hello
// carries the mode, and hello must be the first frame it gets. The caller
// holds h.mu.
func (h *Hub) noteOnlineLocked(newcomer *Client) {
	on := directModeAfter(h.direct, len(h.clients), h.DirectOver)
	if on == h.direct {
		return
	}
	h.direct = on
	slog.Info("direct chats", "on", on, "online", len(h.clients))
	frame := encode(directModeEvent{Type: "direct", On: on})
	for _, c := range h.clients {
		if c != newcomer {
			c.deliver(frame)
		}
	}
}
