package sizebench

import (
	"testing"

	"golang.org/x/sys/unix"
)

// Linux can back memory with 2 MB pages in place of 4 KB ones, so the TLB
// reaches 512 times further. This touches 1 GB at random both ways.
func BenchmarkHugePages(b *testing.B) {
	const size = 1 << 30
	for _, c := range []struct {
		name   string
		advice int
	}{{"4KB-pages", unix.MADV_NOHUGEPAGE}, {"2MB-pages", unix.MADV_HUGEPAGE}} {
		b.Run(c.name, func(b *testing.B) {
			mem, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
			if err != nil {
				b.Fatal(err)
			}
			defer func() { _ = unix.Munmap(mem) }()
			if err := unix.Madvise(mem, c.advice); err != nil {
				b.Skipf("madvise: %v", err)
			}
			for i := 0; i < size; i += 4096 {
				mem[i] = 1
			}
			x, sum := uint64(88172645463325252), 0
			b.ResetTimer()
			for b.Loop() {
				x ^= x << 13
				x ^= x >> 7
				x ^= x << 17
				sum += int(mem[x&(size-1)])
			}
			sinkInt = sum
		})
	}
}
