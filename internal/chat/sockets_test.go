package chat

import (
	"net"
	"testing"

	"golang.org/x/sys/unix"
)

// acceptedSocket is the server's end of a loopback TCP connection, as the
// HTTP server would hand one to the upgrader.
func acceptedSocket(t *testing.T) *net.TCPConn {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	peer, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn.(*net.TCPConn)
}

func socketOption(t *testing.T, tcp *net.TCPConn, level, option int) int {
	t.Helper()
	raw, err := tcp.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var value int
	var getErr error
	if err := raw.Control(func(fd uintptr) { value, getErr = unix.GetsockoptInt(int(fd), level, option) }); err != nil || getErr != nil {
		t.Fatalf("read socket option: %v, %v", err, getErr)
	}
	return value
}

func TestSocketTuningReachesTheKernel(t *testing.T) {
	tcp := acceptedSocket(t)
	if socketOption(t, tcp, unix.SOL_SOCKET, unix.SO_KEEPALIVE) == 0 {
		t.Fatal("an accepted socket should start with keepalive on")
	}
	before := socketOption(t, tcp, unix.SOL_SOCKET, unix.SO_SNDBUF)
	if socketOption(t, tcp, unix.IPPROTO_TCP, unix.TCP_NODELAY) == 0 {
		t.Fatal("an accepted socket should start with Nagle off")
	}
	tuning := SocketTuning{SendBuffer: 32 << 10, RecvBuffer: 8 << 10, NotsentLowat: 16 << 10, NoKeepAlive: true, Nagle: true}
	if err := tuning.apply(tcp); err != nil {
		t.Fatal(err)
	}
	// Linux doubles the size asked for, to leave room for its own records.
	if got := socketOption(t, tcp, unix.SOL_SOCKET, unix.SO_SNDBUF); got < 32<<10 || got > 64<<10 || got == before {
		t.Errorf("send buffer is %d (was %d), want 32 KB to 64 KB", got, before)
	}
	if got := socketOption(t, tcp, unix.SOL_SOCKET, unix.SO_RCVBUF); got < 8<<10 || got > 16<<10 {
		t.Errorf("receive buffer is %d, want 8 KB to 16 KB", got)
	}
	if socketOption(t, tcp, unix.SOL_SOCKET, unix.SO_KEEPALIVE) != 0 {
		t.Error("keepalive is still on")
	}
	if socketOption(t, tcp, unix.IPPROTO_TCP, unix.TCP_NODELAY) != 0 {
		t.Error("Nagle is still off")
	}
	checkNotsentLowat(t, tcp, 16<<10)
}

func TestNoSocketTuningLeavesTheSocketAlone(t *testing.T) {
	tcp := acceptedSocket(t)
	before := socketOption(t, tcp, unix.SOL_SOCKET, unix.SO_SNDBUF)
	if err := (SocketTuning{}).apply(tcp); err != nil {
		t.Fatal(err)
	}
	if got := socketOption(t, tcp, unix.SOL_SOCKET, unix.SO_SNDBUF); got != before {
		t.Errorf("send buffer changed from %d to %d with no tuning asked for", before, got)
	}
	if socketOption(t, tcp, unix.SOL_SOCKET, unix.SO_KEEPALIVE) == 0 {
		t.Error("keepalive was turned off with no tuning asked for")
	}
	if socketOption(t, tcp, unix.IPPROTO_TCP, unix.TCP_NODELAY) == 0 {
		t.Error("Nagle was turned on with no tuning asked for")
	}
}
