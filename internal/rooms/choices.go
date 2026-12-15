package rooms

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/v3danth/free-chat/internal/database"
)

// ChoiceStore keeps the rooms each person left or joined beyond the ones
// the server gives them, so a restart does not undo a Leave (the hub keeps
// the same in memory while it runs; internal/chat/choices.go).
//
// Its queries are prepared once (database.Stmts): Choices runs for every
// person who connects, and preparing it again each time was part of the
// cost of a crowd arriving.
type ChoiceStore struct {
	stmts *database.Stmts
}

func NewChoiceStore(db *sql.DB) *ChoiceStore {
	return &ChoiceStore{stmts: database.NewStmts(db)}
}

// Choices is userID's left and joined rooms.
func (s *ChoiceStore) Choices(ctx context.Context, userID uint64) (left, joined []uint64, err error) {
	rows, err := s.stmts.QueryContext(ctx, `SELECT room_id, joined FROM room_choices WHERE user_id = ?`, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("read room choices of user %d: %w", userID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			room uint64
			in   bool
		)
		if err := rows.Scan(&room, &in); err != nil {
			return nil, nil, fmt.Errorf("read room choice: %w", err)
		}
		if in {
			joined = append(joined, room)
		} else {
			left = append(left, room)
		}
	}
	return left, joined, rows.Err()
}

// Save records that userID joined (true) or left (false) roomID.
func (s *ChoiceStore) Save(ctx context.Context, userID, roomID uint64, joined bool) error {
	_, err := s.stmts.ExecContext(ctx, `INSERT INTO room_choices (user_id, room_id, joined) VALUES (?, ?, ?)
		ON CONFLICT (user_id, room_id) DO UPDATE SET joined = excluded.joined`, userID, roomID, joined)
	if err != nil {
		return fmt.Errorf("save room choice of user %d: %w", userID, err)
	}
	return nil
}
