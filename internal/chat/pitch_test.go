package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/karma"
)

const pitch = "Hi! I sell private photo sets, cheap prices, message me on my other account"

func TestPitchSpread(t *testing.T) {
	log := &karmaLog{}
	h := &Hub{}
	h.Karma = log
	c := &Client{uid: 1}
	for person := uint64(10); person < 10+pitchFlag-1; person++ {
		if h.isPitchSpam(c, lineShape(pitch), destination{user: person}) {
			t.Fatal("muted before the flag")
		}
	}
	if len(log.events) != 0 {
		t.Fatalf("karma before %d people: %v", pitchFlag, log.events)
	}
	h.isPitchSpam(c, lineShape(pitch), destination{user: 100})
	h.isPitchSpam(c, lineShape(pitch), destination{user: 101})
	if len(log.events) != 1 || log.events[0] != "1:"+string(karma.PitchSpread) {
		t.Fatalf("karma after %d people: %v; charged once per spell", pitchFlag+1, log.events)
	}
	muted := false
	for person := uint64(200); person < 200+pitchMute; person++ {
		muted = h.isPitchSpam(c, lineShape(pitch), destination{user: person}) || muted
	}
	if !muted {
		t.Fatalf("not muted after %d people", pitchMute)
	}
}

func TestPitchSpreadLeavesNormalPeopleAlone(t *testing.T) {
	h := &Hub{}
	c := &Client{uid: 1}
	for person := uint64(1); person <= 20; person++ {
		if h.isPitchSpam(c, lineShape("hey there"), destination{user: person}) {
			t.Fatal("a short greeting to many people was muted")
		}
	}
	for range 20 {
		if h.isPitchSpam(c, lineShape(pitch), destination{user: 7}) {
			t.Fatal("one conversation counted as many people (repeatRun handles that)")
		}
	}
	if h.isPitchSpam(c, lineShape(pitch), destination{room: 1}) {
		t.Fatal("a room line counted")
	}
}

func TestPitchWindowForgets(t *testing.T) {
	var r pitchRun
	now := time.Unix(1_800_000_000, 0)
	shape := lineHash(destination{}, lineShape(strings.Repeat("x", 40)))
	r.add(shape, 1, now)
	n := r.add(shape, 2, now.Add(pitchWindow+time.Second))
	if n != 1 || len(r.sends) != 1 {
		t.Fatalf("people %d, kept %d; the old send should be forgotten", n, len(r.sends))
	}
}

// The memory keeps the newest pitchMemory sends, oldest out first, and
// the count of people stops at pitchMute: nothing reads past it.
func TestPitchMemoryKeepsTheNewest(t *testing.T) {
	var r pitchRun
	now := time.Unix(1_800_000_000, 0)
	var n int
	for person := range uint64(pitchMemory + 6) {
		n = r.add(7, person, now)
	}
	if len(r.sends) != pitchMemory || r.sends[0].to != 6 || r.sends[pitchMemory-1].to != pitchMemory+5 {
		t.Fatalf("kept %d sends, first to %d, last to %d", len(r.sends), r.sends[0].to, r.sends[len(r.sends)-1].to)
	}
	if n != pitchMute {
		t.Fatalf("people = %d, want it to stop at %d", n, pitchMute)
	}
	if n := r.add(8, 1, now); n != 1 {
		t.Fatalf("another pitch counted %d people, want 1", n)
	}
}

// BenchmarkPrivateSpamChecks is the repeat and pitch checks every private
// message passes, with a sender whose pitch memory is full: the worst case,
// run with the hub's lock held for part of it.
func BenchmarkPrivateSpamChecks(b *testing.B) {
	h := &Hub{}
	h.Karma = &karmaLog{}
	c := &Client{uid: 1}
	for person := range uint64(pitchMemory) {
		h.isPitchSpam(c, lineShape(pitch+" "+strings.Repeat("x", int(person%7))), destination{user: 1000 + person})
	}
	b.ReportAllocs()
	var person uint64
	for b.Loop() {
		person++
		to := destination{user: 10 + person%pitchFlag}
		shape := lineShape(pitch)
		_ = h.isRepeatSpam(c, repeatHash(to, shape, pitch, 0), isPitch(shape))
		_ = h.isPitchSpam(c, shape, to)
	}
}

// BenchmarkPitchAdd is the pitch memory's update alone (under the lock).
func BenchmarkPitchAdd(b *testing.B) {
	var r pitchRun
	now := time.Unix(1_800_000_000, 0)
	for i := range uint64(pitchMemory) {
		r.add(i%9, 1000+i, now)
	}
	b.ReportAllocs()
	var i uint64
	for b.Loop() {
		i++
		r.add(i%9, 10+i%pitchFlag, now)
	}
}
