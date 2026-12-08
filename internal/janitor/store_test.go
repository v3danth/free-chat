package janitor

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/mediaticket"
	"github.com/v3danth/free-chat/internal/moderation"
	"github.com/v3danth/free-chat/internal/user"
)

// testTickets signs the tickets newImages' service opens images by.
var testTickets = mediaticket.NewSigner(strings.Repeat("k", 32), time.Hour, time.Hour)

// testHashEmail stands in for auth.Service.HashEmail, which the server
// gives the store: any hash the same for every case of an email will do.
func testHashEmail(email string) []byte { return []byte("hash:" + strings.ToLower(email)) }

// newImages is the image service on db with its files under a fresh
// directory, as the server wires it, and that directory.
func newImages(t *testing.T, db *sql.DB) (*media.Service, *media.Storage, string) {
	t.Helper()
	dir := t.TempDir()
	storage, err := media.NewStorage(filepath.Join(dir, "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	return media.NewService(media.NewRepository(db), storage, testTickets), storage, dir
}

// photo is a small JPEG, as a browser sends one.
func photo(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 64, 48)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// filesIn lists every file under dir.
func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// rowCount answers a COUNT(*) query.
func rowCount(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// TestStoreSQL checks the janitor's deletes on a real database: old
// messages go in batches, guests gone past the cutoff go with their images
// (but not while online), and expired IP bans go.
func TestStoreSQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db, testHashEmail)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	gone, online, fresh := dbtest.Guest(t, db, "gone", 48*time.Hour), dbtest.Guest(t, db, "here", 48*time.Hour), dbtest.Guest(t, db, "new", 0)
	exec(`INSERT INTO media (owner_id, file_key, sha256, width, height, bytes) VALUES (?, 'k-gone', x'00', 1, 1, 1)`, gone)
	ids := &id.Generator{}
	var first uint64
	for i := range 5 {
		mid := ids.Next()
		if i == 0 {
			first = mid
		}
		exec(`INSERT INTO messages (id, room_id, sender_id, sender_name, body) VALUES (?, 1, ?, 'here', 'hi')`, mid, online)
	}

	if n, err := s.PurgeMessages(ctx, first+1, 10); err != nil || n != 1 {
		t.Fatalf("PurgeMessages = %d, %v", n, err)
	}
	if n, err := s.PurgeMessages(ctx, ids.Next(), 3); err != nil || n != 3 {
		t.Fatalf("a batch of 3 = %d, %v", n, err)
	}

	guests, keys, err := s.ExpireGuests(ctx, time.Now().Add(-24*time.Hour), []uint64{online})
	if err != nil || len(guests) != 1 || guests[0] != gone || len(keys) != 1 || keys[0] != "k-gone" {
		t.Fatalf("ExpireGuests = %v %v %v; want only the offline old guest, with their image key", guests, keys, err)
	}
	var left int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id IN (?, ?)`, online, fresh).Scan(&left); err != nil || left != 2 {
		t.Fatalf("kept users = %d, %v", left, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("media left after its owner went = %d, %v (the cascade)", left, err)
	}

	exec(`INSERT INTO ip_bans (ip_hash, expires_at) VALUES (x'01', datetime('now', '-1 minute')), (x'02', datetime('now', '+1 hour'))`)
	if n, err := s.PurgeExpiredBans(ctx); err != nil || n != 1 {
		t.Fatalf("PurgeExpiredBans = %d, %v", n, err)
	}
}

// Deleting an account switches it off and keeps the row: its tokens stop
// working, its images go (their keys come back for the files on disk),
// and so does every letter to or from it, while its room lines, blocks
// and other people's letters stay. The owner's delete and restore are in
// the audit log; a second delete is refused, and a second restore changes
// nothing.
func TestDeleteAndRestoreAccountSQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db, testHashEmail)
	leaving, friend, other := dbtest.Guest(t, db, "leaving", 0), dbtest.Guest(t, db, "friend", 0), dbtest.Guest(t, db, "other", 0)
	for _, q := range []string{
		`INSERT INTO media (owner_id, file_key, sha256, width, height, bytes) VALUES (?1, 'k-leaving', x'00', 1, 1, 1)`,
		`INSERT INTO messages (id, room_id, sender_id, sender_name, body) VALUES (1, 1, ?1, 'leaving', 'hi')`,
		`INSERT INTO letters (id, sender_id, recipient_id, sender_name, body, deliver_at) VALUES (1, ?1, ?2, 'leaving', 'to you', '2026-12-07 10:00:00')`,
		`INSERT INTO letters (id, sender_id, recipient_id, sender_name, body, deliver_at) VALUES (2, ?2, ?1, 'friend', 'to them', '2026-12-07 10:00:00')`,
		`INSERT INTO letters (id, sender_id, recipient_id, sender_name, body, deliver_at) VALUES (3, ?2, ?3, 'friend', 'not theirs', '2026-12-07 10:00:00')`,
		`INSERT INTO blocks (blocker_id, blocked_id) VALUES (?1, ?3)`,
	} {
		if _, err := db.ExecContext(ctx, q, leaving, friend, other); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	now := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	deleted, hidden, err := s.DeleteAccount(ctx, leaving, now)
	if err != nil || !slices.Equal(deleted, []string{"k-leaving"}) || len(hidden) != 0 {
		t.Fatalf("DeleteAccount = deleted %v, hidden %v, %v; want its one image deleted", deleted, hidden, err)
	}
	count := func(q string, args ...any) int {
		t.Helper()
		return rowCount(t, db, q, args...)
	}
	var deletedAt time.Time
	var version int
	if err := db.QueryRowContext(ctx, `SELECT deleted_at, token_version FROM users WHERE id = ?`, leaving).Scan(&deletedAt, &version); err != nil {
		t.Fatal(err)
	}
	if !deletedAt.Equal(now) || version != 1 {
		t.Fatalf("the row: deleted_at %v, token_version %d; want the delete's time and its tokens revoked", deletedAt, version)
	}
	for _, c := range []struct {
		what string
		got  int
		want int
	}{
		{"their images", count(`SELECT COUNT(*) FROM media`), 0},
		{"their letters, both ways", count(`SELECT COUNT(*) FROM letters WHERE ? IN (sender_id, recipient_id)`, leaving), 0},
		{"other people's letters", count(`SELECT COUNT(*) FROM letters WHERE id = 3`), 1},
		{"their room lines", count(`SELECT COUNT(*) FROM messages`), 1},
		{"their blocks", count(`SELECT COUNT(*) FROM blocks`), 1},
		{"audit rows for the delete", count(`SELECT COUNT(*) FROM mod_actions WHERE action = 'delete_account' AND actor_id = ?1 AND target_user_id = ?1 AND target_name = 'leaving'`, leaving), 1},
	} {
		if c.got != c.want {
			t.Errorf("after the delete, %s: %d, want %d", c.what, c.got, c.want)
		}
	}
	if _, _, err := s.DeleteAccount(ctx, leaving, now); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("a second delete: %v, want not found", err)
	}

	for range 2 {
		if err := s.RestoreAccount(ctx, leaving); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(`SELECT COUNT(*) FROM users WHERE id = ? AND deleted_at IS NULL`, leaving); n != 1 {
		t.Fatal("RestoreAccount must switch the account back on")
	}
	if n := count(`SELECT COUNT(*) FROM mod_actions WHERE action = 'restore_account' AND actor_id = ?1 AND target_user_id = ?1`, leaving); n != 1 {
		t.Fatalf("restore audit rows = %d, want 1: a restore of a live account changes nothing", n)
	}
}

// The sweep erases accounts deleted before the cutoff for good, with all
// that cascades from them, but not one deleted later, one online, or one
// never deleted.
func TestEraseDeletedSQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db, testHashEmail)
	old, recent, online, live := dbtest.Guest(t, db, "old", 0), dbtest.Guest(t, db, "recent", 0), dbtest.Guest(t, db, "online", 0), dbtest.Guest(t, db, "live", 0)
	now := time.Now()
	for _, del := range []struct {
		id uint64
		at time.Time
	}{{old, now.Add(-30 * 24 * time.Hour)}, {recent, now.Add(-time.Hour)}, {online, now.Add(-30 * 24 * time.Hour)}} {
		if _, _, err := s.DeleteAccount(ctx, del.id, del.at); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO media (owner_id, file_key, sha256, width, height, bytes) VALUES (?, 'k-after', x'00', 1, 1, 1)`, old); err != nil {
		t.Fatal(err)
	}
	erased, keys, err := s.EraseDeleted(ctx, now.Add(-28*24*time.Hour), []uint64{online})
	if err != nil || !slices.Equal(erased, []uint64{old}) || !slices.Equal(keys, []string{"k-after"}) {
		t.Fatalf("EraseDeleted = %v, %v, %v; want only the old one, with its image key", erased, keys, err)
	}
	var left int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id IN (?, ?, ?, ?)`, old, recent, online, live).Scan(&left); err != nil || left != 3 {
		t.Fatalf("users left = %d, %v; want 3", left, err)
	}
}

// Erasing an account must not end a ban still running on it (review note
// 64): the keyed hash of its email stays until the ban ends, so the email
// cannot sign up again, and its network is banned for at most
// moderation.MaxIPBan, never past the ban, as networks are shared. An
// account not banned, or whose ban has ended, leaves nothing. An email or
// network ban already longer is never cut short, and the purge takes both
// away once they end.
func TestEraseKeepsARunningBan(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db, testHashEmail)
	now := time.Now().Truncate(time.Second)
	short, long, free, ended := dbtest.Guest(t, db, "short", 0), dbtest.Guest(t, db, "long", 0),
		dbtest.Guest(t, db, "free", 0), dbtest.Guest(t, db, "ended", 0)
	shortEnd, longEnd := now.Add(2*24*time.Hour), now.Add(365*24*time.Hour)
	for _, a := range []struct {
		id    uint64
		email string
		ip    []byte
		until *time.Time
	}{
		{short, "Short@Example.com", []byte{1}, &shortEnd},
		{long, "long@example.com", []byte{2}, &longEnd},
		{free, "free@example.com", []byte{3}, nil},
		{ended, "ended@example.com", []byte{4}, new(now.Add(-time.Hour))},
	} {
		if _, err := db.ExecContext(ctx, `UPDATE users SET kind = 'member', email = ?, password_hash = 'x', ip_hash = ?, banned_until = ? WHERE id = ?`,
			a.email, a.ip, database.NullTime(a.until), a.id); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.DeleteAccount(ctx, a.id, now.Add(-30*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	// The long ban's network is already banned for longer by a moderator:
	// the erase must not shorten that.
	moderatorEnd := now.Add(10 * 24 * time.Hour)
	if _, err := db.ExecContext(ctx, `INSERT INTO ip_bans (ip_hash, expires_at, reason) VALUES (x'02', ?, 'by hand')`, database.Time(moderatorEnd)); err != nil {
		t.Fatal(err)
	}

	erased, _, err := s.EraseDeleted(ctx, now.Add(-28*24*time.Hour), nil)
	if err != nil || len(erased) != 4 {
		t.Fatalf("EraseDeleted = %v, %v; want all four", erased, err)
	}
	kept := func(table, key string, id []byte) (time.Time, bool) {
		t.Helper()
		var until time.Time
		err := db.QueryRowContext(ctx, `SELECT expires_at FROM `+table+` WHERE `+key+` = ?`, id).Scan(&until)
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, false
		}
		if err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		return until, true
	}
	for _, c := range []struct {
		what   string
		table  string
		key    string
		id     []byte
		want   time.Time // zero: nothing kept
		within time.Duration
	}{
		{"the short ban's email, until its end", "banned_emails", "email_hash", testHashEmail("short@example.com"), shortEnd, 0},
		{"the long ban's email, until its end", "banned_emails", "email_hash", testHashEmail("long@example.com"), longEnd, 0},
		{"no email of an account never banned", "banned_emails", "email_hash", testHashEmail("free@example.com"), time.Time{}, 0},
		{"no email of a ban that has ended", "banned_emails", "email_hash", testHashEmail("ended@example.com"), time.Time{}, 0},
		{"the short ban's network, until the ban ends", "ip_bans", "ip_hash", []byte{1}, shortEnd, 0},
		{"the long ban's network, kept at the moderator's longer ban", "ip_bans", "ip_hash", []byte{2}, moderatorEnd, 0},
		{"no network of an account never banned", "ip_bans", "ip_hash", []byte{3}, time.Time{}, 0},
		{"no network of a ban that has ended", "ip_bans", "ip_hash", []byte{4}, time.Time{}, 0},
	} {
		got, found := kept(c.table, c.key, c.id)
		if found != !c.want.IsZero() || (found && !got.Equal(c.want)) {
			t.Errorf("%s: kept=%v until %v, want %v", c.what, found, got, c.want)
		}
	}

	// With no moderator's ban, a long ban leaves its network banned for
	// MaxIPBan only.
	if _, err := db.ExecContext(ctx, `DELETE FROM ip_bans`); err != nil {
		t.Fatal(err)
	}
	again := dbtest.Guest(t, db, "again", 0)
	if _, err := db.ExecContext(ctx, `UPDATE users SET kind = 'member', email = 'again@example.com', password_hash = 'x', ip_hash = x'05', banned_until = ? WHERE id = ?`,
		database.Time(longEnd), again); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.DeleteAccount(ctx, again, now.Add(-30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Truncate(time.Second)
	if _, _, err := s.EraseDeleted(ctx, now.Add(-28*24*time.Hour), nil); err != nil {
		t.Fatal(err)
	}
	if got, found := kept("ip_bans", "ip_hash", []byte{5}); !found || got.Before(before.Add(moderation.MaxIPBan)) || got.After(time.Now().Add(moderation.MaxIPBan)) {
		t.Errorf("the network of a ban longer than a week: kept=%v until %v, want %v from now", found, got, moderation.MaxIPBan)
	}

	// Once the bans end, the purge takes them away.
	if _, err := db.ExecContext(ctx, `UPDATE banned_emails SET expires_at = datetime('now', '-1 minute') WHERE email_hash = ?`,
		testHashEmail("short@example.com")); err != nil {
		t.Fatal(err)
	}
	if n, err := s.PurgeExpiredBans(ctx); err != nil || n != 1 {
		t.Fatalf("PurgeExpiredBans = %d, %v; want the one email whose ban ended", n, err)
	}
	if _, found := kept("banned_emails", "email_hash", testHashEmail("short@example.com")); found {
		t.Error("an email whose ban ended is still kept")
	}
}

// An upload still running when its owner deletes the account (a slow
// photo, a voice note being encoded, a GIF being fetched) finishes after
// the delete took the owner's images. It must not leave one behind: the
// row is refused and the files it wrote are removed.
func TestUploadAfterDeleteIsRefused(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	owner := dbtest.Guest(t, db, "leaving", 0)
	images, _, dir := newImages(t, db)
	if _, _, err := NewSQLiteStore(db, testHashEmail).DeleteAccount(ctx, owner, time.Now()); err != nil {
		t.Fatal(err)
	}
	m, err := images.Upload(ctx, owner, photo(t))
	if !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("an upload that finished after the delete: image %d, %v; want user not found", m.ID, err)
	}
	if n := rowCount(t, db, `SELECT COUNT(*) FROM media`); n != 0 {
		t.Fatalf("media rows = %d, want 0", n)
	}
	if files := filesIn(t, dir); len(files) != 0 {
		t.Fatalf("files left on disk: %v", files)
	}
}

// A delete keeps what an open report still needs, so a reported sender
// cannot wipe the evidence by deleting and then keeping the account: the
// photo an open report names, the photo of a message one names, and the
// original behind a reported blurred copy. They are taken down (hidden)
// and kept, also after Keep my account: staff can open them, the owner
// cannot. Everything else goes, rows and files, also what is already
// taken down but no open report needs: a copy a moderator removed, with
// the unblurred original behind it, and a photo reports took down whose
// report was dismissed. Nothing would delete those later: the retention
// job leaves taken-down images to the moderators.
func TestDeleteKeepsWhatReportsNeed(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db, testHashEmail)
	owner, reporter := dbtest.Guest(t, db, "leaving", 0), dbtest.Guest(t, db, "reporter", 0)
	images, storage, _ := newImages(t, db)
	reports := moderation.NewRepository(db)
	upload := func() media.Media {
		t.Helper()
		m, err := images.Upload(ctx, owner, photo(t))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	report := func(target moderation.TargetType, id uint64, ev moderation.Evidence) {
		t.Helper()
		raw, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		err = reports.CreateReport(ctx, moderation.Report{ReporterID: &reporter, TargetType: target, TargetID: id,
			TargetUserID: &owner, Reason: "nudity", Evidence: raw})
		if err != nil {
			t.Fatal(err)
		}
	}
	reportImage := func(m media.Media) {
		t.Helper()
		report(moderation.TargetMedia, m.ID, moderation.Evidence{Image: &moderation.EvidenceImage{ID: m.ID, OwnerID: owner}})
	}

	plain, reported, inMessage, original, hidden, dismissed, behindRemoved, hiddenDismissed :=
		upload(), upload(), upload(), upload(), upload(), upload(), upload(), upload()
	blurred, err := images.AttachBlurred(ctx, owner, original.ID, photo(t))
	if err != nil {
		t.Fatal(err)
	}
	plainCopy, err := images.AttachBlurred(ctx, owner, plain.ID, photo(t)) // goes by the cascade from plain
	if err != nil {
		t.Fatal(err)
	}
	removed, err := images.AttachBlurred(ctx, owner, behindRemoved.ID, photo(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := images.Remove(ctx, removed.ID, 0, false); err != nil { // a moderator removed it
		t.Fatal(err)
	}
	reportImage(reported)
	reportImage(blurred)
	if _, err := db.ExecContext(ctx, `INSERT INTO messages (id, recipient_id, sender_id, sender_name, media_id) VALUES (7, ?, ?, 'leaving', ?)`,
		reporter, owner, inMessage.ID); err != nil {
		t.Fatal(err)
	}
	report(moderation.TargetMessage, 7, moderation.Evidence{Message: &moderation.EvidenceMessage{ID: 7, SenderID: owner, MediaID: inMessage.ID}})
	reportImage(hidden)
	if _, err := images.Hide(ctx, hidden.ID); err != nil { // three reports took it down
		t.Fatal(err)
	}
	reportImage(dismissed)
	if _, err := reports.ResolveTarget(ctx, moderation.TargetMedia, dismissed.ID, moderation.StatusDismissed, 0); err != nil {
		t.Fatal(err)
	}
	reportImage(hiddenDismissed)
	if _, err := images.Hide(ctx, hiddenDismissed.ID); err != nil {
		t.Fatal(err)
	}
	// Dismissed, and not brought back: the delete came before the restore.
	if _, err := reports.ResolveTarget(ctx, moderation.TargetMedia, hiddenDismissed.ID, moderation.StatusDismissed, 0); err != nil {
		t.Fatal(err)
	}

	var steps []string
	accounts := Accounts{Store: s, Files: images, Live: fakeLiveAccount{&steps}}
	if err := accounts.Delete(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if err := accounts.Restore(ctx, owner); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	staff := media.Viewer{ID: 99, Name: "mod", Staff: true}
	for _, kept := range []struct {
		what string
		m    media.Media
	}{{"the reported photo", reported}, {"the photo of a reported message", inMessage},
		{"a reported blurred copy", blurred}, {"the original behind it", original}, {"a photo reports took down", hidden}} {
		row, err := images.Get(ctx, kept.m.ID)
		if err != nil || row.RemovedAt == nil {
			t.Errorf("%s: %+v, %v; want it kept and taken down", kept.what, row.RemovedAt, err)
			continue
		}
		if _, err := storage.Read(mediapath.Full, kept.m.Key); !errors.Is(err, media.ErrNotFound) {
			t.Errorf("%s is still served: %v", kept.what, err)
		}
		if _, _, err := images.OpenOwn(ctx, staff, kept.m.ID, mediapath.Full, now); err != nil {
			t.Errorf("staff opening %s: %v", kept.what, err)
		}
		if _, _, err := images.OpenOwn(ctx, media.Viewer{ID: owner}, kept.m.ID, mediapath.Full, now); !errors.Is(err, media.ErrRemoved) {
			t.Errorf("the owner opening %s after Keep my account: %v, want removed", kept.what, err)
		}
	}
	if _, _, err := images.OpenOwn(ctx, staff, blurred.ID, mediapath.Original, now); err != nil {
		t.Errorf("staff opening the original behind the reported copy: %v", err)
	}
	for _, gone := range []struct {
		what string
		m    media.Media
	}{{"a photo nobody reported", plain}, {"its blurred copy", plainCopy}, {"a photo whose report was dismissed", dismissed},
		{"the copy a moderator removed", removed}, {"the original behind a removed copy", behindRemoved},
		{"a photo reports took down whose report was dismissed", hiddenDismissed}} {
		if _, err := images.Get(ctx, gone.m.ID); !errors.Is(err, media.ErrNotFound) {
			t.Errorf("%s: %v, want deleted", gone.what, err)
		}
		if _, err := storage.ReadAny(mediapath.Full, gone.m.Key); !errors.Is(err, media.ErrNotFound) {
			t.Errorf("%s: its file is still on disk (%v)", gone.what, err)
		}
	}
}

// Dismissing the last report on a photo reports took down brings it back
// (moderation restoreImage), but not a photo of a deleted account. The
// dismissal reads the owner before it restores, so a delete can land in
// between: the restore must still leave the photo down, row and files
// alike, and the person it was sent to cannot open it. With no other open
// report the delete takes the photo; with an open report on a message
// that shows it, the delete keeps it, taken down, for the moderators.
func TestRestoreAfterTheDeleteLeavesThePhotoDown(t *testing.T) {
	for _, tc := range []struct {
		name string
		kept bool // an open report on its message keeps it through the delete
	}{{"no other report", false}, {"an open report on its message", true}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := dbtest.Open(t)
			owner, reporter := dbtest.Guest(t, db, "leaving", 0), dbtest.Guest(t, db, "reporter", 0)
			images, storage, _ := newImages(t, db)
			reports := moderation.NewRepository(db)
			m, err := images.Upload(ctx, owner, photo(t))
			if err != nil {
				t.Fatal(err)
			}
			const messageID = 7
			if _, err := db.ExecContext(ctx, `INSERT INTO messages (id, recipient_id, sender_id, sender_name, media_id) VALUES (?, ?, ?, 'leaving', ?)`,
				messageID, reporter, owner, m.ID); err != nil {
				t.Fatal(err)
			}
			report := func(target moderation.TargetType, id uint64, ev moderation.Evidence) {
				t.Helper()
				raw, err := json.Marshal(ev)
				if err != nil {
					t.Fatal(err)
				}
				if err := reports.CreateReport(ctx, moderation.Report{ReporterID: &reporter, TargetType: target, TargetID: id,
					TargetUserID: &owner, Reason: "nudity", Evidence: raw}); err != nil {
					t.Fatal(err)
				}
			}
			report(moderation.TargetMedia, m.ID, moderation.Evidence{Image: &moderation.EvidenceImage{ID: m.ID, OwnerID: owner}})
			if tc.kept {
				report(moderation.TargetMessage, messageID, moderation.Evidence{Message: &moderation.EvidenceMessage{ID: messageID, SenderID: owner, MediaID: m.ID}})
			}
			if _, err := images.Hide(ctx, m.ID); err != nil { // reports took it down
				t.Fatal(err)
			}
			// The dismissal closes the report and finds the owner not deleted yet.
			if _, err := reports.ResolveTarget(ctx, moderation.TargetMedia, m.ID, moderation.StatusDismissed, 0); err != nil {
				t.Fatal(err)
			}
			if err := (Accounts{Store: NewSQLiteStore(db, testHashEmail), Files: images, Live: fakeLiveAccount{new([]string)}}).Delete(ctx, owner); err != nil {
				t.Fatal(err)
			}

			restored, err := images.Restore(ctx, m.ID)
			if restored || (err != nil && !errors.Is(err, media.ErrNotFound)) {
				t.Errorf("Restore after the delete = %v, %v; want not restored", restored, err)
			}
			if _, err := storage.Read(mediapath.Full, m.Key); !errors.Is(err, media.ErrNotFound) {
				t.Errorf("the photo is served again: %v", err)
			}
			ticket := testTickets.ForPair(m.ID, messageID, owner, reporter, false, time.Now())
			if _, err := images.Open(ctx, media.Viewer{ID: reporter, Name: "reporter"}, ticket, mediapath.Full, time.Now()); err == nil {
				t.Error("the person it was sent to can open it again")
			}
			row, err := images.Get(ctx, m.ID)
			if !tc.kept {
				if !errors.Is(err, media.ErrNotFound) {
					t.Errorf("the photo no report needs: %+v, %v; want deleted", row.RemovedAt, err)
				}
				return
			}
			if err != nil || row.RemovedAt == nil {
				t.Errorf("the photo kept for the open report: %+v, %v; want it taken down", row.RemovedAt, err)
			}
			if _, err := storage.ReadAny(mediapath.Full, m.Key); err != nil {
				t.Errorf("the photo kept for the open report lost its file: %v", err)
			}
		})
	}
}

// The final erase is for good: an image a delete kept for a report goes
// with the account, its hidden files too. The report stays, with its
// evidence, for the moderators.
func TestEraseRemovesKeptImages(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db, testHashEmail)
	owner, reporter := dbtest.Guest(t, db, "leaving", 0), dbtest.Guest(t, db, "reporter", 0)
	images, _, dir := newImages(t, db)
	m, err := images.Upload(ctx, owner, photo(t))
	if err != nil {
		t.Fatal(err)
	}
	ev, err := json.Marshal(moderation.Evidence{Image: &moderation.EvidenceImage{ID: m.ID, OwnerID: owner}})
	if err != nil {
		t.Fatal(err)
	}
	if err := moderation.NewRepository(db).CreateReport(ctx, moderation.Report{ReporterID: &reporter,
		TargetType: moderation.TargetMedia, TargetID: m.ID, TargetUserID: &owner, Reason: "nudity", Evidence: ev}); err != nil {
		t.Fatal(err)
	}
	if err := (Accounts{Store: s, Files: images, Live: fakeLiveAccount{new([]string)}}).Delete(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if len(filesIn(t, dir)) == 0 {
		t.Fatal("the delete did not keep the reported photo")
	}

	later := time.Now().Add(29 * 24 * time.Hour)
	Sweep(ctx, s, images, &fakeLive{}, Config{Retention: 365 * 24 * time.Hour, KeepDeleted: 28 * 24 * time.Hour}, later)
	if files := filesIn(t, dir); len(files) != 0 {
		t.Errorf("files left after the erase: %v", files)
	}
	if n := rowCount(t, db, `SELECT COUNT(*) FROM media`); n != 0 {
		t.Errorf("image rows left after the erase: %d, want 0", n)
	}
	if n := rowCount(t, db, `SELECT COUNT(*) FROM reports WHERE target_id = ? AND target_user_id IS NULL AND evidence <> ''`, m.ID); n != 1 {
		t.Errorf("reports left with their evidence: %d, want 1", n)
	}
}

// The owner's own delete and restore rows name the account. Once the
// account is erased for good, by its time running out or by the guest
// sweep, those rows keep no name: the erase promises nothing is left
// but what keeps Drift safe. A ban row keeps its name, as moderation
// records are kept for safety; so do the rows of accounts not erased.
func TestEraseBlanksTheNameInTheOwnersAuditRows(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db, testHashEmail)
	old, recent, guest := dbtest.Guest(t, db, "old", 0), dbtest.Guest(t, db, "recent", 0), dbtest.Guest(t, db, "away", 48*time.Hour)
	monthAgo := time.Now().Add(-30 * 24 * time.Hour)
	for _, step := range []func() error{
		func() error { _, _, err := s.DeleteAccount(ctx, old, monthAgo); return err },
		func() error { return s.RestoreAccount(ctx, old) },
		func() error { _, _, err := s.DeleteAccount(ctx, old, monthAgo); return err },
		func() error { _, _, err := s.DeleteAccount(ctx, recent, time.Now()); return err },
		func() error { _, _, err := s.DeleteAccount(ctx, guest, time.Now()); return err },
		func() error {
			return moderation.LogTo(ctx, db, moderation.Action{Action: moderation.ActBan, TargetUserID: old, TargetName: "old"})
		},
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	if erased, _, err := s.EraseDeleted(ctx, time.Now().Add(-28*24*time.Hour), nil); err != nil || !slices.Equal(erased, []uint64{old}) {
		t.Fatalf("EraseDeleted = %v, %v; want only the old one", erased, err)
	}
	if swept, _, err := s.ExpireGuests(ctx, time.Now().Add(-24*time.Hour), nil); err != nil || !slices.Equal(swept, []uint64{guest}) {
		t.Fatalf("ExpireGuests = %v, %v; want the guest away for two days", swept, err)
	}
	for _, c := range []struct {
		what  string
		query string
		want  int
	}{
		{"the erased account's delete and restore rows with no name",
			`SELECT COUNT(*) FROM mod_actions WHERE action IN ('delete_account', 'restore_account') AND target_name = '' AND target_user_id IS NULL`, 4},
		{"rows still naming an erased account, other than its ban",
			`SELECT COUNT(*) FROM mod_actions WHERE target_name IN ('old', 'away') AND action <> 'ban'`, 0},
		{"the erased account's ban, with its name",
			`SELECT COUNT(*) FROM mod_actions WHERE action = 'ban' AND target_name = 'old'`, 1},
		{"the delete of an account not erased yet, with its name",
			`SELECT COUNT(*) FROM mod_actions WHERE action = 'delete_account' AND target_name = 'recent'`, 1},
	} {
		if got := rowCount(t, db, c.query); got != c.want {
			t.Errorf("%s: %d, want %d", c.what, got, c.want)
		}
	}
}

// The sweep deletes images, voice notes and GIFs made before the cutoff
// once nothing still needs them, with their blurred copies and files, as
// the privacy page promises (server-accounts F5: only blurred originals
// went, so a member's other images stayed until the account was deleted).
// It keeps a card photo, what an open report still needs, what is already
// taken down, and what a message sent after the cutoff shows. An original
// also stays while a blurred copy of it is newer or still used, since
// deleting an original deletes its copies; a copy a moderator removed goes
// with its original.
func TestSweepDeletesOldMediaNothingNeeds(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	owner, friend := dbtest.Guest(t, db, "owner", 0), dbtest.Guest(t, db, "friend", 0)
	now := time.Now()
	cutoff := now.Add(-7 * 24 * time.Hour)
	before, after := cutoff.Add(-time.Hour), cutoff.Add(time.Hour)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	add := func(key string, made time.Time, source uint64) uint64 {
		t.Helper()
		var img uint64
		if err := db.QueryRowContext(ctx, `
			INSERT INTO media (owner_id, source_id, file_key, sha256, width, height, bytes, created_at)
			VALUES (?, NULLIF(?, 0), ?, x'00', 1, 1, 1, ?) RETURNING id`, owner, source, key, database.Time(made)).Scan(&img); err != nil {
			t.Fatal(err)
		}
		return img
	}
	var sent uint64
	send := func(img uint64, at time.Time) {
		t.Helper()
		sent++
		exec(`INSERT INTO messages (id, recipient_id, sender_id, sender_name, media_id) VALUES (?, ?, ?, 'owner', ?)`,
			id.Floor(at)+sent, friend, owner, img)
	}
	reports := moderation.NewRepository(db)
	report := func(img uint64) {
		t.Helper()
		ev, err := json.Marshal(moderation.Evidence{Image: &moderation.EvidenceImage{ID: img, OwnerID: owner}})
		if err != nil {
			t.Fatal(err)
		}
		if err := reports.CreateReport(ctx, moderation.Report{ReporterID: &friend, TargetType: moderation.TargetMedia,
			TargetID: img, TargetUserID: &owner, Reason: "nudity", Evidence: ev}); err != nil {
			t.Fatal(err)
		}
	}
	takeDown := func(img uint64) { exec(`UPDATE media SET removed_at = ? WHERE id = ?`, database.Time(before), img) }

	// Deleted: made before the cutoff, and nothing needs them.
	add("plain", before, 0)
	add(mediapath.VoiceWebMPrefix+"voice", before, 0)
	add(mediapath.AnimatedPrefix+"gif", before, 0)
	add("blurred", before, add("original", before, 0))
	send(add("sent-before", before, 0), before)
	dismissed := add("dismissed", before, 0)
	report(dismissed)
	if _, err := reports.ResolveTarget(ctx, moderation.TargetMedia, dismissed, moderation.StatusDismissed, 0); err != nil {
		t.Fatal(err)
	}
	takeDown(add("removed-copy", before, add("behind-removed-copy", before, 0)))
	card := add("card", before, 0)
	exec(`UPDATE users SET photo_media_id = ? WHERE id = ?`, card, owner)
	add("copy-of-card", before, card)

	// Kept: made after the cutoff, or still needed.
	add("new", after, 0)
	report(add("reported", before, 0))
	report(add("reported-copy", before, add("behind-reported-copy", before, 0)))
	takeDown(add("taken-down", before, 0))
	send(add("sent-after", before, 0), after)
	add("new-copy", after, add("behind-new-copy", before, 0))
	send(add("sent-copy", before, add("behind-sent-copy", before, 0)), after)

	files := &fakeFiles{}
	Sweep(ctx, NewSQLiteStore(db, testHashEmail), files, &fakeLive{}, Config{Retention: 7 * 24 * time.Hour}, now)

	slices.Sort(files.deleted)
	if want := []string{mediapath.AnimatedPrefix + "gif", mediapath.VoiceWebMPrefix + "voice", "behind-removed-copy", "blurred",
		"copy-of-card", "dismissed", "original", "plain", "removed-copy", "sent-before"}; !slices.Equal(files.deleted, want) {
		t.Errorf("files deleted %v,\nwant %v", files.deleted, want)
	}
	left, err := database.Collect[string](ctx, db, `SELECT file_key FROM media ORDER BY file_key`)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"behind-new-copy", "behind-reported-copy", "behind-sent-copy", "card", "new", "new-copy",
		"reported", "reported-copy", "sent-after", "sent-copy", "taken-down"}; !slices.Equal(left, want) {
		t.Errorf("images left %v,\nwant %v", left, want)
	}
}
