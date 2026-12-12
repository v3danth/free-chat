package chat

import (
	"net"
	"testing"

	"golang.org/x/sys/unix"
)

func checkNotsentLowat(t *testing.T, tcp *net.TCPConn, want int) {
	t.Helper()
	if got := socketOption(t, tcp, unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT); got != want {
		t.Errorf("unsent limit is %d, want %d", got, want)
	}
}
