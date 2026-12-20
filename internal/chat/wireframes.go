package chat

import (
	"fmt"
	"reflect"

	"github.com/v3danth/free-chat/internal/wire"
)

// framePlans is how each frame struct is written in the socket's format
// (internal/wire): the schema message it is, matched field by field when
// the server starts. A struct and the schema that disagree stop the
// server at once, not a reader later.
var framePlans = mustBindFrames()

func mustBindFrames() map[reflect.Type]*wire.Plan {
	type binding struct {
		msg    *wire.Msg
		sample any
		skip   []string
	}
	plans := map[reflect.Type]*wire.Plan{}
	for _, b := range []binding{
		// A room line's time is in its id (id.Time); readers take it from there.
		{wire.Chat, chatEvent{}, []string{"ts"}},
		{wire.Image, imageView{}, nil},
		{wire.Hello, helloEvent{}, nil},
		{wire.Rooms, roomsEvent{}, nil},
		{wire.Places, placesEvent{}, nil},
		{wire.DM, dmEvent{}, nil},
		{wire.Door, doorEvent{}, nil},
		{wire.DoorClosed, doorClosedEvent{}, nil},
		{wire.Closer, closerEvent{}, nil},
		{wire.Call, callEvent{}, nil},
		{wire.Direct, directModeEvent{}, nil},
		{wire.Seen, seenEvent{}, nil},
		{wire.Letter, letterEvent{}, nil},
		{wire.LetterSent, letterSentEvent{}, nil},
		{wire.Viewed, viewedEvent{}, nil},
		{wire.Removed, removedEvent{}, nil},
		{wire.Notice, noticeEvent{}, nil},
		{wire.Error, errorEvent{}, nil},
	} {
		plan, err := wire.Bind(b.msg, b.sample, b.skip...)
		if err != nil {
			panic(fmt.Sprintf("chat: frame structs and the wire schema disagree: %v", err))
		}
		plans[reflect.TypeOf(b.sample)] = plan
	}
	return plans
}

// frameSize is room for a small frame: most are under this, and a bigger
// one grows the buffer once or twice.
const frameSize = 96

// encode writes one frame struct as a field of a batch: the frame's
// number, then its message. The number comes from the struct's type word
// ("door_closed"), since two frames may share a struct (viewed and
// captured). It panics on a struct or a word that is not a frame, which
// only a programming mistake can cause; the tests send every frame.
func encode(v any) []byte {
	rv := reflect.ValueOf(v)
	plan, ok := framePlans[rv.Type()]
	if !ok {
		panic(fmt.Sprintf("chat: %T is not a frame", v))
	}
	frame, ok := wire.FrameByType(plan.TypeOf(rv))
	if !ok {
		panic(fmt.Sprintf("chat: %T has no frame for type %q", v, plan.TypeOf(rv)))
	}
	buf, start := wire.Open(make([]byte, 0, frameSize), frame.Num)
	return wire.Close(plan.Append(buf, rv), start)
}
