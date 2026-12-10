// Package device recognises a browser that comes back after its account
// was banned (docs/requirements.md item 4). Moderation is hands-off: a
// strong match bans the new account automatically (Match), and a weak one
// is listed for moderators (Suspects). So is the short automatic ban on a
// similar device (moderation AutoBan), so a moderator can make it longer.
//
// The browser sends two values when its socket connects:
//
//   - id: a random value it keeps in local storage. Strong while it lasts;
//     gone after clearing site data or in a private window.
//   - print: a hash of coarse traits (screen, time zone, languages, cores,
//     platform). It survives clearing storage, but two people with the same
//     phone model can share it, so a match on it alone is "similar".
//
// Both are hashed again with the server's key before they are stored, so
// the database never holds a value that identifies a browser elsewhere.
// A ban copies the banned account's hashes to a list of their own, which
// lives as long as the ban, even after the account itself is deleted.
//
// Two people with the same phone on one network look alike, so a similar
// device bans on arrival only in the first NetworkMatchFor of a ban, and
// never an account a moderator unbanned (review note 31).
package device

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/database"
)

// Kind names a signal.
type Kind string

const (
	KindID    Kind = "id"    // the browser's stored random id: the same browser
	KindPrint Kind = "print" // its traits: a similar device
	// The print's three parts. One part alone is shared by a whole city
	// or a whole phone model, so only two of them together say anything,
	// and then only to a moderator (Suspects): one changed setting, a new
	// monitor or a travel time zone, no longer hides a similar device
	// (docs/research/fingerprinting.md, finding F122). They never ban.
	KindScreen   Kind = "screen"
	KindLocale   Kind = "locale"
	KindHardware Kind = "hardware"
	// KindRender is how the browser draws a hidden picture, which graphics
	// chip it reports, how it renders a silent test sound and which fonts it
	// has: much more telling than the print, but a whole phone model can
	// share it too, so alone it is a hint (Suspects), and it bans only
	// together with two of the print's parts (Match; the owner's decision,
	// finding F129).
	KindRender Kind = "render"
	// KindParts is no stored kind: Suspects names a match on two parts.
	KindParts Kind = "parts"
)

// partKinds are the print's parts, in the order the browser sends them.
var partKinds = [...]Kind{KindScreen, KindLocale, KindHardware}

// recentFor is how long ago an account must have been seen to be listed
// as a suspect.
const recentFor = 7 * 24 * time.Hour

// NetworkMatchFor is how long, from the start of a ban, a similar device
// on the banned account's network counts as the same person (Match).
// Networks are shared (campus Wi-Fi, an office, a mobile carrier), so,
// like a network ban, this always ends; after it a similar device is
// only a hint for moderators (Suspects).
const NetworkMatchFor = 7 * 24 * time.Hour

// Hasher keys a value, as auth.Service.HashIP does for addresses.
type Hasher func(string) []byte

// Signals are what one browser sent, hashed and ready to store.
type Signals map[Kind][]byte

// ParseSignals checks what the browser sent and hashes each value, with
// its kind folded in. A value with the wrong shape is ignored: the signal
// is a hint, and a client that sends nothing is still served.
func ParseSignals(hash Hasher, id, print string) Signals {
	s := Signals{}
	if isToken(id, 16, 64) {
		s[KindID] = hash("device-id:" + id)
	}
	if isToken(print, 64, 64) {
		s[KindPrint] = hash("device-print:" + print)
	}
	return s
}

// ParseParts checks the print's parts the browser sent, "screen.locale.
// hardware" as three 64-digit hex hashes, then the render print as a
// fourth when the browser could make one, and hashes each with its kind
// folded in. The render print rides with the parts so a page from before
// it still sends a valid value. A value of the wrong shape gives nothing,
// as in ParseSignals.
func ParseParts(hash Hasher, parts string) Signals {
	values := strings.Split(parts, ".")
	if len(values) != len(partKinds) && len(values) != len(partKinds)+1 {
		return Signals{}
	}
	s := make(Signals, len(values))
	for i, v := range values {
		if !isToken(v, 64, 64) {
			return Signals{}
		}
		kind := KindRender
		if i < len(partKinds) {
			kind = partKinds[i]
		}
		s[kind] = hash("device-" + string(kind) + ":" + v)
	}
	return s
}

// isToken reports whether v is between min and max letters, digits or '-'.
func isToken(v string, min, max int) bool {
	if len(v) < min || len(v) > max {
		return false
	}
	for i := 0; i < len(v); i++ {
		if !isTokenByte(v[i]) {
			return false
		}
	}
	return true
}

func isTokenByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
}

// Suspect is a recent account on a device a banned account used.
type Suspect struct {
	UserID     uint64    `json:"user_id"`
	Name       string    `json:"name"`
	LastSeen   time.Time `json:"last_seen"`
	BannedID   uint64    `json:"banned_user_id"`
	BannedName string    `json:"banned_name"`
	// BannedUntil is when the banned account's ban ends.
	BannedUntil time.Time `json:"banned_until"`
	// Kind is the strongest signal that matched: "id" (the same browser),
	// "print" (a similar device), "render" (the same render print: it
	// draws, plays and lists fonts the same way) or "parts" (two of the
	// print's three parts: a partly similar device).
	Kind Kind `json:"signal"`
	// Until is when this account's own ban ends. It is set only while an
	// automatic ban on a similar device to the banned account runs: that
	// ban is short, so a moderator may make it last until BannedUntil.
	Until *time.Time `json:"until,omitempty"`
}

// Repository stores device hashes in SQLite.
type Repository struct {
	db    *sql.DB
	stmts *database.Stmts
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db, stmts: database.NewStmts(db)}
}

// Seen records that user connected with signals now.
func (r *Repository) Seen(ctx context.Context, user uint64, s Signals) error {
	for kind, hash := range s {
		if _, err := r.stmts.ExecContext(ctx, `
			INSERT INTO devices (user_id, kind, hash, last_seen) VALUES (?, ?, ?, ?)
			ON CONFLICT (user_id, kind, hash) DO UPDATE SET last_seen = excluded.last_seen`,
			user, string(kind), hash, database.Time(time.Now())); err != nil {
			return fmt.Errorf("record device of %d: %w", user, err)
		}
	}
	return nil
}

// Ban copies user's device hashes, with their network (ipHash, may be
// nil), to the banned list on terms t (ModeratorTerms, AutoTerms), so the
// signal outlives the account (guests are deleted after the retention).
// A ban that names no match also clears an earlier one.
//
// The new terms reach every row the account already has on the list, not
// only the devices still recorded: an earlier ban copied browsers seen up
// to a week before it, which Purge may have forgotten since. Otherwise
// such a row would keep naming a match after a moderator's ban, and
// outlive a shorter one.
func (r *Repository) Ban(ctx context.Context, user uint64, name string, ipHash []byte, t Terms) error {
	until, network := database.Time(t.Until), database.NullTime(t.NetworkUntil)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("ban devices of %d: %w", user, err)
	}
	defer func() { _ = tx.Rollback() }() // a no-op once committed
	if _, err := tx.ExecContext(ctx, `
		UPDATE banned_devices SET banned_name = ?, ip_hash = ?, matched_user_id = NULLIF(?, 0), expires_at = ?, network_until = ?,
		       source_user_id = NULLIF(?, 0)
		WHERE banned_user_id = ?`,
		name, ipHash, t.Matched, until, network, t.Source, user); err != nil {
		return fmt.Errorf("ban listed devices of %d: %w", user, err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO banned_devices (kind, hash, banned_user_id, banned_name, ip_hash, matched_user_id, expires_at, network_until, source_user_id)
		SELECT kind, hash, user_id, ?, ?, NULLIF(?, 0), ?, ?, NULLIF(?, 0) FROM devices WHERE user_id = ?
		ON CONFLICT (kind, hash, banned_user_id) DO NOTHING`,
		name, ipHash, t.Matched, until, network, t.Source, user); err != nil {
		return fmt.Errorf("ban devices of %d: %w", user, err)
	}
	// A moderator's ban decides for the copies an automatic ban on the
	// same browser made of this one: they end when it does (review note
	// 78). An automatic ban leaves them as they are.
	if t.Moderator {
		if _, err := tx.ExecContext(ctx, `UPDATE banned_devices SET expires_at = ?, network_until = ? WHERE source_user_id = ?`,
			until, network, user); err != nil {
			return fmt.Errorf("ban copies of %d: %w", user, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ban devices of %d: %w", user, err)
	}
	return nil
}

// Terms are how a ban lists an account's devices.
type Terms struct {
	Until time.Time
	// Matched is the banned account an automatic ban on a similar device
	// matched, or 0. That ban is short, so Suspects keeps listing it for
	// a moderator to make longer.
	Matched uint64
	// NetworkUntil is when a similar device on the account's network
	// stops counting as the banned person (Match); nil, never.
	NetworkUntil *time.Time
	// Source is the account whose ban an automatic ban on the same
	// browser copied, or 0. Its moderator's later ban or Unban reaches
	// the copy (review note 78).
	Source uint64
	// Moderator says a moderator decided this ban, so it also decides the
	// copies made of it.
	Moderator bool
}

// ModeratorTerms are the terms of a moderator's ban that ends at until,
// made at now. A moderator has looked, so the ban names no match, and it
// starts NetworkMatchFor of its own, never past the ban: a moderator's
// later ban starts it again.
func ModeratorTerms(until, now time.Time) Terms {
	network := earliest(now.Add(NetworkMatchFor), until)
	return Terms{Until: until, NetworkUntil: &network, Moderator: true}
}

// AutoTerms are the terms of an automatic ban on m that ends at until.
//
// The same browser is the same person, so the ban keeps the network time
// of the ban it matched, and none if that had none. A time of its own
// would start again each time they came back, and keep banning
// strangers with the same phone on a shared network for the whole ban
// (finding F106).
//
// A similar device may be a stranger, so the ban names the account it
// matched and starts no time: it matched the very network and device
// whose time already runs, and its own would only stretch that time. Any
// kind other than the same browser counts as a similar device, so a new
// kind fails safe.
func AutoTerms(m Match, until time.Time) Terms {
	if m.Kind != KindID {
		return Terms{Until: until, Matched: m.BannedID}
	}
	t := Terms{Until: until, Source: m.Source}
	if m.NetworkUntil != nil {
		network := earliest(*m.NetworkUntil, until)
		t.NetworkUntil = &network
	}
	return t
}

// earliest is the earlier of a and b.
func earliest(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// Match is a running ban that an arriving browser matches strongly
// (Repository.Match).
type Match struct {
	BannedID   uint64
	BannedName string
	Until      time.Time
	// Kind is KindID (the same browser), KindPrint for a similar device
	// on the banned account's own network (two weak signals together), or
	// KindRender for the same render print and two of the print's parts.
	Kind Kind
	// NetworkUntil is the matched ban's network time (Terms), which an
	// automatic ban on the same browser keeps (AutoTerms).
	NetworkUntil *time.Time
	// Source is the account the matched ban began with: the banned
	// account, or the one its own copy came from.
	Source uint64
}

// Match finds the running ban that user, connecting with s from ipHash
// (their network), matches strongly: the same stored browser id; the same
// traits on the banned account's network in the first NetworkMatchFor of
// its ban; or the same render print with two of the three print parts,
// on any network (the owner chose that a strong render match bans,
// finding F129). The last two never hold for an account a moderator
// unbanned (Unban). The print alone never matches here; Suspects lists it
// instead, since two people with the same phone model share it.
func (r *Repository) Match(ctx context.Context, user uint64, s Signals, ipHash []byte) (Match, bool, error) {
	byPrint := len(s[KindPrint]) > 0 && len(ipHash) > 0
	if len(s[KindID]) == 0 && !byPrint && len(s[KindRender]) == 0 {
		return Match{}, false, nil
	}
	var (
		m       Match
		kind    string
		network sql.NullTime
	)
	err := r.stmts.QueryRowContext(ctx, `
		SELECT banned_user_id, banned_name, expires_at, kind, network_until, COALESCE(source_user_id, banned_user_id) FROM banned_devices
		WHERE expires_at > ?1 AND (
			(kind = 'id' AND hash = ?2) OR
			(kind = 'print' AND hash = ?3 AND ip_hash IS NOT NULL AND ip_hash = ?4 AND network_until > ?1
			 AND NOT EXISTS (SELECT 1 FROM devices_cleared WHERE user_id = ?5)) OR
			(kind = 'render' AND hash = ?6
			 AND (SELECT COUNT(DISTINCT p.kind) FROM banned_devices p
			      WHERE p.banned_user_id = banned_devices.banned_user_id AND p.expires_at > ?1
			        AND ((p.kind = 'screen' AND p.hash = ?7) OR (p.kind = 'locale' AND p.hash = ?8)
			             OR (p.kind = 'hardware' AND p.hash = ?9))) >= 2
			 AND NOT EXISTS (SELECT 1 FROM devices_cleared WHERE user_id = ?5)))
		ORDER BY kind = 'id' DESC, expires_at DESC
		LIMIT 1`,
		database.Time(time.Now()), s[KindID], s[KindPrint], ipHash, user,
		s[KindRender], s[KindScreen], s[KindLocale], s[KindHardware]).Scan(&m.BannedID, &m.BannedName, &m.Until, &kind, &network, &m.Source)
	if errors.Is(err, sql.ErrNoRows) {
		return Match{}, false, nil
	}
	if err != nil {
		return Match{}, false, fmt.Errorf("match device: %w", err)
	}
	m.Kind, m.NetworkUntil = Kind(kind), database.TimePtr(network)
	return m, true, nil
}

// Unban drops user's devices from the banned list, and keeps a similar
// device from banning user on arrival again (Match): a moderator looked
// and let them stay, and a similar device is weak (review note 31).
// Without it a stranger with the same phone on a banned network was
// banned again at their next connect. The same browser still bans.
func (r *Repository) Unban(ctx context.Context, user uint64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("unban devices of %d: %w", user, err)
	}
	defer func() { _ = tx.Rollback() }() // a no-op once committed
	// The copies an automatic ban on the same browser made of this ban go
	// too: the moderator's Unban decides for them (review note 78).
	if _, err := tx.ExecContext(ctx, `DELETE FROM banned_devices WHERE banned_user_id = ? OR source_user_id = ?`, user, user); err != nil {
		return fmt.Errorf("unban devices of %d: %w", user, err)
	}
	// An account already erased has nothing left to clear.
	if _, err := tx.ExecContext(ctx, `INSERT INTO devices_cleared (user_id) SELECT id FROM users WHERE id = ? ON CONFLICT (user_id) DO NOTHING`, user); err != nil {
		return fmt.Errorf("clear devices of %d: %w", user, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("unban devices of %d: %w", user, err)
	}
	return nil
}

// Suspects lists accounts seen in the last week on a device of an account
// whose ban is still running: one row per pair, with the strongest signal
// that matched, newest first. A pair that shares only the print's parts
// is listed when two of the three match; one alone says nothing. An account that is banned itself is left
// out, unless it is an automatic ban on a similar device to that very
// account (Ban's matched) that still runs: that ban is short, so a
// moderator should see it. Pairing such a ban only with the account it
// matched keeps the banned account off the list against its alts' copied
// devices, and the alts off each other's.
func (r *Repository) Suspects(ctx context.Context) ([]Suspect, error) {
	now := time.Now()
	rows, err := r.db.QueryContext(ctx, `
		SELECT d.user_id, u.name, MAX(d.last_seen), b.banned_user_id, b.banned_name, MAX(b.expires_at),
		       MIN(CASE d.kind WHEN 'id' THEN 0 WHEN 'print' THEN 1 WHEN 'render' THEN 2 ELSE 3 END), u.banned_until
		FROM devices d
		JOIN banned_devices b ON b.kind = d.kind AND b.hash = d.hash
		     AND b.banned_user_id != d.user_id AND b.expires_at > CURRENT_TIMESTAMP
		JOIN users u ON u.id = d.user_id
		     AND (u.banned_until IS NULL OR u.banned_until <= CURRENT_TIMESTAMP OR EXISTS (
		          SELECT 1 FROM banned_devices a
		          WHERE a.banned_user_id = d.user_id AND a.matched_user_id = b.banned_user_id
		                AND a.expires_at > CURRENT_TIMESTAMP))
		WHERE d.last_seen > ?
		GROUP BY d.user_id, b.banned_user_id
		HAVING MIN(CASE WHEN d.kind IN ('id', 'print', 'render') THEN 0 ELSE 1 END) = 0
		    OR COUNT(DISTINCT CASE WHEN d.kind IN ('screen', 'locale', 'hardware') THEN d.kind END) >= 2
		ORDER BY MAX(d.last_seen) DESC
		LIMIT 200`, database.Time(now.Add(-recentFor)))
	if err != nil {
		return nil, fmt.Errorf("device suspects: %w", err)
	}
	defer rows.Close()
	out := []Suspect{}
	for rows.Next() {
		s, err := scanSuspect(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// scanSuspect reads one row of Suspects. The account's own ban end is
// kept only while that ban runs, so an ended ban reads as none.
func scanSuspect(rows *sql.Rows, now time.Time) (Suspect, error) {
	var (
		s                 Suspect
		seen, bannedUntil string // MAX() drops the column's type: UTC text (database.Time)
		strong            int
		until             sql.NullTime // a bare column keeps its DATETIME type
	)
	if err := rows.Scan(&s.UserID, &s.Name, &seen, &s.BannedID, &s.BannedName, &bannedUntil, &strong, &until); err != nil {
		return Suspect{}, fmt.Errorf("scan device suspect: %w", err)
	}
	s.Kind = [...]Kind{KindID, KindPrint, KindRender, KindParts}[strong]
	s.LastSeen, _ = time.Parse(time.DateTime, seen)
	s.BannedUntil, _ = time.Parse(time.DateTime, bannedUntil)
	if until.Valid && until.Time.After(now) {
		s.Until = &until.Time
	}
	return s, nil
}

// Purge forgets devices not seen since cutoff and device bans that ended.
func (r *Repository) Purge(ctx context.Context, cutoff time.Time) error {
	_, err1 := r.db.ExecContext(ctx, `DELETE FROM devices WHERE last_seen < ?`, database.Time(cutoff))
	_, err2 := r.db.ExecContext(ctx, `DELETE FROM banned_devices WHERE expires_at <= CURRENT_TIMESTAMP`)
	return errors.Join(err1, err2)
}
