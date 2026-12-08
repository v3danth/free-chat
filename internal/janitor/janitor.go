// Package janitor enforces retention: old messages, letters and images,
// guests who left long ago (with their image files), and expired IP bans. It also
// deletes the letters a ban failed to delete, switches accounts off and
// on for their owners (accounts.go), and erases deleted accounts for good
// once their time is up.
package janitor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/device"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/letters"
	"github.com/v3danth/free-chat/internal/moderation"
)

const purgeBatch = 5000

type Store interface {
	// PurgeMessages deletes up to batch messages with id < cutoff.
	PurgeMessages(ctx context.Context, cutoff uint64, batch int) (int64, error)
	// ExpireGuests deletes guests last seen before cutoff and returns their
	// ids and the file keys of their images, whose rows the delete cascades away.
	ExpireGuests(ctx context.Context, cutoff time.Time, online []uint64) (guests []uint64, keys []string, err error)
	// EraseDeleted erases for good the accounts deleted before cutoff, as
	// ExpireGuests deletes guests, and returns their ids and image keys.
	EraseDeleted(ctx context.Context, cutoff time.Time, online []uint64) (users []uint64, keys []string, err error)
	// PurgeExpiredBans deletes network bans and kept email hashes whose
	// ban has ended.
	PurgeExpiredBans(ctx context.Context) (int64, error)
	// PurgeDevices forgets device signals not seen since cutoff, and device
	// bans that have ended (internal/device).
	PurgeDevices(ctx context.Context, cutoff time.Time) error
	// PurgeKarma forgets karma events older than karma.Window.
	PurgeKarma(ctx context.Context) error
	// PurgeLetters deletes letters written before cutoff, delivered or not.
	PurgeLetters(ctx context.Context, cutoff uint64) (int64, error)
	// DropLettersFromBanned deletes the letters on their way from anyone
	// banned at now, which a ban failed to delete (internal/letters).
	DropLettersFromBanned(ctx context.Context, now time.Time) (int64, error)
	// PurgeViews forgets who opened view-once images in messages before cutoff.
	PurgeViews(ctx context.Context, cutoff uint64) (int64, error)
	// PurgeMedia deletes up to batch images, voice notes and GIFs made
	// before cutoff that nothing still needs, oldest first, with their
	// blurred copies, and returns every file key the delete removed.
	PurgeMedia(ctx context.Context, cutoff time.Time, batch int) ([]string, error)
}

type Files interface {
	DeleteFiles(key string)
}

// Live is the chat hub: who is online, and its in-memory room history,
// which must forget what the sweep deletes.
type Live interface {
	OnlineIDs() []uint64
	Forget(beforeID uint64, senders []uint64)
}

type Config struct {
	Retention time.Duration
	Interval  time.Duration
	// KeepDeleted is how long a deleted account waits for its owner to
	// bring it back before the sweep erases it for good. 0 never erases
	// it (DELETED_ACCOUNT_DAYS).
	KeepDeleted time.Duration
}

// Run sweeps every cfg.Interval until ctx is cancelled.
func Run(ctx context.Context, store Store, files Files, online Live, cfg Config) {
	slog.Info("janitor started", "retention", cfg.Retention, "interval", cfg.Interval, "keep_deleted", cfg.KeepDeleted)
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			Sweep(ctx, store, files, online, cfg, time.Now())
		}
	}
}

func Sweep(ctx context.Context, store Store, files Files, online Live, cfg Config, now time.Time) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cutoff := now.Add(-cfg.Retention)

	// Ids are time-ordered, so retention is a primary-key range delete,
	// done in batches to keep each transaction small.
	var purged int64
	for {
		n, err := store.PurgeMessages(ctx, id.Floor(cutoff), purgeBatch)
		if err != nil {
			slog.Error("janitor purge messages", "err", err)
			break
		}
		purged += n
		if n < purgeBatch {
			break
		}
	}

	here := online.OnlineIDs()
	guests, keys, err := store.ExpireGuests(ctx, cutoff, here)
	if err != nil {
		slog.Error("janitor expire guests", "err", err)
	}
	erased, erasedKeys := eraseDeleted(ctx, store, cfg.KeepDeleted, now, here)
	for _, k := range slices.Concat(keys, erasedKeys) {
		files.DeleteFiles(k)
	}
	online.Forget(id.Floor(cutoff), slices.Concat(guests, erased))

	if _, err := store.PurgeExpiredBans(ctx); err != nil {
		slog.Error("janitor purge bans", "err", err)
	}
	if err := store.PurgeDevices(ctx, cutoff); err != nil {
		slog.Error("janitor purge devices", "err", err)
	}
	if err := store.PurgeKarma(ctx); err != nil {
		slog.Error("janitor purge karma", "err", err)
	}
	if _, err := store.PurgeLetters(ctx, id.Floor(cutoff)); err != nil {
		slog.Error("janitor purge letters", "err", err)
	}
	bannedLetters, err := store.DropLettersFromBanned(ctx, now)
	if err != nil {
		slog.Error("janitor drop letters from the banned", "err", err)
	}
	if _, err := store.PurgeViews(ctx, id.Floor(cutoff)); err != nil {
		slog.Error("janitor purge views", "err", err)
	}
	images := purgeMedia(ctx, store, files, cutoff)
	if purged > 0 || len(keys) > 0 || images > 0 || bannedLetters > 0 || len(erased) > 0 {
		slog.Info("janitor purged", "messages", purged, "guest_images", len(keys), "images", images,
			"letters_from_banned", bannedLetters, "deleted_accounts_erased", len(erased))
	}
}

// mediaBatch caps the images one purge transaction deletes, as purgeBatch
// does for messages; each takes its blurred copies with it.
const mediaBatch = 1000

// purgeMedia deletes the old images nothing needs, in batches, and their
// files after each batch commits. Without it a member's photos and voice
// notes stayed until the account went (a guest's go with the guest), and
// the privacy page promises they go after the retention. It returns how
// many images it deleted, blurred copies included.
func purgeMedia(ctx context.Context, store Store, files Files, cutoff time.Time) int {
	var deleted int
	for {
		keys, err := store.PurgeMedia(ctx, cutoff, mediaBatch)
		if err != nil {
			slog.Error("janitor purge media", "err", err)
			return deleted
		}
		for _, k := range keys {
			files.DeleteFiles(k)
		}
		deleted += len(keys)
		// Each image deleted brings its own key, so fewer keys than a
		// batch means none was left.
		if len(keys) < mediaBatch {
			return deleted
		}
	}
}

// eraseDeleted erases the accounts deleted more than keep ago and returns
// their ids and image keys. With keep 0 it erases none: every deleted
// account waits for its owner.
func eraseDeleted(ctx context.Context, store Store, keep time.Duration, now time.Time, online []uint64) ([]uint64, []string) {
	if keep <= 0 {
		return nil, nil
	}
	users, keys, err := store.EraseDeleted(ctx, now.Add(-keep), online)
	if err != nil {
		slog.Error("janitor erase deleted accounts", "err", err)
	}
	return users, keys
}

// SQLiteStore implements Store.
type SQLiteStore struct {
	db *sql.DB
	// hashEmail is the keyed hash sign-up checks an email against
	// (auth.Service.HashEmail), so an erased banned account keeps only that.
	hashEmail func(email string) []byte
}

func NewSQLiteStore(db *sql.DB, hashEmail func(email string) []byte) *SQLiteStore {
	return &SQLiteStore{db: db, hashEmail: hashEmail}
}

func (s *SQLiteStore) PurgeMessages(ctx context.Context, cutoff uint64, batch int) (int64, error) {
	return database.Affected(s.db.ExecContext(ctx, `DELETE FROM messages WHERE id IN (SELECT id FROM messages WHERE id < ? ORDER BY id LIMIT ?)`, cutoff, batch))
}

// ExpireGuests deletes guests gone past cutoff. A guest has no email or
// password to come back with, so nothing of a ban needs to stay.
func (s *SQLiteStore) ExpireGuests(ctx context.Context, cutoff time.Time, online []uint64) ([]uint64, []string, error) {
	return s.deleteWhere(ctx, `kind = 'guest' AND last_seen_at < ?`, cutoff, online, nil)
}

// EraseDeleted erases accounts deleted before cutoff. A deleted account
// cannot sign in, but one is left alone while online, as a guest is: a
// socket that connected as the account was deleted would otherwise
// outlive its row. A ban still running outlives the row in a smaller
// form (keepRunningBans).
func (s *SQLiteStore) EraseDeleted(ctx context.Context, cutoff time.Time, online []uint64) ([]uint64, []string, error) {
	return s.deleteWhere(ctx, `deleted_at < ?`, cutoff, online, s.keepRunningBans)
}

// deleteWhere finds up to 1000 users who match cond, whose one argument is
// cutoff, leaves out those online, and deletes the rest with deleteUsers,
// in one transaction. keep, when set, runs first in it, to save what must
// outlive the rows. It returns their ids and image keys.
func (s *SQLiteStore) deleteWhere(ctx context.Context, cond string, cutoff time.Time, online []uint64,
	keep func(ctx context.Context, tx *sql.Tx, users []uint64) error) ([]uint64, []string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	query := `SELECT id FROM users WHERE ` + cond
	args := []any{database.Time(cutoff)}
	if len(online) > 0 {
		in, ids := database.In(online)
		query += ` AND id NOT IN ` + in
		args = append(args, ids...)
	}
	users, err := database.Collect[uint64](ctx, tx, query+` LIMIT 1000`, args...)
	if err != nil || len(users) == 0 {
		return nil, nil, err
	}
	if keep != nil {
		if err := keep(ctx, tx, users); err != nil {
			return nil, nil, err
		}
	}

	keys, err := deleteUsers(ctx, tx, users)
	if err != nil {
		return nil, nil, err
	}
	return users, keys, tx.Commit()
}

// runningBan is what keepRunningBans reads of an account it erases.
type runningBan struct {
	email  sql.NullString
	ipHash []byte
	until  time.Time
}

// erasedBanReason says why a network was banned when no moderator did it.
const erasedBanReason = "a banned account was erased"

// keepRunningBans keeps what a ban still running needs once the accounts
// in users are erased (review note 64). The ban is a column of the row,
// so it would go with it, and the email would be free to sign up again.
// So the keyed hash of the email stays until the ban ends (sign-up checks
// it), and the network the account signed up from is banned for at most
// moderation.MaxIPBan, like a moderator's network ban, as networks are
// shared. Nothing is kept of an account that is not banned.
func (s *SQLiteStore) keepRunningBans(ctx context.Context, tx *sql.Tx, users []uint64) error {
	now := time.Now()
	in, ids := database.In(users)
	rows, err := tx.QueryContext(ctx, `SELECT email, ip_hash, banned_until FROM users WHERE banned_until > ? AND id IN `+in,
		append([]any{database.Time(now)}, ids...)...)
	if err != nil {
		return fmt.Errorf("read running bans: %w", err)
	}
	var bans []runningBan
	for rows.Next() {
		var b runningBan
		if err := rows.Scan(&b.email, &b.ipHash, &b.until); err != nil {
			rows.Close()
			return fmt.Errorf("read running ban: %w", err)
		}
		bans = append(bans, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read running bans: %w", err)
	}
	for _, b := range bans {
		if err := s.keepBan(ctx, tx, b, now); err != nil {
			return err
		}
	}
	return nil
}

// keepBan saves b's email hash and network ban (keepRunningBans). A ban
// already kept for either is only ever made longer.
func (s *SQLiteStore) keepBan(ctx context.Context, tx *sql.Tx, b runningBan, now time.Time) error {
	if b.email.Valid {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO banned_emails (email_hash, expires_at) VALUES (?, ?)
			ON CONFLICT (email_hash) DO UPDATE SET expires_at = MAX(expires_at, excluded.expires_at)`,
			s.hashEmail(b.email.String), database.Time(b.until)); err != nil {
			return fmt.Errorf("keep the email of a banned account: %w", err)
		}
	}
	if len(b.ipHash) == 0 {
		return nil
	}
	network := now.Add(moderation.MaxIPBan)
	if b.until.Before(network) {
		network = b.until
	}
	// The network ban cache (moderation.BanCache) reads it at its next
	// refresh, within a minute.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ip_bans (ip_hash, expires_at, reason) VALUES (?, ?, ?)
		ON CONFLICT (ip_hash) DO UPDATE SET expires_at = MAX(expires_at, excluded.expires_at)`,
		b.ipHash, database.Time(network), erasedBanReason); err != nil {
		return fmt.Errorf("ban the network of a banned account: %w", err)
	}
	return nil
}

// deleteUsers reads the image keys of users and deletes the users inside
// tx, which holds the write lock from the start, so no key is lost to the
// cascade that takes their media rows, messages, letters and blocks. The
// audit rows of their own deletes and restores lose the name too, since
// an erase is for good; bans and other moderation rows keep it, to keep
// Drift safe (docs/account-deletion.md).
func deleteUsers(ctx context.Context, tx *sql.Tx, users []uint64) ([]string, error) {
	in, ids := database.In(users)
	keys, err := database.Collect[string](ctx, tx, `SELECT file_key FROM media WHERE owner_id IN `+in, ids...)
	if err != nil {
		return nil, fmt.Errorf("read image keys: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE mod_actions SET target_name = '' WHERE action IN (?, ?) AND target_user_id IN `+in,
		append([]any{moderation.ActDeleteAccount, moderation.ActRestoreAccount}, ids...)...); err != nil {
		return nil, fmt.Errorf("forget names in the audit log: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id IN `+in, ids...); err != nil {
		return nil, fmt.Errorf("delete users: %w", err)
	}
	return keys, nil
}

func (s *SQLiteStore) PurgeLetters(ctx context.Context, cutoff uint64) (int64, error) {
	return database.Affected(s.db.ExecContext(ctx, `DELETE FROM letters WHERE id < ?`, cutoff))
}

func (s *SQLiteStore) DropLettersFromBanned(ctx context.Context, now time.Time) (int64, error) {
	return letters.NewStore(s.db).DropPendingFromBanned(ctx, now)
}

func (s *SQLiteStore) PurgeViews(ctx context.Context, cutoff uint64) (int64, error) {
	return database.Affected(s.db.ExecContext(ctx, `DELETE FROM message_views WHERE message_id < ?`, cutoff))
}

// unneededMedia is SQL for up to ?3 images made before ?1 that nothing
// still needs, oldest first. An image is still needed when:
//   - it is taken down: the moderators decide what happens to it;
//   - an open report needs it (moderation.MediaReportsNeed);
//   - it, or a blurred copy of it, was made from ?1 on, is a card photo,
//     or is in a message from ?2 on (the first message id at ?1).
//
// Copies count because deleting an original deletes its copies, and
// messages because an image can be sent again, so an old image can be in
// a new message. A copy taken down does not keep its original: only a
// moderator's Remove takes a copy down without its original, and it
// already deleted the copy's files, while the unblurred original is the
// most sensitive file on disk.
const unneededMedia = `
	SELECT m.id FROM media m
	WHERE m.created_at < ?1 AND m.removed_at IS NULL
	  AND m.id NOT IN (` + moderation.MediaReportsNeed + `)
	  AND NOT EXISTS (
		SELECT 1 FROM media f
		WHERE (f.id = m.id OR f.source_id = m.id)
		  AND (f.created_at >= ?1
		    OR EXISTS (SELECT 1 FROM users u WHERE u.photo_media_id = f.id)
		    OR EXISTS (SELECT 1 FROM messages s WHERE s.media_id = f.id AND s.id >= ?2)))
	ORDER BY m.id
	LIMIT ?3`

// PurgeMedia picks the images, reads their keys and deletes them in one
// transaction, which holds the write lock from the start. So no key is
// lost to the cascade onto blurred copies, and nothing can come to need
// an image between the pick and the delete: a card photo, a saved message
// and a report all arrive by writes. The pick reads every image row; on a
// busy server's database (20,000 card photos among 50,000 images, and
// 200,000 closed reports) it holds the lock 12 ms, and a full batch 18 ms,
// once a sweep (BenchmarkPurgeMediaFindsNothing, BenchmarkPurgeMediaFullBatch,
// M1).
func (s *SQLiteStore) PurgeMedia(ctx context.Context, cutoff time.Time, batch int) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	images, err := database.Collect[uint64](ctx, tx, unneededMedia, database.Time(cutoff), id.Floor(cutoff), batch)
	if err != nil {
		return nil, fmt.Errorf("pick images: %w", err)
	}
	if len(images) == 0 {
		return nil, nil
	}
	in, ids := database.In(images)
	keys, err := database.Collect[string](ctx, tx, `SELECT file_key FROM media WHERE id IN `+in+` OR source_id IN `+in, append(ids, ids...)...)
	if err != nil {
		return nil, fmt.Errorf("read image keys: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media WHERE id IN `+in, ids...); err != nil {
		return nil, fmt.Errorf("delete images: %w", err)
	}
	return keys, tx.Commit()
}

func (s *SQLiteStore) PurgeKarma(ctx context.Context) error {
	return karma.NewStore(s.db).Purge(ctx)
}

// PurgeDevices also forgets the watches on networks that ended
// (moderation NetworkWatch): they are kept for the same reason, to catch
// someone banned who comes back.
func (s *SQLiteStore) PurgeDevices(ctx context.Context, cutoff time.Time) error {
	_, watchErr := s.db.ExecContext(ctx, `DELETE FROM watched_networks WHERE expires_at <= CURRENT_TIMESTAMP`)
	return errors.Join(device.NewRepository(s.db).Purge(ctx, cutoff), watchErr)
}

func (s *SQLiteStore) PurgeExpiredBans(ctx context.Context) (int64, error) {
	networks, err := database.Affected(s.db.ExecContext(ctx, `DELETE FROM ip_bans WHERE expires_at <= CURRENT_TIMESTAMP`))
	if err != nil {
		return 0, fmt.Errorf("purge network bans: %w", err)
	}
	emails, err := database.Affected(s.db.ExecContext(ctx, `DELETE FROM banned_emails WHERE expires_at <= CURRENT_TIMESTAMP`))
	if err != nil {
		return networks, fmt.Errorf("purge kept emails: %w", err)
	}
	return networks + emails, nil
}
