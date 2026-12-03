package mediapath

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestBlurVariant(t *testing.T) {
	if !slices.Contains(Variants, Blur) {
		t.Fatalf("Variants = %v, want Blur included", Variants)
	}
	if got := File(Blur, "abc123"); got != "blur/abc123.jpg" {
		t.Fatalf("File(Blur) = %q, want blur/abc123.jpg", got)
	}
	if got := File(Blur, AnimatedPrefix+"gifkey"); got != "blur/0gifkey.jpg" {
		t.Fatalf("File(Blur, animated) = %q, want blur/0gifkey.jpg", got)
	}
	if got := TicketURL("tok", Blur); got != "/media/t/tok/blur" {
		t.Fatalf("TicketURL(Blur) = %q, want /media/t/tok/blur", got)
	}
	if got := OwnURL(42, Blur); got != "/media/own/42/blur" {
		t.Fatalf("OwnURL(Blur) = %q, want /media/own/42/blur", got)
	}
}

// Property 5: Mediapath template holds for any non-empty key without a path separator.
func TestMediapathTemplateProperty(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 7))
	const alphabet = "abcdefghijklmnopqrstuvwxyz234567"
	for range 120 {
		n := 4 + rng.IntN(24)
		buf := make([]byte, n)
		for j := range n {
			buf[j] = alphabet[rng.IntN(len(alphabet))]
		}
		key := string(buf)
		for _, v := range Variants {
			want := string(v) + "/" + key + ".jpg"
			if got := File(v, key); got != want {
				t.Fatalf("File(%q, %q) = %q, want %q", v, key, got, want)
			}
		}
	}
}
