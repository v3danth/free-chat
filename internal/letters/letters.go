// Package letters is slow mail between members. A letter is written in an
// open chat and arrives hours later, which gives a conversation a pause to
// look forward to. Delivery needs the recipient online, so a loop hands due
// letters to whoever is connected and leaves the rest for the next pass.
package letters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/id"
)

var (
	// ErrPending stops a second letter while the first is still on its
	// way, so a letter stays special and cannot be used to flood someone.
	ErrPending = apperr.New(apperr.Conflict, "your last letter to them has not arrived yet")
	// ErrUnavailable refuses a letter to someone who deleted their account:
	// it could never be read. It says no more than any other way someone
	// can be out of reach.
	ErrUnavailable = apperr.New(apperr.NotFound, "this person is not available")
)

type Letter struct {
	ID          uint64
	SenderID    uint64
	RecipientID uint64
	SenderName  string
	Body        string
	DeliverAt   time.Time
}

// SentAt is when the letter was written; ids are time-ordered.
func (l Letter) SentAt() time.Time { return id.Time(l.ID) }

type SQLiteStore struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *SQLiteStore { return &SQLiteStore{db: db} }

// Send stores l unless the sender already has one on its way to the same
// person, is banned or deleted their account, or the recipient deleted
// theirs. The checks and the insert are one statement, so two quick sends
// cannot both get through, and a letter sent while a ban or a delete
// lands is either stored before it, where the ban's DropPendingFrom or
// the delete removes it, or refused. A banned or deleted sender gets
// ErrPending too, but they are being disconnected and never see it.
func (s *SQLiteStore) Send(ctx context.Context, l Letter) error {
	err := database.ExecOne(ctx, s.db, ErrPending, `
		INSERT INTO letters (id, sender_id, recipient_id, sender_name, body, deliver_at)
		SELECT ?, ?, ?, ?, ?, ?
		WHERE NOT EXISTS (
			SELECT 1 FROM letters WHERE sender_id = ? AND recipient_id = ? AND delivered_at IS NULL)
		AND NOT EXISTS (
			SELECT 1 FROM users WHERE id = ? AND (banned_until > CURRENT_TIMESTAMP OR deleted_at IS NOT NULL))
		AND EXISTS (
			SELECT 1 FROM users WHERE id = ? AND deleted_at IS NULL)`,
		l.ID, l.SenderID, l.RecipientID, l.SenderName, l.Body, database.Time(l.DeliverAt),
		l.SenderID, l.RecipientID, l.SenderID, l.RecipientID)
	if errors.Is(err, ErrPending) {
		return s.refusal(ctx, l.RecipientID)
	}
	return err
}

// refusal says why Send stored nothing: the recipient is gone, or a
// letter is still on its way. It runs only after a refusal, so the send
// itself stays one statement.
func (s *SQLiteStore) refusal(ctx context.Context, recipient uint64) error {
	var reachable bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND deleted_at IS NULL)`, recipient).Scan(&reachable)
	switch {
	case err != nil:
		return fmt.Errorf("check letter recipient %d: %w", recipient, err)
	case !reachable:
		return ErrUnavailable
	}
	return ErrPending
}

// DropPendingFrom deletes the letters sender wrote that have not arrived.
// A ban calls it: a letter lands hours after it is written, so without it
// a person banned for harassing someone would still reach them.
func (s *SQLiteStore) DropPendingFrom(ctx context.Context, sender uint64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM letters WHERE sender_id = ? AND delivered_at IS NULL`, sender); err != nil {
		return fmt.Errorf("drop letters from %d: %w", sender, err)
	}
	return nil
}

// DropPendingFromBanned deletes the letters on their way from anyone
// banned at now, and says how many. It is the retry for DropPendingFrom:
// a ban stands even if that delete fails, and Due holds the letters back
// only while the ban runs, so they would arrive once a timed ban ends.
// The janitor runs it on every sweep.
func (s *SQLiteStore) DropPendingFromBanned(ctx context.Context, now time.Time) (int64, error) {
	return database.Affected(s.db.ExecContext(ctx, `
		DELETE FROM letters WHERE delivered_at IS NULL
		AND sender_id IN (SELECT id FROM users WHERE banned_until > ?)`, database.Time(now)))
}

// Due returns up to limit letters whose time has come for the given
// recipients, oldest first. Asking only for people online means letters to
// the offline are not read every pass, and cannot fill the batch and hold
// back letters for people who are here. A letter whose writer is banned
// at now is held back: a ban deletes them (DropPendingFrom), and if that
// failed, they must still not arrive before the janitor's next sweep
// deletes them (DropPendingFromBanned). So is one whose writer deleted
// their account, which deletes their letters: none may arrive from an
// account that is switched off.
func (s *SQLiteStore) Due(ctx context.Context, now time.Time, recipients []uint64, limit int) ([]Letter, error) {
	if len(recipients) == 0 {
		return nil, nil
	}
	at := database.Time(now)
	in, args := database.In(recipients)
	args = append(args, at, at, limit)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, sender_id, recipient_id, sender_name, body, deliver_at
		FROM letters WHERE recipient_id IN `+in+` AND delivered_at IS NULL AND deliver_at <= ?
		AND NOT EXISTS (SELECT 1 FROM users WHERE id = letters.sender_id AND (banned_until > ? OR deleted_at IS NOT NULL))
		ORDER BY deliver_at LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	due := make([]Letter, 0, limit)
	for rows.Next() {
		var l Letter
		if err := rows.Scan(&l.ID, &l.SenderID, &l.RecipientID, &l.SenderName, &l.Body, &l.DeliverAt); err != nil {
			return nil, err
		}
		due = append(due, l)
	}
	return due, rows.Err()
}

// MarkDelivered records that the letters reached their recipients.
func (s *SQLiteStore) MarkDelivered(ctx context.Context, ids []uint64) error {
	if len(ids) == 0 {
		return nil
	}
	in, args := database.In(ids)
	_, err := s.db.ExecContext(ctx, `UPDATE letters SET delivered_at = CURRENT_TIMESTAMP WHERE id IN `+in, args...)
	return err
}

// Store is what delivery needs from storage.
type Store interface {
	Due(ctx context.Context, now time.Time, recipients []uint64, limit int) ([]Letter, error)
	MarkDelivered(ctx context.Context, ids []uint64) error
}

// Postbox hands a letter to its recipient. Done is true when the letter
// is finished with: delivered, or dropped because the two blocked each other.
type Postbox interface {
	DeliverLetter(l Letter) (done bool)
	OnlineIDs() []uint64
}

const batch = 200

// Run delivers due letters every interval until ctx ends.
func Run(ctx context.Context, store Store, box Postbox, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := Deliver(ctx, store, box, time.Now()); err != nil && !errors.Is(err, context.Canceled) {
				slog.Error("deliver letters", "err", err)
			}
		}
	}
}

// Deliver makes one pass: every due letter whose recipient is online is
// handed over and marked, the others wait for the next pass.
func Deliver(ctx context.Context, store Store, box Postbox, now time.Time) error {
	online := box.OnlineIDs()
	if len(online) == 0 {
		return nil
	}
	due, err := store.Due(ctx, now, online, batch)
	if err != nil {
		return err
	}
	done := make([]uint64, 0, len(due))
	for _, l := range due {
		if box.DeliverLetter(l) {
			done = append(done, l.ID)
		}
	}
	return store.MarkDelivered(ctx, done)
}
