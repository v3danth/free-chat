package janitor

import (
	"context"
	"database/sql"
	"strconv"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/id"
)

// closedReports is how many closed reports seedImages adds. Reports are
// never deleted, so they pile up, and every lookup of the open ones must
// skip them (moderation.MediaReportsNeed).
const closedReports = 200_000

// seedImages fills db as docs/perf/database-indexes.md sizes a busy
// server: 20,000 accounts whose card photos were made before cutoff,
// 30,000 images sent since, and 100,000 private messages since, a third
// of them with one of those images; and closedReports, half about images
// and half about messages.
func seedImages(b *testing.B, db *sql.DB, cutoff time.Time) {
	b.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	exec := func(q string, args ...any) int64 {
		b.Helper()
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			b.Fatalf("%s: %v", q, err)
		}
		n, err := res.LastInsertId()
		if err != nil {
			b.Fatal(err)
		}
		return n
	}
	const accounts, sent, messages = 20_000, 30_000, 100_000
	old, recent := database.Time(cutoff.Add(-24*time.Hour)), database.Time(cutoff.Add(24*time.Hour))
	owners := make([]int64, accounts)
	for i := range owners {
		name := "u" + strconv.Itoa(i)
		owners[i] = exec(`INSERT INTO users (kind, name, name_key, gender, age) VALUES ('guest', ?, ?, 'other', 25)`, name, name)
		photo := exec(`INSERT INTO media (owner_id, file_key, sha256, width, height, bytes, created_at) VALUES (?, ?, x'00', 1, 1, 1, ?)`,
			owners[i], "card-"+name, old)
		exec(`UPDATE users SET photo_media_id = ? WHERE id = ?`, photo, owners[i])
	}
	images := make([]int64, sent)
	for i := range images {
		images[i] = exec(`INSERT INTO media (owner_id, file_key, sha256, width, height, bytes, created_at) VALUES (?, ?, x'00', 1, 1, 1, ?)`,
			owners[i%accounts], "sent-"+strconv.Itoa(i), recent)
	}
	first := id.Floor(cutoff.Add(time.Hour))
	for i := range messages {
		var img any
		if i%3 == 0 {
			img = images[(i/3)%sent]
		}
		exec(`INSERT INTO messages (id, recipient_id, sender_id, sender_name, body, media_id) VALUES (?, ?, ?, 'u', 'hi', ?)`,
			first+uint64(i)<<12, owners[(i+1)%accounts], owners[i%accounts], img)
	}
	for i := range closedReports {
		target, evidence := "media", `{"image":{"id":1}}`
		if i%2 == 1 {
			target, evidence = "message", `{"message":{"id":1,"media_id":1}}`
		}
		exec(`INSERT INTO reports (reporter_id, target_type, target_id, reason, evidence, status) VALUES (?, ?, ?, 'spam', ?, 'dismissed')`,
			owners[i%accounts], target, i, evidence)
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
}

// BenchmarkPurgeMediaFindsNothing is a sweep's image pick when nothing is
// old enough to go, on the seedImages database. The pick holds the write
// lock, so this is how long every write waits for it once a sweep.
func BenchmarkPurgeMediaFindsNothing(b *testing.B) {
	db := dbtest.Open(b)
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	seedImages(b, db, cutoff)
	s := NewSQLiteStore(db, testHashEmail)
	for b.Loop() {
		keys, err := s.PurgeMedia(context.Background(), cutoff, mediaBatch)
		if err != nil || len(keys) != 0 {
			b.Fatalf("PurgeMedia = %d keys, %v; want none", len(keys), err)
		}
	}
}

// BenchmarkPurgeMediaFullBatch deletes one full batch of old images that
// nothing needs, on the seedImages database: the longest one purge
// transaction holds the write lock.
func BenchmarkPurgeMediaFullBatch(b *testing.B) {
	ctx := context.Background()
	db := dbtest.Open(b)
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	seedImages(b, db, cutoff)
	owner := dbtest.Guest(b, db, "sender", 0)
	s := NewSQLiteStore(db, testHashEmail)
	old := database.Time(cutoff.Add(-time.Hour))
	next := 0
	for b.Loop() {
		b.StopTimer()
		for range mediaBatch {
			next++
			if _, err := db.ExecContext(ctx, `INSERT INTO media (owner_id, file_key, sha256, width, height, bytes, created_at) VALUES (?, ?, x'00', 1, 1, 1, ?)`,
				owner, "old-"+strconv.Itoa(next), old); err != nil {
				b.Fatal(err)
			}
		}
		b.StartTimer()
		keys, err := s.PurgeMedia(ctx, cutoff, mediaBatch)
		if err != nil || len(keys) != mediaBatch {
			b.Fatalf("PurgeMedia = %d keys, %v; want %d", len(keys), err, mediaBatch)
		}
	}
}

// BenchmarkDeleteAccount is one account delete, of an owner with 20
// images, on the seedImages database. Its transaction holds the write
// lock, and in it the delete asks three times what open reports need
// among the owner's images (moderation.MediaReportsNeed).
func BenchmarkDeleteAccount(b *testing.B) {
	ctx := context.Background()
	db := dbtest.Open(b)
	seedImages(b, db, time.Now().Add(-7*24*time.Hour))
	s := NewSQLiteStore(db, testHashEmail)
	now := time.Now()
	next := 0
	for b.Loop() {
		b.StopTimer()
		next++
		name := "leaving-" + strconv.Itoa(next)
		owner := dbtest.Guest(b, db, name, 0)
		for i := range 20 {
			if _, err := db.ExecContext(ctx, `INSERT INTO media (owner_id, file_key, sha256, width, height, bytes) VALUES (?, ?, x'00', 1, 1, 1)`,
				owner, name+"-"+strconv.Itoa(i)); err != nil {
				b.Fatal(err)
			}
		}
		b.StartTimer()
		deleted, _, err := s.DeleteAccount(ctx, owner, now)
		if err != nil || len(deleted) != 20 {
			b.Fatalf("DeleteAccount = %d keys, %v; want 20", len(deleted), err)
		}
	}
}
