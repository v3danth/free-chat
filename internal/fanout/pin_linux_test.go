package fanout

import (
	"testing"

	"golang.org/x/sys/unix"
)

// TestPinThreadHoldsTheCallerToItsCores runs on a goroutine of its own,
// which ends locked to its thread, so the test's thread is left as it was.
func TestPinThreadHoldsTheCallerToItsCores(t *testing.T) {
	var allowed unix.CPUSet
	if err := unix.SchedGetaffinity(0, &allowed); err != nil {
		t.Fatal(err)
	}
	core := -1
	for i := range 1024 {
		if allowed.IsSet(i) {
			core = i
		}
	}
	type outcome struct {
		err error
		set unix.CPUSet
	}
	done := make(chan outcome)
	go func() {
		var o outcome
		if o.err = pinThread([]int{core}); o.err == nil {
			o.err = unix.SchedGetaffinity(0, &o.set)
		}
		done <- o
	}()
	o := <-done
	if o.err != nil {
		t.Fatal(o.err)
	}
	if o.set.Count() != 1 || !o.set.IsSet(core) {
		t.Errorf("the thread may run on %d cores, want only core %d", o.set.Count(), core)
	}
}
