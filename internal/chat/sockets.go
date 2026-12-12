package chat

import (
	"fmt"
	"net"
)

// SocketTuning asks the kernel to keep less for each chat socket than it
// does by default. A chat socket carries a few hundred bytes at a time, and
// with tens of thousands open, what the kernel holds for each adds up. Zero
// values leave the system's own choice (docs/perf/os-concepts-2026-12-12.md).
type SocketTuning struct {
	// SendBuffer and RecvBuffer are the kernel's buffers for one socket,
	// in bytes. Set, they also stop the kernel resizing that buffer.
	SendBuffer, RecvBuffer int
	// NotsentLowat is how many bytes the kernel may hold for a socket that
	// it has not yet sent (Linux). Past it a write is refused, so a slow
	// reader's backlog waits in Drift, where it is counted and capped.
	NotsentLowat int
	// NoKeepAlive turns the kernel's own dead-peer probes off. The sender
	// already pings every socket (pingPeriod) and drops one that is silent.
	NoKeepAlive bool
	// Nagle lets the kernel hold a small frame back while the one before it
	// is unanswered, and send the two as one packet. Go turns that off for
	// every socket; the sender already joins a pass's frames into one write.
	Nagle bool
}

// apply sets t on a socket just upgraded. A proxy's socket that is not TCP
// (a Unix socket) is left as it is.
func (t SocketTuning) apply(conn net.Conn) error {
	tcp, ok := conn.(*net.TCPConn)
	if !ok || t == (SocketTuning{}) {
		return nil
	}
	if t.SendBuffer > 0 {
		if err := tcp.SetWriteBuffer(t.SendBuffer); err != nil {
			return fmt.Errorf("send buffer: %w", err)
		}
	}
	if t.RecvBuffer > 0 {
		if err := tcp.SetReadBuffer(t.RecvBuffer); err != nil {
			return fmt.Errorf("receive buffer: %w", err)
		}
	}
	if t.NoKeepAlive {
		if err := tcp.SetKeepAlive(false); err != nil {
			return fmt.Errorf("keepalive: %w", err)
		}
	}
	if t.Nagle {
		if err := tcp.SetNoDelay(false); err != nil {
			return fmt.Errorf("nagle: %w", err)
		}
	}
	if t.NotsentLowat > 0 {
		if err := setNotsentLowat(tcp, t.NotsentLowat); err != nil {
			return fmt.Errorf("unsent limit: %w", err)
		}
	}
	return nil
}
