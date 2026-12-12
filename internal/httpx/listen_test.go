package httpx

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// TestListenServesWithAndWithoutDeferredAccept checks a request is answered
// through the listener either way: the option changes when the server is
// woken, never what it serves.
func TestListenServesWithAndWithoutDeferredAccept(t *testing.T) {
	for _, wait := range []time.Duration{0, 3 * time.Second} {
		ln, err := Listen(context.Background(), "127.0.0.1:0", wait)
		if err != nil {
			t.Fatalf("defer %v: %v", wait, err)
		}
		checkDeferAccept(t, ln.(*net.TCPListener), wait)
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "here") })}
		go func() { _ = srv.Serve(ln) }()
		t.Cleanup(func() { _ = srv.Close() })

		resp, err := http.Get("http://" + ln.Addr().String() + "/")
		if err != nil {
			t.Fatalf("defer %v: %v", wait, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(body) != "here" {
			t.Errorf("defer %v: body %q", wait, body)
		}
	}
}
