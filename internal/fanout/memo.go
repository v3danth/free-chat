package fanout

import (
	"slices"
	"unsafe"
)

// Most listeners in a pass get the same batch: the room's new lines and
// presence changes, each built once by the caller and handed to everyone
// as the same []byte. With permessage-deflate and no context takeover, the
// same bytes always compress to the same frame, so the sender compresses
// a batch once per pass and copies the frame to every other listener
// holding it. At 12,000 people deflating each listener's copy was 35% of
// the server's CPU (docs/perf); BenchmarkEncodeSharedBatch measures it.
//
// A batch is known by the identity of its messages (the address and
// length of each slice), not their bytes, so the lookup costs a few
// words per message. A hit is checked against the full list, never the
// hash alone: a false hit would send one person's batch to another.
// Slices handed to Send are never modified, so the same address and
// length within a pass is the same message.

// memoEntry is one batch frame made this pass.
type memoEntry struct {
	keyStart, keyEnd     int // its messages' identities, in batchMemo.keys
	frameStart, frameEnd int // the frame, in Sender.arena
	deflated             bool
}

// batchMemo is owned by the sender goroutine and emptied each pass.
type batchMemo struct {
	byHash map[uint64]memoEntry
	keys   []uintptr // address, length, address, length...
	// last is the batch asked for most recently, and hasLast whether there
	// is one this pass. In a room, one listener after another gets the
	// same batch, so comparing with it first skips the hash and the map
	// (BenchmarkRoomFanout).
	last    memoEntry
	hasLast bool

	// joins are runs of frames copied end to end this pass, for sends of
	// more than one frame (joinedFrames): by hash of the frames' places.
	joins    map[uint64]joinEntry
	joinKeys []int // start, end, start, end...
	lastJoin joinEntry
	hasJoin  bool
}

// joinEntry is one run of frames joined this pass.
type joinEntry struct {
	keyStart, keyEnd int // the frames' places, in batchMemo.joinKeys
	start, end       int // the run, in Sender.arena
}

// startPass empties the memo: arena offsets are only good for one pass.
func (s *Sender) startPass() {
	if s.memo.byHash == nil {
		s.memo.byHash = make(map[uint64]memoEntry)
	}
	clear(s.memo.byHash)
	s.memo.keys = s.memo.keys[:0]
	s.memo.hasLast = false
	clear(s.memo.joins)
	s.memo.joinKeys = s.memo.joinKeys[:0]
	s.memo.hasJoin = false
}

// batchHash mixes each message's address and length (FNV-1a over words),
// and whether the frame is compressed.
func batchHash(items []item, deflated bool) uint64 {
	h := uint64(14695981039346656037)
	if deflated {
		h = (h ^ 1) * 1099511628211
	}
	for _, it := range items {
		h = (h ^ uint64(uintptr(unsafe.Pointer(unsafe.SliceData(it.msg))))) * 1099511628211
		h = (h ^ uint64(len(it.msg))) * 1099511628211
	}
	return h
}

// sameBatch reports whether items are exactly the messages stored for e.
func (s *Sender) sameBatch(e memoEntry, items []item, deflated bool) bool {
	if e.deflated != deflated {
		return false
	}
	key := s.memo.keys[e.keyStart:e.keyEnd]
	if len(key) != 2*len(items) {
		return false
	}
	for i, it := range items {
		if key[2*i] != uintptr(unsafe.Pointer(unsafe.SliceData(it.msg))) || key[2*i+1] != uintptr(len(it.msg)) {
			return false
		}
	}
	return true
}

// batchFrame is where in the arena the text frame of items, joined, is
// (deflated or not): made once per pass, the first time a listener needs
// it. Callers copy it, or point a send straight at it (encode).
func (s *Sender) batchFrame(items []item, size int, deflated bool) (start, end int) {
	if s.memo.hasLast && s.sameBatch(s.memo.last, items, deflated) {
		return s.memo.last.frameStart, s.memo.last.frameEnd
	}
	h := batchHash(items, deflated)
	e, seen := s.memo.byHash[h]
	if seen && s.sameBatch(e, items, deflated) {
		s.memo.last = e
		return e.frameStart, e.frameEnd
	}
	start = len(s.arena)
	if deflated {
		s.arena = s.fw.appendFrame(s.arena, s.opts.dataOp(), s.joined(items, size), true, s.opts.CompressFrom)
	} else {
		s.arena = appendJoined(s.arena, s.opts.dataOp(), items, s.opts.Separator, size)
	}
	if seen {
		return start, len(s.arena) // a different batch with the same hash: keep the first
	}
	keyStart := len(s.memo.keys)
	for _, it := range items {
		s.memo.keys = append(s.memo.keys, uintptr(unsafe.Pointer(unsafe.SliceData(it.msg))), uintptr(len(it.msg)))
	}
	s.memo.last = memoEntry{keyStart: keyStart, keyEnd: len(s.memo.keys), frameStart: start, frameEnd: len(s.arena), deflated: deflated}
	s.memo.hasLast = true
	s.memo.byHash[h] = s.memo.last
	return start, len(s.arena)
}

// appendBatch appends the text frame of items to the arena, copying it
// when a listener earlier in the pass already got the same batch.
func (s *Sender) appendBatch(items []item, size int, deflated bool) {
	at := len(s.arena)
	start, end := s.batchFrame(items, size, deflated)
	if start < at {
		s.arena = append(s.arena, s.arena[start:end]...)
	}
}

// joinedFrames is where in the arena the frames at spans (start, end,
// start, end...) lie end to end: copied once per pass, the first time a
// listener needs that run. Like batchFrame, the last run is tried first.
func (s *Sender) joinedFrames(spans []int) (start, end int) {
	if s.memo.hasJoin && s.isJoinOf(s.memo.lastJoin, spans) {
		return s.memo.lastJoin.start, s.memo.lastJoin.end
	}
	h := uint64(14695981039346656037)
	for _, at := range spans {
		h = (h ^ uint64(at)) * 1099511628211
	}
	e, seen := s.memo.joins[h]
	if seen && s.isJoinOf(e, spans) {
		s.memo.lastJoin, s.memo.hasJoin = e, true
		return e.start, e.end
	}
	start = len(s.arena)
	for i := 0; i < len(spans); i += 2 {
		s.arena = append(s.arena, s.arena[spans[i]:spans[i+1]]...)
	}
	if seen {
		return start, len(s.arena) // a different run with the same hash: keep the first
	}
	keyStart := len(s.memo.joinKeys)
	s.memo.joinKeys = append(s.memo.joinKeys, spans...)
	s.memo.lastJoin = joinEntry{keyStart: keyStart, keyEnd: len(s.memo.joinKeys), start: start, end: len(s.arena)}
	s.memo.hasJoin = true
	if s.memo.joins == nil {
		s.memo.joins = make(map[uint64]joinEntry)
	}
	s.memo.joins[h] = s.memo.lastJoin
	return start, len(s.arena)
}

// isJoinOf reports whether e is the run of exactly the frames at spans.
func (s *Sender) isJoinOf(e joinEntry, spans []int) bool {
	return slices.Equal(s.memo.joinKeys[e.keyStart:e.keyEnd], spans)
}
