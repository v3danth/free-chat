package media

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

// processCPU is the CPU time the process has used, in and out of the
// kernel. The client is the same in every arm, so a difference between
// arms is the server's.
func processCPU(b *testing.B) int64 {
	b.Helper()
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		b.Fatal(err)
	}
	return ru.Utime.Nano() + ru.Stime.Nano()
}

// BenchmarkServeUnmarkedFile asks how a file that leaves the server as it
// is stored (a GIF, a voice note, an owner's own photo) should be sent:
// read whole into memory and written out, as before, or handed to the
// kernel from the open file (sendfile), which never copies it into the
// process. It is the whole request through net/http. Unlike a static
// file (BenchmarkServeStaticFile in internal/httpx), nothing here is in
// memory already: the old way pays an allocation the size of the file and
// a read on every request.
func BenchmarkServeUnmarkedFile(b *testing.B) {
	for _, size := range []int{30 << 10, 100 << 10, 500 << 10, 2 << 20} {
		body := make([]byte, size)
		for i := range body {
			body[i] = byte(i * 31)
		}
		path := filepath.Join(b.TempDir(), "file")
		if err := os.WriteFile(path, body, 0o600); err != nil {
			b.Fatal(err)
		}
		arms := map[string]http.HandlerFunc{
			"read-then-write": func(w http.ResponseWriter, _ *http.Request) {
				raw, err := os.ReadFile(path)
				if err != nil {
					http.Error(w, "read", http.StatusInternalServerError)
					return
				}
				writePrivate(w, Served{Body: raw, ContentType: "image/gif"})
			},
			"sendfile": func(w http.ResponseWriter, _ *http.Request) {
				f, err := os.Open(path)
				if err != nil {
					http.Error(w, "open", http.StatusInternalServerError)
					return
				}
				defer func() { _ = f.Close() }()
				st, err := f.Stat()
				if err != nil {
					http.Error(w, "stat", http.StatusInternalServerError)
					return
				}
				writePrivate(w, Served{File: f, Size: st.Size(), ContentType: "image/gif"})
			},
		}
		for _, name := range []string{"read-then-write", "sendfile"} {
			b.Run(fmt.Sprintf("%s/%s", name, strconv.Itoa(size>>10)+"KB"), func(b *testing.B) {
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
				request := []byte("GET /file HTTP/1.1\r\nHost: drift\r\n\r\n")

				b.SetBytes(int64(size))
				b.ReportAllocs()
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
