package httpx

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/andybalholm/brotli"
)

// BenchmarkBrotliWindow compares compressing a web file with brotli's
// default window (4 MB, whatever the file's size) and with the window
// brotlied picks, the smallest that holds the file. Run:
//
//	go test ./internal/httpx -run xxx -bench BrotliWindow -benchmem
//
// The "bytes" figure is the compressed size: the same, or one byte more.
func BenchmarkBrotliWindow(b *testing.B) {
	for _, name := range []string{"../../web/style.css", "../../web/room/thread.js", "../../web/index.html"} {
		body, err := os.ReadFile(name)
		if err != nil {
			b.Fatalf("read %s: %v", name, err)
		}
		ways := []struct {
			name     string
			compress func() []byte
		}{
			{"default-window", func() []byte { return brotliedWith(body, brotli.WriterOptions{Quality: BrotliBest}) }},
			{"fitted-window", func() []byte { return brotlied(body, BrotliBest) }},
		}
		for _, way := range ways {
			b.Run(fmt.Sprintf("%s/%dKB/%s", way.name, len(body)>>10, shortName(name)), func(b *testing.B) {
				b.ReportAllocs()
				size := 0
				for b.Loop() {
					size = len(way.compress())
				}
				b.ReportMetric(float64(size), "bytes")
			})
		}
	}
}

func shortName(path string) string {
	return string(path[bytes.LastIndexByte([]byte(path), '/')+1:])
}

// The fitted window must cover every size up to brotli's largest, and the
// result must still be what a browser can read back.
func TestBrotliWindowFitsBody(t *testing.T) {
	for _, tc := range []struct{ size, want int }{
		{0, 10}, {1, 10}, {1008, 10}, {1009, 11}, {65520, 16}, {65521, 17}, {4 << 20, 23}, {64 << 20, 24},
	} {
		if got := brotliWindowBits(tc.size); got != tc.want {
			t.Errorf("brotliWindowBits(%d) = %d, want %d", tc.size, got, tc.want)
		}
	}
	body := bytes.Repeat([]byte("the quick brown fox jumps over the lazy dog. "), 3000)
	got, err := io.ReadAll(brotli.NewReader(bytes.NewReader(brotlied(body, BrotliBest))))
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("read back %d of %d bytes, err %v", len(got), len(body), err)
	}
}
