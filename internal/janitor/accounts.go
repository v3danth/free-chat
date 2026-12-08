package janitor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/moderation"
	"github.com/v3danth/free-chat/internal/user"
)

// AccountStore switches accounts off and on in the database (SQLiteStore).
type AccountStore interface {
	// DeleteAccount switches userID off as of now and returns the file
	// keys of the images it deleted, and of those it took down and kept
	// for a report.
	DeleteAccount(ctx context.Context, userID uint64, now time.Time) (deleted, hidden []string, err error)
	RestoreAccount(ctx context.Context, userID uint64) error
}

// AccountFiles is the disk side of a delete (media.Service): the files of
// deleted images go, and those of images kept for a report move where
// nothing serves them, as a hide by reports does.
type AccountFiles interface {
	Files
	HideFiles(key string)
}

// LiveAccount is the chat hub's part in a delete (chat.Hub.EndAccount):
// the connection, chats, knocks and room lines it holds in memory.
type LiveAccount interface {
	EndAccount(userID uint64)
}

// Accounts switches an account off when its owner deletes it, and on
// again when they sign in to keep it (auth.Accounts). Owners change their
// minds, so the row stays, with the card, settings, blocks, room choices,
// karma, reports and staff two-step, and moderators can still ban it.
// What the owner shared goes at once: images, voice notes and letters,
// except the images a report still needs, which are taken down and kept
// for the moderators. The sweep erases the row for good after
// Config.KeepDeleted (docs/account-deletion.md).
type Accounts struct {
	Store AccountStore
	Files AccountFiles
	Live  LiveAccount
}

// Delete switches userID off. The row goes first, so a socket that
// reconnects while the hub closes the old one finds its token revoked;
// then the hub ends what is live, and last the files leave the disk, or
// leave the served place when a report still needs them.
func (a Accounts) Delete(ctx context.Context, userID uint64) error {
	deleted, hidden, err := a.Store.DeleteAccount(ctx, userID, time.Now())
	if err != nil {
		return err
	}
	a.Live.EndAccount(userID)
	for _, k := range hidden {
		a.Files.HideFiles(k)
	}
	for _, k := range deleted {
		a.Files.DeleteFiles(k)
	}
	return nil
}

// Restore switches userID back on.
func (a Accounts) Restore(ctx context.Context, userID uint64) error {
	return a.Store.RestoreAccount(ctx, userID)
}

// DeleteAccount switches userID off in one transaction, which holds the
// write lock from its start, so no image key is lost to a concurrent
// upload: the row is marked and its tokens revoked, its images and every
// letter to or from it are deleted, and the audit log gets the owner's
// delete. The images a report still needs are taken down and kept
// instead (keepForReports), so a reported sender cannot wipe the evidence
// by deleting the account and then keeping it. An account already
// deleted is user.ErrNotFound.
func (s *SQLiteStore) DeleteAccount(ctx context.Context, userID uint64, now time.Time) (deleted, hidden []string, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	var name string
	err = tx.QueryRowContext(ctx, `
		UPDATE users SET deleted_at = ?, token_version = token_version + 1
		WHERE id = ? AND deleted_at IS NULL RETURNING name`, database.Time(now), userID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, user.ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("switch off: %w", err)
	}
	if hidden, err = keepForReports(ctx, tx, userID, now); err != nil {
		return nil, nil, fmt.Errorf("keep images for reports: %w", err)
	}
	if deleted, err = deleteUnneededImages(ctx, tx, userID); err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM letters WHERE sender_id = ? OR recipient_id = ?`, userID, userID); err != nil {
		return nil, nil, fmt.Errorf("delete letters: %w", err)
	}
	err = moderation.LogTo(ctx, tx, moderation.Action{ActorID: userID, Action: moderation.ActDeleteAccount, TargetUserID: userID, TargetName: name})
	if err != nil {
		return nil, nil, fmt.Errorf("log delete: %w", err)
	}
	return deleted, hidden, tx.Commit()
}

// keepForReports takes down the owner's images that a report still needs
// (moderation.MediaReportsNeed), as a hide by reports does: staff can still
// open them, the owner and the people they sent them to cannot. It returns
// the keys it took down, whose files must be hidden. Afterwards every
// image of the owner's to keep is taken down.
func keepForReports(ctx context.Context, tx *sql.Tx, owner uint64, now time.Time) ([]string, error) {
	return database.Collect[string](ctx, tx, `
		UPDATE media SET removed_at = ?
		WHERE owner_id = ? AND removed_at IS NULL AND id IN (`+moderation.MediaReportsNeed+`)
		RETURNING file_key`, database.Time(now), owner)
}

// unneededImages is the SQL condition for the images of one owner, its
// only argument, that no open report needs, taken down or not. One taken
// down must go too: the retention job leaves those to the moderators, and
// the final erase may never come. The cascade from an original to its
// blurred copies stays inside this set, since a copy has its original's
// owner and MediaReportsNeed names the original of every copy it names.
const unneededImages = `owner_id = ? AND id NOT IN (` + moderation.MediaReportsNeed + `)`

// deleteUnneededImages deletes the owner's images that no open report
// needs and returns their keys, for the files on disk, served or hidden.
// The keys are read before the delete, in the same transaction: a DELETE
// ... RETURNING would miss a copy that the cascade from its original
// deleted first.
func deleteUnneededImages(ctx context.Context, tx *sql.Tx, owner uint64) ([]string, error) {
	keys, err := database.Collect[string](ctx, tx, `SELECT file_key FROM media WHERE `+unneededImages, owner)
	if err != nil {
		return nil, fmt.Errorf("read image keys: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media WHERE `+unneededImages, owner); err != nil {
		return nil, fmt.Errorf("delete images: %w", err)
	}
	return keys, nil
}

// RestoreAccount switches userID back on, with its audit row, in one
// transaction. An account that is not deleted is left as it is, so two
// sign-ins that both bring it back log one restore.
func (s *SQLiteStore) RestoreAccount(ctx context.Context, userID uint64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var name string
	err = tx.QueryRowContext(ctx, `
		UPDATE users SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL RETURNING name`, userID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("switch on: %w", err)
	}
	err = moderation.LogTo(ctx, tx, moderation.Action{ActorID: userID, Action: moderation.ActRestoreAccount, TargetUserID: userID, TargetName: name})
	if err != nil {
		return fmt.Errorf("log restore: %w", err)
	}
	return tx.Commit()
}
