// Package database opens the app's SQLite database and holds the small
// helpers every repository shares.
package database

import (
	"context"
	"database/sql"
	_ "embed" // schema.sql
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mattn/go-sqlite3"

	"github.com/v3danth/free-chat/internal/text"
)

//go:embed schema.sql
var schema string

// schemaVersion is stored in PRAGMA user_version once schema.sql is loaded.
const schemaVersion = 27

// upgrades bring a database from the version it is keyed by to the next,
// so a dev database keeps its accounts across a small schema change.
// schema.sql always holds the newest schema for a fresh database.
var upgrades = map[int]string{
	1: `ALTER TABLE media ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0`,
	2: `CREATE TABLE devices (
		user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		kind      TEXT NOT NULL CHECK (kind IN ('id', 'print')),
		hash      BLOB NOT NULL,
		last_seen DATETIME NOT NULL,
		PRIMARY KEY (user_id, kind, hash)
	);
	CREATE INDEX idx_devices_hash ON devices (kind, hash);
	CREATE INDEX idx_devices_seen ON devices (last_seen);
	CREATE TABLE banned_devices (
		kind           TEXT NOT NULL CHECK (kind IN ('id', 'print')),
		hash           BLOB NOT NULL,
		banned_user_id INTEGER NOT NULL,
		banned_name    TEXT NOT NULL,
		expires_at     DATETIME NOT NULL,
		PRIMARY KEY (kind, hash, banned_user_id)
	);
	CREATE INDEX idx_banned_devices_user ON banned_devices (banned_user_id);`,
	3: `ALTER TABLE banned_devices ADD COLUMN ip_hash BLOB NULL`,
	4: `CREATE TABLE karma_events (
		id      INTEGER PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		event   TEXT NOT NULL,
		at      DATETIME NOT NULL
	);
	CREATE INDEX idx_karma_user_at ON karma_events (user_id, at);
	CREATE INDEX idx_karma_at ON karma_events (at);`,
	5: `ALTER TABLE karma_events ADD COLUMN actor_id INTEGER NULL`,
	// Room lines, most of all messages, have no recipient or photo: indexing
	// only the rows that do skips two of four index writes per line.
	6: `DROP INDEX idx_messages_recipient;
	DROP INDEX idx_messages_media;
	CREATE INDEX idx_messages_recipient ON messages (recipient_id) WHERE recipient_id IS NOT NULL;
	CREATE INDEX idx_messages_media ON messages (media_id) WHERE media_id IS NOT NULL;`,
	7: `ALTER TABLE rooms ADD COLUMN place TEXT NULL;
	CREATE UNIQUE INDEX uniq_room_place ON rooms (place) WHERE place IS NOT NULL;`,
	// SQLite cannot alter a CHECK, and rebuilding users would cascade
	// deletes through every table that points at it. Widening the list of
	// allowed values leaves every stored row valid, so the table's own SQL
	// is edited in place, the way the SQLite docs describe for such
	// changes (sqlite.org/lang_altertable.html, section 7); upgrade then
	// bumps schema_version so every connection reads the new SQL.
	8: `ALTER TABLE users ADD COLUMN hide_city INTEGER NOT NULL DEFAULT 0;
	PRAGMA writable_schema = ON;
	UPDATE sqlite_schema SET sql = replace(sql, '''members'', ''nobody'')', '''members'', ''nobody'', ''women'', ''men'')')
	WHERE type = 'table' AND name = 'users';
	PRAGMA writable_schema = OFF;`,
	9: `CREATE TABLE place_hours (
		place     TEXT NOT NULL,
		hour      INTEGER NOT NULL CHECK (hour BETWEEN 0 AND 23),
		samples   INTEGER NOT NULL,
		people    INTEGER NOT NULL,
		last_slot INTEGER NOT NULL,
		PRIMARY KEY (place, hour)
	) WITHOUT ROWID;`,
	// Staff two-step codes and the attack switches, plus their audit
	// kinds (the CHECK is widened in place, as in 8).
	10: `CREATE TABLE staff_two_step (
		user_id      INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
		secret       TEXT NOT NULL,
		turned_on_at DATETIME NULL,
		last_step    INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE switches (
		name       TEXT PRIMARY KEY,
		off        INTEGER NOT NULL,
		changed_by INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
		changed_at DATETIME NOT NULL
	);
	PRAGMA writable_schema = ON;
	UPDATE sqlite_schema SET sql = replace(sql, '''open_room'', ''rename_room'', ''close_room'')', '''open_room'', ''rename_room'', ''close_room'', ''set_switch'', ''reset_two_step'')')
	WHERE type = 'table' AND name = 'mod_actions';
	PRAGMA writable_schema = OFF;`,
	// Every column that points at users or media gets an index. Deleting a
	// row makes SQLite find the rows pointing at it (ON DELETE SET NULL),
	// and without an index that is a full scan per deleted row: with 200,000
	// accounts, deleting 2,000 guests took 12 s and 2,000 photos 46 s, all
	// under the write lock; with these, 47 ms and 8 ms
	// (docs/perf/database-indexes.md). Partial indexes hold only rows that
	// point somewhere, so they cost almost nothing on insert. The muted and
	// banned ones serve the desk's lists.
	11: `CREATE INDEX IF NOT EXISTS idx_users_photo ON users (photo_media_id) WHERE photo_media_id IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_users_muted ON users (muted_until) WHERE muted_until IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_users_banned ON users (banned_until) WHERE banned_until IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_reports_target_user ON reports (target_user_id) WHERE target_user_id IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_reports_handled_by ON reports (handled_by) WHERE handled_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_mod_actions_actor ON mod_actions (actor_id) WHERE actor_id IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_rooms_created_by ON rooms (created_by) WHERE created_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_banned_media_hashes_by ON banned_media_hashes (created_by) WHERE created_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_banned_words_by ON banned_words (created_by) WHERE created_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_ip_bans_by ON ip_bans (created_by) WHERE created_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_switches_by ON switches (changed_by) WHERE changed_by IS NOT NULL;`,
	// Rooms each person left or joined, so a restart keeps them.
	12: `CREATE TABLE IF NOT EXISTS room_choices (
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		room_id INTEGER NOT NULL REFERENCES rooms (id) ON DELETE CASCADE,
		joined  INTEGER NOT NULL,
		PRIMARY KEY (user_id, room_id)
	) WITHOUT ROWID;
	CREATE INDEX IF NOT EXISTS idx_room_choices_room ON room_choices (room_id);`,
	// An automatic ban on a similar device names the banned account it
	// matched, so the desk can list it for a moderator (internal/device).
	13: `ALTER TABLE banned_devices ADD COLUMN matched_user_id INTEGER NULL`,
	// Deleting an account switches it off and keeps the row, so its owner
	// can sign in to bring it back (internal/janitor/accounts.go). The
	// audit log learns the two actions (the CHECK is widened in place, as
	// in 8).
	14: `ALTER TABLE users ADD COLUMN deleted_at DATETIME NULL;
	CREATE INDEX IF NOT EXISTS idx_users_deleted ON users (deleted_at) WHERE deleted_at IS NOT NULL;
	PRAGMA writable_schema = ON;
	UPDATE sqlite_schema SET sql = replace(sql, '''set_switch'', ''reset_two_step'')', '''set_switch'', ''reset_two_step'', ''delete_account'', ''restore_account'')')
	WHERE type = 'table' AND name = 'mod_actions';
	PRAGMA writable_schema = OFF;`,
	// The janitor asks what the open reports need while it holds the write
	// lock (moderation.MediaReportsNeed). Without an index of the open ones
	// it read every report of a type, and reports are never deleted: with
	// 200,000 closed ones the retention job's pick took 20 ms, not 12
	// (docs/perf/README.md).
	15: `CREATE INDEX IF NOT EXISTS idx_reports_open ON reports (target_type, target_id) WHERE status = 'open'`,
	// A similar device on a banned network bans on arrival only in the
	// first 7 days of a ban, and never an account a moderator unbanned
	// (internal/device, review note 31). A running ban keeps the hash of
	// its email once the account is erased (internal/janitor, review note
	// 64). Bans already running get their 7 days from the upgrade.
	16: `ALTER TABLE banned_devices ADD COLUMN network_until DATETIME NULL;
	UPDATE banned_devices SET network_until = min(expires_at, datetime('now', '+7 days'))
	WHERE matched_user_id IS NULL;
	CREATE TABLE IF NOT EXISTS devices_cleared (
		user_id INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS banned_emails (
		email_hash BLOB NOT NULL PRIMARY KEY,
		expires_at DATETIME NOT NULL
	);`,
	// The print's parts (screen, locale, hardware) are kinds of their own,
	// so two of three matching is a hint when one setting changed
	// (internal/device, finding F122). SQLite cannot change a CHECK, so
	// both tables are made again with their rows.
	17: `CREATE TABLE devices_new (
		user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		kind      TEXT NOT NULL CHECK (kind IN ('id', 'print', 'screen', 'locale', 'hardware')),
		hash      BLOB NOT NULL,
		last_seen DATETIME NOT NULL,
		PRIMARY KEY (user_id, kind, hash)
	);
	INSERT INTO devices_new SELECT user_id, kind, hash, last_seen FROM devices;
	DROP TABLE devices;
	ALTER TABLE devices_new RENAME TO devices;
	CREATE INDEX idx_devices_hash ON devices (kind, hash);
	CREATE INDEX idx_devices_seen ON devices (last_seen);
	CREATE TABLE banned_devices_new (
		kind           TEXT NOT NULL CHECK (kind IN ('id', 'print', 'screen', 'locale', 'hardware')),
		hash           BLOB NOT NULL,
		banned_user_id INTEGER NOT NULL,
		banned_name    TEXT NOT NULL,
		ip_hash        BLOB NULL,
		matched_user_id INTEGER NULL,
		expires_at     DATETIME NOT NULL,
		network_until  DATETIME NULL,
		PRIMARY KEY (kind, hash, banned_user_id)
	);
	INSERT INTO banned_devices_new SELECT kind, hash, banned_user_id, banned_name, ip_hash, matched_user_id, expires_at, network_until FROM banned_devices;
	DROP TABLE banned_devices;
	ALTER TABLE banned_devices_new RENAME TO banned_devices;
	CREATE INDEX idx_banned_devices_user ON banned_devices (banned_user_id);`,
	// A ban watches the network it came from for a while (finding F123).
	18: `ALTER TABLE users ADD COLUMN net_hash BLOB NULL;
	CREATE TABLE IF NOT EXISTS watched_networks (
		net_hash   BLOB NOT NULL PRIMARY KEY,
		expires_at DATETIME NOT NULL
	);`,
	// A same-browser copy of a ban remembers whose ban it copied, so a
	// moderator's later ban or Unban of that account reaches it (review
	// note 78).
	19: `ALTER TABLE banned_devices ADD COLUMN source_user_id INTEGER NULL`,
	// The render print: how the browser draws, plays and lists fonts
	// (finding F129). The kind CHECK can only change by a rebuild.
	20: `CREATE TABLE devices_new (
		user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		kind      TEXT NOT NULL CHECK (kind IN ('id', 'print', 'screen', 'locale', 'hardware', 'render')),
		hash      BLOB NOT NULL,
		last_seen DATETIME NOT NULL,
		PRIMARY KEY (user_id, kind, hash)
	);
	INSERT INTO devices_new SELECT user_id, kind, hash, last_seen FROM devices;
	DROP TABLE devices;
	ALTER TABLE devices_new RENAME TO devices;
	CREATE INDEX idx_devices_hash ON devices (kind, hash);
	CREATE INDEX idx_devices_seen ON devices (last_seen);
	CREATE TABLE banned_devices_new (
		kind           TEXT NOT NULL CHECK (kind IN ('id', 'print', 'screen', 'locale', 'hardware', 'render')),
		hash           BLOB NOT NULL,
		banned_user_id INTEGER NOT NULL,
		banned_name    TEXT NOT NULL,
		ip_hash        BLOB NULL,
		matched_user_id INTEGER NULL,
		expires_at     DATETIME NOT NULL,
		network_until  DATETIME NULL,
		source_user_id INTEGER NULL,
		PRIMARY KEY (kind, hash, banned_user_id)
	);
	INSERT INTO banned_devices_new SELECT kind, hash, banned_user_id, banned_name, ip_hash, matched_user_id, expires_at, network_until, source_user_id FROM banned_devices;
	DROP TABLE banned_devices;
	ALTER TABLE banned_devices_new RENAME TO banned_devices;
	CREATE INDEX idx_banned_devices_user ON banned_devices (banned_user_id);`,
	// Read receipts are on unless turned off, both ways (F143).
	21: `ALTER TABLE users ADD COLUMN no_receipts INTEGER NOT NULL DEFAULT 0`,
	// Voice calls can be turned off per person (F147).
	22: `ALTER TABLE users ADD COLUMN no_calls INTEGER NOT NULL DEFAULT 0`,
	// A person may pick their own city, inside the country they are in.
	23: `ALTER TABLE users ADD COLUMN picked_city TEXT NOT NULL DEFAULT '';
	ALTER TABLE users ADD COLUMN picked_city_country TEXT NOT NULL DEFAULT ''`,
	// Gender words, orientation and pride flags (docs/design/gender-and-pride.md).
	26: `ALTER TABLE users ADD COLUMN gender_word TEXT NOT NULL DEFAULT '' CHECK (length(gender_word) <= 24);
	ALTER TABLE users ADD COLUMN orientation TEXT NOT NULL DEFAULT '';
	ALTER TABLE users ADD COLUMN show_orientation INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE users ADD COLUMN flag TEXT NOT NULL DEFAULT ''`,
}

// codeUpgrades are the upgrades SQL cannot do on its own, by the version
// they upgrade from.
var codeUpgrades = map[int]func(context.Context, *sql.Tx) error{
	24: rekeyNames,
	// The owner wants digits to stay digits ("N0va" and "nova" are two
	// names), so the keys upgrade 24 wrote are written again.
	25: rekeyNames,
}

// rekeyNames rewrites name_key with today's user.NameKey (text.NameLook,
// 2026-12-15), so names that only look alike count as one: "Bill" and
// "BiII". It runs again whenever that rule changes. Two members whose names now match both keep their accounts: the
// older keeps the name, and the newer one's key gets "#" and its id, which
// no name can contain, so it blocks nobody and its sign-in still works.
func rekeyNames(ctx context.Context, tx *sql.Tx) error {
	type row struct {
		id     uint64
		member bool
		name   string
	}
	var users []row
	rows, err := tx.QueryContext(ctx, `SELECT id, kind = 'member', name FROM users ORDER BY id`)
	if err != nil {
		return fmt.Errorf("read names: %w", err)
	}
	for rows.Next() {
		var u row
		if err := rows.Scan(&u.id, &u.member, &u.name); err != nil {
			_ = rows.Close()
			return fmt.Errorf("read name: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("read names: %w", err)
	}
	// A new key may equal another row's old key before that row's turn, and
	// member keys are unique, so every key is cleared first.
	if _, err := tx.ExecContext(ctx, `UPDATE users SET name_key = '#' || id`); err != nil {
		return fmt.Errorf("clear name keys: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, `UPDATE users SET name_key = ? WHERE id = ?`)
	if err != nil {
		return fmt.Errorf("prepare name key: %w", err)
	}
	defer func() { _ = stmt.Close() }() // the transaction ends it anyway
	memberKeys := make(map[string]bool)
	clashes := 0
	for _, u := range users {
		key := text.NameLook(u.name)
		if u.member {
			if memberKeys[key] {
				key += "#" + strconv.FormatUint(u.id, 10)
				clashes++
			} else {
				memberKeys[key] = true
			}
		}
		if _, err := stmt.ExecContext(ctx, key, u.id); err != nil {
			return fmt.Errorf("set name key of user %d: %w", u.id, err)
		}
	}
	if clashes > 0 {
		slog.Warn("members whose names now look alike keep their accounts, the newer without the name", "count", clashes)
	}
	return nil
}

// DefaultMaxConns sizes the pool. WAL lets readers run beside the one
// writer; more connections than this only queue on SQLite's write lock.
const DefaultMaxConns = 8

// driverName is mattn's driver with Drift's per-connection settings.
const driverName = "sqlite3_drift"

var registerOnce sync.Once

// connPragmas run on every new connection. The DSN cannot set these.
//   - temp_store=MEMORY: sorts and temporary tables never touch the disk.
//   - mmap_size=0: in WAL mode a page-cache hit beats an mmap read, which
//     also probes the WAL index (optimize skill, techniques.md §3).
//   - wal_autocheckpoint=0: checkpoints run on their own goroutine
//     (RunCheckpoints), so no write waits for one.
const connPragmas = `PRAGMA temp_store = MEMORY; PRAGMA mmap_size = 0; PRAGMA wal_autocheckpoint = 0;`

func register() {
	sql.Register(driverName, &sqlite3.SQLiteDriver{
		ConnectHook: func(c *sqlite3.SQLiteConn) error {
			_, err := c.Exec(connPragmas, nil)
			return err
		},
	})
}

type Config struct {
	// Path is the database file. It is made, with the schema, if missing.
	Path string
	// MaxConns caps the pool; zero means DefaultMaxConns.
	MaxConns int
}

// Open opens (and on first use, creates) the database. The settings are the
// ones the fastest one-box servers use (optimize skill, techniques.md §4):
//   - WAL with synchronous=NORMAL: a commit is one append to the log, with
//     no fsync; a power cut can lose the last commits, never corrupt the file.
//   - _txlock=immediate: every transaction takes the write lock when it
//     begins, so two transactions never deadlock trying to upgrade, and a
//     read-then-write transaction is as safe as SELECT ... FOR UPDATE elsewhere.
//   - busy_timeout: a writer waits up to 5 s for the lock instead of failing.
//   - a 64 MB page cache per connection, and foreign keys on.
func Open(ctx context.Context, cfg Config) (*sql.DB, error) {
	registerOnce.Do(register)
	// A first start (a new server, a CI checkout) has no data folder yet.
	// Only Drift's user may read it: it holds accounts and messages.
	if dir := filepath.Dir(cfg.Path); cfg.Path != ":memory:" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("make database folder %s: %w", dir, err)
		}
	}
	q := url.Values{}
	q.Set("_journal_mode", "WAL")
	q.Set("_synchronous", "NORMAL")
	q.Set("_busy_timeout", "5000")
	q.Set("_foreign_keys", "on")
	q.Set("_txlock", "immediate")
	q.Set("_cache_size", "-65536") // KiB, so 64 MB
	db, err := sql.Open(driverName, "file:"+cfg.Path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	conns := cfg.MaxConns
	if conns <= 0 {
		conns = DefaultMaxConns
	}
	// Connections are never closed for age: each one keeps its page cache
	// warm, and the statements Stmts prepared on it.
	db.SetMaxOpenConns(conns)
	db.SetMaxIdleConns(conns)
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// migrate loads schema.sql into an empty database, or runs the upgrades
// an older one needs.
func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	switch {
	case version == schemaVersion:
		return nil
	case version > 0 && version < schemaVersion:
		return upgrade(ctx, db, version)
	case version != 0:
		return fmt.Errorf("database has schema version %d, this build knows %d", version, schemaVersion)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin schema: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("load schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return fmt.Errorf("set schema version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit schema: %w", err)
	}
	slog.Info("database created", "version", schemaVersion)
	return nil
}

// upgrade runs the upgrades from version to schemaVersion in one
// transaction, so a failed step leaves the database as it was.
func upgrade(ctx context.Context, db *sql.DB, version int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upgrade: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for v := version; v < schemaVersion; v++ {
		if step, ok := codeUpgrades[v]; ok {
			if err := step(ctx, tx); err != nil {
				return fmt.Errorf("upgrade schema from %d: %w", v, err)
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, upgrades[v]); err != nil {
			return fmt.Errorf("upgrade schema from %d: %w", v, err)
		}
	}
	if err := bumpSchemaCookie(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return fmt.Errorf("set schema version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upgrade: %w", err)
	}
	slog.Info("database upgraded", "from", version, "to", schemaVersion)
	return nil
}

// bumpSchemaCookie raises PRAGMA schema_version by one. An upgrade that
// edits sqlite_schema directly is otherwise invisible to the connection
// that ran it, which keeps its parsed copy of the old schema.
func bumpSchemaCookie(ctx context.Context, tx *sql.Tx) error {
	var cookie int
	if err := tx.QueryRowContext(ctx, `PRAGMA schema_version`).Scan(&cookie); err != nil {
		return fmt.Errorf("read schema cookie: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA schema_version = %d`, cookie+1)); err != nil {
		return fmt.Errorf("bump schema cookie: %w", err)
	}
	return nil
}

// checkpointFrames is how big the log may grow before a checkpoint copies
// it back into the database: 4,096 pages of 4 KB, 16 MB.
const checkpointFrames = 4096

// RunCheckpoints copies the write-ahead log back into the database on its
// own connection until ctx ends. Automatic checkpoints are off, so a write
// never waits for this fsync. A PASSIVE checkpoint never waits for readers
// or the writer; it copies what it can and the next round does the rest.
func RunCheckpoints(ctx context.Context, db *sql.DB, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			checkpoint(context.Background(), db, "TRUNCATE")
			return
		case <-t.C:
			checkpoint(ctx, db, "PASSIVE")
		}
	}
}

// checkpoint runs one checkpoint of the given mode. A log far past the
// limit (a long-running reader kept PASSIVE from finishing) gets a RESTART,
// which waits for readers once so the log can start over.
func checkpoint(ctx context.Context, db *sql.DB, mode string) {
	var busy, logFrames, done int
	err := db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(`+mode+`)`).Scan(&busy, &logFrames, &done)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("checkpoint", "mode", mode, "err", err)
		}
		return
	}
	if mode == "PASSIVE" && logFrames > 16*checkpointFrames {
		checkpoint(ctx, db, "RESTART")
	}
}

// Time is t as the database stores it: UTC, to the second, in the format
// of CURRENT_TIMESTAMP. Times are compared as text, so every time written
// must go through this.
func Time(t time.Time) string {
	return t.UTC().Format(time.DateTime)
}

// NullTime is Time for an optional time: nil stays NULL.
func NullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return Time(*t)
}

// SecondsAgo is SQL for "now minus ? seconds" in the stored time format;
// pass the number of seconds as the argument.
const SecondsAgo = `datetime('now', '-' || ? || ' seconds')`

// IsDuplicateKey reports a UNIQUE or PRIMARY KEY conflict.
func IsDuplicateKey(err error) bool {
	var se sqlite3.Error
	return errors.As(err, &se) &&
		(se.ExtendedCode == sqlite3.ErrConstraintUnique || se.ExtendedCode == sqlite3.ErrConstraintPrimaryKey)
}

// IsDuplicateKeyOn reports a UNIQUE conflict on the named column
// ("users.member_key").
func IsDuplicateKeyOn(err error, column string) bool {
	return IsDuplicateKey(err) && strings.Contains(err.Error(), column)
}

// IsConstraint reports that a table's rules refused a row: it points at
// a user who is gone, repeats a unique value or fails a CHECK. Only then
// is a failed batch worth trying again row by row; any other error, such
// as a locked or full database, would fail every row again.
func IsConstraint(err error) bool {
	var se sqlite3.Error
	return errors.As(err, &se) && se.Code == sqlite3.ErrConstraint
}

// maxInPlaceholders is the longest list In writes as one "?" for each
// value. SQLite refuses a statement with more than 32,766 variables, and a
// list of everyone online passes that at 32,767 people: letters then
// stopped arriving for everyone ("too many SQL variables", finding F158).
const maxInPlaceholders = 1000

// In builds the right-hand side of "IN" and its args for a non-empty slice
// of ids or names: "(?, ?, ...)", or for a long list one JSON array that
// SQLite reads as rows, so the list can be any length.
func In[T any](vals []T) (string, []any) {
	if len(vals) > maxInPlaceholders {
		// Numbers and strings: Marshal cannot fail on them.
		list, _ := json.Marshal(vals)
		return "(SELECT value FROM json_each(?))", []any{string(list)}
	}
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return "(" + strings.TrimSuffix(strings.Repeat("?, ", len(vals)), ", ") + ")", args
}

// Collect scans a single-column result set.
func Collect[T any](ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []T
	for rows.Next() {
		var v T
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// TimePtr converts a nullable time for scanning targets.
func TimePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
