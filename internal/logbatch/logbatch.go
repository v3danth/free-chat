// Package logbatch collects log lines in memory and writes them out
// together. A log line written on its own costs one write system call,
// and system calls are what the server spends most of its CPU on
// (docs/perf). Lines that wait here share one call.
//
// The trade-off: lines still waiting when the process is killed are
// lost, at most FlushEvery of them. A clean stop and a failed start both
// call Flush, so only a crash or kill -9 loses any.
package logbatch

import (
	"io"
	"sync"
	"time"
)

const (
	// FlushEvery is the longest a line waits before it is written.
	FlushEvery = 100 * time.Millisecond
	// flushSize is how many waiting bytes are written at once without
	// waiting for the timer, so a burst cannot grow the buffer unbounded.
	flushSize = 32 << 10
)

// Writer is an io.Writer for log lines. It is safe for use by many
// goroutines.
type Writer struct {
	out   io.Writer
	every time.Duration

	mu      sync.Mutex
	waiting []byte
	spare   []byte // the buffer of the last flush, kept to be reused
	timer   *time.Timer
}

// New returns a Writer that writes to out at most every interval, and
// sooner when many lines wait.
func New(out io.Writer, every time.Duration) *Writer {
	return &Writer{out: out, every: every, waiting: make([]byte, 0, flushSize), spare: make([]byte, 0, flushSize)}
}

// Write keeps line for the next flush. The timer is set only when the
// first line of a batch arrives, so an idle server wakes for nothing.
func (w *Writer) Write(line []byte) (int, error) {
	w.mu.Lock()
	w.waiting = append(w.waiting, line...)
	if len(w.waiting) < flushSize {
		if len(w.waiting) == len(line) {
			w.armLocked()
		}
		w.mu.Unlock()
		return len(line), nil
	}
	batch := w.takeLocked()
	w.mu.Unlock()
	return len(line), w.writeOut(batch)
}

// Flush writes every waiting line now. Call it before the process ends.
func (w *Writer) Flush() error {
	w.mu.Lock()
	batch := w.takeLocked()
	w.mu.Unlock()
	return w.writeOut(batch)
}

func (w *Writer) armLocked() {
	if w.timer == nil {
		w.timer = time.AfterFunc(w.every, func() { _ = w.Flush() }) // a log that cannot be written has nowhere to report it
		return
	}
	w.timer.Reset(w.every)
}

// takeLocked hands over the waiting lines and leaves an empty buffer in
// their place, so the slow write happens outside the lock.
func (w *Writer) takeLocked() []byte {
	batch := w.waiting
	w.waiting, w.spare = w.spare[:0], nil
	if w.waiting == nil {
		w.waiting = make([]byte, 0, flushSize)
	}
	return batch
}

// writeOut writes batch and gives its buffer back for reuse. Two flushes
// at once (the timer and a full buffer) each write their own batch whole,
// so lines are never mixed inside one another.
func (w *Writer) writeOut(batch []byte) error {
	if len(batch) == 0 {
		w.reuse(batch)
		return nil
	}
	_, err := w.out.Write(batch)
	w.reuse(batch)
	return err
}

func (w *Writer) reuse(batch []byte) {
	w.mu.Lock()
	if w.spare == nil && cap(batch) <= 2*flushSize {
		w.spare = batch[:0]
	}
	w.mu.Unlock()
}
