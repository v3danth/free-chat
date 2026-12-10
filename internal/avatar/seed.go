// Package avatar draws a masked animal face from a name. The same name
// always gives the same face: the name is normalized and seeds the
// numbers the face is picked from.
//
// The arithmetic matches the browser prototype bit for bit (32-bit integer
// math on UTF-16 code units), so a face never depends on where it is drawn.
package avatar

import (
	"math"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/v3danth/free-chat/internal/text"
)

// Normalize folds look-alike characters, case and spacing, so "Night_Owl "
// and "night_owl" are the same seed.
func Normalize(name string) string {
	return strings.ToLower(text.SingleSpaced(norm.NFKC.String(name)))
}

// mulberry32 is a tiny seeded generator of numbers in [0, 1).
func mulberry32(a uint32) func() float64 {
	return func() float64 {
		a += 0x6D2B79F5
		t := (a ^ a>>15) * (1 | a)
		t = (t + (t^t>>7)*(61|t)) ^ t
		return float64(t^t>>14) / 4294967296
	}
}

func pick[T any](v float64, items []T) T {
	return items[min(len(items)-1, int(math.Floor(v*float64(len(items)))))]
}

// jsRound is JavaScript's Math.round: halves round up, not away from zero.
func jsRound(x float64) int { return int(math.Floor(x + 0.5)) }
