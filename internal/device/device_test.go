package device

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/database/dbtest"
)

func testHash(s string) []byte {
	sum := sha256.Sum256([]byte("key:" + s))
	return sum[:]
}

var (
	browserA = "5b0c6f3e-1d2a-4c8e-9f00-aaaaaaaaaaaa"
	browserB = "5b0c6f3e-1d2a-4c8e-9f00-bbbbbbbbbbbb"
	phone    = strings.Repeat("ab", 32) // a print: 64 hex digits
	laptop   = strings.Repeat("cd", 32)
)

func TestParseSignalsIgnoresBadValues(t *testing.T) {
	if s := ParseSignals(testHash, browserA, phone); len(s[KindID]) == 0 || len(s[KindPrint]) == 0 {
		t.Fatalf("good values: %v", s)
	}
	for _, tc := range []struct{ id, print string }{
		{"", ""}, {"short", "nothex"}, {strings.Repeat("x", 65), phone[:63]}, {"has space in it ok", phone + "00"}, {"semi;colon-0123456", "<script>"},
	} {
		if s := ParseSignals(testHash, tc.id, tc.print); len(s) != 0 {
			t.Errorf("ParseSignals(%q, %q) = %v, want nothing", tc.id, tc.print, s)
		}
	}
	if a, b := ParseSignals(testHash, browserA, ""), ParseSignals(testHash, browserA, ""); string(a[KindID]) != string(b[KindID]) {
		t.Error("the same browser must hash the same way")
	}
}

// suspectsBy lists who is suspected of being whom, as "name:banned:signal".
func suspectsBy(t *testing.T, r *Repository) []string {
	t.Helper()
	list, err := r.Suspects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range list {
		out = append(out, s.Name+":"+s.BannedName+":"+string(s.Kind))
	}
	return out
}

// banUntil bans user until until as moderation does: the account, then its
// devices, naming matched (0 for a moderator's ban).
func banUntil(t *testing.T, db *sql.DB, r *Repository, user uint64, name string, until time.Time, matched uint64) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `UPDATE users SET banned_until = ? WHERE id = ?`, database.Time(until), user); err != nil {
		t.Fatal(err)
	}
	if err := r.Ban(ctx, user, name, nil, until, matched); err != nil {
		t.Fatal(err)
	}
}

func TestSuspects(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll := dbtest.Guest(t, db, "troll", time.Hour)
	again := dbtest.Guest(t, db, "again", 0)
	lookalike := dbtest.Guest(t, db, "lookalike", 0)
	stranger := dbtest.Guest(t, db, "stranger", 0)
	seen := func(user uint64, id, print string) {
		if err := r.Seen(ctx, user, ParseSignals(testHash, id, print)); err != nil {
			t.Fatal(err)
		}
	}
	seen(troll, browserA, phone)
	seen(again, browserA, phone)     // the same browser, back after the ban
	seen(lookalike, browserB, phone) // another browser, the same phone model
	seen(stranger, browserB, laptop)
	if got := suspectsBy(t, r); len(got) != 0 {
		t.Fatalf("before any ban: %v", got)
	}

	day := time.Now().Add(24 * time.Hour)
	banUntil(t, db, r, troll, "troll", day, 0)
	got := strings.Join(suspectsBy(t, r), " ")
	for _, want := range []string{"again:troll:id", "lookalike:troll:print"} {
		if !strings.Contains(got, want) {
			t.Errorf("suspects %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "stranger") || strings.Contains(got, "troll:troll") {
		t.Errorf("suspects %q: a stranger, or the banned account itself", got)
	}

	t.Run("a banned guest deleted by the janitor still leaves the signal", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, troll); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(suspectsBy(t, r), " "); !strings.Contains(got, "again:troll:id") {
			t.Fatalf("after deleting the banned account: %q", got)
		}
	})

	t.Run("an account banned itself is not listed", func(t *testing.T) {
		banUntil(t, db, r, again, "again", day, 0)
		if got := strings.Join(suspectsBy(t, r), " "); strings.Contains(got, "again:troll") {
			t.Fatalf("%q", got)
		}
	})

	t.Run("unban clears the signal", func(t *testing.T) {
		if err := r.Unban(ctx, troll); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(suspectsBy(t, r), " "); strings.Contains(got, ":troll:") {
			t.Fatalf("after unban: %q", got)
		}
	})
}

// An automatic ban on a similar device is short, so it is listed against
// the account it matched, with both bans' ends, until a moderator bans the
// account themselves. The banned account is never listed against its
// alts' copied devices, nor the alts against each other.
func TestSuspectsListsAnAutomaticBanOnASimilarDevice(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll := dbtest.Guest(t, db, "troll", time.Hour)
	twin := dbtest.Guest(t, db, "twin", 0)
	twin2 := dbtest.Guest(t, db, "twin2", 0)
	browserC := "5b0c6f3e-1d2a-4c8e-9f00-cccccccccccc"
	for user, id := range map[uint64]string{troll: browserA, twin: browserB, twin2: browserC} {
		if err := r.Seen(ctx, user, ParseSignals(testHash, id, phone)); err != nil { // all the same phone model
			t.Fatal(err)
		}
	}
	forever := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	week := time.Now().Add(7 * 24 * time.Hour).Truncate(time.Second)
	banUntil(t, db, r, troll, "troll", forever, 0)
	banUntil(t, db, r, twin, "twin", week, troll)
	banUntil(t, db, r, twin2, "twin2", week, troll)
	twinRows := func(t *testing.T) []Suspect {
		t.Helper()
		list, err := r.Suspects(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(list, func(s Suspect) bool { return s.UserID != twin })
	}

	got := suspectsBy(t, r)
	slices.Sort(got)
	if want := []string{"twin2:troll:print", "twin:troll:print"}; !slices.Equal(got, want) {
		t.Fatalf("suspects %q, want %q", got, want)
	}
	if s := twinRows(t)[0]; s.Until == nil || !s.Until.Equal(week) || !s.BannedUntil.Equal(forever) {
		t.Fatalf("twin's ban ends %v and troll's %v, want %v and %v", s.Until, s.BannedUntil, week, forever)
	}

	t.Run("once its own ban ends, no end is shown", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, `UPDATE users SET banned_until = ? WHERE id = ?`, database.Time(time.Now().Add(-time.Minute)), twin); err != nil {
			t.Fatal(err)
		}
		rows := twinRows(t)
		if len(rows) == 0 {
			t.Fatal("twin is no longer listed")
		}
		for _, s := range rows {
			if s.Until != nil {
				t.Fatalf("twin against %s: a ban that ended still shows its end %v", s.BannedName, s.Until)
			}
		}
	})

	t.Run("a moderator's ban takes it off the list", func(t *testing.T) {
		banUntil(t, db, r, twin, "twin", time.Now().Add(30*24*time.Hour), 0)
		if got := suspectsBy(t, r); !slices.Equal(got, []string{"twin2:troll:print"}) {
			t.Fatalf("after a moderator's ban: %q", got)
		}
	})
}

// An automatic ban copies every browser the account was seen on, one of
// them maybe days before. Once Purge has forgotten that browser, only the
// banned list still has it, and a moderator's ban must reach that row too:
// otherwise it keeps naming the match, so the desk lists a moderator's ban
// as an automatic one, and it outlives a shorter ban.
func TestModeratorBanReachesBrowsersNoLongerRecorded(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll := dbtest.Guest(t, db, "troll", time.Hour)
	twin := dbtest.Guest(t, db, "twin", time.Hour)
	browserC := "5b0c6f3e-1d2a-4c8e-9f00-cccccccccccc"
	seen := func(user uint64, id, print string) {
		t.Helper()
		if err := r.Seen(ctx, user, ParseSignals(testHash, id, print)); err != nil {
			t.Fatal(err)
		}
	}
	seen(troll, browserA, phone)
	seen(twin, browserB, laptop)
	if _, err := db.ExecContext(ctx, `UPDATE devices SET last_seen = ? WHERE user_id = ?`,
		database.Time(time.Now().Add(-156*time.Hour)), twin); err != nil { // twin's old laptop, 6.5 days ago
		t.Fatal(err)
	}
	seen(twin, browserC, phone) // today, on troll's phone model
	forever := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	week := time.Now().Add(7 * 24 * time.Hour).Truncate(time.Second)
	banUntil(t, db, r, troll, "troll", forever, 0)
	banUntil(t, db, r, twin, "twin", week, troll)
	if err := r.Purge(ctx, time.Now().Add(-6*24*time.Hour)); err != nil { // forgets the laptop
		t.Fatal(err)
	}
	if got := suspectsBy(t, r); !slices.Equal(got, []string{"twin:troll:print"}) {
		t.Fatalf("before the moderator's ban: %q", got)
	}

	month := time.Now().Add(30 * 24 * time.Hour).Truncate(time.Second)
	banUntil(t, db, r, twin, "twin", month, 0)
	if got := suspectsBy(t, r); len(got) != 0 {
		t.Fatalf("after a moderator's ban: %q", got)
	}
	var stale, rows int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FILTER (WHERE matched_user_id IS NOT NULL OR expires_at != ?), COUNT(*)
		FROM banned_devices WHERE banned_user_id = ?`, database.Time(month), twin).Scan(&stale, &rows); err != nil {
		t.Fatal(err)
	}
	if rows != 4 || stale != 0 {
		t.Fatalf("twin has %d rows on the list, %d still naming a match or ending at another time; want 4 and 0", rows, stale)
	}
}

// The mark an automatic ban leaves counts only while that ban runs. Once
// its rows have ended, an account banned again some other way is not
// listed as an automatic ban, even before Purge removes them.
func TestSuspectsIgnoresTheMarkOfAnEndedAutomaticBan(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll := dbtest.Guest(t, db, "troll", time.Hour)
	twin := dbtest.Guest(t, db, "twin", 0)
	for user, id := range map[uint64]string{troll: browserA, twin: browserB} {
		if err := r.Seen(ctx, user, ParseSignals(testHash, id, phone)); err != nil {
			t.Fatal(err)
		}
	}
	banUntil(t, db, r, troll, "troll", time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), 0)
	banUntil(t, db, r, twin, "twin", time.Now().Add(7*24*time.Hour), troll)
	// The automatic ban is over, and a later ban reached the account but not
	// its devices.
	if _, err := db.ExecContext(ctx, `UPDATE banned_devices SET expires_at = ? WHERE banned_user_id = ?`,
		database.Time(time.Now().Add(-time.Minute)), twin); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET banned_until = ? WHERE id = ?`,
		database.Time(time.Now().Add(30*24*time.Hour)), twin); err != nil {
		t.Fatal(err)
	}
	if got := suspectsBy(t, r); len(got) != 0 {
		t.Fatalf("an ended automatic ban still lists twin: %q", got)
	}
}

func TestPurge(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	old, fresh := dbtest.Guest(t, db, "old", 0), dbtest.Guest(t, db, "fresh", 0)
	for _, u := range []uint64{old, fresh} {
		if err := r.Seen(ctx, u, ParseSignals(testHash, browserA, phone)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE devices SET last_seen = ? WHERE user_id = ?`, database.Time(time.Now().Add(-30*24*time.Hour)), old); err != nil {
		t.Fatal(err)
	}
	if err := r.Ban(ctx, fresh, "fresh", nil, time.Now().Add(-time.Minute), 0); err != nil { // a ban already over
		t.Fatal(err)
	}
	if err := r.Purge(ctx, time.Now().Add(-7*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var devices, banned int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM devices WHERE user_id = ?), (SELECT COUNT(*) FROM banned_devices)`, old).Scan(&devices, &banned); err != nil {
		t.Fatal(err)
	}
	if devices != 0 || banned != 0 {
		t.Fatalf("after purge: %d stale devices, %d ended bans", devices, banned)
	}
}

// Match bans on the same browser, or a similar device on the banned
// account's own network; a similar device elsewhere, or an ended ban,
// matches nothing.
func TestMatch(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll := dbtest.Guest(t, db, "troll", time.Hour)
	home, cafe := testHash("ip:home"), testHash("ip:cafe")
	if err := r.Seen(ctx, troll, ParseSignals(testHash, browserA, phone)); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	if err := r.Ban(ctx, troll, "troll", home, until, 0); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		id, print string
		ip        []byte
		want      Kind // "" for no match
	}{
		{"the same browser, anywhere", browserA, laptop, cafe, KindID},
		{"a similar device at home", browserB, phone, home, KindPrint},
		{"a similar device elsewhere", browserB, phone, cafe, ""},
		{"a similar device, network unknown", browserB, phone, nil, ""},
		{"a different device at home", browserB, laptop, home, ""},
		{"nothing sent", "", "", home, ""},
	} {
		m, found, err := r.Match(ctx, 0, ParseSignals(testHash, tc.id, tc.print), tc.ip)
		if err != nil {
			t.Fatal(err)
		}
		got := Kind("")
		if found {
			got = m.Kind
			if m.BannedName != "troll" || !m.Until.Equal(until) {
				t.Errorf("%s: matched %+v", tc.name, m)
			}
		}
		if got != tc.want {
			t.Errorf("%s: matched %q, want %q", tc.name, got, tc.want)
		}
	}
	if err := r.Ban(ctx, troll, "troll", home, time.Now().Add(-time.Second), 0); err != nil { // the ban ends
		t.Fatal(err)
	}
	if _, found, _ := r.Match(ctx, 0, ParseSignals(testHash, browserA, ""), nil); found {
		t.Error("an ended ban still matches")
	}
}

// matchKind is the kind of running ban user, on a browser with id and
// print, matches from ip, or "" for none.
func matchKind(t *testing.T, r *Repository, user uint64, id, print string, ip []byte) Kind {
	t.Helper()
	m, found, err := r.Match(context.Background(), user, ParseSignals(testHash, id, print), ip)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		return ""
	}
	return m.Kind
}

// A network is often shared, so a similar device on the banned network
// bans on arrival only in the first NetworkMatchFor of a ban, and is a
// hint after that. The same browser bans for the whole ban (review note
// 31).
func TestASimilarDeviceMatchesOnlyInTheFirstWeek(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll := dbtest.Guest(t, db, "troll", time.Hour)
	home := testHash("ip:home")
	if err := r.Seen(ctx, troll, ParseSignals(testHash, browserA, phone)); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := r.Ban(ctx, troll, "troll", home, start.Add(30*24*time.Hour), 0); err != nil {
		t.Fatal(err)
	}
	var window time.Time
	if err := db.QueryRowContext(ctx, `SELECT network_until FROM banned_devices WHERE banned_user_id = ? LIMIT 1`, troll).Scan(&window); err != nil {
		t.Fatal(err)
	}
	if week := start.Add(NetworkMatchFor).Truncate(time.Second); window.Before(week) || window.After(week.Add(time.Minute)) {
		t.Fatalf("a similar device matches until %v, want %v from the ban", window, NetworkMatchFor)
	}
	if got := matchKind(t, r, 0, browserB, phone, home); got != KindPrint {
		t.Fatalf("in the first week a similar device at home matched %q, want %q", got, KindPrint)
	}

	// Eight days into the ban.
	if _, err := db.ExecContext(ctx, `UPDATE banned_devices SET network_until = ? WHERE banned_user_id = ?`, database.Time(start.Add(-time.Hour)), troll); err != nil {
		t.Fatal(err)
	}
	if got := matchKind(t, r, 0, browserB, phone, home); got != "" {
		t.Errorf("after the first week a similar device at home matched %q, want nothing", got)
	}
	if got := matchKind(t, r, 0, browserA, laptop, home); got != KindID {
		t.Errorf("the same browser matched %q, want %q for the whole ban", got, KindID)
	}
}

// A short ban ends its network time with it, and an automatic ban on a
// similar device gets none: it matched the very network and device whose
// time already runs, so its own would only stretch that time.
func TestNetworkTimeNeverOutlivesTheBanOrStretchesIt(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll, twin := dbtest.Guest(t, db, "troll", time.Hour), dbtest.Guest(t, db, "twin", time.Hour)
	home := testHash("ip:home")
	for _, u := range []uint64{troll, twin} {
		if err := r.Seen(ctx, u, ParseSignals(testHash, "", phone)); err != nil {
			t.Fatal(err)
		}
	}
	short := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	if err := r.Ban(ctx, troll, "troll", home, short, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.Ban(ctx, twin, "twin", home, short, troll); err != nil {
		t.Fatal(err)
	}
	windows := map[uint64]sql.NullTime{}
	for _, u := range []uint64{troll, twin} {
		var w sql.NullTime
		if err := db.QueryRowContext(ctx, `SELECT network_until FROM banned_devices WHERE banned_user_id = ?`, u).Scan(&w); err != nil {
			t.Fatal(err)
		}
		windows[u] = w
	}
	if w := windows[troll]; !w.Valid || !w.Time.Equal(short) {
		t.Errorf("a 2-hour ban's network time ends %v, want with the ban, %v", w, short)
	}
	if w := windows[twin]; w.Valid {
		t.Errorf("an automatic ban on a similar device has network time to %v, want none", w.Time)
	}
}

// A moderator who unbans an account has looked and let it stay, so a
// similar device never bans it on arrival again. The same browser still
// does, and nobody else is cleared (review note 31).
func TestUnbanStopsASimilarDeviceMatch(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll, twin, other := dbtest.Guest(t, db, "troll", time.Hour), dbtest.Guest(t, db, "twin", time.Hour), dbtest.Guest(t, db, "other", time.Hour)
	home := testHash("ip:home")
	if err := r.Seen(ctx, troll, ParseSignals(testHash, browserA, phone)); err != nil {
		t.Fatal(err)
	}
	if err := r.Ban(ctx, troll, "troll", home, time.Now().Add(30*24*time.Hour), 0); err != nil {
		t.Fatal(err)
	}
	if err := r.Seen(ctx, twin, ParseSignals(testHash, browserB, phone)); err != nil {
		t.Fatal(err)
	}
	if err := r.Ban(ctx, twin, "twin", home, time.Now().Add(7*24*time.Hour), troll); err != nil { // the automatic ban
		t.Fatal(err)
	}
	if err := r.Unban(ctx, twin); err != nil { // a moderator lets twin stay
		t.Fatal(err)
	}
	if got := matchKind(t, r, twin, browserB, phone, home); got != "" {
		t.Errorf("after the unban twin's similar device matched %q, want nothing", got)
	}
	if got := matchKind(t, r, twin, browserA, phone, home); got != KindID {
		t.Errorf("twin on the banned browser matched %q, want %q", got, KindID)
	}
	if got := matchKind(t, r, other, browserB, phone, home); got != KindPrint {
		t.Errorf("someone else's similar device matched %q, want %q", got, KindPrint)
	}
	if err := r.Unban(ctx, twin); err != nil {
		t.Fatalf("a second unban: %v", err)
	}
}
