package chat

import (
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/karma"
)

// The same long message (a pitch) to many different people in private is
// how scams and paid-service ads spread. Per-conversation repeats do not
// catch it: each person gets it once. Pasting one friendly intro into a
// few knocks is normal, so the first step only costs karma, which
// moderators see on the person's trust score; only a wide spread mutes.
const (
	pitchWindow = 30 * time.Minute
	pitchFlag   = 5  // different people: karma.PitchSpread
	pitchMute   = 10 // different people: muted for spam (knocks allow 6 per 10 minutes, so 20 minutes at least)
	pitchMemory = 64 // private pitches kept per sender
)

// pitchSend is one private pitch: the hash of its words (not where it
// went), who got it, and when.
type pitchSend struct {
	shape uint64
	to    uint64
	atMS  int64
}

// pitchRun is a sender's recent private pitches, oldest first. flagged
// says this spell already cost karma, so it is charged once.
type pitchRun struct {
	sends   []pitchSend
	flagged bool
}

// add records a pitch with shape sent to user at now, and returns how
// many different people got that pitch within pitchWindow, counted up to
// pitchMute. It works in place: it runs for every long private message
// under the hub's lock, where a new slice and map each time cost 640 ns
// and 4.9 KB (BenchmarkPitchAdd, now 112 ns and none); people fit in an
// array on the stack.
func (r *pitchRun) add(shape, to uint64, now time.Time) int {
	nowMS := now.UnixMilli()
	since := nowMS - pitchWindow.Milliseconds()
	kept := r.sends[:0]
	for _, s := range r.sends {
		if s.atMS > since {
			kept = append(kept, s)
		}
	}
	if len(kept) == pitchMemory {
		kept = append(kept[:0], kept[1:]...)
	}
	r.sends = append(kept, pitchSend{shape: shape, to: to, atMS: nowMS})
	var people [pitchMute]uint64
	n := 0
	for _, s := range r.sends {
		if s.shape != shape || slices.Contains(people[:n], s.to) {
			continue
		}
		people[n] = s.to
		if n++; n == pitchMute {
			break
		}
	}
	return n
}

// isPitchSpam records a private message from c, whose words have shape
// (lineShape), and reports whether they reached pitchMute people; at
// pitchFlag it costs karma once. Short lines ("hi", "hey there") never
// count.
func (h *Hub) isPitchSpam(c *Client, shape string, to destination) bool {
	if to.user == 0 || len(shape) < pitchLen {
		return false
	}
	words := lineHash(destination{}, shape)
	h.mu.Lock()
	run := &c.spam.pitches
	people := run.add(words, to.user, time.Now())
	flag := people >= pitchFlag && !run.flagged
	if flag {
		run.flagged = true
	}
	mute := people >= pitchMute
	if mute {
		*run = pitchRun{}
	}
	h.mu.Unlock()
	if flag {
		h.karma(c.id(), karma.PitchSpread)
	}
	return mute
}
