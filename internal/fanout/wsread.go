package fanout

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"sync"
)

// The client-to-server half of RFC 6455, for the epoll reader
// (docs/perf/design-epoll-reads.md): bytes come in as the kernel hands
// them over, frames come out. It holds nothing between messages except a
// frame that a read split in two.

// Opcodes beyond those in frame.go.
const (
	opContinuation = 0x0
	opBinary       = 0x2
)

// maxControl is the longest a control frame may be (RFC 6455 section 5.5).
const maxControl = 125

var (
	errProtocol = errors.New("fanout: websocket protocol error")
	errTooLong  = errors.New("fanout: websocket message too long")
	// errInboxFull is a sink saying it took the message and can take no
	// more for now: feed stops there and keeps the rest.
	errInboxFull = errors.New("fanout: inbox full")
)

// keepBuf is the most a per-connection buffer keeps between uses: enough
// for any usual chat line, small enough that idle people stay cheap.
const keepBuf = 4 << 10

// frameReader reads one connection's frames.
type frameReader struct {
	partial []byte // the start of a frame a read cut off; empty otherwise
	msg     []byte // fragments of a message not finished yet
	msgOp   byte   // its opcode (text or binary); 0 when none is open
	deflate bool   // its first frame was compressed

	// plain is where compressed messages inflate. The Reader points it at
	// one buffer for the loop, as messages are handed on before the next
	// one inflates; nil means a fresh buffer each time.
	plain *[]byte
}

// reused is b emptied for its next use, or nil when a rare big message
// grew it past keepBuf.
func reused(b []byte) []byte {
	if cap(b) > keepBuf {
		return nil
	}
	return b[:0]
}

// frameSink gets each complete message and control frame. Payloads point
// into the caller's buffer and are only valid during the call.
type frameSink interface {
	message(op byte, payload []byte) error
	control(op byte, payload []byte) error
}

// feed parses data, which may end mid-frame, and calls sink for every
// complete message (inflated when it was compressed) and control frame.
// limit bounds a message, before and after inflating. When the sink
// answers errInboxFull, feed keeps the frames after that one and returns
// it; feeding no data later goes on from there. Any other error means the
// connection must close.
func (r *frameReader) feed(data []byte, limit int, sink frameSink) error {
	buffered := len(r.partial) > 0
	if buffered {
		r.partial = append(r.partial, data...)
		data = r.partial
	}
	var full error
	for len(data) > 0 && full == nil {
		n, err := r.frame(data, limit, sink)
		switch {
		case errors.Is(err, errInboxFull):
			full = err
		case err != nil:
			return err
		}
		if n == 0 {
			break // an incomplete frame: keep it for the next read
		}
		data = data[n:]
	}
	switch {
	case len(data) == 0:
		r.partial = reused(r.partial) // nothing held between frames
	case buffered:
		r.partial = r.partial[:copy(r.partial, data)] // data is the tail of partial
	default:
		r.partial = append(r.partial, data...) // data is the caller's buffer
	}
	return full
}

// frame handles the frame at the start of data and returns its length, or
// 0 when data does not hold all of it yet.
func (r *frameReader) frame(data []byte, limit int, sink frameSink) (int, error) {
	if len(data) < 2 {
		return 0, nil
	}
	fin, rsv1, op := data[0]&0x80 != 0, data[0]&0x40 != 0, data[0]&0x0F
	if data[0]&0x30 != 0 || data[1]&0x80 == 0 {
		return 0, errProtocol // RSV2/RSV3 set, or a client frame not masked
	}
	size, at := uint64(data[1]&0x7F), 2
	switch size {
	case 126:
		if len(data) < 4 {
			return 0, nil
		}
		size, at = uint64(binary.BigEndian.Uint16(data[2:])), 4
	case 127:
		if len(data) < 10 {
			return 0, nil
		}
		size, at = binary.BigEndian.Uint64(data[2:]), 10
	}
	control := op >= opClose
	switch {
	case control && (!fin || size > maxControl || rsv1):
		return 0, errProtocol
	case !control && size > uint64(limit):
		return 0, errTooLong
	}
	end := at + 4 + int(size)
	if len(data) < end {
		return 0, nil
	}
	payload := data[at+4 : end]
	unmask(payload, data[at:at+4])
	if control {
		return end, sink.control(op, payload)
	}
	return end, r.data(op, fin, rsv1, payload, limit, sink)
}

// data adds a text, binary or continuation frame to the open message and
// hands the message on once it is complete.
func (r *frameReader) data(op byte, fin, rsv1 bool, payload []byte, limit int, sink frameSink) error {
	switch {
	case op == opContinuation && r.msgOp == 0, op != opContinuation && r.msgOp != 0:
		return errProtocol // a continuation of nothing, or a new message mid-message
	case op != opContinuation && op != opText && op != opBinary:
		return errProtocol
	case op == opContinuation && rsv1:
		return errProtocol // only a message's first frame carries the flag
	}
	if op != opContinuation {
		if fin { // the usual case: one frame, read straight from the buffer
			return r.deliver(sink, op, rsv1, payload, limit)
		}
		r.msgOp, r.deflate = op, rsv1
	}
	if len(r.msg)+len(payload) > limit {
		return errTooLong
	}
	r.msg = append(r.msg, payload...)
	if !fin {
		return nil
	}
	msgOp, compressed, msg := r.msgOp, r.deflate, r.msg
	r.msgOp, r.deflate = 0, false
	err := r.deliver(sink, msgOp, compressed, msg, limit)
	r.msg = reused(msg) // the sink is done with it
	return err
}

func (r *frameReader) deliver(sink frameSink, op byte, compressed bool, payload []byte, limit int) error {
	if !compressed {
		return sink.message(op, payload)
	}
	var dst []byte
	if r.plain != nil {
		dst = (*r.plain)[:0]
	}
	plain, err := inflateMessage(dst, payload, limit)
	if r.plain != nil && cap(plain) <= keepBuf {
		*r.plain = plain[:0]
	}
	if err != nil {
		return err
	}
	return sink.message(op, plain)
}

func unmask(p, key []byte) {
	k := binary.LittleEndian.Uint32(key)
	k64 := uint64(k) | uint64(k)<<32
	i := 0
	for ; i+8 <= len(p); i += 8 { // eight bytes at a time
		binary.LittleEndian.PutUint64(p[i:], binary.LittleEndian.Uint64(p[i:])^k64)
	}
	for ; i < len(p); i++ {
		p[i] ^= key[i&3]
	}
}

// inflater is a pooled flate reader with its input: building one
// allocates ~40 KB of tables, and its source readers would otherwise be
// allocated for every message.
type inflater struct {
	fr  io.ReadCloser
	src inflateSource
}

var inflaters = sync.Pool{New: func() any {
	in := &inflater{}
	in.fr = flate.NewReader(&in.src)
	return in
}}

// inflateTail ends each message's deflate stream: the sync-flush marker
// permessage-deflate strips, then an empty final block.
var inflateTail = append(append([]byte(nil), deflateTail...), 1, 0, 0, 0xff, 0xff)

// inflateSource reads a message and then inflateTail. It is an
// io.ByteReader so flate reads it directly, without a bufio.Reader.
type inflateSource struct{ msg, tail bytes.Reader }

func (s *inflateSource) Read(p []byte) (int, error) {
	if s.msg.Len() > 0 {
		return s.msg.Read(p)
	}
	return s.tail.Read(p)
}

func (s *inflateSource) ReadByte() (byte, error) {
	if s.msg.Len() > 0 {
		return s.msg.ReadByte()
	}
	return s.tail.ReadByte()
}

// inflateMessage undoes permessage-deflate for one message (no context
// takeover, so each stands alone), appending it to dst and refusing more
// than limit bytes of output.
func inflateMessage(dst, p []byte, limit int) ([]byte, error) {
	in := inflaters.Get().(*inflater)
	defer inflaters.Put(in)
	in.src.msg.Reset(p)
	in.src.tail.Reset(inflateTail)
	if err := in.fr.(flate.Resetter).Reset(&in.src, nil); err != nil {
		return dst, err
	}
	start := len(dst)
	for {
		if len(dst) == cap(dst) {
			dst = append(dst, 0)[:len(dst)] // let append pick the growth
		}
		n, err := in.fr.Read(dst[len(dst):cap(dst)])
		dst = dst[:len(dst)+n]
		if len(dst)-start > limit {
			return dst, errTooLong
		}
		switch {
		case errors.Is(err, io.EOF):
			return dst, nil
		case err != nil && !errors.Is(err, io.ErrUnexpectedEOF):
			return dst, errProtocol
		case err != nil:
			return dst, nil // as io.ReadAll took it before
		}
	}
}
