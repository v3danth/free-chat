package httpx

import (
	"context"
	"net"
	"syscall"
	"time"
)

// Listen opens the server's TCP listener. With deferAccept set, the kernel
// keeps a new connection to itself until the request arrives or that long
// has passed (Linux), so the server is woken once for a connection with
// work to do, not once to accept it and again to read it. A client that
// connects and says nothing costs no goroutine until the time is up.
func Listen(ctx context.Context, addr string, deferAccept time.Duration) (net.Listener, error) {
	cfg := net.ListenConfig{}
	if deferAccept > 0 {
		cfg.Control = func(_, _ string, c syscall.RawConn) error {
			var setErr error
			if err := c.Control(func(fd uintptr) { setErr = setDeferAccept(fd, deferAccept) }); err != nil {
				return err
			}
			return setErr
		}
	}
	return cfg.Listen(ctx, "tcp", addr)
}
