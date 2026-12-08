package moderation

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/user"
)

// A ban watches the network the banned account was made on for WatchFor,
// so new accounts from there are slowed (finding F123); other networks
// are not watched, and a watch that ended counts for nothing.
func TestABanWatchesItsNetwork(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	watch := NewNetworkWatch(dbtest.Open(t))
	f.svc.Networks = watch
	mod := f.person(t, "mod", user.KindMember, user.RoleModerator)
	troll, err := f.users.Create(ctx, user.User{Kind: user.KindGuest, NetHash: []byte("home-64"),
		Profile: user.Profile{Name: "troll", Gender: user.GenderOther, Age: 30}})
	if err != nil {
		t.Fatal(err)
	}
	if watch.IsWatched(ctx, []byte("home-64")) {
		t.Fatal("watched before any ban")
	}
	if err := f.svc.Ban(ctx, mod, troll.ID, time.Hour, false, "spam"); err != nil {
		t.Fatal(err)
	}
	if !watch.IsWatched(ctx, []byte("home-64")) {
		t.Error("a ban did not watch its network")
	}
	if watch.IsWatched(ctx, []byte("cafe-64")) {
		t.Error("another network is watched")
	}
	if err := watch.Watch(ctx, []byte("old-64"), time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if watch.IsWatched(ctx, []byte("old-64")) {
		t.Error("an ended watch still counts")
	}
}
