//go:build !linux

package fanout

import "errors"

func pinThread([]int) error { return errors.New("holding the sender to a core needs Linux") }
