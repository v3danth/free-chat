package moderation

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/filter"
)

type SQLiteRepository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db}
}

// --- banned words ---

func (r *SQLiteRepository) ListWords(ctx context.Context) ([]Word, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, word, action, created_at FROM banned_words ORDER BY word`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Word
	for rows.Next() {
		var w Word
		if err := rows.Scan(&w.ID, &w.Word, &w.Action, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) AddWord(ctx context.Context, word string, action filter.Action, actor uint64) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO banned_words (word, action, created_by) VALUES (?, ?, NULLIF(?, 0))`, word, action, actor)
	if database.IsDuplicateKey(err) {
		return ErrWordExists
	}
	return err
}

func (r *SQLiteRepository) RemoveWord(ctx context.Context, id uint64) (string, error) {
	var word string
	err := r.db.QueryRowContext(ctx, `SELECT word FROM banned_words WHERE id = ?`, id).Scan(&word)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrWordNotFound
	}
	if err != nil {
		return "", err
	}
	_, err = r.db.ExecContext(ctx, `DELETE FROM banned_words WHERE id = ?`, id)
	return word, err
}

// --- IP bans ---

func (r *SQLiteRepository) BanIP(ctx context.Context, ipHash []byte, until time.Time, reason string, actor uint64) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO ip_bans (ip_hash, expires_at, reason, created_by) VALUES (?, ?, ?, NULLIF(?, 0))
		ON CONFLICT (ip_hash) DO UPDATE SET expires_at = MAX(expires_at, excluded.expires_at), reason = excluded.reason`,
		ipHash, database.Time(until), reason, actor)
	return err
}

func (r *SQLiteRepository) IsIPBanned(ctx context.Context, ipHash []byte) (bool, error) {
	var banned bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM ip_bans WHERE ip_hash = ? AND expires_at > CURRENT_TIMESTAMP)`, ipHash).Scan(&banned)
	return banned, err
}

// IsEmailBanned reports whether emailHash is the email of a banned account
// erased for good while its ban ran (internal/janitor keepRunningBans).
func (r *SQLiteRepository) IsEmailBanned(ctx context.Context, emailHash []byte) (bool, error) {
	var banned bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM banned_emails WHERE email_hash = ? AND expires_at > CURRENT_TIMESTAMP)`, emailHash).Scan(&banned)
	return banned, err
}

// activeIPBans is every unexpired ban, keyed by IP hash.
func (r *SQLiteRepository) activeIPBans(ctx context.Context) (map[string]time.Time, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT ip_hash, expires_at FROM ip_bans WHERE expires_at > CURRENT_TIMESTAMP`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var h []byte
		var until time.Time
		if err := rows.Scan(&h, &until); err != nil {
			return nil, err
		}
		out[string(h)] = until
	}
	return out, rows.Err()
}

// --- reports ---

const selectReport = `
	SELECT r.id, r.reporter_id, r.target_type, r.target_id, r.target_user_id, u.deleted_at, r.reason, r.note,
	       r.evidence, r.status, r.handled_by, r.handled_at, r.created_at
	FROM reports r LEFT JOIN users u ON u.id = r.target_user_id `

// MediaReportsNeed is SQL for the ids of the media an open report still
// needs, so whatever deletes media can leave them out (`id IN` or
// `id NOT IN` it): a report must not lose what it is about before a
// moderator decides. That is the image a report names, the image of a
// message a report names (read from the evidence, which outlives the
// message), and the original or blurred copy linked to either: deleting
// an original deletes its copies, and staff open the original behind a
// copy. It never yields NULL.
const MediaReportsNeed = `
	WITH named(id) AS (
		SELECT target_id FROM reports WHERE target_type = 'media' AND status = 'open'
		UNION
		SELECT json_extract(evidence, '$.message.media_id') FROM reports WHERE target_type = 'message' AND status = 'open')
	SELECT id FROM named WHERE id IS NOT NULL
	UNION SELECT source_id FROM media WHERE id IN named AND source_id IS NOT NULL
	UNION SELECT id FROM media WHERE source_id IN named`

func (r *SQLiteRepository) CreateReport(ctx context.Context, rep Report) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reports (reporter_id, target_type, target_id, target_user_id, reason, note, evidence)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rep.ReporterID, rep.TargetType, rep.TargetID, rep.TargetUserID, rep.Reason, rep.Note, string(rep.Evidence))
	if database.IsDuplicateKey(err) {
		return ErrAlreadyReported
	}
	return err
}

func (r *SQLiteRepository) CountOpen(ctx context.Context, t TargetType, targetID uint64) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM reports WHERE target_type = ? AND target_id = ? AND status = 'open'`, t, targetID).Scan(&n)
	return n, err
}

// CountTrustedOpen leaves out reports from guests younger than minAge, so a
// burst of throwaway guests cannot hide content (see trustedReporterAge).
func (r *SQLiteRepository) CountTrustedOpen(ctx context.Context, t TargetType, targetID uint64, minAge time.Duration) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM reports r JOIN users u ON u.id = r.reporter_id
		WHERE r.target_type = ? AND r.target_id = ? AND r.status = 'open'
		  AND (u.kind = 'member' OR u.created_at <= `+database.SecondsAgo+`)`,
		t, targetID, int64(minAge/time.Second)).Scan(&n)
	return n, err
}

// ListReports returns reports with status, oldest first (a queue).
func (r *SQLiteRepository) ListReports(ctx context.Context, status Status, limit int) ([]Report, error) {
	// The open queue is worked oldest first; closed reports are history,
	// where the latest matter most.
	order := "r.id"
	if status != StatusOpen {
		order = "r.id DESC"
	}
	rows, err := r.db.QueryContext(ctx, selectReport+`WHERE r.status = ? ORDER BY `+order+` LIMIT ?`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Report
	for rows.Next() {
		rep, err := scanReport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rep)
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) SetReportStatus(ctx context.Context, id uint64, status Status, actor uint64) error {
	return database.ExecOne(ctx, r.db, ErrReportNotFound, `
		UPDATE reports SET status = ?, handled_by = NULLIF(?, 0), handled_at = CURRENT_TIMESTAMP
		WHERE id = ? AND status = 'open'`, status, actor, id)
}

func (r *SQLiteRepository) GetReport(ctx context.Context, id uint64) (Report, error) {
	rep := Report{ID: id}
	var reporter sql.NullInt64
	err := r.db.QueryRowContext(ctx, `SELECT target_type, target_id, status, reporter_id FROM reports WHERE id = ?`, id).
		Scan(&rep.TargetType, &rep.TargetID, &rep.Status, &reporter)
	if errors.Is(err, sql.ErrNoRows) {
		return Report{}, ErrReportNotFound
	}
	if reporter.Valid {
		u := uint64(reporter.Int64)
		rep.ReporterID = &u
	}
	return rep, err
}

func (r *SQLiteRepository) WasActioned(ctx context.Context, t TargetType, targetID uint64) (bool, error) {
	var done bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM reports WHERE target_type = ? AND target_id = ? AND status = 'actioned')`,
		t, targetID).Scan(&done)
	return done, err
}

// ResolveTarget closes every open report about one target and returns the
// reporters. The transaction holds the write lock from its start, so a report
// closed by a concurrent action is never thanked twice.
func (r *SQLiteRepository) ResolveTarget(ctx context.Context, t TargetType, targetID uint64, status Status, actor uint64) ([]uint64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() // a no-op once committed
	reporters, err := database.Collect[uint64](ctx, tx, `
		SELECT reporter_id FROM reports
		WHERE target_type = ? AND target_id = ? AND status = 'open' AND reporter_id IS NOT NULL`, t, targetID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE reports SET status = ?, handled_by = NULLIF(?, 0), handled_at = CURRENT_TIMESTAMP
		WHERE target_type = ? AND target_id = ? AND status = 'open'`, status, actor, t, targetID); err != nil {
		return nil, err
	}
	return reporters, tx.Commit()
}

func scanReport(row interface{ Scan(...any) error }) (Report, error) {
	var (
		rep                Report
		evidence           []byte
		deleted, handledAt sql.NullTime
	)
	err := row.Scan(&rep.ID, &rep.ReporterID, &rep.TargetType, &rep.TargetID, &rep.TargetUserID, &deleted, &rep.Reason,
		&rep.Note, &evidence, &rep.Status, &rep.HandledBy, &handledAt, &rep.CreatedAt)
	rep.Evidence = evidence
	rep.TargetDeletedAt = database.TimePtr(deleted)
	rep.HandledAt = database.TimePtr(handledAt)
	return rep, err
}

// --- audit log ---

func (r *SQLiteRepository) Log(ctx context.Context, a Action) error { return LogTo(ctx, r.db, a) }

// LogTo adds a to the audit log through db, so a change and its audit row
// can be one transaction: deleting an account (internal/janitor) must
// not happen without its row, nor leave a row for a delete that failed.
func LogTo(ctx context.Context, db database.Execer, a Action) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO mod_actions (actor_id, action, target_user_id, target_name, target_id, detail)
		VALUES (NULLIF(?, 0), ?, NULLIF(?, 0), ?, NULLIF(?, 0), ?)`,
		a.ActorID, a.Action, a.TargetUserID, a.TargetName, a.TargetID, a.Detail)
	return err
}

func (r *SQLiteRepository) ListActions(ctx context.Context, limit int) ([]Action, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT a.id, COALESCE(a.actor_id, 0), COALESCE(u.name, ''), a.action, COALESCE(a.target_user_id, 0),
		       a.target_name, COALESCE(a.target_id, 0), a.detail, a.created_at
		FROM mod_actions a LEFT JOIN users u ON u.id = a.actor_id
		ORDER BY a.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Action
	for rows.Next() {
		var a Action
		if err := rows.Scan(&a.ID, &a.ActorID, &a.ActorName, &a.Action, &a.TargetUserID, &a.TargetName, &a.TargetID,
			&a.Detail, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
