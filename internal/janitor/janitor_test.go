package janitor

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/id"
)

type fakeStore struct {
	remaining int64
	cutoffs   []uint64
	online    []uint64
	keys      []string
	guests    []uint64
	// media is what each PurgeMedia call deletes, a batch at a time, and
	// mediaErr its error once they run out; mediaCutoffs is what each call
	// was asked.
	media        [][]string
	mediaErr     error
	mediaCutoffs []time.Time
	// bannedAt is the time the sweep dropped the letters of the banned as of.
	bannedAt time.Time
	// erased and erasedKeys are what EraseDeleted erases; erasedBefore
	// and erasedOnline what it was asked, once it was.
	erased       []uint64
	erasedKeys   []string
	erasedBefore time.Time
	erasedOnline []uint64
}

func (f *fakeStore) PurgeMessages(_ context.Context, cutoff uint64, batch int) (int64, error) {
	f.cutoffs = append(f.cutoffs, cutoff)
	n := min(f.remaining, int64(batch))
	f.remaining -= n
	return n, nil
}

func (f *fakeStore) ExpireGuests(_ context.Context, _ time.Time, online []uint64) ([]uint64, []string, error) {
	f.online = online
	return f.guests, f.keys, nil
}

func (f *fakeStore) EraseDeleted(_ context.Context, cutoff time.Time, online []uint64) ([]uint64, []string, error) {
	f.erasedBefore, f.erasedOnline = cutoff, online
	return f.erased, f.erasedKeys, nil
}

func (f *fakeStore) PurgeExpiredBans(context.Context) (int64, error)     { return 0, nil }
func (f *fakeStore) PurgeDevices(context.Context, time.Time) error       { return nil }
func (f *fakeStore) PurgeKarma(context.Context) error                    { return nil }
func (f *fakeStore) PurgeLetters(context.Context, uint64) (int64, error) { return 0, nil }
func (f *fakeStore) DropLettersFromBanned(_ context.Context, now time.Time) (int64, error) {
	f.bannedAt = now
	return 0, nil
}
func (f *fakeStore) PurgeViews(context.Context, uint64) (int64, error) { return 0, nil }
func (f *fakeStore) PurgeMedia(_ context.Context, cutoff time.Time, _ int) ([]string, error) {
	f.mediaCutoffs = append(f.mediaCutoffs, cutoff)
	if len(f.media) == 0 {
		return nil, f.mediaErr
	}
	batch := f.media[0]
	f.media = f.media[1:]
	return batch, nil
}

// fullMediaBatch is a batch of old image keys as large as one purge may
// delete, so the sweep must ask for more.
func fullMediaBatch() []string {
	keys := make([]string, mediaBatch)
	for i := range keys {
		keys[i] = "old-" + strconv.Itoa(i)
	}
	return keys
}

type fakeFiles struct{ deleted, hidden []string }

func (f *fakeFiles) DeleteFiles(key string) { f.deleted = append(f.deleted, key) }
func (f *fakeFiles) HideFiles(key string)   { f.hidden = append(f.hidden, key) }

type fakeLive struct {
	online        []uint64
	forgotBefore  uint64
	forgotSenders []uint64
}

func (f *fakeLive) OnlineIDs() []uint64 { return f.online }
func (f *fakeLive) Forget(before uint64, senders []uint64) {
	f.forgotBefore, f.forgotSenders = before, senders
}

func TestSweep(t *testing.T) {
	full := fullMediaBatch()
	store := &fakeStore{remaining: 12_000, keys: []string{"a", "b"}, guests: []uint64{40, 41}, media: [][]string{full, {"o", "blurred"}}}
	files := &fakeFiles{}
	live := &fakeLive{online: []uint64{7}}
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	Sweep(context.Background(), store, files, live, Config{Retention: 7 * 24 * time.Hour}, now)

	if len(store.cutoffs) != 3 || store.remaining != 0 {
		t.Fatalf("expected 3 batches to purge 12000 rows, got %d (left %d)", len(store.cutoffs), store.remaining)
	}
	if want := id.Floor(now.Add(-7 * 24 * time.Hour)); store.cutoffs[0] != want {
		t.Fatalf("cutoff id = %d, want %d", store.cutoffs[0], want)
	}
	if !slices.Equal(store.online, []uint64{7}) {
		t.Fatal("online users must be excluded from expiry")
	}
	// Old images go in batches until one comes back short, each batch's
	// files right after it.
	cutoff := now.Add(-7 * 24 * time.Hour)
	if len(store.mediaCutoffs) != 2 || !store.mediaCutoffs[0].Equal(cutoff) || !store.mediaCutoffs[1].Equal(cutoff) {
		t.Fatalf("PurgeMedia asked %v, want twice with the cutoff %v", store.mediaCutoffs, cutoff)
	}
	if want := slices.Concat([]string{"a", "b"}, full, []string{"o", "blurred"}); !slices.Equal(files.deleted, want) {
		t.Fatalf("deleted %d files, want %d: the guests' images, then each batch of old images", len(files.deleted), len(want))
	}
	if live.forgotBefore != store.cutoffs[0] || !slices.Equal(live.forgotSenders, []uint64{40, 41}) {
		t.Fatalf("the hub must forget what was deleted: before=%d senders=%v", live.forgotBefore, live.forgotSenders)
	}
	// A ban whose own letter delete failed still stands; the sweep is
	// what deletes those letters, as of its own time.
	if !store.bannedAt.Equal(now) {
		t.Fatalf("letters from the banned dropped as of %v, want the sweep's time %v", store.bannedAt, now)
	}
	if !store.erasedBefore.IsZero() {
		t.Fatal("with DELETED_ACCOUNT_DAYS at 0 no deleted account is erased")
	}
}

// A purge that fails stops the image batches for this sweep: the files of
// the batches already deleted go, and the next sweep tries again.
func TestSweepStopsPurgingMediaOnAnError(t *testing.T) {
	full := fullMediaBatch()
	store := &fakeStore{media: [][]string{full}, mediaErr: errors.New("database is locked")}
	files := &fakeFiles{}

	Sweep(context.Background(), store, files, &fakeLive{}, Config{Retention: 7 * 24 * time.Hour}, time.Now())

	if len(store.mediaCutoffs) != 2 {
		t.Fatalf("PurgeMedia called %d times, want 2: the full batch, then the one that failed", len(store.mediaCutoffs))
	}
	if !slices.Equal(files.deleted, full) {
		t.Fatalf("deleted %d files, want the %d of the batch that went", len(files.deleted), len(full))
	}
}

// With a time set for deleted accounts, the sweep erases those deleted
// longer ago, never one online, with their files and room lines.
func TestSweepErasesDeletedAccountsOnceTheirTimeIsUp(t *testing.T) {
	store := &fakeStore{guests: []uint64{40}, keys: []string{"guest"}, erased: []uint64{50}, erasedKeys: []string{"deleted"}}
	files, live := &fakeFiles{}, &fakeLive{online: []uint64{7}}
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	Sweep(context.Background(), store, files, live, Config{Retention: 7 * 24 * time.Hour, KeepDeleted: 28 * 24 * time.Hour}, now)

	if want := now.Add(-28 * 24 * time.Hour); !store.erasedBefore.Equal(want) {
		t.Fatalf("erased accounts deleted before %v, want %v", store.erasedBefore, want)
	}
	if !slices.Equal(store.erasedOnline, []uint64{7}) {
		t.Fatalf("online people left out of the erase: %v, want [7]", store.erasedOnline)
	}
	if !slices.Equal(files.deleted, []string{"guest", "deleted"}) {
		t.Fatalf("deleted files = %v", files.deleted)
	}
	if !slices.Equal(live.forgotSenders, []uint64{40, 50}) {
		t.Fatalf("the hub forgot the lines of %v, want the guest's and the erased account's", live.forgotSenders)
	}
}

// fakeAccountStore records what Accounts asked of it, in order, in steps.
// Its delete answers the keys of the images it deleted and hid.
type fakeAccountStore struct {
	steps           *[]string
	deleted, hidden []string
	err             error
}

func (f fakeAccountStore) DeleteAccount(context.Context, uint64, time.Time) ([]string, []string, error) {
	*f.steps = append(*f.steps, "store")
	return f.deleted, f.hidden, f.err
}

func (f fakeAccountStore) RestoreAccount(context.Context, uint64) error {
	*f.steps = append(*f.steps, "restore")
	return f.err
}

type fakeLiveAccount struct{ steps *[]string }

func (f fakeLiveAccount) EndAccount(uint64) { *f.steps = append(*f.steps, "hub") }

// Deleting switches the row off first, so a reconnect finds the token
// revoked, then ends what is live, then deletes the files, but only hides
// those of the images kept for a report. A delete the database refused
// touches nothing else.
func TestAccountsDelete(t *testing.T) {
	var steps []string
	files := &fakeFiles{}
	store := fakeAccountStore{steps: &steps, deleted: []string{"a", "b"}, hidden: []string{"reported"}}
	accounts := Accounts{Store: store, Files: files, Live: fakeLiveAccount{&steps}}
	if err := accounts.Delete(context.Background(), 9); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(steps, []string{"store", "hub"}) || !slices.Equal(files.deleted, []string{"a", "b"}) || !slices.Equal(files.hidden, []string{"reported"}) {
		t.Fatalf("steps %v, files deleted %v and hidden %v", steps, files.deleted, files.hidden)
	}

	steps, files.deleted, files.hidden = nil, nil, nil
	refused := errors.New("disk full")
	accounts.Store = fakeAccountStore{steps: &steps, deleted: []string{"a"}, hidden: []string{"reported"}, err: refused}
	if err := accounts.Delete(context.Background(), 9); !errors.Is(err, refused) {
		t.Fatalf("err = %v, want the store's", err)
	}
	if !slices.Equal(steps, []string{"store"}) || len(files.deleted) != 0 || len(files.hidden) != 0 {
		t.Fatalf("after a refused delete: steps %v, files deleted %v and hidden %v", steps, files.deleted, files.hidden)
	}
}
