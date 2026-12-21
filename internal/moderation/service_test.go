package moderation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/device"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

// --- fakes ---

type memStore struct {
	users   *usertest.Memory // who reported, for CountTrustedOpen
	words   []Word
	reports []Report
	actions []Action
	ipBans  map[string]time.Time
}

func (m *memStore) ListWords(context.Context) ([]Word, error) { return m.words, nil }
func (m *memStore) AddWord(_ context.Context, w string, a filter.Action, _ uint64) error {
	for _, x := range m.words {
		if x.Word == w {
			return ErrWordExists
		}
	}
	m.words = append(m.words, Word{ID: uint64(len(m.words) + 1), Word: w, Action: a})
	return nil
}
func (m *memStore) RemoveWord(_ context.Context, id uint64) (string, error) {
	for i, w := range m.words {
		if w.ID == id {
			m.words = append(m.words[:i], m.words[i+1:]...)
			return w.Word, nil
		}
	}
	return "", ErrWordNotFound
}
func (m *memStore) BanIP(_ context.Context, h []byte, until time.Time, _ string, _ uint64) error {
	m.ipBans[string(h)] = until
	return nil
}
func (m *memStore) CreateReport(_ context.Context, r Report) error {
	for _, x := range m.reports {
		if *x.ReporterID == *r.ReporterID && x.TargetType == r.TargetType && x.TargetID == r.TargetID {
			return ErrAlreadyReported
		}
	}
	r.Status = StatusOpen
	r.ID = uint64(len(m.reports) + 1)
	m.reports = append(m.reports, r)
	return nil
}
func (m *memStore) GetReport(_ context.Context, id uint64) (Report, error) {
	for _, r := range m.reports {
		if r.ID == id {
			return r, nil
		}
	}
	return Report{}, ErrReportNotFound
}
func (m *memStore) WasActioned(_ context.Context, t TargetType, id uint64) (bool, error) {
	for _, r := range m.reports {
		if r.TargetType == t && r.TargetID == id && r.Status == StatusActioned {
			return true, nil
		}
	}
	return false, nil
}
func (m *memStore) CountOpen(_ context.Context, t TargetType, id uint64) (int, error) {
	n := 0
	for _, r := range m.reports {
		if r.TargetType == t && r.TargetID == id && r.Status == StatusOpen {
			n++
		}
	}
	return n, nil
}
func (m *memStore) CountTrustedOpen(ctx context.Context, t TargetType, id uint64, minAge time.Duration) (int, error) {
	n := 0
	for _, r := range m.reports {
		if r.TargetType != t || r.TargetID != id || r.Status != StatusOpen || r.ReporterID == nil {
			continue
		}
		u, err := m.users.GetByID(ctx, *r.ReporterID)
		if err == nil && (u.Kind == user.KindMember || time.Since(u.CreatedAt) >= minAge) {
			n++
		}
	}
	return n, nil
}
func (m *memStore) ListReports(context.Context, Status, int) ([]Report, error) { return m.reports, nil }
func (m *memStore) SetReportStatus(_ context.Context, id uint64, s Status, _ uint64) error {
	for i := range m.reports {
		if m.reports[i].ID == id && m.reports[i].Status == StatusOpen {
			m.reports[i].Status = s
			return nil
		}
	}
	return ErrReportNotFound
}
func (m *memStore) ResolveTarget(_ context.Context, t TargetType, id uint64, s Status, _ uint64) ([]uint64, error) {
	var reporters []uint64
	for i := range m.reports {
		rep := &m.reports[i]
		if rep.TargetType == t && rep.TargetID == id && rep.Status == StatusOpen {
			rep.Status = s
			if rep.ReporterID != nil {
				reporters = append(reporters, *rep.ReporterID)
			}
		}
	}
	return reporters, nil
}
func (m *memStore) Log(_ context.Context, a Action) error {
	m.actions = append(m.actions, a)
	return nil
}
func (m *memStore) ListActions(context.Context, int) ([]Action, error) { return m.actions, nil }

type memMessages struct {
	byID   map[uint64]message.Message
	hidden map[uint64]bool
}

func (m *memMessages) Get(_ context.Context, id uint64) (message.Message, error) {
	if msg, ok := m.byID[id]; ok {
		return msg, nil
	}
	return message.Message{}, message.ErrNotFound
}
func (m *memMessages) Before(context.Context, message.Message, int) ([]message.Message, error) {
	return nil, nil
}
func (m *memMessages) BySender(context.Context, uint64, int) ([]message.Message, error) {
	return nil, nil
}
func (m *memMessages) Hide(_ context.Context, id uint64) error {
	m.hidden[id] = true
	return nil
}
func (m *memMessages) Unhide(_ context.Context, id uint64) error {
	delete(m.hidden, id)
	return nil
}
func (m *memMessages) MediaSeenBy(_ context.Context, mediaID, viewer uint64) (bool, error) {
	for _, msg := range m.byID {
		if msg.MediaID == mediaID && (!msg.IsDirect() || msg.Involves(viewer)) {
			return true, nil
		}
	}
	return false, nil
}

type noFlush struct{}

func (noFlush) Flush(context.Context) error { return nil }

// memImages tracks which images are served, hidden (restorable) or removed.
type memImages struct {
	byID    map[uint64]media.Media
	hidden  map[uint64]bool
	removed map[uint64]bool
}

func (m *memImages) Get(_ context.Context, id uint64) (media.Media, error) {
	if img, ok := m.byID[id]; ok {
		return img, nil
	}
	return media.Media{}, media.ErrNotFound
}
func (m *memImages) Remove(_ context.Context, id, _ uint64, _ bool) (media.Media, error) {
	m.removed[id], m.hidden[id] = true, false
	return m.byID[id], nil
}
func (m *memImages) Hide(_ context.Context, id uint64) (media.Media, error) {
	m.hidden[id] = true
	return m.byID[id], nil
}
func (m *memImages) Restore(_ context.Context, id uint64) (bool, error) {
	was := m.hidden[id]
	m.hidden[id] = false
	return was, nil
}

type liveLog struct {
	kicked  []uint64
	banned  []uint64
	unmuted []uint64
	removed []uint64
	thanked []uint64
	shared  map[[2]uint64]bool
}

func (l *liveLog) Kick(id uint64, _, _ string, _ time.Time) { l.kicked = append(l.kicked, id) }
func (l *liveLog) Ban(id uint64, _ string, _ time.Time)     { l.banned = append(l.banned, id) }
func (l *liveLog) Mute(uint64, time.Time)                   {}
func (l *liveLog) Unmute(id uint64)                         { l.unmuted = append(l.unmuted, id) }
func (l *liveLog) RemoveMessage(m message.Message)          { l.removed = append(l.removed, m.ID) }
func (l *liveLog) RemoveMedia(uint64)                       {}
func (l *liveLog) UpdateUser(user.User)                     {}
func (l *liveLog) PhotosShared(a, b uint64) bool            { return l.shared[[2]uint64{min(a, b), max(a, b)}] }
func (l *liveLog) ThankReporters(ids []uint64)              { l.thanked = append(l.thanked, ids...) }

// --- harness ---

type fixture struct {
	svc    *Service
	store  *memStore
	msgs   *memMessages
	images *memImages
	live   *liveLog
	users  *usertest.Memory
	words  *filter.Live
	// devices is who has device signals on the banned list, and until when.
	devices *memDevices
	letters *memLetters
	karma   *memKarma
}

// memKarma keeps the karma events it was given, in order.
type memKarma struct{ events []karmaEvent }

type karmaEvent struct {
	user  uint64
	event karma.Event
}

func (k *memKarma) Add(user uint64, e karma.Event) { k.events = append(k.events, karmaEvent{user, e}) }

// memLetters records whose letters on their way were dropped. It refuses
// to drop the letters of someone not banned yet: letters.Send refuses only
// a banned writer, so a drop before the ban is saved lets a letter in
// after it.
type memLetters struct {
	users   *usertest.Memory
	dropped []uint64
	fail    error
}

func (l *memLetters) DropPendingFrom(ctx context.Context, sender uint64) error {
	if l.fail != nil {
		return l.fail
	}
	u, err := l.users.GetByID(ctx, sender)
	if err != nil {
		return err
	}
	if !u.BannedAt(time.Now()) {
		return errors.New("letters dropped before the ban was saved")
	}
	l.dropped = append(l.dropped, sender)
	return nil
}

// memDevices is the banned-device list, by account. matched is the banned
// account each one's last ban named (device.Repository.Ban).
type memDevices struct {
	banned  map[uint64]time.Time
	matched map[uint64]uint64
	network map[uint64]*time.Time // until when a similar device bans on arrival
	match   *device.Match
	seen    []uint64
	asked   []uint64 // the arriving accounts Match was asked about
}

func (d *memDevices) Ban(_ context.Context, user uint64, _ string, _ []byte, t device.Terms) error {
	d.banned[user] = t.Until
	d.matched[user] = t.Matched
	d.network[user] = t.NetworkUntil
	return nil
}

func (d *memDevices) Seen(_ context.Context, user uint64, _ device.Signals) error {
	d.seen = append(d.seen, user)
	return nil
}

func (d *memDevices) Unban(_ context.Context, user uint64) error {
	delete(d.banned, user)
	return nil
}

func (d *memDevices) Suspects(context.Context) ([]device.Suspect, error) { return nil, nil }

// Match matches every browser while match is set, as the device store
// would for a browser on its banned list.
func (d *memDevices) Match(_ context.Context, user uint64, _ device.Signals, _ []byte) (device.Match, bool, error) {
	d.asked = append(d.asked, user)
	if d.match == nil {
		return device.Match{}, false, nil
	}
	return *d.match, true, nil
}

func newFixture(t *testing.T) *fixture {
	users := usertest.NewMemory()
	f := &fixture{
		store:   &memStore{users: users, ipBans: map[string]time.Time{}},
		msgs:    &memMessages{byID: map[uint64]message.Message{}, hidden: map[uint64]bool{}},
		images:  &memImages{byID: map[uint64]media.Media{}, hidden: map[uint64]bool{}, removed: map[uint64]bool{}},
		live:    &liveLog{shared: map[[2]uint64]bool{}},
		users:   users,
		words:   filter.NewLive(filter.New(100, nil)),
		devices: &memDevices{banned: map[uint64]time.Time{}, matched: map[uint64]uint64{}, network: map[uint64]*time.Time{}},
		letters: &memLetters{users: users},
		karma:   &memKarma{},
	}
	f.svc = NewService(Deps{Store: f.store, Users: users, Messages: f.msgs, Writer: noFlush{}, Images: f.images,
		Live: f.live, Filter: f.words, MaxLength: 100, AutoHide: 2, Devices: f.devices, Letters: f.letters, Karma: f.karma})
	return f
}

// expectBanRecorded fails the test unless the last audit row is a ban of
// target by actor (0 for an automatic ban) and karma counted the ban.
func (f *fixture) expectBanRecorded(t *testing.T, target, actor uint64) {
	t.Helper()
	if len(f.store.actions) == 0 {
		t.Fatal("no audit row")
	}
	if last := f.store.actions[len(f.store.actions)-1]; last.Action != ActBan || last.TargetUserID != target || last.ActorID != actor {
		t.Fatalf("audit = %+v, want a ban of %d by %d", last, target, actor)
	}
	if !slices.Contains(f.karma.events, karmaEvent{target, karma.Banned}) {
		t.Fatalf("karma = %v, want %d banned", f.karma.events, target)
	}
}

func (f *fixture) person(t *testing.T, name string, kind user.Kind, role user.Role) auth.Identity {
	t.Helper()
	u, err := f.users.Create(context.Background(), user.User{Kind: kind, Role: role, IPHash: []byte(name),
		Profile: user.Profile{Name: name, Gender: user.GenderOther, Age: 30}})
	if err != nil {
		t.Fatal(err)
	}
	return auth.IdentityOf(u)
}

// --- tests ---

func TestRoleLadder(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	admin := f.person(t, "boss", user.KindMember, user.RoleAdmin)
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	mod2 := f.person(t, "mod2", user.KindMember, user.RoleModerator)
	guest := f.person(t, "guest", user.KindGuest, user.RoleUser)

	if err := f.svc.Kick(ctx, mod, guest.UserID); err != nil {
		t.Fatalf("mod kicks user: %v", err)
	}
	if err := f.svc.Kick(ctx, mod, mod2.UserID); !errors.Is(err, ErrOutranked) {
		t.Fatalf("mod vs mod: %v", err)
	}
	if err := f.svc.Kick(ctx, mod, admin.UserID); !errors.Is(err, ErrOutranked) {
		t.Fatalf("mod vs admin: %v", err)
	}
	if err := f.svc.Kick(ctx, admin, admin.UserID); !errors.Is(err, ErrSelf) {
		t.Fatalf("self: %v", err)
	}
	if err := f.svc.SetRole(ctx, admin, guest.UserID, user.RoleModerator); !errors.Is(err, ErrMembersOnly) {
		t.Fatalf("guests cannot be staff: %v", err)
	}
}

func TestReportVisibilityAndAutoHide(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.person(t, "a", user.KindGuest, user.RoleUser)
	b := f.person(t, "b", user.KindMember, user.RoleUser)
	c := f.person(t, "c", user.KindMember, user.RoleUser)
	f.msgs.byID[10] = message.NewDirect(10, b.UserID, a.UserID, "a", "nasty dm", 0)
	f.msgs.byID[11] = message.NewRoom(11, 1, a.UserID, "a", "spam", 0)

	in := func(id uint64) ReportInput {
		return ReportInput{TargetType: TargetMessage, TargetID: id, Reason: "harassment"}
	}
	if err := f.svc.Report(ctx, c, in(10)); !errors.Is(err, ErrNotVisible) {
		t.Fatalf("outsider reporting a private message: %v", err)
	}
	if err := f.svc.Report(ctx, a, in(11)); !errors.Is(err, ErrReportSelf) {
		t.Fatalf("self report: %v", err)
	}
	if err := f.svc.Report(ctx, b, in(10)); err != nil {
		t.Fatalf("recipient reports: %v", err)
	}
	if err := f.svc.Report(ctx, b, in(10)); !errors.Is(err, ErrAlreadyReported) {
		t.Fatalf("duplicate report: %v", err)
	}

	// Two reports on the room message reach the auto-hide threshold.
	if err := f.svc.Report(ctx, b, in(11)); err != nil {
		t.Fatal(err)
	}
	if f.msgs.hidden[11] {
		t.Fatal("hidden too early")
	}
	if err := f.svc.Report(ctx, c, in(11)); err != nil {
		t.Fatal(err)
	}
	if !f.msgs.hidden[11] || len(f.live.removed) != 1 {
		t.Fatal("message should be auto-hidden and pulled from live screens")
	}
	if got := f.store.reports[0].Evidence; len(got) == 0 {
		t.Fatal("evidence snapshot missing")
	}
}

func TestBanCapsIPBanAndKicks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	troll := f.person(t, "troll", user.KindGuest, user.RoleUser)

	if err := f.svc.Ban(ctx, mod, troll.UserID, 0, true, "spam"); err != nil {
		t.Fatal(err)
	}
	until := f.store.ipBans["troll"]
	if d := time.Until(until); d <= 0 || d > MaxIPBan {
		t.Fatalf("permanent account ban must still cap the IP ban, got %v", d)
	}
	u, _ := f.users.GetByID(ctx, troll.UserID)
	if !u.BannedAt(time.Now().AddDate(50, 0, 0)) {
		t.Fatal("d=0 is a permanent ban")
	}
	if len(f.live.banned) != 1 {
		t.Fatal("a banned user is disconnected immediately")
	}
	if got := f.devices.banned[troll.UserID]; !got.Equal(*u.BannedUntil) {
		t.Fatalf("device ban until %v, want the account's %v", got, u.BannedUntil)
	}
	if err := f.svc.Unban(ctx, mod, troll.UserID); err != nil {
		t.Fatal(err)
	}
	if _, kept := f.devices.banned[troll.UserID]; kept {
		t.Fatal("unban must drop the device signals")
	}
}

func TestWordsReloadLive(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)

	if err := f.svc.AddWord(ctx, mod, "Telegram.me", filter.Mask); !errors.Is(err, ErrInvalidWord) {
		t.Fatalf("phrases can only block: %v", err)
	}
	if err := f.svc.AddWord(ctx, mod, "Telegram.me", filter.Block); err != nil {
		t.Fatal(err)
	}
	if !f.words.Load().Apply("join telegram me now").Blocked {
		t.Fatal("new rule must apply to the live filter immediately")
	}
	if err := f.svc.RemoveWord(ctx, mod, 1); err != nil {
		t.Fatal(err)
	}
	if f.words.Load().Apply("join telegram me now").Blocked {
		t.Fatal("removed rule must stop applying")
	}
}

func TestImageReportsNeedVisibilityAndOnlyHide(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	owner := f.person(t, "owner", user.KindMember, user.RoleUser)
	b := f.person(t, "b", user.KindMember, user.RoleUser)
	c := f.person(t, "c", user.KindMember, user.RoleUser)
	f.images.byID[5] = media.Media{ID: 5, OwnerID: owner.UserID, Key: "k5"}
	report := func(who auth.Identity) error {
		return f.svc.Report(ctx, who, ReportInput{TargetType: TargetMedia, TargetID: 5, Reason: "spam"})
	}

	// A profile photo nobody was shown cannot be reported by guessing its id.
	if err := report(b); !errors.Is(err, ErrNotVisible) {
		t.Fatalf("unseen image: %v", err)
	}
	// Once both choose to get closer, the other side sees the photo and may report it.
	if err := f.users.UpdateCard(ctx, owner.UserID, user.Profile{}, ptr(uint64(5))); err != nil {
		t.Fatal(err)
	}
	f.live.shared[[2]uint64{min(owner.UserID, b.UserID), max(owner.UserID, b.UserID)}] = true
	if err := report(b); err != nil {
		t.Fatalf("photo revealed through a door: %v", err)
	}
	// Posted in the room: anyone may report it.
	f.msgs.byID[20] = message.NewRoom(20, 1, owner.UserID, "owner", "", 5)
	if err := report(c); err != nil {
		t.Fatalf("room image: %v", err)
	}

	// Two reports reach the threshold: hidden, not deleted.
	if !f.images.hidden[5] || f.images.removed[5] {
		t.Fatalf("want hidden and restorable, got hidden=%v removed=%v", f.images.hidden[5], f.images.removed[5])
	}
	// Dismissing every report brings it back.
	mod := f.person(t, "mod", user.KindMember, user.RoleModerator)
	for _, r := range f.store.reports {
		if err := f.svc.Dismiss(ctx, mod, r.ID); err != nil {
			t.Fatal(err)
		}
	}
	if f.images.hidden[5] {
		t.Fatal("image should be restored once all reports are dismissed")
	}
}

// A photo a delete kept, taken down, for its open report stays down when
// the report is dismissed while the account is still deleted: the delete
// took the owner's photos, and the people they sent it to still hold its
// ticket. Once the owner kept the account, a dismissal gives it back, as
// for anyone.
func TestDismissKeepsADeletedAccountsPhotoDown(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	owner := f.person(t, "owner", user.KindMember, user.RoleUser)
	mod := f.person(t, "mod", user.KindMember, user.RoleModerator)
	f.images.byID[5] = media.Media{ID: 5, OwnerID: owner.UserID, Key: "k5"}
	f.images.hidden[5] = true // the delete took it down and kept it
	deletedAt := time.Now()
	if err := f.users.SetDeleted(owner.UserID, &deletedAt); err != nil {
		t.Fatal(err)
	}
	f.store.reports = append(f.store.reports, Report{ID: 1, TargetType: TargetMedia, TargetID: 5, Status: StatusOpen})
	if err := f.svc.Dismiss(ctx, mod, 1); err != nil {
		t.Fatal(err)
	}
	if !f.images.hidden[5] {
		t.Fatal("dismissing the report brought back a photo of a deleted account")
	}

	if err := f.users.SetDeleted(owner.UserID, nil); err != nil { // Keep my account
		t.Fatal(err)
	}
	f.store.reports = append(f.store.reports, Report{ID: 2, TargetType: TargetMedia, TargetID: 5, Status: StatusOpen})
	if err := f.svc.Dismiss(ctx, mod, 2); err != nil {
		t.Fatal(err)
	}
	if f.images.hidden[5] {
		t.Fatal("dismissing the report after Keep my account did not give the photo back")
	}
}

func TestDismissRestoresAutoHiddenMessageButNotRemovedOnes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.person(t, "a", user.KindGuest, user.RoleUser)
	b := f.person(t, "b", user.KindMember, user.RoleUser)
	c := f.person(t, "c", user.KindMember, user.RoleUser)
	mod := f.person(t, "mod", user.KindMember, user.RoleModerator)
	f.msgs.byID[11] = message.NewRoom(11, 1, a.UserID, "a", "fine actually", 0)
	f.msgs.byID[12] = message.NewRoom(12, 1, a.UserID, "a", "really bad", 0)
	for _, who := range []auth.Identity{b, c} {
		if err := f.svc.Report(ctx, who, ReportInput{TargetType: TargetMessage, TargetID: 11, Reason: "spam"}); err != nil {
			t.Fatal(err)
		}
	}
	if !f.msgs.hidden[11] {
		t.Fatal("auto-hide expected")
	}
	if err := f.svc.Dismiss(ctx, mod, 1); err != nil {
		t.Fatal(err)
	}
	if !f.msgs.hidden[11] {
		t.Fatal("restored while a report is still open")
	}
	if err := f.svc.Dismiss(ctx, mod, 2); err != nil {
		t.Fatal(err)
	}
	if f.msgs.hidden[11] {
		t.Fatal("all reports dismissed: the message should be back")
	}

	// A moderator removes 12; a late report on it, once dismissed, must not undo that.
	if err := f.svc.RemoveMessage(ctx, mod, 12); err != nil {
		t.Fatal(err)
	}
	f.store.reports = append(f.store.reports, Report{ID: 99, TargetType: TargetMessage, TargetID: 12, Status: StatusOpen})
	f.store.reports = append(f.store.reports, Report{ID: 98, TargetType: TargetMessage, TargetID: 12, Status: StatusActioned})
	if err := f.svc.Dismiss(ctx, mod, 99); err != nil {
		t.Fatal(err)
	}
	if !f.msgs.hidden[12] {
		t.Fatal("a moderator's removal must stand")
	}
}

func TestContentRemovalFollowsTheRoleLadder(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	admin := f.person(t, "boss", user.KindMember, user.RoleAdmin)
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	b := f.person(t, "b", user.KindMember, user.RoleUser)
	c := f.person(t, "c", user.KindMember, user.RoleUser)
	f.msgs.byID[30] = message.NewRoom(30, 1, admin.UserID, "boss", "admin note", 0)
	f.images.byID[6] = media.Media{ID: 6, OwnerID: admin.UserID, Key: "k6"}

	if err := f.svc.RemoveMessage(ctx, mod, 30); !errors.Is(err, ErrOutranked) {
		t.Fatalf("mod removing the admin's message: %v", err)
	}
	if err := f.svc.RemoveMedia(ctx, mod, 6); !errors.Is(err, ErrOutranked) {
		t.Fatalf("mod removing the admin's image: %v", err)
	}
	// Reports on staff content wait for a human: never auto-hidden. A
	// moderator's line shows it; an admin's cannot be reported at all.
	f.msgs.byID[31] = message.NewRoom(31, 1, mod.UserID, "mod1", "mod note", 0)
	for _, who := range []auth.Identity{b, c} {
		if err := f.svc.Report(ctx, who, ReportInput{TargetType: TargetMessage, TargetID: 31, Reason: "spam"}); err != nil {
			t.Fatal(err)
		}
	}
	if f.msgs.hidden[31] {
		t.Fatal("staff content must not be auto-hidden")
	}
}

func TestRemovalThanksEveryoneWhoReported(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.person(t, "a", user.KindGuest, user.RoleUser)
	b := f.person(t, "b", user.KindMember, user.RoleUser)
	c := f.person(t, "c", user.KindMember, user.RoleUser)
	mod := f.person(t, "mod", user.KindMember, user.RoleModerator)
	f.msgs.byID[40] = message.NewRoom(40, 1, a.UserID, "a", "rude", 0)
	for _, who := range []auth.Identity{b, c} {
		if err := f.svc.Report(ctx, who, ReportInput{TargetType: TargetMessage, TargetID: 40, Reason: "harassment"}); err != nil {
			t.Fatal(err)
		}
	}

	if err := f.svc.RemoveMessage(ctx, mod, 40); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.live.thanked, []uint64{b.UserID, c.UserID}) {
		t.Fatalf("thanked %v, want both reporters", f.live.thanked)
	}
}

// notReady is staff whose second step is not on yet, for actingRole: a
// StaffCheck that says no for the ids in it.
type notReady map[uint64]bool

func (n notReady) IsStaffReady(_ context.Context, u user.User) (bool, error) { return !n[u.ID], nil }

// A staff account without its second step has no staff powers, so it
// keeps none of what shields staff: a moderator outranks it, reports hide
// its lines, and a banned person's browser bans it. With two-step on, it
// is shielded again (review note 59).
func TestStaffWithoutTwoStepIsNotShielded(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	fresh := f.person(t, "fresh", user.KindMember, user.RoleModerator)
	f.svc.Staff = notReady{fresh.UserID: true}

	if err := f.svc.Mute(ctx, mod, fresh.UserID, 30*time.Minute); err != nil {
		t.Fatalf("a moderator muting staff without two-step: %v", err)
	}
	f.msgs.byID[50] = message.NewRoom(50, 1, fresh.UserID, "fresh", "trust me, I am staff", 0)
	for _, name := range []string{"m1", "m2"} {
		member := f.person(t, name, user.KindMember, user.RoleUser)
		if err := f.svc.Report(ctx, member, ReportInput{TargetType: TargetMessage, TargetID: 50, Reason: "spam"}); err != nil {
			t.Fatal(err)
		}
	}
	if !f.msgs.hidden[50] {
		t.Fatal("reports must hide a line from staff without two-step")
	}
	u, _ := f.users.GetByID(ctx, fresh.UserID)
	f.devices.match = &device.Match{BannedID: 30, BannedName: "troll", Until: time.Now().Add(time.Hour), Kind: device.KindID}
	if banned, err := f.svc.AutoBan(ctx, u, device.Signals{device.KindID: []byte("browser")}); err != nil || !banned {
		t.Fatalf("staff without two-step on a banned browser: banned=%v, %v", banned, err)
	}

	f.svc.Staff = notReady{}
	if err := f.svc.Mute(ctx, mod, fresh.UserID, 30*time.Minute); !errors.Is(err, ErrOutranked) {
		t.Fatalf("with two-step on, a moderator must not outrank a moderator: %v", err)
	}
}

// Fresh guests cost nothing to make, so three of them must not be able to
// hide a message. Their reports still reach the queue.
func TestFreshGuestReportsDoNotAutoHide(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	author := f.person(t, "author", user.KindGuest, user.RoleUser)
	f.msgs.byID[50] = message.NewRoom(50, 1, author.UserID, "author", "fine", 0)
	for _, name := range []string{"g1", "g2", "g3"} {
		guest := f.person(t, name, user.KindGuest, user.RoleUser)
		if err := f.svc.Report(ctx, guest, ReportInput{TargetType: TargetMessage, TargetID: 50, Reason: "spam"}); err != nil {
			t.Fatal(err)
		}
	}
	if f.msgs.hidden[50] {
		t.Fatal("fresh guests hid a message")
	}
	if len(f.store.reports) != 3 {
		t.Fatalf("queue has %d reports, want all 3", len(f.store.reports))
	}
	member := f.person(t, "m1", user.KindMember, user.RoleUser)
	member2 := f.person(t, "m2", user.KindMember, user.RoleUser)
	for _, who := range []auth.Identity{member, member2} {
		if err := f.svc.Report(ctx, who, ReportInput{TargetType: TargetMessage, TargetID: 50, Reason: "spam"}); err != nil {
			t.Fatal(err)
		}
	}
	if !f.msgs.hidden[50] {
		t.Fatal("two member reports reach the threshold of 2")
	}
}

func TestUnmuteLiftsAMuteAndFollowsTheLadder(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	mod2 := f.person(t, "mod2", user.KindMember, user.RoleModerator)
	guest := f.person(t, "guest", user.KindGuest, user.RoleUser)
	if err := f.svc.Mute(ctx, mod, guest.UserID, 30*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Unmute(ctx, mod, guest.UserID); err != nil {
		t.Fatal(err)
	}
	u, _ := f.users.GetByID(ctx, guest.UserID)
	if u.MutedUntil != nil {
		t.Fatalf("still muted until %v", u.MutedUntil)
	}
	if !slices.Equal(f.live.unmuted, []uint64{guest.UserID}) {
		t.Fatalf("live unmute sent to %v", f.live.unmuted)
	}
	if last := f.store.actions[len(f.store.actions)-1]; last.Action != ActUnmute || last.ActorID != mod.UserID {
		t.Fatalf("audit = %+v", last)
	}
	if err := f.svc.Unmute(ctx, mod, mod2.UserID); !errors.Is(err, ErrOutranked) {
		t.Fatalf("mod unmuting a mod: %v", err)
	}
}

// A Mute from the report queue never shortens a longer mute: someone the
// spam guard muted for 24 hours stays muted that long after "Mute 30 min".
// A longer Mute still extends a shorter one (review note 20).
func TestMuteNeverShortensALongerMute(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	guest := f.person(t, "guest", user.KindGuest, user.RoleUser)
	spamEnd := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	if err := f.users.SetMute(ctx, guest.UserID, &spamEnd); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Mute(ctx, mod, guest.UserID, 30*time.Minute); err != nil {
		t.Fatal(err)
	}
	u, _ := f.users.GetByID(ctx, guest.UserID)
	if u.MutedUntil == nil || !u.MutedUntil.Equal(spamEnd) {
		t.Fatalf("muted until %v, want the running mute's end %v", u.MutedUntil, spamEnd)
	}
	if err := f.svc.Mute(ctx, mod, guest.UserID, 48*time.Hour); err != nil {
		t.Fatal(err)
	}
	u, _ = f.users.GetByID(ctx, guest.UserID)
	if u.MutedUntil == nil || !u.MutedUntil.After(spamEnd.Add(23*time.Hour)) {
		t.Fatalf("muted until %v, want about 48 hours from now", u.MutedUntil)
	}
}

// A browser on the banned list is banned on arrival, hands-off: until the
// old ban ends, its devices join the list, it is kicked, and the audit log
// says it was automatic. Staff are never banned this way, and no match
// bans no one.
func TestAutoBanOnABannedBrowser(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	again := f.person(t, "again", user.KindGuest, user.RoleUser)
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	signals := device.Signals{device.KindID: []byte("browser")}
	u, _ := f.users.GetByID(ctx, again.UserID)

	if banned, err := f.svc.AutoBan(ctx, u, signals); err != nil || banned {
		t.Fatalf("no match: banned=%v, %v", banned, err)
	}
	// The store skips a similar device for an account a moderator
	// unbanned, so it must be told whose browser it is (review note 31).
	if !slices.Equal(f.devices.asked, []uint64{again.UserID}) {
		t.Fatalf("Match asked about %v, want the arriving account %d", f.devices.asked, again.UserID)
	}

	until := time.Now().Add(3 * time.Hour).Truncate(time.Second)
	f.devices.match = &device.Match{BannedID: 30, BannedName: "troll", Until: until, Kind: device.KindID}
	banned, err := f.svc.AutoBan(ctx, u, signals)
	if err != nil || !banned {
		t.Fatalf("match: banned=%v, %v", banned, err)
	}
	u, _ = f.users.GetByID(ctx, again.UserID)
	if u.BannedUntil == nil || !u.BannedUntil.Equal(until) {
		t.Fatalf("banned until %v, want the old ban's %v", u.BannedUntil, until)
	}
	if !slices.Contains(f.devices.seen, again.UserID) || !f.devices.banned[again.UserID].Equal(until) {
		t.Fatal("the new account's devices must join the list, so the next one is caught too")
	}
	if len(f.live.banned) != 1 {
		t.Fatal("not kicked")
	}
	last := f.store.actions[len(f.store.actions)-1]
	if last.Action != ActBan || last.ActorID != 0 || !strings.Contains(last.Detail, "automatic: same browser as banned troll") {
		t.Fatalf("audit = %+v", last)
	}

	staff, _ := f.users.GetByID(ctx, mod.UserID)
	if banned, _ := f.svc.AutoBan(ctx, staff, signals); banned {
		t.Fatal("staff must never be banned automatically")
	}
}

// Only the same browser copies the old ban whole. A similar device on the
// banned network may be a stranger with the same phone, so its automatic
// ban lasts at most MaxIPBan, like a network ban, and names the account it
// matched, so the desk lists it. The cap never makes a ban longer.
func TestAutoBanCopiesTheWholeBanOnlyForTheSameBrowser(t *testing.T) {
	soon := time.Now().Add(3 * time.Hour).Truncate(time.Second)
	const similar = "automatic: similar device on the same network as banned troll"
	for _, tc := range []struct {
		name    string
		kind    device.Kind
		old     time.Time // when the matched ban ends
		capped  bool      // the new ban ends MaxIPBan from now instead
		matched uint64
		why     string
	}{
		{"the same browser copies a permanent ban", device.KindID, forever, false, 0, "automatic: same browser as banned troll"},
		{"a similar device gets at most MaxIPBan", device.KindPrint, forever, true, 30, similar},
		{"a similar device keeps a shorter ban", device.KindPrint, soon, false, 30, similar},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			twin := f.person(t, "twin", user.KindGuest, user.RoleUser)
			u, _ := f.users.GetByID(ctx, twin.UserID)
			f.devices.match = &device.Match{BannedID: 30, BannedName: "troll", Until: tc.old, Kind: tc.kind}
			start := time.Now()
			if banned, err := f.svc.AutoBan(ctx, u, device.Signals{tc.kind: []byte("signal")}); err != nil || !banned {
				t.Fatalf("banned=%v, %v", banned, err)
			}
			u, _ = f.users.GetByID(ctx, twin.UserID)
			if u.BannedUntil == nil {
				t.Fatal("not banned")
			}
			got := *u.BannedUntil
			if tc.capped && (got.Before(start.Add(MaxIPBan)) || got.After(time.Now().Add(MaxIPBan))) {
				t.Fatalf("banned until %v, want %v from now", got, MaxIPBan)
			}
			if !tc.capped && !got.Equal(tc.old) {
				t.Fatalf("banned until %v, want the old ban's %v", got, tc.old)
			}
			if !f.devices.banned[twin.UserID].Equal(got) || f.devices.matched[twin.UserID] != tc.matched {
				t.Fatalf("devices listed until %v naming %d, want %v naming %d",
					f.devices.banned[twin.UserID], f.devices.matched[twin.UserID], got, tc.matched)
			}
			if !slices.Equal(f.live.banned, []uint64{twin.UserID}) {
				t.Fatalf("kicked %v", f.live.banned)
			}
			last := f.store.actions[len(f.store.actions)-1]
			if want := tc.why + "; until " + got.UTC().Format(time.DateTime); last.ActorID != 0 || last.Detail != want {
				t.Fatalf("audit = %+v, want detail %q", last, want)
			}
		})
	}
}

// The network time a ban lists is how long a similar device on the
// banned network is banned on arrival (SPEC 3). A moderator's ban starts
// it, never past the ban's end; an automatic ban on the same browser keeps
// the time of the ban it matched; one on a similar device starts none, so
// a chain of look-alikes cannot stretch it (findings F98 and F106).
func TestBansListTheirNetworkTime(t *testing.T) {
	ctx := context.Background()
	soon := time.Now().Add(3 * time.Hour).Truncate(time.Second)
	later := time.Now().Add(72 * time.Hour).Truncate(time.Second)
	t.Run("a moderator's ban starts it, never past the ban's end", func(t *testing.T) {
		for _, d := range []time.Duration{0, time.Hour} { // 0 is permanent
			f := newFixture(t)
			mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
			troll := f.person(t, "troll", user.KindGuest, user.RoleUser)
			start := time.Now()
			if err := f.svc.Ban(ctx, mod, troll.UserID, d, false, "spam"); err != nil {
				t.Fatal(err)
			}
			got := f.devices.network[troll.UserID]
			if got == nil {
				t.Fatalf("a %v ban lists no network time", d)
			}
			if u, _ := f.users.GetByID(ctx, troll.UserID); d > 0 && !got.Equal(*u.BannedUntil) {
				t.Fatalf("a %v ban lists network time until %v, want its end %v", d, got, u.BannedUntil)
			}
			if d == 0 && (got.Before(start.Add(device.NetworkMatchFor)) || got.After(time.Now().Add(device.NetworkMatchFor))) {
				t.Fatalf("a permanent ban lists network time until %v, want %v from now", got, device.NetworkMatchFor)
			}
		}
	})
	for _, tc := range []struct {
		name    string
		match   device.Match
		want    *time.Time
		matched uint64
	}{
		{"the same browser keeps the matched ban's time",
			device.Match{BannedID: 30, Kind: device.KindID, Until: forever, NetworkUntil: &later}, &later, 0},
		{"the same browser keeps it only until its own ban ends",
			device.Match{BannedID: 30, Kind: device.KindID, Until: soon, NetworkUntil: &later}, &soon, 0},
		{"the same browser after the time ended lists none",
			device.Match{BannedID: 30, Kind: device.KindID, Until: forever}, nil, 0},
		{"a similar device starts none",
			device.Match{BannedID: 30, Kind: device.KindPrint, Until: forever, NetworkUntil: &later}, nil, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			twin := f.person(t, "twin", user.KindGuest, user.RoleUser)
			u, _ := f.users.GetByID(ctx, twin.UserID)
			m := tc.match
			m.BannedName = "troll"
			f.devices.match = &m
			if banned, err := f.svc.AutoBan(ctx, u, device.Signals{m.Kind: []byte("signal")}); err != nil || !banned {
				t.Fatalf("banned=%v, %v", banned, err)
			}
			got := f.devices.network[twin.UserID]
			if (got == nil) != (tc.want == nil) || (got != nil && !got.Equal(*tc.want)) {
				t.Fatalf("network time until %v, want %v", got, tc.want)
			}
			if f.devices.matched[twin.UserID] != tc.matched {
				t.Fatalf("the ban names %d, want %d", f.devices.matched[twin.UserID], tc.matched)
			}
		})
	}
}

// "Same ban as" on the desk is a moderator's ban. It names no match, so
// the account leaves the desk's evasion list once a moderator decided.
func TestModeratorBanAfterAutoBanNamesNoMatch(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	twin := f.person(t, "twin", user.KindGuest, user.RoleUser)
	u, _ := f.users.GetByID(ctx, twin.UserID)
	f.devices.match = &device.Match{BannedID: 30, BannedName: "troll", Until: forever, Kind: device.KindPrint}
	if banned, err := f.svc.AutoBan(ctx, u, device.Signals{device.KindPrint: []byte("phone")}); err != nil || !banned {
		t.Fatalf("automatic ban: banned=%v, %v", banned, err)
	}
	if err := f.svc.Ban(ctx, mod, twin.UserID, 0, false, "same device as banned troll"); err != nil {
		t.Fatal(err)
	}
	if got := f.devices.matched[twin.UserID]; got != 0 || !f.devices.banned[twin.UserID].Equal(forever) {
		t.Fatalf("devices listed until %v naming %d, want forever naming no one", f.devices.banned[twin.UserID], got)
	}
}

// A ban by a moderator, and an automatic one, drop the letters the banned
// person has on their way, once the ban is saved (memLetters checks it).
// A refused ban drops nothing.
func TestBanDropsLettersOnTheirWay(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	mod2 := f.person(t, "mod2", user.KindMember, user.RoleModerator)
	troll := f.person(t, "troll", user.KindMember, user.RoleUser)
	again := f.person(t, "again", user.KindMember, user.RoleUser)

	if err := f.svc.Ban(ctx, mod, mod2.UserID, time.Hour, false, ""); !errors.Is(err, ErrOutranked) {
		t.Fatalf("mod banning a mod: %v", err)
	}
	if len(f.letters.dropped) != 0 {
		t.Fatalf("a refused ban dropped the letters of %v", f.letters.dropped)
	}
	if err := f.svc.Ban(ctx, mod, troll.UserID, time.Hour, false, "harassment"); err != nil {
		t.Fatal(err)
	}
	f.devices.match = &device.Match{BannedID: troll.UserID, BannedName: "troll", Until: time.Now().Add(time.Hour), Kind: device.KindID}
	u, _ := f.users.GetByID(ctx, again.UserID)
	if banned, err := f.svc.AutoBan(ctx, u, device.Signals{device.KindID: []byte("browser")}); err != nil || !banned {
		t.Fatalf("automatic ban: banned=%v, %v", banned, err)
	}
	if want := []uint64{troll.UserID, again.UserID}; !slices.Equal(f.letters.dropped, want) {
		t.Fatalf("letters dropped for %v, want %v", f.letters.dropped, want)
	}
}

// A failed letter delete does not fail the ban: the ban, the kick, karma,
// the report close-out and the audit row all happen, and the moderator
// sees success. An error would only get the ban sent again, counted
// twice; the janitor's sweep deletes the letters instead.
func TestBanKicksEvenWhenLettersFail(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mod := f.person(t, "mod1", user.KindMember, user.RoleModerator)
	troll := f.person(t, "troll", user.KindMember, user.RoleUser)
	f.store.reports = append(f.store.reports, Report{ID: 1, TargetType: TargetUser, TargetID: troll.UserID, Status: StatusOpen})
	f.letters.fail = errors.New("disk full")

	if err := f.svc.Ban(ctx, mod, troll.UserID, time.Hour, false, ""); err != nil {
		t.Fatalf("ban with letters failing: %v; want success", err)
	}
	u, _ := f.users.GetByID(ctx, troll.UserID)
	if !u.BannedAt(time.Now()) || !slices.Equal(f.live.banned, []uint64{troll.UserID}) {
		t.Fatalf("banned=%v, kicked %v: a letters failure must not stop the ban or the kick",
			u.BannedAt(time.Now()), f.live.banned)
	}
	if f.store.reports[0].Status != StatusActioned {
		t.Fatalf("report on the troll is %q, want %q", f.store.reports[0].Status, StatusActioned)
	}
	f.expectBanRecorded(t, troll.UserID, mod.UserID)
}

// Nothing runs AutoBan again for an account it banned, and for the same
// browser its audit row is the only place a moderator can find the ban.
// So a letters failure still bans, kicks, counts karma and logs, with no
// error: the janitor's sweep deletes the letters.
func TestAutoBanIsLoggedEvenWhenLettersFail(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	again := f.person(t, "again", user.KindMember, user.RoleUser)
	u, _ := f.users.GetByID(ctx, again.UserID)
	f.letters.fail = errors.New("database is locked")
	f.devices.match = &device.Match{BannedID: 30, BannedName: "troll", Until: forever, Kind: device.KindID}

	banned, err := f.svc.AutoBan(ctx, u, device.Signals{device.KindID: []byte("browser")})
	if !banned || err != nil {
		t.Fatalf("banned=%v, %v; want banned, with no error", banned, err)
	}
	if u, _ = f.users.GetByID(ctx, again.UserID); !u.BannedAt(time.Now()) || !slices.Equal(f.live.banned, []uint64{again.UserID}) {
		t.Fatalf("banned=%v, kicked %v", u.BannedAt(time.Now()), f.live.banned)
	}
	f.expectBanRecorded(t, again.UserID, 0)
	if want := "automatic: same browser as banned troll; until 9999-12-31 00:00:00"; f.store.actions[len(f.store.actions)-1].Detail != want {
		t.Fatalf("audit detail %q, want %q", f.store.actions[len(f.store.actions)-1].Detail, want)
	}
}

// An admin cannot be reported: reports go to the admin, and three of them
// must never hide an admin's line. An admin's own reports have no limit.
func TestAnAdminCannotBeReportedAndReportsWithoutLimit(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	admin := f.person(t, "boss", user.KindMember, user.RoleAdmin)
	mod := f.person(t, "mod", user.KindMember, user.RoleModerator)
	a := f.person(t, "a", user.KindMember, user.RoleUser)
	f.msgs.byID[20] = message.NewRoom(20, 1, admin.UserID, "boss", "a notice", 0)
	f.msgs.byID[21] = message.NewRoom(21, 1, mod.UserID, "mod", "a word", 0)

	msg := func(id uint64) ReportInput {
		return ReportInput{TargetType: TargetMessage, TargetID: id, Reason: "harassment"}
	}
	if err := f.svc.Report(ctx, a, msg(20)); !errors.Is(err, ErrReportAdmin) {
		t.Fatalf("a report of an admin's line: %v, want ErrReportAdmin", err)
	}
	if err := f.svc.Report(ctx, a, ReportInput{TargetType: TargetUser, TargetID: admin.UserID, Reason: "spam"}); !errors.Is(err, ErrReportAdmin) {
		t.Fatalf("a report of an admin: %v, want ErrReportAdmin", err)
	}
	if got := len(f.store.reports); got != 0 {
		t.Fatalf("%d reports kept against an admin, want 0", got)
	}
	if err := f.svc.Report(ctx, a, msg(21)); err != nil {
		t.Fatalf("a moderator can be reported: %v", err)
	}

	for i := range 12 {
		id := uint64(100 + i)
		f.msgs.byID[id] = message.NewRoom(id, 1, a.UserID, "a", "a line", 0)
		if err := f.svc.Report(ctx, admin, msg(id)); err != nil {
			t.Fatalf("report %d by an admin: %v", i+1, err)
		}
	}
}
