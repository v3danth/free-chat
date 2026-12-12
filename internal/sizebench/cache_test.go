package sizebench

import (
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
)

// conn is the size of fanout.Conn (256 bytes, four cache lines) with the
// one field a sender pass reads for every socket.
type conn struct {
	queued bool
	_      [255]byte
}

const people = 16_000

// A pass of the shared sender looks at every socket. Reading one flag from
// 16,000 records spread over the heap misses the cache for each one;
// the same flags packed together fit in a few lines.
func BenchmarkPassOverPeople(b *testing.B) {
	scattered := make([]*conn, people)
	for i := range scattered {
		scattered[i] = &conn{queued: i%8 == 0}
		sinkBytes = make([]byte, 512+rand.IntN(2048)) // other joins' memory in between
	}
	rand.Shuffle(people, func(i, j int) { scattered[i], scattered[j] = scattered[j], scattered[i] })
	packed := make([]bool, people)
	for i, c := range scattered {
		packed[i] = c.queued
	}
	b.Run("records-on-the-heap", func(b *testing.B) {
		n := 0
		for b.Loop() {
			for _, c := range scattered {
				if c.queued {
					n++
				}
			}
		}
		sinkInt = n
	})
	b.Run("flags-packed", func(b *testing.B) {
		n := 0
		for b.Loop() {
			for _, queued := range packed {
				if queued {
					n++
				}
			}
		}
		sinkInt = n
	})
}

// Two counters on one cache line slow each other down only when two cores
// write them at once. Drift's server is sized for one core, where this
// cannot happen; it would matter on more.
func BenchmarkCountersOnOneLine(b *testing.B) {
	type shared struct{ a, b atomic.Int64 }
	type apart struct {
		a atomic.Int64
		_ [120]byte // past a 128-byte line (Apple) as well as a 64-byte one
		b atomic.Int64
	}
	run := func(b *testing.B, x, y *atomic.Int64) {
		var wg sync.WaitGroup
		wg.Add(2)
		for _, counter := range []*atomic.Int64{x, y} {
			go func() {
				defer wg.Done()
				for range b.N {
					counter.Add(1)
				}
			}()
		}
		wg.Wait()
	}
	b.Run("same-line", func(b *testing.B) { var s shared; run(b, &s.a, &s.b) })
	b.Run("apart", func(b *testing.B) { var s apart; run(b, &s.a, &s.b) })
}

// The TLB maps a page of addresses at a time. Touching memory at random
// over more pages than it holds costs a table walk for each touch.
func BenchmarkRandomTouch(b *testing.B) {
	for _, mb := range []int{1, 64, 1024} {
		mem := make([]byte, mb<<20)
		for i := 0; i < len(mem); i += 4096 {
			mem[i] = 1
		}
		mask := uint64(len(mem) - 1)
		b.Run(fmt.Sprintf("%dMB", mb), func(b *testing.B) {
			x, sum := uint64(88172645463325252), 0
			for b.Loop() {
				x ^= x << 13
				x ^= x >> 7
				x ^= x << 17
				sum += int(mem[x&mask])
			}
			sinkInt = sum
		})
	}
}
