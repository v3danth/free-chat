//go:build !linux

package httpx

import "time"

// Holding a connection back until its request arrives is a Linux option.
func setDeferAccept(uintptr, time.Duration) error { return nil }
