package chat

import (
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/wire"
)

// ---------------------------------------------------------------------------
// Inbound boundary: raw frame → validated command.
// ---------------------------------------------------------------------------

// inbound is a command as the page sent it (wire.Command), before any
// rule is checked.
type inbound struct {
	Type    string
	Hidden  bool
	RoomID  uint64
	To      uint64
	UserID  uint64
	Content string
	MediaID uint64
	// ViewOnce lets each viewer open the image one time.
	ViewOnce bool
	// Confirm sends a message the word filter flagged, after the sender
	// was asked whether they meant it.
	Confirm bool
	// Undo marks a block its sender may take back for a few seconds
	// (Leave and block), and the unblock that takes it back.
	Undo bool
	// Call and Signal carry a voice call step (voicecall.go): Call names
	// the step, Signal is the browser's offer, answer or ICE candidate,
	// passed on unread.
	Call   string
	Signal string
	// MessageID is the newest message a "seen" step covers (receipts.go).
	MessageID uint64
	// ReplyTo is the earlier message a chat or dm answers (answeredID).
	ReplyTo uint64
}

// readCommand reads a wire.Command by hand: one pass over the bytes and
// no reflection (30 ns against 450 for the JSON it replaced,
// BenchmarkParseCommand). Text must be UTF-8: JSON could not carry
// anything else, and everything after this trusts it. An unknown field
// is skipped; an unknown command type leaves Type empty, which
// parseCommand refuses by name.
func readCommand(raw []byte) (in inbound, ok bool) {
	valid := true
	text := func(body []byte) string {
		if !utf8.Valid(body) {
			valid = false
		}
		return string(body)
	}
	err := wire.Each(raw, func(num int, value uint64, body []byte) error {
		switch num {
		case 1:
			if value >= 1 && value <= uint64(len(wire.CommandTypes)) {
				in.Type = wire.CommandTypes[value-1]
			}
		case 2:
			in.Hidden = value != 0
		case 3:
			in.RoomID = value
		case 4:
			in.To = value
		case 5:
			in.UserID = value
		case 6:
			in.Content = text(body)
		case 7:
			in.MediaID = value
		case 8:
			in.ViewOnce = value != 0
		case 9:
			in.Confirm = value != 0
		case 10:
			in.Undo = value != 0
		case 11:
			in.Call = text(body)
		case 12:
			in.Signal = text(body)
		case 13:
			in.MessageID = value
		case 14:
			in.ReplyTo = value
		}
		return nil
	})
	return in, err == nil && valid
}

// command is a closed set of validated client intents.
type command interface{ isCommand() }

type (
	joinCmd     struct{ room uint64 }
	leaveCmd    struct{ room uint64 }
	roomSendCmd struct {
		room    uint64
		content string
		mediaID uint64 // a room GIF, on a line with no words
		confirm bool
		replyTo uint64
	}
	dmCmd struct {
		to      uint64
		content string
		mediaID uint64
		once    bool
		confirm bool
		replyTo uint64
	}
	blockCmd struct {
		user uint64
		undo bool
	}
	unblockCmd struct {
		user uint64
		undo bool
	}
	// hiddenCmd says the tab is hidden (or back): nobody is reading, so
	// its frames can wait and leave together (fanout BackgroundEvery).
	hiddenCmd  struct{ hidden bool }
	closerCmd  struct{ user uint64 }
	declineCmd struct{ user uint64 }
	// leaveChatCmd ends the chat or the knock with one person, without
	// blocking them.
	leaveChatCmd struct{ user uint64 }
	letterCmd    struct {
		to      uint64
		content string
		confirm bool
	}
)

func (joinCmd) isCommand()      {}
func (declineCmd) isCommand()   {}
func (leaveCmd) isCommand()     {}
func (roomSendCmd) isCommand()  {}
func (dmCmd) isCommand()        {}
func (blockCmd) isCommand()     {}
func (unblockCmd) isCommand()   {}
func (hiddenCmd) isCommand()    {}
func (closerCmd) isCommand()    {}
func (leaveChatCmd) isCommand() {}
func (letterCmd) isCommand()    {}

var (
	errFrame   = apperr.New(apperr.Invalid, "invalid message format")
	errRoom    = apperr.New(apperr.Invalid, "room_id is required")
	errTarget  = apperr.New(apperr.Invalid, "a user id is required")
	errEmpty   = apperr.New(apperr.Invalid, "message text or an image is required")
	errUnknown = apperr.New(apperr.Invalid, "unknown message type")
	errNoText  = apperr.New(apperr.Invalid, "a letter needs words")
	errOnce    = apperr.New(apperr.Invalid, "view once needs a photo")
	// errRoomText keeps photos, uploads and voice notes out of the public
	// rooms: a stranger should never see a picture they did not ask for.
	// Private chats still take them once both choose to get closer. The
	// one file a room takes is a GIF from the GIF search that the library
	// rates mild (media.Attachment.RoomGIF), on a line of its own.
	errRoomText  = apperr.New(apperr.Unsupported, "rooms take words and GIFs from the GIF search; send photos in a private chat")
	errGIFAlone  = apperr.New(apperr.Invalid, "a GIF goes on a line of its own")
	errGIFPace   = apperr.New(apperr.RateLimited, "one GIF every 30 seconds in a room; words are fine now")
	errGIFInARow = apperr.New(apperr.RateLimited, "your last line here was a GIF; say something first")
)

func parseCommand(raw []byte) (command, error) {
	in, ok := readCommand(raw)
	if !ok {
		return nil, errFrame
	}
	hasBody := strings.TrimSpace(in.Content) != "" || in.MediaID != 0
	if in.ViewOnce && in.MediaID == 0 {
		return nil, errOnce
	}

	switch in.Type {
	case "hidden":
		return hiddenCmd{hidden: in.Hidden}, nil
	case "join", "leave":
		if in.RoomID == 0 {
			return nil, errRoom
		}
		if in.Type == "join" {
			return joinCmd{room: in.RoomID}, nil
		}
		return leaveCmd{room: in.RoomID}, nil
	case "chat":
		switch {
		case in.RoomID == 0:
			return nil, errRoom
		case in.ViewOnce:
			return nil, errRoomText
		case in.MediaID != 0 && strings.TrimSpace(in.Content) != "":
			return nil, errGIFAlone
		case !hasBody:
			return nil, errEmpty
		}
		return roomSendCmd{room: in.RoomID, content: in.Content, mediaID: in.MediaID, confirm: in.Confirm, replyTo: in.ReplyTo}, nil
	case "dm":
		switch {
		case in.To == 0:
			return nil, errTarget
		case !hasBody:
			return nil, errEmpty
		}
		return dmCmd{to: in.To, content: in.Content, mediaID: in.MediaID, once: in.ViewOnce, confirm: in.Confirm, replyTo: in.ReplyTo}, nil
	case "letter":
		switch {
		case in.To == 0:
			return nil, errTarget
		case strings.TrimSpace(in.Content) == "":
			return nil, errNoText
		}
		return letterCmd{to: in.To, content: in.Content, confirm: in.Confirm}, nil
	case "call":
		return parseCall(in)
	case "link":
		return parseLink(in)
	case "seen":
		if in.To == 0 || in.MessageID == 0 {
			return nil, errTarget
		}
		return seenCmd{to: in.To, message: in.MessageID}, nil
	case "block", "unblock":
		if in.UserID == 0 {
			return nil, errTarget
		}
		if in.Type == "block" {
			return blockCmd{user: in.UserID, undo: in.Undo}, nil
		}
		return unblockCmd{user: in.UserID, undo: in.Undo}, nil
	}
	if build, ok := personCommands[in.Type]; ok {
		if in.UserID == 0 {
			return nil, errTarget
		}
		return build(in.UserID), nil
	}
	return nil, errUnknown
}

// personCommands builds the commands whose only argument is another person.
var personCommands = map[string]func(uint64) command{
	"closer":     func(id uint64) command { return closerCmd{user: id} },
	"decline":    func(id uint64) command { return declineCmd{user: id} },
	"leave_chat": func(id uint64) command { return leaveChatCmd{user: id} },
}

// ---------------------------------------------------------------------------
// Outbound boundary: domain values → wire frames.
// ---------------------------------------------------------------------------

// imageView names an image or voice note for whoever its ticket admits.
// A view-once image has no thumbnail: the chat shows a sealed bubble
// instead; a voice note never has one. MediaID lets a viewer report the
// file itself; it opens nothing without the ticket, so it is safe to send.
type imageView struct {
	MediaID  uint64 `json:"media_id"`
	URL      string `json:"url"`
	ThumbURL string `json:"thumb_url,omitempty"`
	Once     bool   `json:"once,omitempty"`
	Animated bool   `json:"animated,omitempty"`
	// Library is a moving GIF from the GIF library: the chat plays it
	// openly, not held like a photo.
	Library bool `json:"library,omitempty"`
	// Voice notes only: the length, shown before playing.
	Voice      bool `json:"voice,omitempty"`
	DurationMS int  `json:"duration_ms,omitempty"`
}

func imageOf(a media.Attachment, ticket string, once bool) *imageView {
	v := &imageView{
		MediaID: a.ID, URL: mediapath.TicketURL(ticket, mediapath.Full), Once: once,
		Animated: a.Animated, Library: a.Library, Voice: a.Voice, DurationMS: a.DurationMS,
	}
	if !once && !a.Voice {
		v.ThumbURL = mediapath.TicketURL(ticket, mediapath.Thumb)
	}
	return v
}

type chatEvent struct {
	Type      string     `json:"type"`
	ID        uint64     `json:"id"`
	RoomID    uint64     `json:"room_id"`
	SenderID  uint64     `json:"sender_id"`
	Name      string     `json:"name"`
	Content   string     `json:"content,omitempty"`
	Image     *imageView `json:"image,omitempty"`
	Timestamp int64      `json:"ts"`
	Filtered  bool       `json:"filtered,omitempty"`
	// Call is what the server let the line ask of its room (calls.go):
	// "any" highlights it, "all" pings everyone. Empty for a plain line.
	Call roomCall `json:"call,omitempty"`
	// ReplyTo is the id of the earlier line this one answers (answeredID).
	ReplyTo uint64 `json:"reply_to,omitempty"`
	mediaID uint64 // for moderation lookups; never serialized
}

type dmEvent struct {
	Type      string     `json:"type"`
	ID        uint64     `json:"id"`
	From      uint64     `json:"from"`
	To        uint64     `json:"to"`
	Content   string     `json:"content,omitempty"`
	Image     *imageView `json:"image,omitempty"`
	Timestamp int64      `json:"ts"`
	// Knock marks a first message the recipient has not answered yet.
	Knock    bool `json:"knock,omitempty"`
	Filtered bool `json:"filtered,omitempty"`
	// ReplyTo is the id of the earlier message this one answers
	// (answeredID). Never set on a knock.
	ReplyTo uint64 `json:"reply_to,omitempty"`
}

type roomView struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// roomsEvent is the room list after an admin opens, renames or closes a room.
type roomsEvent struct {
	Type  string     `json:"type"`
	Rooms []roomView `json:"rooms"`
}

// placesEvent is a person's own rooms after they changed during the
// visit: hiding the city takes its room away (leaveCityRoomLocked), and so
// does taking a tag off the card (leaveDroppedTagRoomsLocked). Both lists
// are always sent whole, with the own rooms the sweep has closed for now,
// so the page needs no other state to follow them.
type placesEvent struct {
	Type     string     `json:"type"`
	Places   []roomView `json:"places"`
	TagRooms []roomView `json:"tag_rooms"`
}

// rateLimitView is the per-minute message limit, so the page can warn
// before it refuses: the limit, its window, and where this person is in it.
type rateLimitView struct {
	Limit     int   `json:"limit"`
	Window    int64 `json:"window_seconds"`
	Remaining int   `json:"remaining"`
	ResetIn   int64 `json:"reset_in_seconds"`
}

// paceView is the burst limit, so the client can hold a line back itself
// instead of sending it to be refused.
type paceView struct {
	Lines   int   `json:"lines"`
	Seconds int64 `json:"seconds"`
}

// WireVersion is the socket format's version (wire.Version). It goes out
// in hello, and a page that knows a lower number loads itself again
// (web/core/wire.js): a tab left open across a deploy would otherwise
// read new frames with old code.
const WireVersion = wire.Version

type helloEvent struct {
	Type string    `json:"type"`
	Wire int       `json:"wire"`
	You  user.Self `json:"you"`
	// Online is spliced in by helloFrame, from cards already encoded.
	Rooms     []roomView    `json:"rooms"`
	RateLimit rateLimitView `json:"rate_limit"`
	Pace      *paceView     `json:"pace,omitempty"`
	// Doors are this user's private chats that survive a reconnect.
	Doors []doorView `json:"doors"`
	// Places are this user's place rooms, city first; the server has put
	// them in these and the main room. FirstRoom is the one to show first.
	Places   []roomView `json:"places,omitempty"`
	TagRooms []roomView `json:"tag_rooms,omitempty"`
	// In is every room this connection starts in: the main room, own
	// rooms not left, and other rooms joined before (choices.go).
	In        []uint64 `json:"in"`
	FirstRoom uint64   `json:"first_room"`
	// LetterTo are the members whose chat with this user ended less than
	// a day ago, who may still get one letter (ended.go).
	LetterTo []letterToView `json:"letter_to,omitempty"`
	// Busy is when the first of Places with enough samples is busiest.
	Busy *busyView `json:"busy,omitempty"`
	// StaffReady says this connection may use staff powers
	// (Client.staffReady), so the page offers @all only then. Left out
	// for everyone else.
	StaffReady bool `json:"staff_ready,omitempty"`
	// KeepDeletedDays is how many days a deleted account waits for its
	// owner before it is erased for good (Deps.KeepDeleted), so the
	// page's delete words say by when signing in still brings it back.
	// Left out at 0, which never erases it.
	KeepDeletedDays int `json:"keep_deleted_days,omitempty"`
	// CallICE is set only when voice calls are on: the STUN or TURN URLs
	// the page gives RTCPeerConnection.
	CallICE []ICEServer `json:"call_ice,omitempty"`
	// Direct says the server is over its limit, so close people's chats
	// may link browser to browser (direct.go). A later change comes as a
	// "direct" frame.
	Direct bool `json:"direct,omitempty"`
}

// letterToView is someone a letter may still go to after a chat ended,
// until Until (Unix seconds).
type letterToView struct {
	ID    uint64 `json:"id"`
	Name  string `json:"name"`
	Until int64  `json:"until"`
}

// busyView is the busiest hours of place room PlaceID, as UTC hours of
// the day: from FromUTC up to, not including, ToUTC (which may wrap past
// midnight).
type busyView struct {
	PlaceID uint64 `json:"place_id"`
	FromUTC int    `json:"from_utc"`
	ToUTC   int    `json:"to_utc"`
}

type doorView struct {
	With uint64 `json:"with"`
	Open bool   `json:"open"`
	// KnockedByMe: still a knock, sent by this user (waiting on them).
	KnockedByMe bool `json:"knocked_by_me,omitempty"`
	// Knock is the waiting knock, so a reload shows it again.
	Knock *knockView `json:"knock,omitempty"`
	ladderView
	// Peer carries their photo once both are close, as closer does.
	Peer *user.Revealed `json:"peer,omitempty"`
	// Away: they dropped off and their chat waits for them (RejoinGrace).
	// Their card comes too, since they are missing from the online list.
	// Card is theirs as the people list carries it (compactCard), already
	// encoded.
	Away bool   `json:"away,omitempty"`
	Card []byte `json:"card,omitempty"`
}

type knockView struct {
	ID        uint64 `json:"id"`
	From      uint64 `json:"from"`
	Content   string `json:"content"`
	Timestamp int64  `json:"ts"`
}

// ladderView is how far an open chat has climbed the reveal ladder: each
// side asks to get closer, and only both asking shares photos.
type ladderView struct {
	AskedByMe   bool `json:"asked_by_me,omitempty"`
	AskedByThem bool `json:"asked_by_them,omitempty"`
	Close       bool `json:"close,omitempty"`
}

type closerEvent struct {
	Type string `json:"type"`
	With uint64 `json:"with"`
	ladderView
	// Peer carries the photo once both sides are close.
	Peer *user.Revealed `json:"peer,omitempty"`
}

// doorClosedEvent ends a door. Reason is "declined" for a knock turned
// down, or "left" when the other person did not come back in time or
// left the chat. ByMe tells the one who declined or left that it was
// their own doing.
// LetterUntil (Unix seconds) is set when a letter may still follow the
// ended chat, until then.
type doorClosedEvent struct {
	Type        string `json:"type"`
	With        uint64 `json:"with"`
	Reason      string `json:"reason"`
	ByMe        bool   `json:"by_me,omitempty"`
	LetterUntil int64  `json:"letter_until,omitempty"`
}

type letterEvent struct {
	Type    string `json:"type"`
	ID      uint64 `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
	SentAt  int64  `json:"sent_at"`
}

type letterSentEvent struct {
	Type      string `json:"type"`
	DeliverAt int64  `json:"deliver_at"`
}

type doorEvent struct {
	Type string        `json:"type"`
	With user.Revealed `json:"with"`
}

// viewedEvent tells a sender (and the viewer's other tabs) that a
// view-once image was opened; as "captured", that the viewer may have
// taken a screenshot of an image.
type viewedEvent struct {
	Type      string `json:"type"`
	MessageID uint64 `json:"id"`
	By        uint64 `json:"by"`
}

type removedEvent struct {
	Type      string `json:"type"`
	MessageID uint64 `json:"message_id"`
}

type noticeEvent struct {
	Type  string `json:"type"`
	Code  string `json:"code"`
	Text  string `json:"text"`
	Until int64  `json:"until,omitempty"`
}

type errorEvent struct {
	Type  string `json:"type"`
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
	// Command and RoomID name a refused join or leave, so the page puts
	// that room back and never mistakes another refusal for it (review
	// note 71, F128).
	Command string `json:"command,omitempty"`
	RoomID  uint64 `json:"room_id,omitempty"`
	// To names the person a refused call step was for, so the page ends
	// that call at once instead of ringing on (F147).
	To uint64 `json:"to,omitempty"`
	// RetryIn is how many seconds until a RATE_LIMITED sender may send
	// again, so the page can say when instead of only "slow down".
	RetryIn int64 `json:"retry_in,omitempty"`
}

var codeByKind = map[apperr.Kind]string{
	apperr.Invalid:      "INVALID",
	apperr.Unauthorized: "UNAUTHORIZED",
	apperr.Forbidden:    "FORBIDDEN",
	apperr.NotFound:     "NOT_FOUND",
	apperr.Conflict:     "CONFLICT",
	apperr.TooLarge:     "TOO_LARGE",
	apperr.Unsupported:  "UNSUPPORTED",
	apperr.RateLimited:  "RATE_LIMITED",
	apperr.Gone:         "GONE",
	apperr.Paused:       "PAUSED",
}

// answeredID is the message a new one with id may say it answers: replyTo
// when it is an earlier message, else 0 (no reply). Ids rise with time, so
// an earlier message has a smaller id. The server passes the number on
// and never the words: each page shows the quote from the messages it
// already holds, so a made-up number, a removed message or one from
// someone the reader blocked shows as a message that is gone, and a reply
// can bring nothing back that the reader may not see.
func answeredID(replyTo, id uint64) uint64 {
	if replyTo >= id {
		return 0
	}
	return replyTo
}

func roomEvent(m message.Message, img *imageView, filtered bool) chatEvent {
	return chatEvent{
		Type:      "chat",
		ID:        m.ID,
		RoomID:    m.RoomID,
		SenderID:  m.SenderID,
		Name:      m.SenderName,
		Content:   m.Body,
		Image:     img,
		Timestamp: id.Time(m.ID).Unix(),
		Filtered:  filtered,
		mediaID:   m.MediaID,
	}
}

func directEvent(m message.Message, img *imageView, knock, filtered bool) dmEvent {
	return dmEvent{
		Type:      "dm",
		ID:        m.ID,
		From:      m.SenderID,
		To:        m.RecipientID,
		Content:   m.Body,
		Image:     img,
		Timestamp: id.Time(m.ID).Unix(),
		Knock:     knock,
		Filtered:  filtered,
	}
}

// historyFrame is a room's last lines for someone who just joined it
// (wire.History), oldest first, each line written as a live line is
// (appendChat), so the page reads both with one function.
func historyFrame(room uint64, oldestFirst []chatEvent) []byte {
	size := 16
	for _, ev := range oldestFirst {
		size += chatSize(ev) + 3
	}
	buf, frame := wire.Open(make([]byte, 0, size), frameHistory)
	buf = wire.AppendUint(buf, 1, room)
	for _, ev := range oldestFirst {
		var line int
		buf, line = wire.Open(buf, 2)
		buf = wire.Close(appendChat(buf, ev), line)
	}
	return wire.Close(buf, frame)
}

// The numbers of the frames written by hand (wire.Frames).
const (
	frameChat       = 1
	framePresence   = 2
	framePeople     = 3
	frameRoomPeople = 7
	frameHistory    = 8
	frameAwake      = 24
)

// Card flags in compactCard.
const (
	cardMember = 1 << iota
	cardHasPhoto
	cardModerator
	cardAdmin
)

// compactCard is a Card as the people list and presence notices send it
// (wire.Card): the kind, role and photo packed into flags, and no face
// address, since the browser draws faces from the name and gender
// (web/core/face.js). It is encoded once when the card changes and
// spliced into every frame that carries it: a newcomer gets everyone's
// card and every notice goes to everyone, so encoding it for each reader
// was most of an arrival's cost. The page turns it back into a Card
// (web/core/cards.js, cardFromWire).
func compactCard(c user.Card) []byte {
	flags := uint64(0)
	if c.Kind == user.KindMember {
		flags |= cardMember
	}
	if c.HasPhoto {
		flags |= cardHasPhoto
	}
	switch c.Role {
	case user.RoleModerator:
		flags |= cardModerator
	case user.RoleAdmin:
		flags |= cardAdmin
	}
	size := 64 + len(c.Name) + len(c.About) + len(c.Location) + len(c.City) + len(c.Word)
	for _, tag := range c.Tags {
		size += len(tag) + 2
	}
	buf := make([]byte, 0, size)
	buf = wire.AppendUint(buf, 1, c.ID)
	buf = wire.AppendString(buf, 2, c.Name)
	buf = appendText(buf, 3, string(c.Gender))
	if c.Age != 0 {
		buf = wire.AppendUint(buf, 4, uint64(c.Age))
	}
	if c.OnlineSince != 0 {
		buf = wire.AppendInt(buf, 5, c.OnlineSince)
	}
	if flags != 0 {
		buf = wire.AppendUint(buf, 6, flags)
	}
	for _, tag := range c.Tags {
		buf = wire.AppendString(buf, 7, tag)
	}
	buf = appendText(buf, 8, c.About)
	buf = appendText(buf, 9, c.Location)
	buf = appendText(buf, 10, c.Country)
	buf = appendText(buf, 11, string(c.KnocksFrom))
	buf = appendText(buf, 12, c.City)
	buf = appendText(buf, 13, c.Word)
	for _, w := range c.Orientation {
		buf = wire.AppendString(buf, 14, w)
	}
	return appendText(buf, 15, c.Flag)
}

// appendText appends a text field, or nothing when it is empty.
func appendText(buf []byte, num int, text string) []byte {
	if text == "" {
		return buf
	}
	return wire.AppendString(buf, num, text)
}

// appendNumber appends a number field, or nothing when it is zero.
func appendNumber(buf []byte, num int, n uint64) []byte {
	if n == 0 {
		return buf
	}
	return wire.AppendUint(buf, num, n)
}

// roomLineFrame is a room line as it goes to everyone in the room
// (wire.Chat). There is no time: the id holds it (id.Time), and the
// browser reads it from there (web/core/lines.js). History sends its
// lines in the same form (historyFrame).
func roomLineFrame(ev chatEvent) []byte {
	// Written by hand, not through the frame's plan: this is the one
	// frame whose cost is paid for every line said (finding F157).
	// TestHandWrittenFramesMatchTheirPlans holds it to the plan's bytes.
	buf, start := wire.Open(make([]byte, 0, chatSize(ev)+3), frameChat)
	return wire.Close(appendChat(buf, ev), start)
}

// chatSize is room for a line without an image; an image makes the
// buffer grow once.
func chatSize(ev chatEvent) int {
	return 4*10 + len(ev.Name) + len(ev.Content) + 12
}

// appendChat appends ev's fields (wire.Chat) to buf.
func appendChat(buf []byte, ev chatEvent) []byte {
	buf = appendNumber(buf, 1, ev.ID)
	buf = appendNumber(buf, 2, ev.RoomID)
	buf = appendNumber(buf, 3, ev.SenderID)
	buf = appendText(buf, 4, ev.Name)
	buf = appendText(buf, 5, ev.Content)
	if ev.Image != nil {
		var start int
		buf, start = wire.Open(buf, 6)
		buf = wire.Close(appendImage(buf, ev.Image), start)
	}
	if ev.Filtered {
		buf = wire.AppendBool(buf, 7)
	}
	buf = appendText(buf, 8, string(ev.Call))
	return appendNumber(buf, 9, ev.ReplyTo)
}

// appendImage appends v's fields (wire.Image) to buf.
func appendImage(buf []byte, v *imageView) []byte {
	buf = appendNumber(buf, 1, v.MediaID)
	buf = appendText(buf, 2, v.URL)
	buf = appendText(buf, 3, v.ThumbURL)
	if v.Once {
		buf = wire.AppendBool(buf, 4)
	}
	if v.Animated {
		buf = wire.AppendBool(buf, 5)
	}
	if v.Library {
		buf = wire.AppendBool(buf, 6)
	}
	if v.Voice {
		buf = wire.AppendBool(buf, 7)
	}
	return appendNumber(buf, 8, uint64(v.DurationMS))
}

// presenceFrame is a presence notice as everyone online gets it
// (wire.Presence): the person's card when they join or change it, their
// id when they leave. A join and a card change read the same: the page
// stores the card either way. The card is spliced in as it was encoded
// (compactCard).
func presenceFrame(event string, userID uint64, card []byte) []byte {
	if event == "leave" || len(card) == 0 {
		buf, start := wire.Open(make([]byte, 0, 16), framePresence)
		return wire.Close(wire.AppendUint(buf, 2, userID), start)
	}
	inner := 1 + wire.VarintLen(uint64(len(card))) + len(card)
	buf := make([]byte, 0, inner+4)
	buf = wire.AppendVarint(append(buf, framePresence<<3|2), uint64(inner))
	return wire.AppendBytes(buf, 1, card)
}

func noticeFrame(code, text string, until time.Time) []byte {
	ev := noticeEvent{Type: "notice", Code: code, Text: text}
	if !until.IsZero() {
		ev.Until = until.Unix()
	}
	return encode(ev)
}

// errorFrame exposes client-safe errors verbatim and hides everything else.
// cmd is the refused command, or nil when it could not be read.
func errorFrame(err error, cmd command, retryIn time.Duration) []byte {
	if errors.Is(err, errReconsider) {
		return encode(errorEvent{Type: "error", Error: errReconsider.Msg, Code: "RECONSIDER"})
	}
	if e, ok := apperr.As(err); ok {
		ev := errorEvent{Type: "error", Error: e.Msg, Code: codeByKind[e.Kind], RetryIn: ceilSeconds(retryIn)}
		switch cmd := cmd.(type) {
		case joinCmd:
			ev.Command, ev.RoomID = "join", cmd.room
		case leaveCmd:
			ev.Command, ev.RoomID = "leave", cmd.room
		case callCmd:
			ev.Command, ev.To = "call", cmd.to
		case linkCmd:
			ev.Command, ev.To = "link", cmd.to
		}
		return encode(ev)
	}
	slog.Error("websocket internal error", "err", err)
	return encode(errorEvent{Type: "error", Error: "internal server error", Code: "INTERNAL"})
}

func ceilSeconds(d time.Duration) int64 { return int64(math.Ceil(d.Seconds())) }

// awakeFrame answers a tab coming back into view (hiddenCmd), proof the
// socket still works. Built once: it never changes.
var awakeFrame = wire.AppendBytes(nil, frameAwake, nil)
