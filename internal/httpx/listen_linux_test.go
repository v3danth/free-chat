package httpx

import (
	"net"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The kernel rounds the wait up to its own retry steps, so a set option
// reads back as at least the seconds asked for.
func checkDeferAccept(t *testing.T, ln *net.TCPListener, want time.Duration) {
	t.Helper()
	raw, err := ln.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var got int
	var getErr error
	if err := raw.Control(func(fd uintptr) { got, getErr = unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_DEFER_ACCEPT) }); err != nil || getErr != nil {
		t.Fatalf("read the option: %v, %v", err, getErr)
	}
	if seconds := int(want / time.Second); (seconds == 0) != (got == 0) || got < seconds {
		t.Errorf("deferred accept is %d s, asked for %d s", got, seconds)
	}
}
