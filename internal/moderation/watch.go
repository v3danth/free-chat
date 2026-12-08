package moderation

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/v3danth/free-chat/internal/database"
)

// WatchFor is how long a ban watches the network it came from. Someone
// banned often comes straight back from the same home line with a new
// card; the friction on new accounts from there (a harder proof of work,
// a wait before knocking or sending photos) works whatever way they get
// around the ban, and ends, as networks are shared (finding F123).
const WatchFor = 7 * 24 * time.Hour

// NetworkWatch keeps the networks bans came from lately (watched_networks).
type NetworkWatch struct{ db *sql.DB }

func NewNetworkWatch(db *sql.DB) *NetworkWatch { return &NetworkWatch{db: db} }

// Watch starts, or stretches, the watch on netHash until until.
func (w *NetworkWatch) Watch(ctx context.Context, netHash []byte, until time.Time) error {
	if len(netHash) == 0 {
		return nil
	}
	_, err := w.db.ExecContext(ctx, `
		INSERT INTO watched_networks (net_hash, expires_at) VALUES (?, ?)
		ON CONFLICT (net_hash) DO UPDATE SET expires_at = MAX(expires_at, excluded.expires_at)`,
		netHash, database.Time(until))
	if err != nil {
		return fmt.Errorf("watch network: %w", err)
	}
	return nil
}

// IsWatched says whether a ban came from netHash lately. A failed lookup
// watches nothing and is logged: the friction is a hint, and a database
// hiccup must not slow everyone.
func (w *NetworkWatch) IsWatched(ctx context.Context, netHash []byte) bool {
	if len(netHash) == 0 {
		return false
	}
	var watched bool
	err := w.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM watched_networks WHERE net_hash = ? AND expires_at > CURRENT_TIMESTAMP)`, netHash).Scan(&watched)
	if err != nil {
		slog.Warn("network watch", "err", err)
		return false
	}
	return watched
}
