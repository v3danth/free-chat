package letters

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/id"
)

// TestStoreSQL checks one letter at a time per pair, and that a letter is
// due exactly when its time comes, compared as stored UTC text.
func TestStoreSQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewStore(db)
	ann, bo := dbtest.Guest(t, db, "ann", 0), dbtest.Guest(t, db, "bo", 0)
	ids := &id.Generator{}

	at := time.Now().Add(time.Hour)
	l := Letter{ID: ids.Next(), SenderID: ann, RecipientID: bo, SenderName: "ann", Body: "hello", DeliverAt: at}
	if err := s.Send(ctx, l); err != nil {
		t.Fatal(err)
	}
	l.ID = ids.Next()
	if err := s.Send(ctx, l); !errors.Is(err, ErrPending) {
		t.Fatalf("second letter on its way: %v", err)
	}
	if due, err := s.Due(ctx, time.Now(), []uint64{bo}, 10); err != nil || len(due) != 0 {
		t.Fatalf("due early: %v, %v", due, err)
	}
	due, err := s.Due(ctx, at.Add(time.Second), []uint64{bo}, 10)
	if err != nil || len(due) != 1 || due[0].Body != "hello" || !due[0].DeliverAt.Equal(at.Truncate(time.Second)) {
		t.Fatalf("due = %+v, %v", due, err)
	}
	if err := s.MarkDelivered(ctx, []uint64{due[0].ID}); err != nil {
		t.Fatal(err)
	}
	if due, _ := s.Due(ctx, at.Add(time.Second), []uint64{bo}, 10); len(due) != 0 {
		t.Fatalf("delivered letter still due: %v", due)
	}
}

// TestBannedWritersLetters checks that a ban stops a writer's letters: the
// ones on their way are dropped and a new one is refused while the ban
// lasts, but delivered letters and other people's letters stay.
func TestBannedWritersLetters(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewStore(db)
	ann, bo, cy := dbtest.Guest(t, db, "ann", 0), dbtest.Guest(t, db, "bo", 0), dbtest.Guest(t, db, "cy", 0)
	ids := &id.Generator{}
	at := time.Now().Add(time.Hour)
	send := func(from, to uint64) error {
		return s.Send(ctx, Letter{ID: ids.Next(), SenderID: from, RecipientID: to, SenderName: "x", Body: "hello", DeliverAt: at})
	}
	annLetters := func() int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM letters WHERE sender_id = ?`, ann).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if err := send(ann, cy); err != nil {
		t.Fatal(err)
	}
	arrived, err := s.Due(ctx, at.Add(time.Second), []uint64{cy}, 10)
	if err != nil || len(arrived) != 1 {
		t.Fatalf("due = %+v, %v", arrived, err)
	}
	if err := s.MarkDelivered(ctx, []uint64{arrived[0].ID}); err != nil {
		t.Fatal(err)
	}
	if err := send(ann, bo); err != nil {
		t.Fatal(err)
	}
	if err := send(cy, bo); err != nil {
		t.Fatal(err)
	}

	banUntil(t, db, ann, time.Now().Add(time.Hour))
	if err := s.DropPendingFrom(ctx, ann); err != nil {
		t.Fatal(err)
	}
	due, err := s.Due(ctx, at.Add(time.Second), []uint64{bo, cy}, 10)
	if err != nil || len(due) != 1 || due[0].SenderID != cy {
		t.Fatalf("due after the ban = %+v, %v; want only cy's letter", due, err)
	}
	if n := annLetters(); n != 1 {
		t.Fatalf("ann has %d letters; the delivered one stays for the janitor", n)
	}

	// Ann has no letter on its way to cy, so only the ban can refuse this.
	if err := send(ann, cy); !errors.Is(err, ErrPending) {
		t.Fatalf("letter from a banned writer: %v", err)
	}
	if n := annLetters(); n != 1 {
		t.Fatalf("a refused letter was stored: ann has %d", n)
	}
	banUntil(t, db, ann, time.Now().Add(-time.Hour))
	if err := send(ann, cy); err != nil {
		t.Fatalf("a ban that has ended must not stop letters: %v", err)
	}
}

// A ban deletes the writer's letters on their way (DropPendingFrom). If
// that delete failed, Due must still hold the letters back while the ban
// runs; a writer whose ban is over is not held back.
func TestDueHoldsBackABannedWritersLetters(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewStore(db)
	ann, bo, cy := dbtest.Guest(t, db, "ann", 0), dbtest.Guest(t, db, "bo", 0), dbtest.Guest(t, db, "cy", 0)
	ids := &id.Generator{}
	at := time.Now().Add(time.Hour)
	for _, from := range []uint64{ann, cy} {
		if err := s.Send(ctx, Letter{ID: ids.Next(), SenderID: from, RecipientID: bo, SenderName: "x", Body: "hello", DeliverAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	banUntil(t, db, ann, at.Add(24*time.Hour))      // banned, and the drop never happened
	banUntil(t, db, cy, time.Now().Add(-time.Hour)) // a ban that is over

	due, err := s.Due(ctx, at.Add(time.Second), []uint64{bo}, 10)
	if err != nil || len(due) != 1 || due[0].SenderID != cy {
		t.Fatalf("due = %+v, %v; want only cy's letter", due, err)
	}
}

// A ban stands even when its own delete (DropPendingFrom) fails, so the
// janitor's sweep deletes those letters, or they would arrive once a
// timed ban ends. It takes only the letters on their way from someone
// banned at now: delivered letters stay, and so do letters from anyone
// else, even someone whose ban is over.
func TestDropPendingFromBanned(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewStore(db)
	ann, bo, cy := dbtest.Guest(t, db, "ann", 0), dbtest.Guest(t, db, "bo", 0), dbtest.Guest(t, db, "cy", 0)
	ids := &id.Generator{}
	now := time.Now()
	send := func(from, to uint64) uint64 {
		t.Helper()
		l := Letter{ID: ids.Next(), SenderID: from, RecipientID: to, SenderName: "x", Body: "hello", DeliverAt: now.Add(time.Hour)}
		if err := s.Send(ctx, l); err != nil {
			t.Fatal(err)
		}
		return l.ID
	}
	arrived := send(ann, cy)
	if err := s.MarkDelivered(ctx, []uint64{arrived}); err != nil {
		t.Fatal(err)
	}
	onItsWay, fromCy, fromBo := send(ann, bo), send(cy, bo), send(bo, cy)
	banUntil(t, db, ann, now.Add(time.Hour)) // banned, and the drop never happened
	banUntil(t, db, bo, now.Add(-time.Hour)) // a ban that is over

	if n, err := s.DropPendingFromBanned(ctx, now); err != nil || n != 1 {
		t.Fatalf("dropped %d letters, %v; want 1, ann's letter on its way", n, err)
	}
	left, err := database.Collect[uint64](ctx, db, `SELECT id FROM letters ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint64{arrived, fromCy, fromBo}; !slices.Equal(left, want) {
		t.Fatalf("letters left %v, want %v: only %d, ann's letter on its way, goes", left, want, onItsWay)
	}
}

// banUntil sets when user's ban ends, as a ban does; a time in the past
// is a ban that is over.
func banUntil(t *testing.T, db *sql.DB, user uint64, until time.Time) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), `UPDATE users SET banned_until = ? WHERE id = ?`, database.Time(until), user); err != nil {
		t.Fatal(err)
	}
}

// setDeleted switches user's account off (deleted) or back on, as its
// owner deleting it and signing in to keep it do.
func setDeleted(t *testing.T, db *sql.DB, user uint64, deleted bool) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), `UPDATE users SET deleted_at = CASE WHEN ? THEN CURRENT_TIMESTAMP END WHERE id = ?`, deleted, user); err != nil {
		t.Fatal(err)
	}
}

// Nobody can write to an account its owner deleted, which could never
// read it, and the refusal says so rather than that a letter is on its
// way. A deleted account cannot write, and a letter from one that is
// still stored never arrives. Once the owner brings it back, letters
// work again.
func TestLettersAndDeletedAccounts(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewStore(db)
	ann, bo, cy := dbtest.Guest(t, db, "ann", 0), dbtest.Guest(t, db, "bo", 0), dbtest.Guest(t, db, "cy", 0)
	ids := &id.Generator{}
	at := time.Now().Add(-time.Minute) // due at once
	send := func(from, to uint64) error {
		return s.Send(ctx, Letter{ID: ids.Next(), SenderID: from, RecipientID: to, SenderName: "x", Body: "hello", DeliverAt: at})
	}
	if err := send(cy, bo); err != nil {
		t.Fatal(err)
	}
	setDeleted(t, db, ann, true)
	setDeleted(t, db, cy, true)

	if err := send(bo, ann); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a letter to a deleted account: %v, want ErrUnavailable", err)
	}
	if err := send(ann, bo); err == nil {
		t.Fatal("a deleted account wrote a letter")
	}
	var fromAnn int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM letters WHERE ? IN (sender_id, recipient_id)`, ann).Scan(&fromAnn); err != nil || fromAnn != 0 {
		t.Fatalf("letters to or from the deleted account = %d, %v; want none stored", fromAnn, err)
	}
	if due, err := s.Due(ctx, time.Now(), []uint64{bo}, 10); err != nil || len(due) != 0 {
		t.Fatalf("due = %+v, %v; a deleted writer's letter must not arrive", due, err)
	}

	setDeleted(t, db, ann, false)
	if err := send(bo, ann); err != nil {
		t.Fatalf("a letter to an account brought back: %v", err)
	}
}

// TestDueWithACrowdOnline checks letters still arrive when more people are
// online than SQLite allows variables in one statement. With 32,767 online
// the query failed and nobody got a letter (finding F158).
func TestDueWithACrowdOnline(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewStore(db)
	ann, bo := dbtest.Guest(t, db, "ann", 0), dbtest.Guest(t, db, "bo", 0)
	at := time.Now()
	if err := s.Send(ctx, Letter{ID: 1, SenderID: ann, RecipientID: bo, SenderName: "ann", Body: "hello", DeliverAt: at}); err != nil {
		t.Fatal(err)
	}
	online := make([]uint64, 0, 40000)
	for stranger := uint64(1 << 40); len(online) < 39999; stranger++ {
		online = append(online, stranger)
	}
	online = append(online, bo)

	due, err := s.Due(ctx, at.Add(time.Second), online, 10)
	if err != nil || len(due) != 1 || due[0].RecipientID != bo {
		t.Fatalf("due with %d online = %+v, %v", len(online), due, err)
	}
}
