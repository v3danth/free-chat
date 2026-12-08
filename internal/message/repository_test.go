package message

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// A restart loads each room's lines again; lines of an account its owner
// deleted stay forgotten, as the hub forgot them at the delete, while
// everyone else's come back.
func TestRecentSkipsDeletedAccounts(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	ann, bo := dbtest.Guest(t, db, "ann", time.Hour), dbtest.Guest(t, db, "bo", time.Hour)
	if err := r.InsertBatch(ctx, []Message{
		NewRoom(1, 1, ann, "ann", "from ann", 0),
		NewRoom(2, 1, bo, "bo", "from bo", 0),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET deleted_at = CURRENT_TIMESTAMP WHERE id = ?`, ann); err != nil {
		t.Fatal(err)
	}
	got, err := r.Recent(ctx, 1, 10)
	if err != nil || len(got) != 1 || got[0].Body != "from bo" {
		t.Fatalf("Recent = %+v, %v; want only bo's line", got, err)
	}
}
