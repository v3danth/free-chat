package config

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// setRequired sets the variables Load cannot start without, so a test
// can look at one setting on its own.
func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("SERVER_PORT", "8080")
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
}

// Only a visit of NAME_HOLD_AFTER holds a name (chat.Deps.NameHoldAfter).
// The bounds stop a typo from turning the hold off or making a moment's
// visit hold the name again.
func TestNameHoldAfter(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      time.Duration
		ok        bool
	}{
		{"unset is a minute", "", time.Minute, true},
		{"whole seconds", "90", 90 * time.Second, true},
		{"the shortest", "1", time.Second, true},
		{"the longest", "600", 10 * time.Minute, true},
		{"zero is refused", "0", 0, false},
		{"over ten minutes is refused", "601", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("NAME_HOLD_AFTER", tc.raw)
			cfg, err := Load()
			if !tc.ok {
				if err == nil || !strings.Contains(err.Error(), "NAME_HOLD_AFTER must be 1-600 seconds") {
					t.Fatalf("NAME_HOLD_AFTER=%s: err = %v, want the 1-600 seconds refusal", tc.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NAME_HOLD_AFTER=%s: %v", tc.raw, err)
			}
			if cfg.NameHoldAfter != tc.want {
				t.Fatalf("NAME_HOLD_AFTER=%s gave %v, want %v", tc.raw, cfg.NameHoldAfter, tc.want)
			}
		})
	}
}

// DELETED_ACCOUNT_DAYS is how long a deleted account waits for its owner
// before the janitor erases it. Unset is the owner's 365 days; 0 never
// erases it; the cap stops a typo from keeping deleted accounts for years.
func TestDeletedAccountDays(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      time.Duration
		ok        bool
	}{
		{"unset is a year", "", 365 * 24 * time.Hour, true},
		{"zero keeps them", "0", 0, true},
		{"whole days", "28", 28 * 24 * time.Hour, true},
		{"the longest", "365", 365 * 24 * time.Hour, true},
		{"over a year is refused", "366", 0, false},
		{"below zero is refused", "-1", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("DELETED_ACCOUNT_DAYS", tc.raw)
			cfg, err := Load()
			if !tc.ok {
				if err == nil || !strings.Contains(err.Error(), "DELETED_ACCOUNT_DAYS must be 0") {
					t.Fatalf("DELETED_ACCOUNT_DAYS=%s: err = %v, want the 0 or 1-365 refusal", tc.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("DELETED_ACCOUNT_DAYS=%s: %v", tc.raw, err)
			}
			if cfg.KeepDeleted != tc.want {
				t.Fatalf("DELETED_ACCOUNT_DAYS=%s gave %v, want %v", tc.raw, cfg.KeepDeleted, tc.want)
			}
		})
	}
}

func TestSignupsPerNetwork(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      int
		ok        bool
	}{
		{"unset is the live site's five", "", 5, true},
		{"a test server raises it", "200", 200, true},
		{"zero would lock everyone out", "0", 0, false},
		{"too many to be a limit", "10001", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("SIGNUPS_PER_NETWORK", tc.raw)
			cfg, err := Load()
			if !tc.ok {
				if err == nil || !strings.Contains(err.Error(), "SIGNUPS_PER_NETWORK must be 1-10000") {
					t.Fatalf("SIGNUPS_PER_NETWORK=%s: err = %v, want the 1-10000 refusal", tc.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("SIGNUPS_PER_NETWORK=%s: %v", tc.raw, err)
			}
			if cfg.NetworkSignups != tc.want {
				t.Fatalf("SIGNUPS_PER_NETWORK=%s gave %d, want %d", tc.raw, cfg.NetworkSignups, tc.want)
			}
		})
	}
}

// CALL_ICE_SERVERS lists several URLs in one variable; empty falls back to
// Cloudflare's STUN server.
func TestICEServers(t *testing.T) {
	for raw, want := range map[string][]string{
		"":                        {defaultICEServer},
		" stun:a:1 , turn:b:2 ,":  {"stun:a:1", "turn:b:2"},
		"turns:relay.example:443": {"turns:relay.example:443"},
	} {
		if got := iceServers(raw); !slices.Equal(got, want) {
			t.Errorf("iceServers(%q) = %v, want %v", raw, got, want)
		}
	}
}

// The message limits a server gets with nothing set. They were 12 a minute
// and 3 in 5 seconds, and a quick talker in two chats hit them in normal
// use; the owner asked for room (2026-12-12). Spam is held by the repeat
// and same-pitch mutes, not by a tight count.
func TestMessageLimitsLeaveRoomToTalk(t *testing.T) {
	setRequired(t)
	for _, key := range []string{"MESSAGE_RATE_LIMIT", "MESSAGE_RATE_WINDOW", "MESSAGE_BURST_LIMIT", "MESSAGE_BURST_WINDOW"} {
		t.Setenv(key, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MessageRateLimit != 60 || cfg.MessageRateWindow != time.Minute {
		t.Errorf("messages: %d in %v, want 60 in 1m0s", cfg.MessageRateLimit, cfg.MessageRateWindow)
	}
	if cfg.MessageBurstLimit != 8 || cfg.MessageBurstWindow != 5*time.Second {
		t.Errorf("burst: %d in %v, want 8 in 5s", cfg.MessageBurstLimit, cfg.MessageBurstWindow)
	}
}
