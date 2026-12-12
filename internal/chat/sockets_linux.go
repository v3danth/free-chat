package chat

import (
	"net"

	"golang.org/x/sys/unix"
)

func setNotsentLowat(tcp *net.TCPConn, bytes int) error {
	raw, err := tcp.SyscallConn()
	if err != nil {
		return err
	}
	var setErr error
	if err := raw.Control(func(fd uintptr) {
		setErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT, bytes)
	}); err != nil {
		return err
	}
	return setErr
}
