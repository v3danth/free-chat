package chat

import (
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/botclient"
)

// Every frame a client sends is parsed here first.
func BenchmarkParseCommand(b *testing.B) {
	frames := map[string][]byte{
		"chat":  wireCommand(b, `{"type":"chat","room_id":1,"content":"hey everyone, how is the night going?"}`),
		"dm":    wireCommand(b, `{"type":"dm","to":7123456789012,"content":"hi there"}`),
		"block": wireCommand(b, `{"type":"block","user_id":7123456789012}`),
	}
	for name, raw := range frames {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := parseCommand(raw); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// A call's setup is one ring with a 2-4 KB offer, one answer, and 5-20 ICE
// candidates each way, all parsed and re-encoded by the hub. These measure
// both halves for the largest (ring) and the most frequent (ice) step.
func BenchmarkCallSteps(b *testing.B) {
	offer := strings.Repeat("a=candidate:1 1 udp 2122260223 192.0.2.1 54321 typ host\r\n", 40) // ~3 KB
	frames := map[string][]byte{
		"ring": mustCommand(b, map[string]any{"type": "call", "to": uint64(7123456789012), "call": "ring", "signal": offer}),
		"ice": mustCommand(b, map[string]any{"type": "call", "to": uint64(7123456789012), "call": "ice",
			"signal": `{"candidate":"candidate:1 1 udp 2122260223 192.0.2.1 54321 typ host","sdpMid":"0","sdpMLineIndex":0}`}),
	}
	for name, raw := range frames {
		b.Run("parse/"+name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(raw)))
			for b.Loop() {
				if _, err := parseCommand(raw); err != nil {
					b.Fatal(err)
				}
			}
		})
		cmd, err := parseCommand(raw)
		if err != nil {
			b.Fatal(err)
		}
		c := cmd.(callCmd)
		b.Run("encode/"+name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = encode(callEvent{Type: "call", From: 42, Call: c.step, Signal: c.signal})
			}
		})
	}
}

// A "seen" is sent once per message the other person reads, so it is the
// most frequent new frame: parse plus encode must stay near a plain dm's.
func BenchmarkSeen(b *testing.B) {
	raw := wireCommand(b, `{"type":"seen","to":7123456789012,"message_id":7123456789099}`)
	b.Run("parse", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := parseCommand(raw); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("encode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = encode(seenEvent{Type: "seen", From: 42, MessageID: 7123456789099, Timestamp: 1796900000})
		}
	})
}

// mustCommand is a command's bytes, for words too awkward to spell as JSON.
func mustCommand(b *testing.B, command map[string]any) []byte {
	b.Helper()
	raw, err := botclient.Command(command)
	if err != nil {
		b.Fatal(err)
	}
	return raw
}
