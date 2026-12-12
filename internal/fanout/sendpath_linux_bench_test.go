//go:build linux

package fanout

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/v3danth/gouring"
)

// sendPathSockets is how many sockets one pass writes, as in the README's
// first comparison of plain writes and io_uring.
const sendPathSockets = 1000

// loopbackSockets returns the server's end of n TCP connections whose other
// ends read and discard. The descriptors block, so a send into a full
// socket waits for its reader and no arm has to handle a partial send
// differently.
func loopbackSockets(b *testing.B, n int) []int {
	b.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = ln.Close() })
	fds := make([]int, 0, n)
	for range n {
		peer, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			b.Fatal(err)
		}
		go func() { _, _ = io.Copy(io.Discard, peer) }()
		b.Cleanup(func() { _ = peer.Close() })
		conn, err := ln.Accept()
		if err != nil {
			b.Fatal(err)
		}
		file, err := conn.(*net.TCPConn).File()
		_ = conn.Close()
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { _ = file.Close() })
		fds = append(fds, int(file.Fd()))
	}
	return fds
}

// threadCPU is the CPU time this thread has used, in and out of the kernel.
func threadCPU(b *testing.B) int64 {
	b.Helper()
	var ru unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_THREAD, &ru); err != nil {
		b.Fatal(err)
	}
	return unix.TimevalToNsec(ru.Utime) + unix.TimevalToNsec(ru.Stime)
}

// measurePasses runs pass once per iteration on one thread and reports the
// CPU each send cost. Wall time also counts waiting for readers; CPU time
// is what a full core runs out of.
func measurePasses(b *testing.B, sends int, pass func()) {
	b.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pass() // warm the sockets
	start := threadCPU(b)
	b.ResetTimer()
	for b.Loop() {
		pass()
	}
	b.StopTimer()
	b.ReportMetric(float64(threadCPU(b)-start)/float64(b.N*sends), "cpu-ns/send")
}

func writeAll(b *testing.B, fd int, buf []byte) {
	for len(buf) > 0 {
		n, err := unix.Write(fd, buf)
		if err != nil {
			b.Fatalf("write: %v", err)
		}
		buf = buf[n:]
	}
}

// zeroCopyReapEvery is how many passes go by between reads of a socket's
// error queue, where the kernel says which zero-copy sends are finished.
// The kernel merges neighbouring notices, so waiting costs little.
const zeroCopyReapEvery = 16

func reapZeroCopy(fd int, oob []byte) {
	for {
		if _, _, _, _, err := unix.Recvmsg(fd, nil, oob, unix.MSG_ERRQUEUE|unix.MSG_DONTWAIT); err != nil {
			return
		}
	}
}

// BenchmarkSendPath compares the ways one pass can hand its sends to the
// kernel, at a chat message's size and at the sizes of web files. Over
// loopback the kernel copies a zero-copy send anyway, so the zero-copy arms
// show what the bookkeeping costs here, not what a network card would save.
func BenchmarkSendPath(b *testing.B) {
	fds := loopbackSockets(b, sendPathSockets)
	for _, size := range []int{300, 4 << 10, 16 << 10, 40 << 10, 140 << 10} {
		payload := make([]byte, size)
		third := size / 3
		pieces := [][]byte{payload[:third], payload[third : 2*third], payload[2*third:]}
		name := func(arm string) string { return fmt.Sprintf("%s/%dB", arm, size) }

		b.Run(name("write"), func(b *testing.B) {
			measurePasses(b, len(fds), func() {
				for _, fd := range fds {
					writeAll(b, fd, payload)
				}
			})
		})

		// Today's path: a person's waiting messages are joined, then written.
		b.Run(name("join-then-write"), func(b *testing.B) {
			joined := make([]byte, 0, size)
			measurePasses(b, len(fds), func() {
				for _, fd := range fds {
					joined = joined[:0]
					for _, p := range pieces {
						joined = append(joined, p...)
					}
					writeAll(b, fd, joined)
				}
			})
		})

		b.Run(name("writev"), func(b *testing.B) {
			measurePasses(b, len(fds), func() {
				for _, fd := range fds {
					if n, err := unix.Writev(fd, pieces); err != nil || n != size {
						b.Fatalf("writev: %d of %d, %v", n, size, err)
					}
				}
			})
		})

		b.Run(name("msg-zerocopy"), func(b *testing.B) {
			for _, fd := range fds {
				if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ZEROCOPY, 1); err != nil {
					b.Skipf("SO_ZEROCOPY: %v", err)
				}
			}
			oob := make([]byte, 128)
			passes := 0
			measurePasses(b, len(fds), func() {
				passes++
				for _, fd := range fds {
					for sent := 0; sent < size; {
						n, err := unix.SendmsgN(fd, payload[sent:], nil, nil, unix.MSG_ZEROCOPY)
						if err == unix.ENOBUFS { // too many sends not yet reported done
							reapZeroCopy(fd, oob)
							continue
						}
						if err != nil {
							b.Fatalf("sendmsg: %v", err)
						}
						sent += n
					}
					if passes%zeroCopyReapEvery == 0 {
						reapZeroCopy(fd, oob)
					}
				}
			})
			for _, fd := range fds {
				reapZeroCopy(fd, oob)
				_ = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ZEROCOPY, 0)
			}
		})

		b.Run(name("sendfile"), func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "payload")
			if err := os.WriteFile(path, payload, 0o600); err != nil {
				b.Fatal(err)
			}
			file, err := os.Open(path)
			if err != nil {
				b.Fatal(err)
			}
			defer func() { _ = file.Close() }()
			src := int(file.Fd())
			measurePasses(b, len(fds), func() {
				for _, fd := range fds {
					offset := int64(0)
					for offset < int64(size) {
						if _, err := unix.Sendfile(fd, src, &offset, size-int(offset)); err != nil {
							b.Fatalf("sendfile: %v", err)
						}
					}
				}
			})
		})

		// A ring send does not wait for a full socket, so the ring arms
		// stop at sizes a drained socket always takes whole.
		if size > 4<<10 {
			continue
		}
		for _, registered := range []bool{false, true} {
			arm := "ring"
			if registered {
				arm = "ring-registered"
			}
			b.Run(name(arm), func(b *testing.B) {
				ring, err := gouring.New(ringEntries)
				if err != nil {
					b.Skipf("io_uring: %v", err)
				}
				defer func() { _ = ring.Close() }()
				if registered {
					if err := ring.RegisterSockets(uint32(len(fds))); err != nil {
						b.Skipf("register sockets: %v", err)
					}
					for i, fd := range fds {
						if err := ring.SetSocket(uint32(i), fd); err != nil {
							b.Fatal(err)
						}
					}
				}
				short := 0
				done := func(_ uint64, res int32) {
					if int(res) != size {
						short++
					}
				}
				measurePasses(b, len(fds), func() {
					for i, fd := range fds {
						if registered {
							err = ring.SendRegistered(uint32(i), payload, 0)
						} else {
							err = ring.Send(fd, payload, 0)
						}
						if err != nil {
							b.Fatalf("queue send: %v", err)
						}
					}
					if err := ring.Submit(uint32(len(fds)), done); err != nil {
						b.Fatalf("submit: %v", err)
					}
					ring.Reap(done)
				})
				b.ReportMetric(float64(short)/float64(b.N*len(fds))*100, "short-%")
			})
		}
	}
}
