package wire

// Kind is how a field's value is written.
type Kind uint8

const (
	// Uint is a whole number that is never negative (ids, counts): a varint.
	Uint Kind = iota + 1
	// Int may be negative (times, seconds left): a zigzag varint (sint64).
	Int
	// Bool is a varint of 1; false is never written.
	Bool
	// String is UTF-8 text.
	String
	// Message is another message from this schema.
	Message
	// Enum is one of a fixed list of words, written as its place in the
	// list (from 1). The page and the tests read and write the word.
	Enum
)

// Field is one field of a message. Name is what the page calls it, which
// is also the JSON name the server's structs carry, so one schema binds
// both sides.
type Field struct {
	Num      int
	Name     string
	Kind     Kind
	Msg      *Msg     // for Message
	Words    []string // for Enum
	Repeated bool
	// Always fields are in the decoded object even when they were not on
	// the wire, with the empty value of their kind. Protobuf never writes
	// an empty value, and the page reads some fields without asking first
	// whether they are there (hello.rooms, door.open).
	Always bool
}

// Msg is one message: a name and its fields, in field-number order.
type Msg struct {
	Name   string
	Fields []Field
}

// FieldByName finds a field by the page's name for it.
func (m *Msg) FieldByName(name string) (Field, bool) {
	for _, f := range m.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// FieldByNum finds a field by its number.
func (m *Msg) FieldByNum(num int) (Field, bool) {
	for _, f := range m.Fields {
		if f.Num == num {
			return f, true
		}
	}
	return Field{}, false
}

// FrameType is one kind of frame the server sends: its number in a
// batch, the word the page's handlers go by, and its message.
type FrameType struct {
	Num  int
	Type string
	Msg  *Msg
}

func u(num int, name string) Field { return Field{Num: num, Name: name, Kind: Uint} }
func i(num int, name string) Field { return Field{Num: num, Name: name, Kind: Int} }
func b(num int, name string) Field { return Field{Num: num, Name: name, Kind: Bool} }
func s(num int, name string) Field { return Field{Num: num, Name: name, Kind: String} }
func m(num int, name string, msg *Msg) Field {
	return Field{Num: num, Name: name, Kind: Message, Msg: msg}
}

// always marks fields the decoded object always has.
func always(fields ...Field) []Field {
	for k := range fields {
		fields[k].Always = true
	}
	return fields
}

// list makes a field repeated.
func list(f Field) Field {
	f.Repeated = true
	return f
}

// fields joins groups of fields into one list.
func fields(groups ...[]Field) []Field {
	var all []Field
	for _, g := range groups {
		all = append(all, g...)
	}
	return all
}

func opt(fields ...Field) []Field { return fields }

// The messages. Numbers are for ever: never reuse one, never change a
// field's kind. Add new fields at the end with a new number.
var (
	// Image is a photo, GIF or voice note in a message.
	Image = &Msg{Name: "Image", Fields: fields(
		always(u(1, "media_id"), s(2, "url")),
		opt(s(3, "thumb_url"), b(4, "once"), b(5, "animated"), b(6, "library"), b(7, "voice"), u(8, "duration_ms")),
	)}

	// Chat is a room line. Its time is not sent: the id holds it.
	Chat = &Msg{Name: "Chat", Fields: fields(
		always(u(1, "id"), u(2, "room_id"), u(3, "sender_id"), s(4, "name")),
		opt(s(5, "content"), m(6, "image", Image), b(7, "filtered"), s(8, "call"), u(9, "reply_to")),
	)}

	// Card is a person as the people list and presence notices carry
	// them. Kind, role and photo are packed into flags (1 member, 2 has a
	// photo, 4 moderator, 8 admin).
	Card = &Msg{Name: "Card", Fields: fields(
		always(u(1, "id"), s(2, "name")),
		opt(s(3, "gender")),
		always(u(4, "age")),
		opt(i(5, "online_since")),
		always(u(6, "flags")),
		opt(list(s(7, "tags")), s(8, "about"), s(9, "location"), s(10, "country"), s(11, "knocks_from"), s(12, "city")),
		opt(s(13, "word"), list(s(14, "orientation")), s(15, "flag")),
	)}

	// Presence is one person joining or changing their card (card), or
	// leaving (left, their id).
	Presence = &Msg{Name: "Presence", Fields: opt(m(1, "card", Card), u(2, "left"))}

	// People is everyone online, sent once on connect.
	People = &Msg{Name: "People", Fields: always(list(m(1, "people", Card)))}

	revealedFields = fields(
		always(u(1, "id"), s(2, "kind"), s(3, "role"), s(4, "name")),
		opt(s(5, "gender")),
		always(u(6, "age"), list(s(7, "tags"))),
		opt(s(8, "about"), s(9, "location"), s(10, "country"), b(11, "has_photo"), i(12, "online_since"),
			s(13, "knocks_from"), s(14, "city"), s(15, "photo_url"), u(16, "photo_id")),
		// 17 to 24 are Self's own; Revealed goes on at 25.
		opt(s(25, "word"), list(s(26, "orientation")), s(27, "flag")),
	)

	// Revealed is a person with the photo an open chat lets you see.
	Revealed = &Msg{Name: "Revealed", Fields: revealedFields}

	// Self is the person themselves, settings included. Its first fields
	// are Revealed's, with the same numbers.
	Self = &Msg{Name: "Self", Fields: selfFields()}

	Room      = &Msg{Name: "Room", Fields: always(u(1, "id"), s(2, "name"))}
	RateLimit = &Msg{Name: "RateLimit", Fields: always(i(1, "limit"), i(2, "window_seconds"), i(3, "remaining"), i(4, "reset_in_seconds"))}
	Pace      = &Msg{Name: "Pace", Fields: always(i(1, "lines"), i(2, "seconds"))}
	Knock     = &Msg{Name: "Knock", Fields: always(u(1, "id"), u(2, "from"), s(3, "content"), i(4, "ts"))}
	LetterTo  = &Msg{Name: "LetterTo", Fields: always(u(1, "id"), s(2, "name"), i(3, "until"))}
	Busy      = &Msg{Name: "Busy", Fields: always(u(1, "place_id"), i(2, "from_utc"), i(3, "to_utc"))}
	ICEServer = &Msg{Name: "ICEServer", Fields: fields(always(s(1, "urls")), opt(s(2, "username"), s(3, "credential")))}

	// DoorView is one private chat that survives a reconnect.
	DoorView = &Msg{Name: "DoorView", Fields: fields(
		always(u(1, "with"), b(2, "open")),
		opt(b(3, "knocked_by_me"), m(4, "knock", Knock), b(5, "asked_by_me"), b(6, "asked_by_them"), b(7, "close"),
			m(8, "peer", Revealed), b(9, "away"), m(10, "card", Card)),
	)}

	Hello = &Msg{Name: "Hello", Fields: fields(
		always(i(1, "wire"), m(2, "you", Self), list(m(3, "rooms", Room)), m(4, "rate_limit", RateLimit)),
		opt(m(5, "pace", Pace)),
		always(list(m(6, "doors", DoorView))),
		opt(list(m(7, "places", Room)), list(m(8, "tag_rooms", Room))),
		always(list(u(9, "in")), u(10, "first_room")),
		opt(list(m(11, "letter_to", LetterTo)), m(12, "busy", Busy), b(13, "staff_ready"), i(14, "keep_deleted_days"),
			list(m(15, "call_ice", ICEServer)), b(16, "direct")),
	)}

	Rooms  = &Msg{Name: "Rooms", Fields: always(list(m(1, "rooms", Room)))}
	Places = &Msg{Name: "Places", Fields: always(list(m(1, "places", Room)), list(m(2, "tag_rooms", Room)))}

	// RoomPeople is who is in a room: ids is the whole list, in and out
	// are changes to it. ids is written even when it is empty, so the
	// page can tell "nobody is here" from "here is a change".
	RoomPeople = &Msg{Name: "RoomPeople", Fields: fields(
		always(u(1, "room_id")),
		opt(list(u(2, "ids")), list(u(3, "in")), list(u(4, "out"))),
	)}

	History = &Msg{Name: "History", Fields: always(u(1, "room_id"), list(m(2, "messages", Chat)))}

	// DM is a private message.
	DM = &Msg{Name: "DM", Fields: fields(
		always(u(1, "id"), u(2, "from"), u(3, "to")),
		opt(s(4, "content"), m(5, "image", Image)),
		always(i(6, "ts")),
		opt(b(7, "knock"), b(8, "filtered"), u(9, "reply_to")),
	)}

	Door       = &Msg{Name: "Door", Fields: always(m(1, "with", Revealed))}
	DoorClosed = &Msg{Name: "DoorClosed", Fields: fields(always(u(1, "with"), s(2, "reason")), opt(b(3, "by_me"), i(4, "letter_until")))}
	Closer     = &Msg{Name: "Closer", Fields: fields(
		always(u(1, "with")),
		opt(b(2, "asked_by_me"), b(3, "asked_by_them"), b(4, "close"), m(5, "peer", Revealed)),
	)}

	// Call is one step of a voice call or of a direct link, passed on.
	Call       = &Msg{Name: "Call", Fields: fields(always(u(1, "from"), s(2, "call")), opt(s(3, "signal")))}
	Direct     = &Msg{Name: "Direct", Fields: always(b(1, "on"))}
	Seen       = &Msg{Name: "Seen", Fields: always(u(1, "from"), u(2, "message_id"), i(3, "ts"))}
	Letter     = &Msg{Name: "Letter", Fields: always(u(1, "id"), s(2, "name"), s(3, "content"), i(4, "sent_at"))}
	LetterSent = &Msg{Name: "LetterSent", Fields: always(i(1, "deliver_at"))}
	Viewed     = &Msg{Name: "Viewed", Fields: always(u(1, "id"), u(2, "by"))}
	Removed    = &Msg{Name: "Removed", Fields: always(u(1, "message_id"))}
	Notice     = &Msg{Name: "Notice", Fields: fields(always(s(1, "code"), s(2, "text")), opt(i(3, "until")))}
	Error      = &Msg{Name: "Error", Fields: fields(
		always(s(1, "error")),
		opt(s(2, "code"), s(3, "command"), u(4, "room_id"), u(5, "to"), i(6, "retry_in")),
	)}
	Awake = &Msg{Name: "Awake"}

	// Command is everything the page sends. One message, since every
	// command is a few of the same dozen fields.
	Command = &Msg{Name: "Command", Fields: fields(
		always(Field{Num: 1, Name: "type", Kind: Enum, Words: CommandTypes}),
		opt(b(2, "hidden"), u(3, "room_id"), u(4, "to"), u(5, "user_id"), s(6, "content"), u(7, "media_id"),
			b(8, "view_once"), b(9, "confirm"), b(10, "undo"), s(11, "call"), s(12, "signal"), u(13, "message_id"),
			u(14, "reply_to")),
	)}
)

// CommandTypes are the commands, in the order of their numbers (from 1).
// Add new ones at the end.
var CommandTypes = []string{
	"hidden", "join", "leave", "chat", "dm", "letter", "call", "link", "seen",
	"block", "unblock", "closer", "decline", "leave_chat",
}

func selfFields() []Field {
	own := append([]Field(nil), revealedFields...)
	for k := range own {
		if own[k].Name == "knocks_from" {
			own[k].Always = true
		}
	}
	return fields(own,
		opt(s(17, "email")),
		always(b(18, "hide_gender"), b(19, "hide_city"), b(20, "read_receipts"), b(21, "calls")),
		opt(b(22, "city_picked"), s(23, "city_was"), s(24, "city_country")),
		always(b(28, "show_orientation")),
		opt(b(29, "risky")),
	)
}

// Frames are the frames the server sends, by number. Numbers are for
// ever; add new frames at the end.
var Frames = []FrameType{
	{1, "chat", Chat},
	{2, "presence", Presence},
	{3, "people", People},
	{4, "hello", Hello},
	{5, "rooms", Rooms},
	{6, "places", Places},
	{7, "room_people", RoomPeople},
	{8, "history", History},
	{9, "dm", DM},
	{10, "door", Door},
	{11, "door_closed", DoorClosed},
	{12, "closer", Closer},
	{13, "call", Call},
	{14, "link", Call},
	{15, "direct", Direct},
	{16, "seen", Seen},
	{17, "letter", Letter},
	{18, "letter_sent", LetterSent},
	{19, "viewed", Viewed},
	{20, "captured", Viewed},
	{21, "removed", Removed},
	{22, "notice", Notice},
	{23, "error", Error},
	{24, "awake", Awake},
}

// Messages is every message, in the order the generated files list them.
var Messages = []*Msg{
	Image, Chat, Card, Presence, People, Revealed, Self, Room, RateLimit, Pace, Knock, LetterTo, Busy,
	ICEServer, DoorView, Hello, Rooms, Places, RoomPeople, History, DM, Door, DoorClosed, Closer, Call,
	Direct, Seen, Letter, LetterSent, Viewed, Removed, Notice, Error, Awake, Command,
}

// FrameByType finds a frame by the word the handlers go by.
func FrameByType(typ string) (FrameType, bool) {
	for _, f := range Frames {
		if f.Type == typ {
			return f, true
		}
	}
	return FrameType{}, false
}

// FrameByNum finds a frame by its number in a batch.
func FrameByNum(num int) (FrameType, bool) {
	if num >= 1 && num <= len(Frames) && Frames[num-1].Num == num {
		return Frames[num-1], true
	}
	return FrameType{}, false
}
