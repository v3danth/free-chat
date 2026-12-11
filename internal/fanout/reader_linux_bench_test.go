//go:build linux

package fanout

import (
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// counter is a ReadHandler that only counts and, when paced, tells its
// connection's writer the message arrived, so a benchmark measures the
// Reader, not the handler.
type counter struct {
	n       *atomic.Int64
	want    int64
	done    chan struct{}
	handled chan struct{} // nil unless paced
}

func (c counter) Message([]byte) {
	if c.handled != nil {
		c.handled <- struct{}{}
	}
	if c.n.Add(1) == c.want {
		close(c.done)
	}
}

func (counter) Closed() {}

// readerKinds are the two ways to read a connection that the benchmarks
// compare: "epoll" is the Reader; "goroutines" is what it replaces, a
// goroutine blocked in gorilla's ReadMessage on each connection.
var readerKinds = []struct {
	name  string
	start func(b *testing.B) (*server, func(*Conn, ReadHandler))
}{
	{"epoll", func(b *testing.B) (*server, func(*Conn, ReadHandler)) {
		srv, r := readerServer(b, ReaderOptions{MaxWaiting: 1 << 20})
		return srv, func(c *Conn, h ReadHandler) {
			if err := r.Add(c, h); err != nil {
				b.Fatal(err)
			}
		}
	}},
	{"goroutines", func(b *testing.B) (*server, func(*Conn, ReadHandler)) {
		srv := newServer(b, Options{Mode: Writes})
		srv.noReads.Store(true)
		return srv, func(c *Conn, h ReadHandler) {
			go func() {
				for {
					_, msg, err := c.ws.ReadMessage()
					if err != nil {
						return
					}
					h.Message(msg)
				}
			}()
		}
	}},
}

// BenchmarkReaderReads is the cost of one read that holds one small
// message, socket to handler, which is how chat lines arrive: each of 64
// clients writes a masked frame and waits until its handler has run.
func BenchmarkReaderReads(b *testing.B) {
	for _, kind := range readerKinds {
		b.Run(kind.name, func(b *testing.B) {
			srv, startReading := kind.start(b)
			benchmarkMessages(b, srv, startReading, 64, true)
		})
	}
}

// BenchmarkReaderLoneReads is BenchmarkReaderReads with one client, so
// every message wakes the loop by itself, as on a server of mostly idle
// sockets. With 64 clients a wake carries many messages and its fixed
// cost is averaged away.
func BenchmarkReaderLoneReads(b *testing.B) {
	for _, kind := range readerKinds {
		b.Run(kind.name, func(b *testing.B) {
			srv, startReading := kind.start(b)
			benchmarkMessages(b, srv, startReading, 1, true)
		})
	}
}

// BenchmarkReaderMessages is the cost of one message when clients flood:
// 64 of them write frames back to back, so one read holds many.
func BenchmarkReaderMessages(b *testing.B) {
	for _, kind := range readerKinds {
		b.Run(kind.name, func(b *testing.B) {
			srv, startReading := kind.start(b)
			benchmarkMessages(b, srv, startReading, 64, false)
		})
	}
}

// benchmarkMessages times b.N messages through conns connections read the
// way startReading sets up. Paced, a client sends its next message only after
// the handler got the last.
func benchmarkMessages(b *testing.B, srv *server, startReading func(*Conn, ReadHandler), conns int, paced bool) {
	var n atomic.Int64
	done := make(chan struct{})
	socks := make([]net.Conn, conns)
	handled := make([]chan struct{}, conns)
	for i := range conns {
		if paced {
			handled[i] = make(chan struct{}, 1)
		}
		ws, c := srv.dial(b, false)
		startReading(c, counter{n: &n, want: int64(b.N), done: done, handled: handled[i]})
		socks[i] = rawSocket(ws)
	}
	frame := clientFrame(opText, true, false, []byte(`{"type":"chat","room_id":1,"content":"hello there"}`), [4]byte{1, 2, 3, 4})
	b.ReportAllocs()
	b.ResetTimer()
	start := time.Now()
	var wg sync.WaitGroup
	for i, sock := range socks {
		count := b.N / conns
		if i < b.N%conns {
			count++
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range count {
				if _, err := sock.Write(frame); err != nil {
					b.Error(err)
					return
				}
				if paced {
					<-handled[i]
				}
			}
		}()
	}
	wg.Wait()
	select {
	case <-done:
	case <-time.After(time.Minute):
		b.Fatalf("handled %d of %d", n.Load(), b.N)
	}
	b.ReportMetric(float64(b.N)/time.Since(start).Seconds(), "msgs/s")
}
