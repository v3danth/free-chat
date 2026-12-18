package chat

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/user"
)

// ---------------------------------------------------------------------------
// Inbound boundary: raw frame → validated command.
// ---------------------------------------------------------------------------

type inbound struct {
	Type    string `json:"type"`
	Hidden  bool   `json:"hidden"`
	RoomID  uint64 `json:"room_id"`
	To      uint64 `json:"to"`
	UserID  uint64 `json:"user_id"`
	Content string `json:"content"`
	MediaID uint64 `json:"media_id"`
	// ViewOnce lets each viewer open the image one time.
	ViewOnce bool `json:"view_once"`
	// Confirm sends a message the word filter flagged, after the sender
	// was asked whether they meant it.
	Confirm bool `json:"confirm"`
	// Undo marks a block its sender may take back for a few seconds
	// (Leave and block), and the unblock that takes it back.
	Undo bool `json:"undo"`
	// Call and Signal carry a voice call step (voicecall.go): Call names
	// the step, Signal is the browser's offer, answer or ICE candidate,
	// passed on unread.
	Call   string `json:"call"`
	Signal string `json:"signal"`
	// MessageID is the newest message a "seen" step covers (receipts.go).
	MessageID uint64 `json:"message_id"`
	// ReplyTo is the earlier message a chat or dm answers (answeredID).
	ReplyTo uint64 `json:"reply_to"`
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
	var in inbound
	if err := json.Unmarshal(raw, &in); err != nil {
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
	case "chat", "media":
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

type helloEvent struct {
	Type string    `json:"type"`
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
	// Card is theirs, since they are missing from the online list.
	Away bool            `json:"away,omitempty"`
	Card json.RawMessage `json:"card,omitempty"`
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
	From    uint64 `json:"from"`
	Name    string `json:"name"`
	Content string `json:"content"`
	SentAt  int64  `json:"sent_at"`
}

type letterSentEvent struct {
	Type      string `json:"type"`
	To        uint64 `json:"to"`
	DeliverAt int64  `json:"deliver_at"`
}

type presenceEvent struct {
	Type   string          `json:"type"`
	Event  string          `json:"event"` // "join" (also re-join), "update", "leave"
	UserID uint64          `json:"user_id"`
	User   json.RawMessage `json:"user,omitempty"` // an encoded user.Card
}

type historyEvent struct {
	Type     string      `json:"type"`
	RoomID   uint64      `json:"room_id"`
	Messages []chatEvent `json:"messages"` // newest first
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

func historyFrame(room uint64, oldestFirst []chatEvent) []byte {
	msgs := make([]chatEvent, len(oldestFirst))
	for i, ev := range oldestFirst {
		msgs[len(msgs)-1-i] = ev
	}
	return encode(historyEvent{Type: "history", RoomID: room, Messages: msgs})
}

// helloFrame encodes hello with the online cards spliced in as they are.
// Each card was encoded when it last changed; json.Marshal would re-validate
// every byte of them, which was most of an arrival's cost at 1000 online,
// paid while the hub is locked.
// Card flags in compactCard.
const (
	cardMember = 1 << iota
	cardHasPhoto
	cardModerator
	cardAdmin
)

// compactCard is a Card as the people list and presence notices send it:
// a JSON array in a fixed order, [id, name, gender, age, online_since,
// flags, tags, about, location, country, knocks_from, city], with empty
// fields at the end left off and the kind, role and photo packed into
// flags. An empty field before a set one keeps its place ("" or null). A
// newcomer gets everyone's card and every notice goes to everyone; at
// 12,000 people the objects were 1.5 MB per join, and the keys were most
// of it. There is no face address: the browser draws faces from the name
// and gender (web/core/face.js). It turns this back into a Card
// (web/core/cards.js, cardFromCompact).
func compactCard(c user.Card) []byte {
	flags := 0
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
	fields := []any{c.ID, c.Name, c.Gender, c.Age, c.OnlineSince, flags,
		c.Tags, c.About, c.Location, c.Country, c.KnocksFrom, c.City}
	last := len(fields)
	for last > 6 && isEmptyField(fields[last-1]) {
		last--
	}
	return encode(fields[:last])
}

func isEmptyField(v any) bool {
	switch v := v.(type) {
	case []string:
		return len(v) == 0
	case string:
		return v == ""
	case user.KnockPolicy:
		return v == ""
	case bool:
		return !v
	case *imageView:
		return v == nil
	}
	return false
}

// roomLineFrame is a room line as it goes to everyone in the room: a JSON
// array, ["c", id, room_id, sender_id, name, content, image, filtered,
// call, reply_to], with empty fields at the end left off. Every member gets every
// line, so key names were multiplied by the room: as an object a line was
// 165 bytes for 38 of text, as an array it is about 95. There is no time:
// the id holds it (id.Time), and the browser reads it from there
// (web/core/lines.js). History still sends whole objects; it goes once,
// to one person.
func roomLineFrame(ev chatEvent) []byte {
	// Written by hand: through json.Marshal this was 16 of the 21
	// allocations a room message made (finding F157). The bytes are the
	// same as Marshal's; TestRoomLineFrameMatchesMarshal holds it to that.
	buf := make([]byte, 0, len(`["c",,,,"","",null,false,"all",]`)+4*20+len(ev.Name)+len(ev.Content)+len(ev.Content)/8)
	buf = append(buf, `["c",`...)
	buf = strconv.AppendUint(buf, ev.ID, 10)
	buf = append(buf, ',')
	buf = strconv.AppendUint(buf, ev.RoomID, 10)
	buf = append(buf, ',')
	buf = strconv.AppendUint(buf, ev.SenderID, 10)
	buf = append(buf, ',')
	buf = appendJSONString(buf, ev.Name)
	// Empty fields at the end are left off; only a marked line carries the
	// call, so a plain one costs what it did before calls.
	fields := roomLineFields(ev)
	if fields > 5 {
		buf = append(buf, ',')
		buf = appendJSONString(buf, ev.Content)
	}
	if fields > 6 {
		buf = append(buf, ',')
		if ev.Image == nil {
			buf = append(buf, "null"...)
		} else {
			buf = append(buf, encode(ev.Image)...)
		}
	}
	if fields > 7 {
		buf = append(buf, ',')
		buf = strconv.AppendBool(buf, ev.Filtered)
	}
	if fields > 8 {
		buf = append(buf, ',')
		buf = appendJSONString(buf, string(ev.Call))
	}
	if fields > 9 {
		buf = append(buf, ',')
		buf = strconv.AppendUint(buf, ev.ReplyTo, 10)
	}
	return append(buf, ']')
}

// roomLineFields is how many of a room line's ten fields are sent: up to
// the last one that is not empty, and never fewer than the first five.
func roomLineFields(ev chatEvent) int {
	switch {
	case ev.ReplyTo != 0:
		return 10
	case ev.Call != "":
		return 9
	case ev.Filtered:
		return 8
	case ev.Image != nil:
		return 7
	case ev.Content != "":
		return 6
	}
	return 5
}

const hexDigits = "0123456789abcdef"

// appendJSONString appends s as a JSON string the way json.Marshal writes
// one: quotes, backslashes and control bytes escaped, and also <, > and &,
// the two Unicode line separators escaped, and bytes that are not UTF-8
// replaced by U+FFFD.
func appendJSONString(buf []byte, s string) []byte {
	buf = append(buf, '"')
	start := 0
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if c >= ' ' && c != '"' && c != '\\' && c != '<' && c != '>' && c != '&' {
				i++
				continue
			}
			buf = append(buf, s[start:i]...)
			switch c {
			case '"', '\\':
				buf = append(buf, '\\', c)
			case '\b':
				buf = append(buf, '\\', 'b')
			case '\f':
				buf = append(buf, '\\', 'f')
			case '\n':
				buf = append(buf, '\\', 'n')
			case '\r':
				buf = append(buf, '\\', 'r')
			case '\t':
				buf = append(buf, '\\', 't')
			default:
				buf = append(buf, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xf])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			buf = append(buf, s[start:i]...)
			buf = append(buf, "\uFFFD"...) // as bytes, not as an escape
			start = i + size
		case r == '\u2028' || r == '\u2029':
			buf = append(buf, s[start:i]...)
			buf = append(buf, '\\', 'u', '2', '0', '2', hexDigits[r&0xf])
			start = i + size
		}
		i += size
	}
	buf = append(buf, s[start:]...)
	return append(buf, '"')
}

func presenceFrame(event string, userID uint64, card json.RawMessage) []byte {
	return encode(presenceEvent{Type: "presence", Event: event, UserID: userID, User: card})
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
var awakeFrame = []byte(`{"type":"awake"}`)

func encode(v any) []byte {
	// Every frame type is a plain struct of strings, numbers and slices of
	// such, which json.Marshal cannot fail on.
	data, _ := json.Marshal(v)
	return data
}
