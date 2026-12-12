//go:build !linux

package httpx

import (
	"net"
	"testing"
	"time"
)

func checkDeferAccept(*testing.T, *net.TCPListener, time.Duration) {}
