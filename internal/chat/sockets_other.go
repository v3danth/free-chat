//go:build !linux

package chat

import "net"

// The limit on unsent bytes is tested and tuned on Linux only.
func setNotsentLowat(*net.TCPConn, int) error { return nil }
