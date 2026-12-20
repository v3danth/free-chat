package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
)

// memoryShare is the part of the machine's memory the Go heap may grow to
// before the collector works harder. The rest is for the kernel's socket
// buffers and everything else on the box.
const memoryShare = 0.7

// tuneGC applies GC_PERCENT and MEMORY_LIMIT_MB. Go reads GOGC and
// GOMEMLIMIT only when the process starts, before .env is loaded, so the
// server sets them itself. In the load test (one core, Linux) GOGC 200 with
// a limit of 1,400 MB took 16,000 people from 1.5% failing to 0.2%, and
// capped memory at 1.43 GB where it had reached 2.2 GB: more than a 2 GB box
// has. limitMB 0 means 70% of the machine's (or the container's) memory, or
// no limit where that cannot be found (macOS).
// It returns the limit in bytes, 0 for none, so other budgets can follow
// the box (media decodes).
func tuneGC(gcPercent, limitMB int) int64 {
	debug.SetGCPercent(gcPercent)
	limit := int64(limitMB) << 20
	if limit == 0 {
		if total := machineMemory(); total > 0 {
			limit = int64(float64(total) * memoryShare)
		}
	}
	if limit > 0 {
		debug.SetMemoryLimit(limit)
	}
	slog.Info("garbage collector", "gc_percent", gcPercent, "memory_limit_mb", limit>>20)
	return limit
}

// machineMemory is the memory this process may use, in bytes: the cgroup
// v2 limit if there is one, else the machine's total; 0 if neither can be
// read.
func machineMemory() int64 {
	if raw, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if n, ok := cgroupLimit(raw); ok {
			return n
		}
	}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		return memTotal(raw)
	}
	return 0
}

// cgroupLimit reads memory.max: a number of bytes, or "max" for none.
func cgroupLimit(raw []byte) (int64, bool) {
	n, err := strconv.ParseInt(string(bytes.TrimSpace(raw)), 10, 64)
	return n, err == nil && n > 0
}

// memTotal reads MemTotal (in kB) from /proc/meminfo, in bytes.
func memTotal(raw []byte) int64 {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "MemTotal:" {
			kb, err := strconv.ParseInt(fields[1], 10, 64)
			if err == nil {
				return kb << 10
			}
		}
	}
	return 0
}

// collector is what the garbage collector has done since the server
// started. Allocated memory is what makes it run, so the two allocation
// counts are the ones to watch: while people only talk and listen they
// should barely move (the sender reuses its buffers), and they climb
// when people join.
type collector struct {
	cycles       uint64  // collections finished
	cpuSeconds   float64 // CPU the collector used
	goCPUSeconds float64 // CPU the runtime counts for the whole server, the collector's included
	allocBytes   uint64  // memory handed out, freed or not
	allocObjects uint64  // objects handed out
	liveBytes    uint64  // memory still in use after the last collection
}

// collectorSamples are the runtime's own names for those numbers, in the
// order readCollector reads them back.
var collectorSamples = []string{
	"/gc/cycles/total:gc-cycles",
	"/cpu/classes/gc/total:cpu-seconds",
	"/cpu/classes/user:cpu-seconds",
	"/gc/heap/allocs:bytes",
	"/gc/heap/allocs:objects",
	"/gc/heap/live:bytes",
}

// readCollector asks the Go runtime. The CPU figures are the runtime's
// estimates, refreshed at each collection.
func readCollector() collector {
	samples := make([]metrics.Sample, len(collectorSamples))
	for i, name := range collectorSamples {
		samples[i].Name = name
	}
	metrics.Read(samples)
	gcCPU := samples[1].Value.Float64()
	return collector{
		cycles:       samples[0].Value.Uint64(),
		cpuSeconds:   gcCPU,
		goCPUSeconds: gcCPU + samples[2].Value.Float64(),
		allocBytes:   samples[3].Value.Uint64(),
		allocObjects: samples[4].Value.Uint64(),
		liveBytes:    samples[5].Value.Uint64(),
	}
}

// writeCollectorMetrics writes c for a scraper. The collector's share of
// the CPU over a period is the rise in drift_gc_cpu_seconds_total divided
// by the rise in drift_go_cpu_seconds_total.
func writeCollectorMetrics(w io.Writer, c collector) error {
	_, err := fmt.Fprintf(w, `# HELP drift_gc_cycles_total Garbage collections finished since the start.
# TYPE drift_gc_cycles_total counter
drift_gc_cycles_total %d
# HELP drift_gc_cpu_seconds_total CPU the garbage collector has used.
# TYPE drift_gc_cpu_seconds_total counter
drift_gc_cpu_seconds_total %.3f
# HELP drift_go_cpu_seconds_total CPU the Go runtime counts for the whole server, the collector's included (its own estimate).
# TYPE drift_go_cpu_seconds_total counter
drift_go_cpu_seconds_total %.3f
# HELP drift_alloc_bytes_total Memory handed out since the start, freed or not.
# TYPE drift_alloc_bytes_total counter
drift_alloc_bytes_total %d
# HELP drift_alloc_objects_total Objects handed out since the start.
# TYPE drift_alloc_objects_total counter
drift_alloc_objects_total %d
# HELP drift_heap_live_bytes Memory still in use after the last collection.
# TYPE drift_heap_live_bytes gauge
drift_heap_live_bytes %d
`, c.cycles, c.cpuSeconds, c.goCPUSeconds, c.allocBytes, c.allocObjects, c.liveBytes)
	return err
}
