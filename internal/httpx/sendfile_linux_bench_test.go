//go:build linux

package httpx

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"golang.org/x/sys/unix"
)

// processCPU is the CPU time the process has used, in and out of the
// kernel. The client is the same in every arm, so a difference between
// arms is the server's.
func processCPU(b *testing.B) int64 {
	b.Helper()
	var ru unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &ru); err != nil {
		b.Fatal(err)
	}
	return ru.Utime.Nano() + ru.Stime.Nano()
}

// BenchmarkServeStaticFile asks whether a static file should leave the
// server through sendfile, which never copies it into the process, or from
// memory as today. BenchmarkSendPath (internal/fanout) says a bare
// sendfile is 30 to 40% cheaper from 16 KB up; this is the whole request
// through net/http, where a sendfile also needs its own open file (taken
// from a pool here) and a seek. 39 KB is the app's script, gzipped.
func BenchmarkServeStaticFile(b *testing.B) {
	for _, size := range []int{4 << 10, 16 << 10, 39 << 10, 140 << 10} {
		body := make([]byte, size)
		for i := range body {
			body[i] = byte(i * 31)
		}
		path := filepath.Join(b.TempDir(), "asset")
		if err := os.WriteFile(path, body, 0o600); err != nil {
			b.Fatal(err)
		}
		files := sync.Pool{New: func() any {
			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			return f
		}}
		length := strconv.Itoa(size)
		arms := map[string]http.HandlerFunc{
			"from-memory": func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/javascript")
				w.Header().Set("Content-Length", length)
				_, _ = w.Write(body)
			},
			"sendfile": func(w http.ResponseWriter, _ *http.Request) {
				f, _ := files.Get().(*os.File)
				if f == nil {
					http.Error(w, "no file", http.StatusInternalServerError)
					return
				}
				defer files.Put(f)
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					http.Error(w, "seek", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "text/javascript")
				w.Header().Set("Content-Length", length)
				_, _ = io.CopyN(w, f, int64(size))
			},
		}
		for _, name := range []string{"from-memory", "sendfile"} {
			b.Run(fmt.Sprintf("%s/%dB", name, size), func(b *testing.B) {
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					b.Fatal(err)
				}
				srv := &http.Server{Handler: arms[name]}
				go func() { _ = srv.Serve(ln) }()
				b.Cleanup(func() { _ = srv.Close() })

				conn, err := net.Dial("tcp", ln.Addr().String())
				if err != nil {
					b.Fatal(err)
				}
				b.Cleanup(func() { _ = conn.Close() })
				reader := bufio.NewReaderSize(conn, 64<<10)
				request := []byte("GET /asset HTTP/1.1\r\nHost: drift\r\n\r\n")

				b.SetBytes(int64(size))
				before := processCPU(b)
				for b.Loop() {
					if _, err := conn.Write(request); err != nil {
						b.Fatal(err)
					}
					resp, err := http.ReadResponse(reader, nil)
					if err != nil {
						b.Fatal(err)
					}
					if n, _ := io.Copy(io.Discard, resp.Body); n != int64(size) {
						b.Fatalf("read %d of %d bytes", n, size)
					}
				}
				b.ReportMetric(float64(processCPU(b)-before)/float64(b.N), "cpu-ns/request")
			})
		}
	}
}
