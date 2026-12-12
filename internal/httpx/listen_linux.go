package httpx

import (
	"time"

	"golang.org/x/sys/unix"
)

// The kernel counts the wait in whole seconds, at least one.
func setDeferAccept(fd uintptr, wait time.Duration) error {
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_DEFER_ACCEPT, max(1, int(wait/time.Second)))
}
