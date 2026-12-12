//go:build !linux

package chat

import (
	"net"
	"testing"
)

func checkNotsentLowat(*testing.T, *net.TCPConn, int) {}
