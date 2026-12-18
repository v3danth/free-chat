package logbatch

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// countingWriter records each write it gets, as a file would.
type countingWriter struct {
	mu     sync.Mutex
	writes int
	got    bytes.Buffer
}

func (c *countingWriter) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes++
	return c.got.Write(p)
}

func (c *countingWriter) snapshot() (int, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writes, c.got.String()
}

func TestLinesWaitThenGoOutInOneWrite(t *testing.T) {
	out := &countingWriter{}
	w := New(out, time.Hour)
	for i := range 10 {
		if _, err := fmt.Fprintf(w, "line %d\n", i); err != nil {
			t.Fatal(err)
		}
	}
	if writes, _ := out.snapshot(); writes != 0 {
		t.Fatalf("%d writes before the flush, want 0", writes)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	writes, got := out.snapshot()
	if writes != 1 || strings.Count(got, "\n") != 10 || !strings.HasSuffix(got, "line 9\n") {
		t.Fatalf("after Flush: %d writes, %q", writes, got)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if writes, _ := out.snapshot(); writes != 1 {
		t.Fatalf("an empty flush wrote: %d writes", writes)
	}
}

func TestTheTimerFlushes(t *testing.T) {
	out := &countingWriter{}
	w := New(out, 5*time.Millisecond)
	for round := range 2 { // the second round proves the timer is set again
		if _, err := io.WriteString(w, "hello\n"); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for {
			if _, got := out.snapshot(); strings.Count(got, "hello\n") == round+1 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("round %d: the line was not written by the timer", round)
			}
			time.Sleep(time.Millisecond)
		}
	}
}

func TestABurstFlushesBySizeAndLosesNothing(t *testing.T) {
	out := &countingWriter{}
	w := New(out, time.Hour)
	const writers, each = 8, 2000
	var wg sync.WaitGroup
	for g := range writers {
		wg.Go(func() {
			for i := range each {
				if _, err := fmt.Fprintf(w, "writer %d line %d of a burst of log lines\n", g, i); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if writes, _ := out.snapshot(); writes == 0 {
		t.Fatal("a burst past the size limit was not written before Flush")
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	writes, got := out.snapshot()
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != writers*each {
		t.Fatalf("%d lines written, want %d", len(lines), writers*each)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "writer ") || !strings.HasSuffix(line, "log lines") {
			t.Fatalf("a line was cut or mixed: %q", line)
		}
	}
	if writes >= writers*each/10 {
		t.Fatalf("%d writes for %d lines: lines were not batched", writes, writers*each)
	}
}

// queueWriter is the other way to log off the caller's path: every line
// is copied onto a channel and one goroutine writes them. It is here only
// to be measured against Writer (docs/perf/logging.md); it lost.
type queueWriter struct {
	lines chan []byte
	done  chan struct{}
}

func newQueueWriter(out io.Writer) *queueWriter {
	q := &queueWriter{lines: make(chan []byte, 4096), done: make(chan struct{})}
	go func() {
		defer close(q.done)
		batch := make([]byte, 0, flushSize)
		for line := range q.lines {
			batch = append(batch[:0], line...)
			for more := true; more && len(batch) < flushSize; {
				select {
				case next, ok := <-q.lines:
					if !ok {
						more = false
						break
					}
					batch = append(batch, next...)
				default:
					more = false
				}
			}
			_, _ = out.Write(batch)
		}
	}()
	return q
}

func (q *queueWriter) Write(p []byte) (int, error) {
	q.lines <- bytes.Clone(p)
	return len(p), nil
}

func (q *queueWriter) stop() { close(q.lines); <-q.done }

// BenchmarkLogLine measures one slog line, written to a real file, each
// way the server could write it. Run with -cpu 1,8.
func BenchmarkLogLine(b *testing.B) {
	logFile := func(b *testing.B) *os.File {
		f, err := os.OpenFile(filepath.Join(b.TempDir(), "server.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { _ = f.Close() })
		return f
	}
	// The server's own format: slog's default handler, which writes
	// through the log package to whatever log.SetOutput names.
	logTo := func(b *testing.B, out io.Writer) {
		log.SetOutput(out)
		b.Cleanup(func() { log.SetOutput(os.Stderr) })
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				slog.Info("room joined", "room", 41, "members", 212, "user", 412345678901999)
			}
		})
	}
	b.Run("each line its own write", func(b *testing.B) { logTo(b, logFile(b)) })
	b.Run("batched", func(b *testing.B) {
		w := New(logFile(b), FlushEvery)
		logTo(b, w)
		if err := w.Flush(); err != nil {
			b.Fatal(err)
		}
	})
	b.Run("queue and a writer goroutine", func(b *testing.B) {
		q := newQueueWriter(logFile(b))
		logTo(b, q)
		q.stop()
	})
	b.Run("no output", func(b *testing.B) { logTo(b, io.Discard) })
}
