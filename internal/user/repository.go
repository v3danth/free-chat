package user

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/database"
)

var (
	ErrNotFound      = apperr.New(apperr.NotFound, "user not found")
	ErrEmailTaken    = apperr.New(apperr.Conflict, "email already registered")
	ErrNameTaken     = apperr.New(apperr.Conflict, "that name belongs to a member")
	ErrPhotoNotYours = apperr.New(apperr.Forbidden, "you can only use a photo you uploaded")
)

// memberKeyColumn is named in SQLite's error when a member name is taken.
const memberKeyColumn = "users.member_key"

type Repository interface {
	// Create inserts u and returns the stored row, including DB defaults.
	Create(ctx context.Context, u User) (User, error)
	GetByID(ctx context.Context, id uint64) (User, error)
	GetByEmail(ctx context.Context, email string) (User, error)
	// UpdateCard changes the editable card fields; photoID must belong to
	// the user and not be removed, or ErrPhotoNotYours.
	UpdateCard(ctx context.Context, id uint64, p Profile, photoID *uint64) error
	UpdateSettings(ctx context.Context, id uint64, s Settings) error
	// TouchMany marks every id seen now, in as few statements as it can.
	TouchMany(ctx context.Context, ids []uint64) error
	SetRole(ctx context.Context, id uint64, role Role) error
	// SetBan sets or clears a ban; banning also revokes every token.
	SetBan(ctx context.Context, id uint64, until *time.Time) error
	SetMute(ctx context.Context, id uint64, until *time.Time) error
	// RevokeTokens ends every session the user has (logout).
	RevokeTokens(ctx context.Context, id uint64) error
	// ListStaff returns every moderator and admin, admins first. A
	// deleted account is no longer staff anyone can turn to, so it is
	// left out until its owner brings it back.
	ListStaff(ctx context.Context) ([]User, error)
	// RevokeGuestsNamed revokes the tokens of every guest called name
	// except keep, and returns their ids.
	RevokeGuestsNamed(ctx context.Context, name string, keep uint64) ([]uint64, error)
	// IsMemberName reports whether a member, deleted or not, is called
	// name.
	IsMemberName(ctx context.Context, name string) (bool, error)
	// IsGuestNameClaimedSince reports whether a guest newer than id is
	// called name.
	IsGuestNameClaimedSince(ctx context.Context, name string, id uint64) (bool, error)
	// AcceptTerms records that the user agreed to terms version now.
	AcceptTerms(ctx context.Context, id uint64, version string) error
	// UpgradeGuest makes guest id a member with email and passwordHash,
	// keeping the row; ErrNotFound when id is not a guest, or is deleted.
	UpgradeGuest(ctx context.Context, id uint64, email, passwordHash string) error
	// SetPassword replaces a member's password and ends every session;
	// ErrNotFound when id is not a member, or is deleted.
	SetPassword(ctx context.Context, id uint64, passwordHash string) error
}

type SQLiteRepository struct {
	db *sql.DB
	// stmts runs the fixed queries prepared; built-up SQL uses db.
	stmts *database.Stmts
}

func NewRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db, stmts: database.NewStmts(db)}
}

const selectUser = `
	SELECT u.id, u.kind, u.role, u.name, u.gender, u.gender_word, u.age, u.tags, u.about, u.location,
	       u.knocks_from, u.hide_gender, u.hide_city, u.no_receipts, u.no_calls, u.picked_city, u.picked_city_country, u.orientation, u.show_orientation, u.flag, u.country_code, u.photo_media_id, m.file_key, u.email, u.password_hash,
	       u.token_version, u.banned_until, u.muted_until, u.deleted_at, u.ip_hash, u.net_hash, u.terms_version, u.last_seen_at, u.created_at
	FROM users u
	LEFT JOIN media m ON m.id = u.photo_media_id AND m.removed_at IS NULL `

func (r *SQLiteRepository) Create(ctx context.Context, u User) (User, error) {
	const query = `
		INSERT INTO users (kind, role, name, name_key, gender, gender_word, age, tags, about, location,
		                   country_code, email, password_hash, ip_hash, net_hash, terms_version, terms_accepted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CASE WHEN ? IS NULL THEN NULL ELSE CURRENT_TIMESTAMP END)`

	p := u.Profile
	terms := nullString(u.TermsVersion)
	res, err := r.db.ExecContext(ctx, query, u.Kind, u.Role, p.Name, NameKey(p.Name), p.Gender, p.Word, p.Age, tagsJSON(p.Tags),
		p.About, p.Location, nullString(u.Country), u.Email, u.PasswordHash, u.IPHash, u.NetHash, terms, terms)
	switch {
	case database.IsDuplicateKeyOn(err, memberKeyColumn):
		return User{}, ErrNameTaken
	case database.IsDuplicateKey(err):
		return User{}, ErrEmailTaken
	case err != nil:
		return User{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	return r.GetByID(ctx, uint64(id))
}

func (r *SQLiteRepository) GetByID(ctx context.Context, id uint64) (User, error) {
	return r.one(ctx, selectUser+`WHERE u.id = ?`, id)
}

func (r *SQLiteRepository) GetByEmail(ctx context.Context, email string) (User, error) {
	return r.one(ctx, selectUser+`WHERE u.email = ?`, email)
}

// UpdateCard saves the parts of p a person may change after signing up:
// tags, about, location and the gender word. Name, age and gender group
// are fixed.
func (r *SQLiteRepository) UpdateCard(ctx context.Context, id uint64, p Profile, photoID *uint64) error {
	const query = `
		UPDATE users SET tags = ?, about = ?, location = ?, gender_word = ?, photo_media_id = ?
		WHERE id = ? AND (? IS NULL OR EXISTS (
			SELECT 1 FROM media WHERE id = ? AND owner_id = ? AND removed_at IS NULL))`

	none := ErrNotFound
	if photoID != nil {
		none = ErrPhotoNotYours
	}
	return database.ExecOne(ctx, r.db, none, query, tagsJSON(p.Tags), p.About, p.Location, p.Word, photoID, id, photoID, photoID, id)
}

func (r *SQLiteRepository) UpdateSettings(ctx context.Context, id uint64, s Settings) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET knocks_from = ?, hide_gender = ?, hide_city = ?, no_receipts = ?, no_calls = ?,
		                 picked_city = ?, picked_city_country = ?, orientation = ?, show_orientation = ?, flag = ? WHERE id = ?`,
		s.KnocksFrom, s.HideGender, s.HideCity, s.NoReceipts, s.NoCalls, s.City, s.CityCountry,
		strings.Join(s.Orientation, ","), s.ShowOrientation, s.Flag, id)
	return err
}

// touchChunk bounds one TouchMany statement's IN list.
const touchChunk = 500

func (r *SQLiteRepository) TouchMany(ctx context.Context, ids []uint64) error {
	var q strings.Builder
	args := make([]any, 0, min(len(ids), touchChunk))
	for start := 0; start < len(ids); start += touchChunk {
		chunk := ids[start:min(start+touchChunk, len(ids))]
		q.Reset()
		q.Grow(64 + 2*len(chunk))
		q.WriteString(`UPDATE users SET last_seen_at = CURRENT_TIMESTAMP WHERE id IN (`)
		args = args[:0]
		for i, id := range chunk {
			if i > 0 {
				q.WriteByte(',')
			}
			q.WriteByte('?')
			args = append(args, id)
		}
		q.WriteByte(')')
		if _, err := r.db.ExecContext(ctx, q.String(), args...); err != nil {
			return fmt.Errorf("touch %d users: %w", len(chunk), err)
		}
	}
	return nil
}

func (r *SQLiteRepository) SetRole(ctx context.Context, id uint64, role Role) error {
	return r.exec(ctx, `UPDATE users SET role = ? WHERE id = ? AND kind = 'member'`, role, id)
}

func (r *SQLiteRepository) SetBan(ctx context.Context, id uint64, until *time.Time) error {
	return r.exec(ctx, `
		UPDATE users SET banned_until = ?,
		       token_version = token_version + (? IS NOT NULL)
		WHERE id = ?`, database.NullTime(until), database.NullTime(until), id)
}

// RevokeGuestsNamed hands a guest name to whoever claims it after its owner
// left: the old owner's token stops working, so two people never answer to
// one name. Names match by NameKey (case, accents and look-alikes
// ignored), the rule the hub applies in memory.
func (r *SQLiteRepository) RevokeGuestsNamed(ctx context.Context, name string, keep uint64) ([]uint64, error) {
	return database.Collect[uint64](ctx, r.db, `
		UPDATE users SET token_version = token_version + 1
		WHERE kind = 'guest' AND name_key = ? AND id <> ?
		RETURNING id`, NameKey(name), keep)
}

// IsMemberName keeps a member's name theirs while the account exists, also
// while it is deleted and can still be brought back (review note 65).
// Names match by NameKey, as member_key holds it.
func (r *SQLiteRepository) IsMemberName(ctx context.Context, name string) (bool, error) {
	var owned bool
	err := r.stmts.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE member_key = ?)`, NameKey(name)).Scan(&owned)
	return owned, err
}

// IsGuestNameClaimedSince tells a returning guest why their session ended.
// Ids only grow, so a newer guest with the name is the one who took it.
func (r *SQLiteRepository) IsGuestNameClaimedSince(ctx context.Context, name string, id uint64) (bool, error) {
	var claimed bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE kind = 'guest' AND name_key = ? AND id > ?)`,
		NameKey(name), id).Scan(&claimed)
	return claimed, err
}

func (r *SQLiteRepository) SetMute(ctx context.Context, id uint64, until *time.Time) error {
	return r.exec(ctx, `UPDATE users SET muted_until = ? WHERE id = ?`, database.NullTime(until), id)
}

func (r *SQLiteRepository) RevokeTokens(ctx context.Context, id uint64) error {
	return r.exec(ctx, `UPDATE users SET token_version = token_version + 1 WHERE id = ?`, id)
}

// UpgradeGuest keeps the guest's id, so their card, chats and karma carry
// over; only the kind and the credentials change. The member name and
// email indexes refuse a name or email someone else holds, as Create does.
// A deleted guest is left as it is: an upgrade still running when the
// card was deleted would give it a password that brings it back, and
// take it out of the guest sweep.
func (r *SQLiteRepository) UpgradeGuest(ctx context.Context, id uint64, email, passwordHash string) error {
	err := database.ExecOne(ctx, r.db, ErrNotFound, `
		UPDATE users SET kind = 'member', email = ?, password_hash = ?
		WHERE id = ? AND kind = 'guest' AND deleted_at IS NULL`, email, passwordHash, id)
	switch {
	case database.IsDuplicateKeyOn(err, memberKeyColumn):
		return ErrNameTaken
	case database.IsDuplicateKey(err):
		return ErrEmailTaken
	}
	return err
}

// SetPassword also raises the token version: someone who learned the old
// password may hold a session, and a new password must end it. A deleted
// account is left as it is: a change still running when it was deleted
// would otherwise sign a session at its new version.
func (r *SQLiteRepository) SetPassword(ctx context.Context, id uint64, passwordHash string) error {
	return r.exec(ctx, `
		UPDATE users SET password_hash = ?, token_version = token_version + 1
		WHERE id = ? AND kind = 'member' AND deleted_at IS NULL`, passwordHash, id)
}

func (r *SQLiteRepository) ListStaff(ctx context.Context) ([]User, error) {
	rows, err := r.db.QueryContext(ctx, selectUser+`
		WHERE u.role IN ('admin', 'moderator') AND u.deleted_at IS NULL
		ORDER BY u.role = 'admin' DESC, u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var staff []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		staff = append(staff, u)
	}
	return staff, rows.Err()
}

func (r *SQLiteRepository) exec(ctx context.Context, query string, args ...any) error {
	return database.ExecOne(ctx, r.stmts, ErrNotFound, query, args...)
}

func (r *SQLiteRepository) AcceptTerms(ctx context.Context, id uint64, version string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET terms_version = ?, terms_accepted_at = CURRENT_TIMESTAMP WHERE id = ?`, version, id)
	return err
}

func (r *SQLiteRepository) one(ctx context.Context, query string, args ...any) (User, error) {
	u, err := scanUser(r.stmts.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var (
		u                      User
		country                sql.NullString
		terms                  sql.NullString
		banned, muted, deleted sql.NullTime
		tags                   []byte
		orientation            string
	)
	err := row.Scan(
		&u.ID, &u.Kind, &u.Role, &u.Profile.Name, &u.Profile.Gender, &u.Profile.Word, &u.Profile.Age,
		&tags, &u.Profile.About, &u.Profile.Location, &u.Settings.KnocksFrom,
		&u.Settings.HideGender, &u.Settings.HideCity, &u.Settings.NoReceipts, &u.Settings.NoCalls,
		&u.Settings.City, &u.Settings.CityCountry, &orientation, &u.Settings.ShowOrientation, &u.Settings.Flag, &country, &u.PhotoID,
		&u.PhotoKey, &u.Email, &u.PasswordHash, &u.TokenVersion, &banned, &muted,
		&deleted, &u.IPHash, &u.NetHash, &terms, &u.LastSeenAt, &u.CreatedAt,
	)
	if err == nil {
		err = json.Unmarshal(tags, &u.Profile.Tags)
	}
	if orientation != "" {
		u.Settings.Orientation = strings.Split(orientation, ",")
	}
	u.Country = country.String
	u.TermsVersion = terms.String
	u.BannedUntil = database.TimePtr(banned)
	u.MutedUntil = database.TimePtr(muted)
	u.DeletedAt = database.TimePtr(deleted)
	return u, err
}

// tagsJSON stores tags as a JSON array; never null, so reads always decode.
func tagsJSON(tags []string) string {
	if tags == nil {
		tags = []string{}
	}
	data, _ := json.Marshal(tags) // a []string always marshals
	return string(data)
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
