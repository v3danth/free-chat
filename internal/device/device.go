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
package device

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/v3danth/free-chat/internal/database"
)

// Kind names a signal.
type Kind string

const (
	KindID    Kind = "id"    // the browser's stored random id: the same browser
	KindPrint Kind = "print" // its traits: a similar device
)

// recentFor is how long ago an account must have been seen to be listed
// as a suspect.
const recentFor = 7 * 24 * time.Hour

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
	// Kind is the strongest signal that matched: "id" (the same browser)
	// or "print" (a similar device).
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
// nil), to the banned list until until, so the signal outlives the
// account (guests are deleted after the retention). matched is the banned
// account an automatic ban on a similar device matched: that ban is short,
// so Suspects keeps listing it for a moderator. Any other ban passes 0,
// which also clears an earlier match.
//
// The new terms reach every row the account already has on the list, not
// only the devices still recorded: an earlier ban copied browsers seen up
// to a week before it, which Purge may have forgotten since. Otherwise
// such a row would keep naming a match after a moderator's ban, and
// outlive a shorter one.
func (r *Repository) Ban(ctx context.Context, user uint64, name string, ipHash []byte, until time.Time, matched uint64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("ban devices of %d: %w", user, err)
	}
	defer func() { _ = tx.Rollback() }() // a no-op once committed
	if _, err := tx.ExecContext(ctx, `
		UPDATE banned_devices SET banned_name = ?, ip_hash = ?, matched_user_id = NULLIF(?, 0), expires_at = ?
		WHERE banned_user_id = ?`,
		name, ipHash, matched, database.Time(until), user); err != nil {
		return fmt.Errorf("ban listed devices of %d: %w", user, err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO banned_devices (kind, hash, banned_user_id, banned_name, ip_hash, matched_user_id, expires_at)
		SELECT kind, hash, user_id, ?, ?, NULLIF(?, 0), ? FROM devices WHERE user_id = ?
		ON CONFLICT (kind, hash, banned_user_id) DO NOTHING`,
		name, ipHash, matched, database.Time(until), user); err != nil {
		return fmt.Errorf("ban devices of %d: %w", user, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ban devices of %d: %w", user, err)
	}
	return nil
}

// Match is a running ban a connecting browser matches strongly enough to
// ban it without asking anyone.
type Match struct {
	BannedID   uint64
	BannedName string
	Until      time.Time
	// Kind is KindID (the same browser), or KindPrint for a similar device
	// on the banned account's own network: two weak signals together.
	Kind Kind
}

// Match finds the running ban s and ipHash (the connecting network) match
// strongly: the same stored browser id, or the same traits on the same
// network. Traits alone never match here; Suspects lists them instead,
// since two people with the same phone model share them.
func (r *Repository) Match(ctx context.Context, s Signals, ipHash []byte) (Match, bool, error) {
	if len(s[KindID]) == 0 && (len(s[KindPrint]) == 0 || len(ipHash) == 0) {
		return Match{}, false, nil
	}
	var (
		m    Match
		kind string
	)
	err := r.stmts.QueryRowContext(ctx, `
		SELECT banned_user_id, banned_name, expires_at, kind FROM banned_devices
		WHERE expires_at > ? AND (
			(kind = 'id' AND hash = ?) OR
			(kind = 'print' AND hash = ? AND ip_hash IS NOT NULL AND ip_hash = ?))
		ORDER BY kind = 'id' DESC, expires_at DESC
		LIMIT 1`,
		database.Time(time.Now()), s[KindID], s[KindPrint], ipHash).Scan(&m.BannedID, &m.BannedName, &m.Until, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return Match{}, false, nil
	}
	if err != nil {
		return Match{}, false, fmt.Errorf("match device: %w", err)
	}
	m.Kind = Kind(kind)
	return m, true, nil
}

// Unban drops user's devices from the banned list.
func (r *Repository) Unban(ctx context.Context, user uint64) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM banned_devices WHERE banned_user_id = ?`, user); err != nil {
		return fmt.Errorf("unban devices of %d: %w", user, err)
	}
	return nil
}

// Suspects lists accounts seen in the last week on a device of an account
// whose ban is still running: one row per pair, with the strongest signal
// that matched, newest first. An account that is banned itself is left
// out, unless it is an automatic ban on a similar device to that very
// account (Ban's matched) that still runs: that ban is short, so a
// moderator should see it. Pairing such a ban only with the account it
// matched keeps the banned account off the list against its alts' copied
// devices, and the alts off each other's.
func (r *Repository) Suspects(ctx context.Context) ([]Suspect, error) {
	now := time.Now()
	rows, err := r.db.QueryContext(ctx, `
		SELECT d.user_id, u.name, MAX(d.last_seen), b.banned_user_id, b.banned_name, MAX(b.expires_at),
		       MIN(CASE d.kind WHEN 'id' THEN 0 ELSE 1 END), u.banned_until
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
	s.Kind = KindPrint
	if strong == 0 {
		s.Kind = KindID
	}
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
