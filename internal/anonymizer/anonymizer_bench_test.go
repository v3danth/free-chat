package anonymizer

import (
	"fmt"
	"strings"
	"testing"
)

// IsAnonymous runs on every resumed request (HTTP and socket), against
// about 50,000 ranges in production.
func BenchmarkIsAnonymous(b *testing.B) {
	var sb strings.Builder
	for i := range 50000 {
		fmt.Fprintf(&sb, "%d.%d.%d.0/24\n", 11+i/65536%200, i/256%256, i%256)
	}
	r, err := ParseRanges(strings.NewReader(sb.String()))
	if err != nil {
		b.Fatal(err)
	}
	g := NewGuard("", nil)
	g.cur.Store(&lists{blocked: []Ranges{r, r, r}, exempt: []Ranges{r}})
	b.ReportAllocs()
	for b.Loop() {
		g.IsAnonymous("73.162.10.10")
	}
}

// BenchmarkParseRanges loads a list the size and shape of Apple's
// Private Relay file: 285,000 lines, mostly neighbours that merge into a
// few thousand ranges. The lists are loaded at start and again after
// every download, so what this allocates is a burst of garbage each time.
func BenchmarkParseRanges(b *testing.B) {
	var sb strings.Builder
	for i := range 285000 {
		fmt.Fprintf(&sb, "172.%d.%d.%d/31,GB,GB-EN,London,\n", 224+i/32768%8, i/128%256, i%128*2)
	}
	list := sb.String()
	b.ReportAllocs()
	b.SetBytes(int64(len(list)))
	for b.Loop() {
		if _, err := ParseRanges(strings.NewReader(list)); err != nil {
			b.Fatal(err)
		}
	}
}
