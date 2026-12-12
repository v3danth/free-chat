package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/device"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/user"
)

const (
	contextMessages = 10
	// MaxIPBan caps network bans: Indian mobile carriers share one IP
	// across many people (CGNAT), so a long network ban punishes
	// strangers. An automatic ban on a similar device from a banned
	// network (AutoBan) is capped the same way, for the same reason, and
	// so is the network ban the janitor leaves when it erases a banned
	// account (internal/janitor).
	MaxIPBan = 7 * 24 * time.Hour
	maxNote  = 500
	maxWord  = 64
)

// forever is the end of a permanent ban: a date no ban outlives.
var forever = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)

type Store interface {
	ListWords(ctx context.Context) ([]Word, error)
	AddWord(ctx context.Context, word string, action filter.Action, actor uint64) error
	RemoveWord(ctx context.Context, id uint64) (string, error)
	BanIP(ctx context.Context, ipHash []byte, until time.Time, reason string, actor uint64) error
	CreateReport(ctx context.Context, r Report) error
	CountOpen(ctx context.Context, t TargetType, targetID uint64) (int, error)
	// CountTrustedOpen counts the open reports on a target whose reporter
	// is a member or has had their account for at least minAge.
	CountTrustedOpen(ctx context.Context, t TargetType, targetID uint64, minAge time.Duration) (int, error)
	// GetReport returns one report, whatever its status.
	GetReport(ctx context.Context, id uint64) (Report, error)
	// WasActioned reports whether a moderator ever acted on a target.
	WasActioned(ctx context.Context, t TargetType, targetID uint64) (bool, error)
	ListReports(ctx context.Context, status Status, limit int) ([]Report, error)
	SetReportStatus(ctx context.Context, id uint64, status Status, actor uint64) error
	// ResolveTarget closes every open report on a target and returns who
	// filed them.
	ResolveTarget(ctx context.Context, t TargetType, targetID uint64, status Status, actor uint64) ([]uint64, error)
	Log(ctx context.Context, a Action) error
	ListActions(ctx context.Context, limit int) ([]Action, error)
}

type Users interface {
	GetByID(ctx context.Context, id uint64) (user.User, error)
	SetBan(ctx context.Context, id uint64, until *time.Time) error
	SetMute(ctx context.Context, id uint64, until *time.Time) error
	SetRole(ctx context.Context, id uint64, role user.Role) error
}

type Messages interface {
	Get(ctx context.Context, id uint64) (message.Message, error)
	Before(ctx context.Context, m message.Message, n int) ([]message.Message, error)
	BySender(ctx context.Context, senderID uint64, limit int) ([]message.Message, error)
	Hide(ctx context.Context, id uint64) error
	Unhide(ctx context.Context, id uint64) error
	// MediaSeenBy: the image was in a room message, or in viewer's own DMs.
	MediaSeenBy(ctx context.Context, mediaID, viewer uint64) (bool, error)
}

type Images interface {
	Get(ctx context.Context, id uint64) (media.Media, error)
	Remove(ctx context.Context, id, actorID uint64, banHash bool) (media.Media, error)
	// Hide takes an image down but keeps it restorable; Restore undoes it.
	Hide(ctx context.Context, id uint64) (media.Media, error)
	Restore(ctx context.Context, id uint64) (bool, error)
}

// Flusher makes sure queued messages are in the database before they are
// looked up.
type Flusher interface {
	Flush(ctx context.Context) error
}

// Live applies decisions to connected users immediately.
type Live interface {
	Kick(userID uint64, code, text string, until time.Time)
	// Ban disconnects a banned user like Kick, and ends their chats at once
	// with no letter to follow (review note 22).
	Ban(userID uint64, text string, until time.Time)
	Mute(userID uint64, until time.Time)
	Unmute(userID uint64)
	RemoveMessage(m message.Message)
	RemoveMedia(mediaID uint64)
	UpdateUser(u user.User)
	// PhotosShared: a and b both chose to get closer, so each sees the
	// other's profile photo.
	PhotosShared(a, b uint64) bool
	// ThankReporters tells reporters that their report led to action.
	ThankReporters(ids []uint64)
}

type Deps struct {
	Store     Store
	Users     Users
	Messages  Messages
	Writer    Flusher
	Images    Images
	Live      Live
	Filter    *filter.Live
	MaxLength int
	// AutoHide is how many open reports from trusted reporters hide a
	// message or image pending review (see trustedReporterAge).
	AutoHide int
	// Devices keeps banned accounts' device signals for moderators
	// (internal/device); nil keeps none.
	Devices Devices
	// Letters drops a banned account's letters still on their way
	// (internal/letters); nil drops none.
	Letters Letters
	// Karma records moderation outcomes for trust scores; nil records
	// nothing. Scores reads them for the desk.
	Karma  KarmaRecorder
	Scores KarmaScores
	// Staff says whether a staff account may use staff powers yet
	// (auth.Service.IsStaffReady); nil treats every staff account as ready.
	Staff StaffCheck
	// Networks watches the network a banned account was made on, for
	// WatchFor; nil watches none.
	Networks *NetworkWatch
}

// watchNetwork watches the network u was made on, after a ban of u.
func (s *Service) watchNetwork(ctx context.Context, u user.User) error {
	if s.Networks == nil {
		return nil
	}
	return s.Networks.Watch(ctx, u.NetHash, time.Now().Add(WatchFor))
}

// StaffCheck says whether u may use staff powers: with STAFF_TWO_STEP,
// only once their second step is on.
type StaffCheck interface {
	IsStaffReady(ctx context.Context, u user.User) (bool, error)
}

// actingRole is the role u is treated with: their own once they may use
// staff powers, a plain user's before that. A staff account without its
// second step has no staff powers, so it must not keep what shields
// staff either: reports hide its lines, it is banned on a banned
// person's device like anyone, and any moderator outranks it. Otherwise a
// stolen staff password alone could buy a trusted badge that reports
// cannot stop (review note 59).
func (s *Service) actingRole(ctx context.Context, u user.User) (user.Role, error) {
	if s.Staff == nil || !u.Role.AtLeast(user.RoleModerator) {
		return u.Role, nil
	}
	ready, err := s.Staff.IsStaffReady(ctx, u)
	if err != nil {
		return u.Role, fmt.Errorf("check staff two-step of user %d: %w", u.ID, err)
	}
	if !ready {
		return user.RoleUser, nil
	}
	return u.Role, nil
}

// KarmaRecorder takes karma events without waiting (karma.Recorder).
type KarmaRecorder interface {
	Add(user uint64, e karma.Event)
}

// karma records that user did e, when there is a recorder.
func (s *Service) karma(user uint64, e karma.Event) {
	if s.Karma != nil {
		s.Karma.Add(user, e)
	}
}

// dropPendingLetters deletes the letters userID wrote that have not
// arrived. A letter lands hours after it is written, so without this a
// person banned for harassing someone would still reach them. Call it
// after SetBan: letters.Send refuses a banned writer, so no letter can
// slip in after the drop. A failed drop is logged, not returned: the ban
// already stands, letters.Due holds the letters back while it runs, and
// the janitor's next sweep deletes them (letters.DropPendingFromBanned).
// An error would only make a moderator send the ban again, which counts
// it twice in karma and the audit log.
func (s *Service) dropPendingLetters(ctx context.Context, userID uint64) {
	if s.Letters == nil {
		return
	}
	if err := s.Letters.DropPendingFrom(ctx, userID); err != nil {
		slog.Warn("drop banned writer's letters", "user", userID, "err", err)
	}
}

// KarmaScores reads trust scores for the desk.
type KarmaScores interface {
	Scores(ctx context.Context, users []uint64) (map[uint64]karma.Score, error)
}

// Devices is the device-signal store moderation needs.
type Devices interface {
	Seen(ctx context.Context, user uint64, s device.Signals) error
	// Ban lists user's devices on terms t (device.ModeratorTerms,
	// device.AutoTerms).
	Ban(ctx context.Context, user uint64, name string, ipHash []byte, t device.Terms) error
	Unban(ctx context.Context, user uint64) error
	Suspects(ctx context.Context) ([]device.Suspect, error)
	// Match is the running ban that user's browser matches strongly, if
	// any. user is the arriving account: a similar device never matches
	// for an account a moderator has unbanned.
	Match(ctx context.Context, user uint64, s device.Signals, ipHash []byte) (device.Match, bool, error)
}

// Letters is the letter store moderation needs.
type Letters interface {
	DropPendingFrom(ctx context.Context, sender uint64) error
}

// trustedReporterAge is how old a guest account must be before its reports
// count toward auto-hide. Guests cost nothing to make, so without it three
// fresh guests could take down any message or photo. Thirty minutes is
// longer than a raid lasts and shorter than a real visit; members count at
// once. Every report still goes to the queue.
const trustedReporterAge = 30 * time.Minute

type Service struct {
	Deps
	reports *ratelimit.Limiter
}

func NewService(d Deps) *Service {
	return &Service{Deps: d, reports: ratelimit.New(ratelimit.Config{Rate: 4, Window: 10 * time.Minute})}
}

// ---------------------------------------------------------------------------
// Reporting (any user)
// ---------------------------------------------------------------------------

type ReportInput struct {
	TargetType TargetType
	TargetID   uint64
	Reason     Reason
	Note       string
}

func ParseReport(targetType, reason string, targetID uint64, note string) (ReportInput, error) {
	t := TargetType(targetType)
	if (t != TargetMessage && t != TargetMedia && t != TargetUser) || targetID == 0 || !reasons[Reason(reason)] {
		return ReportInput{}, ErrInvalidReport
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxNote {
		return ReportInput{}, ErrInvalidReport
	}
	return ReportInput{TargetType: t, TargetID: targetID, Reason: Reason(reason), Note: note}, nil
}

func (s *Service) Report(ctx context.Context, reporter auth.Identity, in ReportInput) error {
	if !reporter.Role.Unlimited() && !s.reports.Allow(reporter.UserID) {
		return ErrReportRate
	}
	evidence, targetUser, err := s.evidence(ctx, reporter.UserID, in)
	if err != nil {
		return err
	}
	if targetUser == reporter.UserID {
		return ErrReportSelf
	}
	// An admin is who reports go to, so one against them has nobody
	// above to read it. The owner's rule, 2026-12-12.
	if target, err := s.Users.GetByID(ctx, targetUser); err == nil && target.Role == user.RoleAdmin {
		return ErrReportAdmin
	}
	raw, err := json.Marshal(evidence)
	if err != nil {
		return err
	}
	reporterID := reporter.UserID
	if err := s.Store.CreateReport(ctx, Report{
		ReporterID: &reporterID, TargetType: in.TargetType, TargetID: in.TargetID,
		TargetUserID: &targetUser, Reason: in.Reason, Note: in.Note, Evidence: raw,
	}); err != nil {
		return err
	}
	return s.maybeAutoHide(ctx, in, evidence, targetUser)
}

// evidence snapshots the target and returns whose it is. A private message
// can only be reported by someone in that conversation.
func (s *Service) evidence(ctx context.Context, reporter uint64, in ReportInput) (Evidence, uint64, error) {
	switch in.TargetType {
	case TargetMessage:
		if err := s.Writer.Flush(ctx); err != nil {
			return Evidence{}, 0, err
		}
		m, err := s.Messages.Get(ctx, in.TargetID)
		if err != nil {
			return Evidence{}, 0, err
		}
		if !m.Involves(reporter) {
			return Evidence{}, 0, ErrNotVisible
		}
		before, err := s.Messages.Before(ctx, m, contextMessages)
		if err != nil {
			return Evidence{}, 0, err
		}
		ev := Evidence{Message: ptr(evidenceMessage(m))}
		for _, b := range before {
			ev.Context = append(ev.Context, evidenceMessage(b))
		}
		return ev, m.SenderID, nil
	case TargetMedia:
		m, err := s.Images.Get(ctx, in.TargetID)
		if err != nil {
			return Evidence{}, 0, err
		}
		seen, err := s.imageSeenBy(ctx, m, reporter)
		if err != nil {
			return Evidence{}, 0, err
		}
		if !seen {
			return Evidence{}, 0, ErrNotVisible
		}
		img := EvidenceImage{ID: m.ID, OwnerID: m.OwnerID, URL: mediapath.OwnURL(m.ID, mediapath.Full), Voice: mediapath.Voice(m.Key)}
		return Evidence{Image: &img}, m.OwnerID, nil
	default:
		u, err := s.Users.GetByID(ctx, in.TargetID)
		if err != nil {
			return Evidence{}, 0, err
		}
		return Evidence{User: &EvidenceUser{
			ID: u.ID, Kind: string(u.Kind), Name: u.Profile.Name, Age: u.Profile.Age,
			About: u.Profile.About, Location: u.Profile.Location, Country: u.Country,
		}}, u.ID, nil
	}
}

// imageSeenBy decides whether viewer could have seen an image: posted in a
// room, sent in their own private chats, or the profile photo of someone
// they have an open door with. Anything else cannot be reported by them.
func (s *Service) imageSeenBy(ctx context.Context, m media.Media, viewer uint64) (bool, error) {
	if m.OwnerID == viewer {
		return true, nil // reporting yourself is refused later, with a clearer error
	}
	seen, err := s.Messages.MediaSeenBy(ctx, m.ID, viewer)
	if err != nil || seen {
		return seen, err
	}
	owner, err := s.Users.GetByID(ctx, m.OwnerID)
	if errors.Is(err, user.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return owner.PhotoID != nil && *owner.PhotoID == m.ID && s.Live.PhotosShared(viewer, owner.ID), nil
}

// maybeAutoHide takes reported content down pending review once enough
// trusted people report it. It hides, never deletes: dismissing the reports
// brings it back. Reports against a user, and content by staff who may
// use staff powers (actingRole: two-step on, while it is needed), are
// never auto-actioned; that needs a human.
func (s *Service) maybeAutoHide(ctx context.Context, in ReportInput, ev Evidence, author uint64) error {
	if in.TargetType == TargetUser {
		return nil
	}
	if u, err := s.Users.GetByID(ctx, author); err == nil {
		if role, err := s.actingRole(ctx, u); err != nil || role.AtLeast(user.RoleModerator) {
			return err
		}
	}
	n, err := s.Store.CountTrustedOpen(ctx, in.TargetType, in.TargetID, trustedReporterAge)
	if err != nil || n < s.AutoHide {
		return err
	}
	if in.TargetType == TargetMessage {
		if err := s.Messages.Hide(ctx, in.TargetID); err != nil {
			return err
		}
		s.Live.RemoveMessage(toMessage(*ev.Message))
	} else {
		if _, err := s.Images.Hide(ctx, in.TargetID); err != nil {
			return err
		}
		s.Live.RemoveMedia(in.TargetID)
	}
	return s.Store.Log(ctx, Action{Action: ActAutoHide, TargetID: in.TargetID,
		Detail: fmt.Sprintf("%s hidden after %d reports", in.TargetType, n)})
}

// ---------------------------------------------------------------------------
// Moderator actions
// ---------------------------------------------------------------------------

func (s *Service) RemoveMessage(ctx context.Context, actor auth.Identity, id uint64) error {
	if err := s.Writer.Flush(ctx); err != nil {
		return err
	}
	m, err := s.Messages.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := s.mayActOn(ctx, actor, m.SenderID); err != nil {
		return err
	}
	if err := s.Messages.Hide(ctx, id); err != nil {
		return err
	}
	s.Live.RemoveMessage(m)
	return s.closeOut(ctx, actor, Action{Action: ActRemoveMessage, TargetUserID: m.SenderID, TargetName: m.SenderName, TargetID: id},
		TargetMessage, id)
}

func (s *Service) RemoveMedia(ctx context.Context, actor auth.Identity, id uint64) error {
	img, err := s.Images.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := s.mayActOn(ctx, actor, img.OwnerID); err != nil {
		return err
	}
	m, err := s.Images.Remove(ctx, id, actor.UserID, true)
	if err != nil {
		return err
	}
	s.Live.RemoveMedia(id)
	return s.closeOut(ctx, actor, Action{Action: ActRemoveMedia, TargetUserID: m.OwnerID, TargetID: id,
		Detail: "image removed and its hash banned"}, TargetMedia, id)
}

func (s *Service) Kick(ctx context.Context, actor auth.Identity, userID uint64) error {
	u, err := s.target(ctx, actor, userID)
	if err != nil {
		return err
	}
	s.Live.Kick(u.ID, "kicked", "A moderator removed you from the chat.", time.Time{})
	s.karma(u.ID, karma.Kicked)
	return s.log(ctx, actor, Action{Action: ActKick, TargetUserID: u.ID, TargetName: u.Profile.Name})
}

func (s *Service) Mute(ctx context.Context, actor auth.Identity, userID uint64, d time.Duration) error {
	u, err := s.target(ctx, actor, userID)
	if err != nil {
		return err
	}
	until := u.MuteEnd(time.Now().Add(d))
	if err := s.Users.SetMute(ctx, u.ID, &until); err != nil {
		return err
	}
	s.Live.Mute(u.ID, until)
	return s.log(ctx, actor, Action{Action: ActMute, TargetUserID: u.ID, TargetName: u.Profile.Name, Detail: d.String()})
}

// Unmute lifts a mute early, for a mute given by mistake or one that has
// done its job. It follows the same role ladder as Mute.
func (s *Service) Unmute(ctx context.Context, actor auth.Identity, userID uint64) error {
	u, err := s.target(ctx, actor, userID)
	if err != nil {
		return err
	}
	if err := s.Users.SetMute(ctx, u.ID, nil); err != nil {
		return err
	}
	s.Live.Unmute(u.ID)
	return s.log(ctx, actor, Action{Action: ActUnmute, TargetUserID: u.ID, TargetName: u.Profile.Name})
}

// Ban blocks the account (d == 0 is permanent), revokes its sessions,
// drops the letters it has on their way, and with ipToo also bans its
// network for at most MaxIPBan.
func (s *Service) Ban(ctx context.Context, actor auth.Identity, userID uint64, d time.Duration, ipToo bool, reason string) error {
	u, err := s.target(ctx, actor, userID)
	if err != nil {
		return err
	}
	until := forever
	if d > 0 {
		until = time.Now().Add(d)
	}
	if err := s.Users.SetBan(ctx, u.ID, &until); err != nil {
		return err
	}
	detail := "until " + until.Format(time.DateTime)
	if ipToo && len(u.IPHash) > 0 {
		ipUntil := time.Now().Add(min(MaxIPBan, d))
		if d == 0 {
			ipUntil = time.Now().Add(MaxIPBan)
		}
		if err := s.Store.BanIP(ctx, u.IPHash, ipUntil, reason, actor.UserID); err != nil {
			return err
		}
		detail += "; network until " + ipUntil.Format(time.DateTime)
	}
	if s.Devices != nil {
		// The signal outlives the account: a banned guest is deleted after
		// the retention, but their device stays on the list until the ban
		// ends. A moderator has now decided, so the ban names no match and
		// leaves the evasion list (AutoBan).
		if err := s.Devices.Ban(ctx, u.ID, u.Profile.Name, u.IPHash, device.ModeratorTerms(until, time.Now())); err != nil {
			return err
		}
	}
	if err := s.watchNetwork(ctx, u); err != nil {
		return err
	}
	s.Live.Ban(u.ID, "You have been banned.", until)
	s.dropPendingLetters(ctx, u.ID)
	s.karma(u.ID, karma.Banned)
	if reason != "" {
		detail += "; " + reason
	}
	return s.closeOut(ctx, actor, Action{Action: ActBan, TargetUserID: u.ID, TargetName: u.Profile.Name, Detail: detail},
		TargetUser, u.ID)
}

// Unban lifts the ban and takes the account's devices off the list. A
// similar device never bans this account on arrival again
// (device.Repository.Unban): a moderator has looked, and a stranger with
// the same phone on a banned network was otherwise banned again at their
// next connect (review note 31).
func (s *Service) Unban(ctx context.Context, actor auth.Identity, userID uint64) error {
	u, err := s.target(ctx, actor, userID)
	if err != nil {
		return err
	}
	if err := s.Users.SetBan(ctx, u.ID, nil); err != nil {
		return err
	}
	if s.Devices != nil {
		if err := s.Devices.Unban(ctx, u.ID); err != nil {
			return err
		}
	}
	return s.log(ctx, actor, Action{Action: ActUnban, TargetUserID: u.ID, TargetName: u.Profile.Name})
}

// AutoBan bans u at once, with no moderator, when its browser strongly
// matches a running ban (device.Repository.Match): the same browser, or a
// similar device on the banned account's network. Moderation is meant to
// be hands-off; autoBanTerms says how long each kind of match is banned.
// Its devices join the list, so the next account is caught too, its
// letters on their way are dropped, as Ban drops them, and the audit log
// says it was automatic. It reports whether u is now banned. A weak match
// (a similar device elsewhere) bans no one; EvasionSuspects lists it.
func (s *Service) AutoBan(ctx context.Context, u user.User, signals device.Signals) (bool, error) {
	if s.Devices == nil || len(signals) == 0 {
		return false, nil
	}
	m, found, err := s.Devices.Match(ctx, u.ID, signals, u.IPHash)
	if err != nil || !found {
		return false, err
	}
	if role, err := s.actingRole(ctx, u); err != nil || role.AtLeast(user.RoleModerator) {
		return false, err
	}
	until, why := autoBanTerms(m, time.Now())
	if err := s.Users.SetBan(ctx, u.ID, &until); err != nil {
		return false, err
	}
	// Record this browser first: Ban copies the account's recorded
	// devices, and a browser refused at the door was never recorded.
	if err := s.Devices.Seen(ctx, u.ID, signals); err != nil {
		return true, err
	}
	if err := s.Devices.Ban(ctx, u.ID, u.Profile.Name, u.IPHash, device.AutoTerms(m, until)); err != nil {
		return true, err
	}
	if err := s.watchNetwork(ctx, u); err != nil {
		return true, err
	}
	s.Live.Ban(u.ID, "You have been banned.", until)
	s.dropPendingLetters(ctx, u.ID)
	s.karma(u.ID, karma.Banned)
	return true, s.log(ctx, auth.Identity{}, Action{Action: ActBan, TargetUserID: u.ID, TargetName: u.Profile.Name,
		Detail: "automatic: " + why + "; until " + until.UTC().Format(time.DateTime)})
}

// autoBanTerms is how long an automatic ban on m lasts, and why, for the
// audit log. The same browser is the same person, so its ban ends with
// the old one. A similar device on the banned network may be a stranger
// with the same phone behind the same shared address, so, like a network
// ban, its ban lasts at most MaxIPBan, and its devices name the account it
// matched (device.AutoTerms), so EvasionSuspects lists it for a moderator
// to make longer. The render print with two print parts (finding F129) is
// such a match too, on any network. Any kind other than the same browser
// gets the short ban, so a new kind fails safe.
func autoBanTerms(m device.Match, now time.Time) (until time.Time, why string) {
	if m.Kind == device.KindID {
		return m.Until, "same browser as banned " + m.BannedName
	}
	until = m.Until
	if capped := now.Add(MaxIPBan); capped.Before(until) {
		until = capped
	}
	if m.Kind == device.KindRender {
		return until, "same render print and a partly similar device as banned " + m.BannedName
	}
	return until, "similar device on the same network as banned " + m.BannedName
}

// EvasionSuspects lists recent accounts on a device a banned account used:
// a signal for a moderator to look at, never acted on by itself. It also
// lists the short automatic bans on a similar device (autoBanTerms), so a
// moderator can make one as long as the ban it matched.
func (s *Service) EvasionSuspects(ctx context.Context) ([]device.Suspect, error) {
	if s.Devices == nil {
		return []device.Suspect{}, nil
	}
	return s.Devices.Suspects(ctx)
}

// SetRole is admin-only (enforced by the route). Staff must be members.
func (s *Service) SetRole(ctx context.Context, actor auth.Identity, userID uint64, role user.Role) error {
	u, err := s.target(ctx, actor, userID)
	if err != nil {
		return err
	}
	if u.Kind != user.KindMember {
		return ErrMembersOnly
	}
	if err := s.Users.SetRole(ctx, u.ID, role); err != nil {
		return err
	}
	if fresh, err := s.Users.GetByID(ctx, u.ID); err == nil {
		s.Live.UpdateUser(fresh)
	}
	return s.log(ctx, actor, Action{Action: ActSetRole, TargetUserID: u.ID, TargetName: u.Profile.Name, Detail: string(role)})
}

func (s *Service) Dismiss(ctx context.Context, actor auth.Identity, reportID uint64) error {
	r, err := s.Store.GetReport(ctx, reportID)
	if err != nil {
		return err
	}
	if err := s.Store.SetReportStatus(ctx, reportID, StatusDismissed, actor.UserID); err != nil {
		return err
	}
	if r.ReporterID != nil {
		s.karma(*r.ReporterID, karma.ReportDropped)
	}
	if err := s.restoreIfCleared(ctx, r.TargetType, r.TargetID); err != nil {
		return err
	}
	return s.log(ctx, actor, Action{Action: ActDismiss, TargetID: reportID})
}

// restoreIfCleared brings back content that reports hid, once every report
// on it is dismissed, unless a moderator ever removed it.
func (s *Service) restoreIfCleared(ctx context.Context, t TargetType, id uint64) error {
	if t == TargetUser {
		return nil
	}
	open, err := s.Store.CountOpen(ctx, t, id)
	if err != nil || open > 0 {
		return err
	}
	actioned, err := s.Store.WasActioned(ctx, t, id)
	if err != nil || actioned {
		return err
	}
	if t == TargetMessage {
		err = s.Messages.Unhide(ctx, id)
	} else {
		err = s.restoreImage(ctx, id)
	}
	if errors.Is(err, message.ErrNotFound) || errors.Is(err, media.ErrNotFound) {
		return nil // already gone through retention
	}
	return err
}

// restoreImage brings back an image reports hid, unless its owner has
// deleted the account: the delete took their images and kept this one,
// taken down, only for the report (janitor.Accounts), while the people
// they sent it to still hold its ticket. Once the owner keeps the
// account, a dismissal brings it back, as for anyone. Images.Restore
// checks the owner again in its write, for a delete that lands after this
// read; the read only spares moving the files out and back.
func (s *Service) restoreImage(ctx context.Context, id uint64) error {
	m, err := s.Images.Get(ctx, id)
	if err != nil {
		return err
	}
	owner, err := s.Users.GetByID(ctx, m.OwnerID)
	if err != nil {
		return fmt.Errorf("read the owner of image %d: %w", id, err)
	}
	if owner.IsDeleted() {
		return nil
	}
	_, err = s.Images.Restore(ctx, id)
	return err
}

// ---------------------------------------------------------------------------
// Banned words
// ---------------------------------------------------------------------------

func (s *Service) AddWord(ctx context.Context, actor auth.Identity, word string, action filter.Action) error {
	norm := filter.Normalize(word)
	isPhrase := strings.Contains(norm, " ")
	if norm == "" || utf8.RuneCountInString(norm) > maxWord ||
		(action != filter.Mask && action != filter.Block) || (isPhrase && action != filter.Block) {
		return ErrInvalidWord
	}
	if err := s.Store.AddWord(ctx, norm, action, actor.UserID); err != nil {
		return err
	}
	if err := s.ReloadWords(ctx); err != nil {
		return err
	}
	return s.log(ctx, actor, Action{Action: ActAddWord, Detail: string(action) + ": " + norm})
}

func (s *Service) RemoveWord(ctx context.Context, actor auth.Identity, id uint64) error {
	word, err := s.Store.RemoveWord(ctx, id)
	if err != nil {
		return err
	}
	if err := s.ReloadWords(ctx); err != nil {
		return err
	}
	return s.log(ctx, actor, Action{Action: ActRemoveWord, Detail: word})
}

// ReloadWords rebuilds the filter from the database and swaps it in; every
// message filtered after this sees the new list.
func (s *Service) ReloadWords(ctx context.Context) error {
	words, err := s.Store.ListWords(ctx)
	if err != nil {
		return err
	}
	rules := make([]filter.Rule, len(words))
	for i, w := range words {
		rules[i] = filter.Rule{Word: w.Word, Action: w.Action}
	}
	s.Filter.Store(filter.New(s.MaxLength, rules))
	return nil
}

// ---------------------------------------------------------------------------
// Reads
// ---------------------------------------------------------------------------

func (s *Service) Reports(ctx context.Context, status Status, limit int) ([]Report, error) {
	return s.Store.ListReports(ctx, status, limit)
}

func (s *Service) Actions(ctx context.Context, limit int) ([]Action, error) {
	return s.Store.ListActions(ctx, limit)
}

func (s *Service) Words(ctx context.Context) ([]Word, error) { return s.Store.ListWords(ctx) }

func (s *Service) UserMessages(ctx context.Context, userID uint64, limit int) ([]EvidenceMessage, error) {
	if err := s.Writer.Flush(ctx); err != nil {
		return nil, err
	}
	msgs, err := s.Messages.BySender(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]EvidenceMessage, len(msgs))
	for i, m := range msgs {
		out[i] = evidenceMessage(m)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// mayActOn applies the role ladder to content: the actor must outrank its
// author. Content whose author's account is gone is fair game.
func (s *Service) mayActOn(ctx context.Context, actor auth.Identity, author uint64) error {
	_, err := s.target(ctx, actor, author)
	if errors.Is(err, user.ErrNotFound) {
		return nil
	}
	return err
}

// target loads the user an action is about and enforces the role ladder:
// nobody moderates themselves or anyone of equal or higher rank.
func (s *Service) target(ctx context.Context, actor auth.Identity, userID uint64) (user.User, error) {
	if userID == actor.UserID {
		return user.User{}, ErrSelf
	}
	u, err := s.Users.GetByID(ctx, userID)
	if err != nil {
		return user.User{}, err
	}
	role, err := s.actingRole(ctx, u)
	if err != nil {
		return user.User{}, err
	}
	if !actor.Role.Outranks(role) {
		return user.User{}, ErrOutranked
	}
	return u, nil
}

// closeOut marks every open report on the target as actioned, thanks the
// people who filed them, and logs.
func (s *Service) closeOut(ctx context.Context, actor auth.Identity, a Action, t TargetType, targetID uint64) error {
	reporters, err := s.Store.ResolveTarget(ctx, t, targetID, StatusActioned, actor.UserID)
	if err != nil {
		return err
	}
	s.Live.ThankReporters(reporters)
	for _, r := range reporters {
		s.karma(r, karma.ReportUpheld)
	}
	if len(reporters) > 0 {
		s.karma(a.TargetUserID, karma.ReportedUpheld)
	}
	return s.log(ctx, actor, a)
}

func (s *Service) log(ctx context.Context, actor auth.Identity, a Action) error {
	a.ActorID = actor.UserID
	return s.Store.Log(ctx, a)
}

func evidenceMessage(m message.Message) EvidenceMessage {
	return EvidenceMessage{ID: m.ID, RoomID: m.RoomID, RecipientID: m.RecipientID, SenderID: m.SenderID,
		SenderName: m.SenderName, Body: m.Body, MediaID: m.MediaID, ViewOnce: m.ViewOnce}
}

func toMessage(e EvidenceMessage) message.Message {
	return message.Message{ID: e.ID, RoomID: e.RoomID, RecipientID: e.RecipientID, SenderID: e.SenderID,
		SenderName: e.SenderName, Body: e.Body, MediaID: e.MediaID, ViewOnce: e.ViewOnce}
}

func ptr[T any](v T) *T { return &v }

// KarmaOf reads the trust scores of users for the desk, with why each is
// what it is. Without a score store, everyone has none.
func (s *Service) KarmaOf(ctx context.Context, users []uint64) (map[uint64]karma.Score, error) {
	if s.Scores == nil {
		return map[uint64]karma.Score{}, nil
	}
	return s.Scores.Scores(ctx, users)
}
