package main

import (
	"runtime"
	"strings"
	"testing"
)

func TestCgroupLimit(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"2147483648\n", 2 << 30, true},
		{"max\n", 0, false}, // no limit
		{"", 0, false},
		{"abc", 0, false},
	}
	for _, tt := range tests {
		if got, ok := cgroupLimit([]byte(tt.in)); got != tt.want || ok != tt.ok {
			t.Errorf("cgroupLimit(%q) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestMemTotal(t *testing.T) {
	meminfo := "MemTotal:        2014196 kB\nMemFree:          123456 kB\n"
	if got, want := memTotal([]byte(meminfo)), int64(2014196)<<10; got != want {
		t.Errorf("memTotal = %d, want %d", got, want)
	}
	if got := memTotal([]byte("nothing here\n")); got != 0 {
		t.Errorf("memTotal of junk = %d", got)
	}
}

// The collector's numbers come from the runtime under names that a new Go
// version may drop: a dropped name reads as a bad value and panics, so
// this fails first. They must also move when memory is used.
func TestCollectorMetricsMoveWithAllocation(t *testing.T) {
	before := readCollector()
	kept := make([][]byte, 0, 1000)
	for range 1000 {
		kept = append(kept, make([]byte, 4096))
	}
	runtime.GC()
	after := readCollector()
	runtime.KeepAlive(kept)
	if after.allocBytes-before.allocBytes < 1000*4096 || after.allocObjects-before.allocObjects < 1000 {
		t.Errorf("allocation counts rose by %d bytes and %d objects, want at least 4096000 and 1000",
			after.allocBytes-before.allocBytes, after.allocObjects-before.allocObjects)
	}
	if after.cycles <= before.cycles {
		t.Errorf("collections %d -> %d, want a rise after runtime.GC", before.cycles, after.cycles)
	}
	if after.liveBytes < 1000*4096 {
		t.Errorf("live memory %d, want at least the 4096000 bytes still held", after.liveBytes)
	}

	var out strings.Builder
	if err := writeCollectorMetrics(&out, collector{cycles: 7, cpuSeconds: 1.5, goCPUSeconds: 60, allocBytes: 9000, allocObjects: 30, liveBytes: 400}); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"drift_gc_cycles_total 7\n", "drift_gc_cpu_seconds_total 1.500\n", "drift_go_cpu_seconds_total 60.000\n",
		"drift_alloc_bytes_total 9000\n", "drift_alloc_objects_total 30\n", "drift_heap_live_bytes 400\n"} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("metrics lack %q:\n%s", line, out.String())
		}
	}
}
