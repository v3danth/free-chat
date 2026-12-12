package fanout

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/unix"
)

// pinThread keeps the calling goroutine on one thread and that thread on
// the given cores, for good: the goroutine must not hand the thread back.
func pinThread(cores []int) error {
	runtime.LockOSThread()
	var set unix.CPUSet
	for _, core := range cores {
		set.Set(core)
	}
	if err := unix.SchedSetaffinity(0, &set); err != nil {
		return fmt.Errorf("hold the sender to cores %v: %w", cores, err)
	}
	return nil
}
