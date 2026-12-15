package chat

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/busy"
	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/letters"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediaticket"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
)

const dbTimeout = 5 * time.Second

// ProbationFor is how long a new account from a network a ban came from
// lately waits before it may knock or send photos (finding F123): someone
// banned who comes straight back with a new card cannot reach anyone new
// at once, whatever way they got around the ban.
const ProbationFor = 30 * time.Minute

var (
	errNoRoom       = apperr.New(apperr.NotFound, "that room does not exist")
	errNotInRoom    = apperr.New(apperr.Forbidden, "join the room before sending to it")
	errRateLimited  = apperr.New(apperr.RateLimited, "slow down, you are sending too fast")
	errMuted        = apperr.New(apperr.Forbidden, "you are muted for now")
	errBlockedWords = apperr.New(apperr.Invalid, "your message contains words that are not allowed")
	errLink         = apperr.New(apperr.Invalid, "links to other websites are not allowed on Drift. Send more and you will be muted")
	errUnavailable  = apperr.New(apperr.NotFound, "this person is not available")
	errSelf         = apperr.New(apperr.Invalid, "you cannot do that to yourself")
	errWaitReply    = apperr.New(apperr.Forbidden, "wait for them to reply before sending more")
	errKnockImage   = apperr.New(apperr.Forbidden, "you can send photos and voice notes once they reply")
	errProbation    = apperr.New(apperr.Forbidden, "new accounts from this network can knock and send photos after 30 minutes")
	errPhotoLater   = apperr.New(apperr.Forbidden, "photos and voice notes open up once you both choose to get closer")
	errNoKnocks     = apperr.New(apperr.Forbidden, "they are not taking knocks right now")
	errMembersOnly  = apperr.New(apperr.Forbidden, "they only take knocks from members")
	errWomenOnly    = apperr.New(apperr.Forbidden, "they only take knocks from women")
	errMenOnly      = apperr.New(apperr.Forbidden, "they only take knocks from men")
	errTooManyKnock = apperr.New(apperr.RateLimited, "you have knocked on a lot of people; give them time to answer")
	errNotOpen      = apperr.New(apperr.Forbidden, "you need an open chat with them first")
	errNoKnock      = apperr.New(apperr.NotFound, "there is no knock from them to decline")
	errDeclined     = apperr.New(apperr.Forbidden, "they passed on this chat")
	errLetterKinds  = apperr.New(apperr.Forbidden, "letters are for members writing to members")
	errAway         = apperr.New(apperr.Forbidden, "they stepped away for a moment; this was not sent, try again when they are back")
	// errReconsider asks the sender whether a flagged message is what they
	// meant; sending it again with confirm goes through.
	errReconsider = apperr.New(apperr.Invalid, "this might land badly. Send it anyway?")
)

type Writer interface {
	Enqueue(message.Message) bool
}

type Attacher interface {
	Attach(ctx context.Context, mediaID, owner uint64) (media.Attachment, error)
}

type Presence interface {
	Touch(ctx context.Context, id uint64) error
}

// Muter saves a mute, so leaving and coming back does not lift it.
type Muter interface {
	SetMute(ctx context.Context, id uint64, until *time.Time) error
}

type Blocks interface {
	Between(ctx context.Context, user uint64) (map[uint64]struct{}, error)
	Add(ctx context.Context, blocker, blocked uint64) (added bool, err error)
	Remove(ctx context.Context, blocker, blocked uint64) error
}

// Letterbox stores letters until they are due.
type Letterbox interface {
	Send(ctx context.Context, l letters.Letter) error
}

type Deps struct {
	Writer  Writer
	IDs     *id.Generator
	Media   Attacher
	Users   Presence
	Mutes   Muter // nil keeps automatic mutes in memory only
	Blocks  Blocks
	Limiter *ratelimit.Limiter
	// KnockLimiter caps new chats per sender, so one person cannot open on
	// everyone in the room at once.
	KnockLimiter *ratelimit.Limiter
	// BurstLimiter caps messages over a few seconds, on top of Limiter, so
	// a sender's minute of messages cannot arrive all at once. Nil means
	// none (most tests send faster than a person).
	BurstLimiter *ratelimit.Limiter
	// CommandLimiter caps every command that is not a message (joining,
	// blocking, asking to get closer), so one client cannot
	// flood a peer with frames or the database with writes. Nil uses
	// defaultCommandRate.
	CommandLimiter *ratelimit.Limiter
	// AnyLimiter caps each person's @any, and RoomCallLimiter each room's
	// highlighted lines (calls.go). Nil uses anyRate and roomCallRate.
	AnyLimiter      *ratelimit.Limiter
	RoomCallLimiter *ratelimit.Limiter
	Filter          *filter.Live
	HistoryLimit    int
	Letters         Letterbox
	// Choices saves the rooms people left or joined, so a restart keeps
	// them; nil keeps them in memory only.
	Choices ChoiceStore
	// Tickets sign who may open each image the hub sends.
	Tickets *mediaticket.Signer
	// LetterDelay is how long a letter takes to arrive.
	LetterDelay time.Duration
	// PresenceEvery batches join, card and leave notices (see presence.go);
	// zero sends each at once. RunPresence must run when it is set.
	PresenceEvery time.Duration
	// RejoinGrace is how long a person's private chats, and their name,
	// wait for them after their last socket closes. Zero uses
	// defaultRejoinGrace.
	RejoinGrace time.Duration
	// NameHoldAfter is how long a visit must last before its name waits
	// for them when it ends (holdNameLocked). Zero uses
	// defaultNameHoldAfter.
	NameHoldAfter time.Duration
	// BlockUndo is how long a chat ended by Leave and block waits for Undo
	// before the person blocked is told it ended. Zero uses
	// defaultBlockUndo.
	BlockUndo time.Duration
	// KeepDeleted is how long a deleted account waits for its owner
	// before the janitor erases it (DELETED_ACCOUNT_DAYS). hello sends it
	// in days, so the page's delete words say by when the account can
	// still come back; 0 never erases it.
	KeepDeleted time.Duration
	// CallICE turns on voice calls (CALLS=on) and lists the STUN or TURN
	// servers hello hands the page. Empty means calls are off.
	CallICE []ICEServer
	// CallStepLimiter caps call steps per person, apart from the command
	// limit: one setup is a ring and 15-25 ICE candidates in a second.
	// RingLimiter caps rings, so nobody is rung over and over.
	CallStepLimiter *ratelimit.Limiter
	RingLimiter     *ratelimit.Limiter
	// DirectOver is how many people may be online before close people's
	// private chats move to a link between their browsers (direct.go). 0
	// means never. LinkStepLimiter caps a person's link setup steps.
	DirectOver      int
	LinkStepLimiter *ratelimit.Limiter
	// Fanout writes every socket from one shared goroutine (fanout.go)
	// instead of a writer goroutine each; FanoutMode picks io_uring or plain
	// writes. If the sender cannot start, the hub logs why and uses a
	// writer per socket.
	Fanout     bool
	FanoutMode fanout.Mode
	// EpollReads reads the shared sender's sockets from one epoll loop
	// (Linux only) instead of a goroutine each. Load-tested on 2026-12-03
	// and kept off: it gained nothing at 28,000 and 32,000 people, where
	// the CPU, not memory, is the limit (docs/perf/README.md, "Epoll
	// reads: tried, kept off").
	EpollReads bool
	// SenderCores holds the shared sender's thread to these CPU cores;
	// empty lets the kernel place it.
	SenderCores []int
	// Sockets is what each chat socket asks of the kernel.
	Sockets SocketTuning
	// CheckDevice looks at the device signals a browser sent with its
	// socket (internal/device) before it is accepted: it bans the account
	// at once when the browser is a banned one, and reports so; otherwise
	// it records the signals. Nil checks nothing.
	CheckDevice func(ctx context.Context, u user.User, id, print, parts string) (banned bool)
	// Watched says whether a ban came from a network lately (moderation
	// NetworkWatch). A new account made there waits ProbationFor before
	// it may knock or send photos; nil watches none.
	Watched func(ctx context.Context, netHash []byte) bool
	// Place finds where an address is (internal/geo), and PlaceRooms opens
	// and closes the rooms for those places (places.go). Either nil means
	// no place rooms: everyone is in the main room only.
	Place      func(ip string) geo.Place
	PlaceRooms PlaceRooms
	// Karma records what people do for their trust score (internal/karma);
	// nil records nothing.
	Karma KarmaRecorder
	// KarmaTimeUnit is the time in the room worth one karma.TimeOnline
	// (default 10 minutes; shorter in tests).
	KarmaTimeUnit time.Duration
}

// defaultRejoinGrace is how long a chat waits for someone who dropped off.
// 45 seconds covered a reload or a lost signal, but not switching apps or
// a phone locked in a pocket (iOS freezes the tab and its socket dies), so
// people came back to an ended chat and had to knock again. Ten minutes
// covers those; the other person sees they stepped away and can still
// Leave at any time.
const defaultRejoinGrace = 10 * time.Minute

// defaultNameHoldAfter is how long someone must be here before their name
// waits for them. A held name is unseen: it is in no list, so nobody can
// report it and staff cannot find it. With no minimum, a script that
// connected for a moment every few minutes kept a name from everyone for
// as long as it liked. Now it must spend a minute in every ten in the
// room, where people see it.
const defaultNameHoldAfter = time.Minute

// Hub is the only mutable shared state for live connections. Everything
// below mu, including each Client's guarded fields, is accessed with it held.
type Hub struct {
	Deps

	stats    hubStats
	presence presenceQueue
	sender   *fanout.Sender // nil: a writer goroutine per socket
	// reader reads the sender's sockets from one epoll loop; nil off
	// Linux or without a sender, and each socket then has a reader.
	reader *fanout.Reader
	// people is the list of everyone online as newcomers get it, shared by
	// all who join until the next presence flush (people.go). peopleGen
	// counts flushes, or every change when presence is not batched.
	people    *peopleShare
	peopleGen uint64
	// senderLag is the shared sender's Lag, which busy reads; nil without a
	// sender. Tests replace it to look busy.
	senderLag func() time.Duration
	// stopAfterCrash ends the server when a crashed command left a lock
	// held (surviveCrash). It panics with the crash again; tests replace it.
	stopAfterCrash func(crash any)
	// callMu makes an @any's two limits one decision (spendAny).
	callMu sync.Mutex

	mu      sync.RWMutex
	clients map[uint64]*Client
	rooms   map[uint64]*room
	order   []uint64 // live room ids, ascending
	// roomList is order with names, as hello sends it. It is replaced, never
	// changed in place, so a hello can send it without copying.
	roomList []roomView
	// placeRooms maps a place ("IN", "IN/Mumbai") to its open room.
	placeRooms map[string]uint64
	// changedRooms are the rooms with changes waiting in room.changes, each
	// once, for the next flush (roompeople.go). idScratch is a list of user
	// ids reused by every room list and change message, so building one
	// allocates only the message. Both are used under mu for writing only.
	changedRooms []*room
	idScratch    []uint64
	// choices are the rooms each person left or joined (choices.go).
	choices map[uint64]roomChoice
	doors   map[pair]*door
	// declined maps a pair to whoever declined the other's knock, so the
	// knocker cannot knock again until one of them leaves.
	declined map[pair]uint64
	// absent holds people whose last socket closed less than RejoinGrace
	// ago and who still have chats, keyed by user id. Every door's two
	// people are each in clients or in absent.
	absent map[uint64]*absence
	// held keeps the doors Leave and block ended less than BlockUndo ago,
	// which Undo may still bring back (blocks.go). A held door is not in
	// doors, so no hello lists it and nothing reaches it.
	held map[pair]*heldDoor
	// heldNames keeps, by user id, the name of everyone whose last socket
	// closed less than RejoinGrace ago after a visit of NameHoldAfter,
	// unless the server sent them away, so nobody else can sign up with it
	// meanwhile (IsNameInUse, holdNameLocked).
	heldNames map[uint64]*nameHold
	// spamMuted counts each person's spam mutes in a row, keyed by user
	// id, so a reconnect does not reset it and the next mute is longer.
	spamMuted map[uint64]spamStrikes
	// ended holds, per member, the chats with other members that ended
	// less than letterWindow ago, oldest first (ended.go).
	ended map[uint64][]endedChat
	// busyHours is each place's busiest hours, keyed like placeRooms, for
	// hello (SetBusy). It is replaced whole, never changed in place.
	busyHours map[string]busy.Window
	// closed is set by Close: sockets that end during shutdown start no grace
	// period, or they would outlive the hub as timers.
	closed bool
	// direct is whether more people are online than DirectOver allows, so
	// close people's chats may link browser to browser (direct.go).
	direct bool
}

// absence keeps what a person left behind while they may still come back:
// a reload or a dropped connection must not end their chats.
type absence struct {
	// last is their closed connection: its card and photo answer a peer's
	// hello, and its run of repeated lines carries over, so reconnecting
	// does not reset the spam count.
	last *Client
	// timer ends their chats when the grace period runs out.
	timer *time.Timer
}

// nameHold keeps a name for someone who dropped off. It has only the
// name, not their *Client as absence does: most people who leave get
// one, so it must cost almost nothing.
type nameHold struct {
	name string
	// until is when the hold ends. A short visit in between may bring the
	// hold back, but only until then (holdNameLocked).
	until time.Time
	// timer frees the name at until.
	timer *time.Timer
}

// NewHub starts with the live rooms and their recent messages (newest
// first, as the repository returns them), so joining never reads the database.
func NewHub(d Deps, live []rooms.Room, recent map[uint64][]message.Entry) *Hub {
	if d.CallStepLimiter == nil {
		d.CallStepLimiter = ratelimit.New(defaultCallStepRate)
	}
	if d.RingLimiter == nil {
		d.RingLimiter = ratelimit.New(defaultRingRate)
	}
	if d.LinkStepLimiter == nil {
		d.LinkStepLimiter = ratelimit.New(defaultLinkStepRate)
	}
	if d.CommandLimiter == nil {
		d.CommandLimiter = ratelimit.New(defaultCommandRate)
	}
	if d.AnyLimiter == nil {
		d.AnyLimiter = ratelimit.New(anyRate)
	}
	if d.RoomCallLimiter == nil {
		d.RoomCallLimiter = ratelimit.New(roomCallRate)
	}
	h := &Hub{
		Deps:           d,
		stopAfterCrash: func(crash any) { panic(crash) },
		clients:        make(map[uint64]*Client),
		rooms:          make(map[uint64]*room),
		placeRooms:     make(map[string]uint64),
		choices:        make(map[uint64]roomChoice),
		doors:          make(map[pair]*door),
		declined:       make(map[pair]uint64),
		absent:         make(map[uint64]*absence),
		held:           make(map[pair]*heldDoor),
		heldNames:      make(map[uint64]*nameHold),
		spamMuted:      make(map[uint64]spamStrikes),
		ended:          make(map[uint64][]endedChat),
	}
	if h.RejoinGrace <= 0 {
		h.RejoinGrace = defaultRejoinGrace
	}
	if h.NameHoldAfter <= 0 {
		h.NameHoldAfter = defaultNameHoldAfter
	}
	if h.BlockUndo <= 0 {
		h.BlockUndo = defaultBlockUndo
	}
	if d.Fanout {
		if h.sender = newFanout(&h.stats, d.FanoutMode, d.SenderCores); h.sender != nil {
			h.senderLag = h.sender.Lag
			if d.EpollReads {
				h.reader = newReader()
			}
		}
	}
	for _, r := range live {
		h.addRoomLocked(r)
		rm := h.rooms[r.ID]
		entries := recent[r.ID]
		for i := len(entries) - 1; i >= 0; i-- {
			rm.push(h.entryEvent(entries[i]), d.HistoryLimit)
		}
	}
	h.roomList = h.roomListLocked()
	return h
}

// defaultCommandRate lets a person act at a human pace (a few blocks or
// room changes in a row) while capping a script at two commands a second.
var defaultCommandRate = ratelimit.Config{Rate: 20, Window: 10 * time.Second}

// defaultCallStepRate fits several call setups and one ICE restart in a
// row (each a ring or answer and up to about 25 candidates) while capping
// a script at 12 steps a second. Call steps used to spend the command
// limit, which cut a phone's setup off after about 19 steps (F148).
var defaultCallStepRate = ratelimit.Config{Rate: 120, Window: 10 * time.Second}

// defaultRingRate allows calling back after a miss, not ringing someone
// over and over.
var defaultRingRate = ratelimit.Config{Rate: 6, Window: time.Minute}

// allowed spends one of c's turns on limit and says whether there was
// one. An admin has no limits (user.Role.Unlimited), and spends nothing.
func allowed(limit *ratelimit.Limiter, c *Client) bool {
	return c.user.Role.Unlimited() || limit.Allow(c.id())
}

// dispatch runs one command. Messages spend the message limit in prepare,
// after the filter, so being asked to reconsider never costs one; every
// other command spends the command limit here.
func (h *Hub) dispatch(c *Client, cmd command) error {
	if !isMessage(cmd) && !isCallStep(cmd) && !allowed(h.CommandLimiter, c) {
		return errRateLimited
	}
	return h.run(c, cmd)
}

// isCallStep covers a direct link's steps too: both set up a connection
// with a burst of candidates that the command limit would cut off.
func isCallStep(cmd command) bool {
	switch cmd.(type) {
	case callCmd, linkCmd:
		return true
	}
	return false
}

func isMessage(cmd command) bool {
	switch cmd.(type) {
	case roomSendCmd, dmCmd, letterCmd:
		return true
	}
	return false
}

func (h *Hub) run(c *Client, cmd command) error {
	switch cmd := cmd.(type) {
	case joinCmd:
		if err := h.join(c, cmd.room); err != nil {
			return err
		}
		h.mu.Lock()
		h.rememberChoiceLocked(c.id(), cmd.room, true)
		h.mu.Unlock()
		h.saveChoice(c.id(), cmd.room, true)
		return nil
	case leaveCmd:
		if cmd.room == rooms.Main {
			return nil // everyone can always talk in the main room
		}
		h.mu.Lock()
		left := h.leaveLocked(c, cmd.room)
		if left {
			// Only a room c was in, and so may pick (join checks): a leave
			// for a made-up id costs nothing, and the list stays short.
			h.rememberChoiceLocked(c.id(), cmd.room, false)
		}
		h.mu.Unlock()
		if left {
			h.saveChoice(c.id(), cmd.room, false)
		}
		return nil
	case hiddenCmd:
		if c.fan != nil {
			c.fan.SetBackground(cmd.hidden)
		}
		if !cmd.hidden {
			// The tab is back in view: answer at once, so a page whose
			// socket died while it slept finds out and reconnects.
			c.deliver(awakeFrame)
		}
		return nil
	case roomSendCmd:
		return h.sendRoom(c, cmd)
	case dmCmd:
		return h.sendDM(c, cmd)
	case blockCmd:
		return h.block(c, cmd)
	case unblockCmd:
		return h.unblock(c, cmd)
	case closerCmd:
		return h.askCloser(c, cmd.user)
	case declineCmd:
		return h.decline(c, cmd.user)
	case leaveChatCmd:
		return h.leaveChat(c, cmd.user)
	case letterCmd:
		return h.sendLetter(c, cmd)
	case callCmd:
		return h.relayCall(c, cmd)
	case linkCmd:
		return h.relayLink(c, cmd)
	case seenCmd:
		h.relaySeen(c, cmd)
		return nil
	}
	return errUnknown
}

func (h *Hub) touch(userID uint64) {
	if err := h.withDB(func(ctx context.Context) error { return h.Users.Touch(ctx, userID) }); err != nil {
		slog.Warn("touch user", "user", userID, "err", err)
	}
}

func (h *Hub) withDB(fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	return fn(ctx)
}

// KarmaRecorder takes karma events without waiting (karma.Recorder).
type KarmaRecorder interface {
	Add(user uint64, e karma.Event)
	AddBy(user uint64, e karma.Event, actor uint64)
}

// karma records that user did e, when there is a recorder.
func (h *Hub) karma(user uint64, e karma.Event) {
	if h.Karma != nil {
		h.Karma.Add(user, e)
	}
}

// karmaBy records that actor caused e for user, for events that count
// once per person (karma.Rule Distinct).
func (h *Hub) karmaBy(user uint64, e karma.Event, actor uint64) {
	if h.Karma != nil {
		h.Karma.AddBy(user, e, actor)
	}
}

// probationEnd is when u, connecting at now, may knock and send photos: a
// new account made on a network a ban came from lately waits ProbationFor
// from its creation. Zero for everyone else, without a lookup for an
// account old enough.
func (h *Hub) probationEnd(ctx context.Context, u user.User, now time.Time) time.Time {
	end := u.CreatedAt.Add(ProbationFor)
	if h.Watched == nil || !now.Before(end) || !h.Watched(ctx, u.NetHash) {
		return time.Time{}
	}
	return end
}

// onProbation says whether c must still wait to knock or send photos.
func (c *Client) onProbation(now time.Time) bool { return now.Before(c.probationUntil) }
