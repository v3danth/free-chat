package config

import (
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
