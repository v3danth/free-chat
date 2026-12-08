package moderation

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/filter"
)

// recordingDriver is a database/sql driver that accepts every statement
// and keeps the arguments, so a test can check what the repository sends.
type recordingDriver struct {
	mu   sync.Mutex
	args [][]driver.Value
}

func (d *recordingDriver) Open(string) (driver.Conn, error) { return recordingConn{d}, nil }

type recordingConn struct{ d *recordingDriver }

func (c recordingConn) Prepare(string) (driver.Stmt, error) { return recordingStmt(c), nil }
func (recordingConn) Close() error                          { return nil }
func (recordingConn) Begin() (driver.Tx, error)             { return nil, errors.New("no transactions") }

type recordingStmt struct{ d *recordingDriver }

func (recordingStmt) Close() error  { return nil }
func (recordingStmt) NumInput() int { return -1 }
func (s recordingStmt) Exec(args []driver.Value) (driver.Result, error) {
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	s.d.args = append(s.d.args, args)
	return driver.RowsAffected(1), nil
}
func (recordingStmt) Query([]driver.Value) (driver.Rows, error) { return nil, errors.New("no queries") }

var reportDriver = &recordingDriver{}

func init() { sql.Register("moderation-recording", reportDriver) }

// Evidence must go to the database as text: stored as bytes it would be a
// BLOB, not JSON text, and reading reports back as JSON would fail.
func TestCreateReportSendsEvidenceAsText(t *testing.T) {
	db, err := sql.Open("moderation-recording", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reporter, target := uint64(1), uint64(2)
	evidence := json.RawMessage(`{"user":{"id":2}}`)
	err = NewRepository(db).CreateReport(context.Background(), Report{
		ReporterID: &reporter, TargetType: TargetUser, TargetID: 2, TargetUserID: &target,
		Reason: "spam", Evidence: evidence,
	})
	if err != nil {
		t.Fatal(err)
	}
	reportDriver.mu.Lock()
	defer reportDriver.mu.Unlock()
	args := reportDriver.args[len(reportDriver.args)-1]
	if got, ok := args[len(args)-1].(string); !ok || got != string(evidence) {
		t.Fatalf("evidence sent as %T %v, want the JSON text", args[len(args)-1], args[len(args)-1])
	}
}

// TestRepositorySQL covers the statements with subtle rules: the
// IP-ban upsert keeps the later end, trusted reports skip new guests, words
// are unique ignoring case, and resolving a target closes its reports once.
func TestRepositorySQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)

	ip := []byte("0123456789abcdef0123456789abcdef")
	later := time.Now().Add(2 * time.Hour)
	if err := r.BanIP(ctx, ip, later, "spam", 0); err != nil {
		t.Fatal(err)
	}
	if err := r.BanIP(ctx, ip, time.Now().Add(time.Hour), "again", 0); err != nil {
		t.Fatal(err)
	}
	bans, err := r.activeIPBans(ctx)
	if err != nil || len(bans) != 1 || !bans[string(ip)].Equal(later.Truncate(time.Second)) {
		t.Fatalf("bans = %v, %v; a shorter ban must not cut a longer one", bans, err)
	}
	if banned, err := r.IsIPBanned(ctx, ip); err != nil || !banned {
		t.Fatalf("IsIPBanned = %v, %v", banned, err)
	}

	if err := r.AddWord(ctx, "scam", filter.Block, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.AddWord(ctx, "SCAM", filter.Mask, 0); !errors.Is(err, ErrWordExists) {
		t.Fatalf("same word in capitals: %v", err)
	}

	old, fresh, target := dbtest.Guest(t, db, "old", 2*time.Hour), dbtest.Guest(t, db, "fresh", time.Minute), dbtest.Guest(t, db, "troll", time.Hour)
	for _, from := range []uint64{old, fresh} {
		rep := Report{ReporterID: &from, TargetType: TargetUser, TargetID: target, TargetUserID: &target, Reason: Reason("spam"), Evidence: []byte(`{}`)}
		if err := r.CreateReport(ctx, rep); err != nil {
			t.Fatal(err)
		}
		if err := r.CreateReport(ctx, rep); !errors.Is(err, ErrAlreadyReported) {
			t.Fatalf("second report: %v", err)
		}
	}
	if n, err := r.CountTrustedOpen(ctx, TargetUser, target, time.Hour); err != nil || n != 1 {
		t.Fatalf("CountTrustedOpen = %d, %v; the guest made a minute ago is not trusted yet", n, err)
	}
	reporters, err := r.ResolveTarget(ctx, TargetUser, target, StatusActioned, 0)
	if err != nil || len(reporters) != 2 {
		t.Fatalf("ResolveTarget = %v, %v", reporters, err)
	}
	if again, _ := r.ResolveTarget(ctx, TargetUser, target, StatusActioned, 0); len(again) != 0 {
		t.Fatalf("resolved twice: %v", again)
	}
	if done, err := r.WasActioned(ctx, TargetUser, target); err != nil || !done {
		t.Fatalf("WasActioned = %v, %v", done, err)
	}
	list, err := r.ListReports(ctx, StatusActioned, 10)
	if err != nil || len(list) != 2 || list[0].HandledAt == nil {
		t.Fatalf("ListReports = %+v, %v", list, err)
	}
}

// GetReport carries who reported, so a dismissal can count against a
// reporter whose reports keep being dismissed (karma.ReportDropped).
func TestGetReportKeepsTheReporter(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	reporter, target := dbtest.Guest(t, db, "kim", time.Hour), dbtest.Guest(t, db, "eve", time.Hour)
	if err := r.CreateReport(ctx, Report{ReporterID: &reporter, TargetType: TargetUser, TargetID: target, TargetUserID: &target, Reason: Reason("spam"), Evidence: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	var id uint64
	if err := db.QueryRow(`SELECT id FROM reports WHERE reporter_id = ?`, reporter).Scan(&id); err != nil {
		t.Fatal(err)
	}
	rep, err := r.GetReport(ctx, id)
	if err != nil || rep.ReporterID == nil || *rep.ReporterID != reporter {
		t.Fatalf("GetReport = %+v, %v; want reporter %d", rep, err, reporter)
	}
}

// A report about someone who deleted their account says when, so the desk
// can say so and offer only a ban; once they bring it back, it does not.
func TestReportsSayWhenTheTargetDeletedTheirAccount(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	reporter, target := dbtest.Guest(t, db, "kim", time.Hour), dbtest.Guest(t, db, "eve", time.Hour)
	if err := r.CreateReport(ctx, Report{ReporterID: &reporter, TargetType: TargetUser, TargetID: target, TargetUserID: &target, Reason: Reason("spam"), Evidence: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	deletedAt := func() *time.Time {
		t.Helper()
		list, err := r.ListReports(ctx, StatusOpen, 10)
		if err != nil || len(list) != 1 {
			t.Fatalf("ListReports = %+v, %v", list, err)
		}
		return list[0].TargetDeletedAt
	}
	if at := deletedAt(); at != nil {
		t.Fatalf("an account in use: target_deleted_at = %v, want none", at)
	}
	when := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, `UPDATE users SET deleted_at = ? WHERE id = ?`, when.Format(time.DateTime), target); err != nil {
		t.Fatal(err)
	}
	if at := deletedAt(); at == nil || !at.Equal(when) {
		t.Fatalf("a deleted account: target_deleted_at = %v, want %v", at, when)
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET deleted_at = NULL WHERE id = ?`, target); err != nil {
		t.Fatal(err)
	}
	if at := deletedAt(); at != nil {
		t.Fatalf("an account brought back: target_deleted_at = %v, want none", at)
	}
}

// MediaReportsNeed names what an open report still needs: the image it
// names, the image of a message it names (read from the evidence, so it
// holds after the message is purged), the original behind a named
// blurred copy, and the copies of a named original. A closed report needs
// nothing. The list has no NULLs, so NOT IN works with it too.
func TestMediaReportsNeed(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	reporter, owner := dbtest.Guest(t, db, "kim", time.Hour), dbtest.Guest(t, db, "eve", time.Hour)
	image := func(source uint64) uint64 {
		t.Helper()
		var id uint64
		err := db.QueryRowContext(ctx, `
			INSERT INTO media (owner_id, source_id, file_key, sha256, width, height, bytes)
			VALUES (?, NULLIF(?, 0), lower(hex(randomblob(8))), x'00', 1, 1, 1) RETURNING id`, owner, source).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	report := func(target TargetType, id uint64, ev Evidence) {
		t.Helper()
		raw, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.CreateReport(ctx, Report{ReporterID: &reporter, TargetType: target, TargetID: id, TargetUserID: &owner,
			Reason: Reason("nudity"), Evidence: raw}); err != nil {
			t.Fatal(err)
		}
	}
	closed := func(id uint64, status Status) {
		t.Helper()
		report(TargetMedia, id, Evidence{Image: &EvidenceImage{ID: id}})
		if _, err := r.ResolveTarget(ctx, TargetMedia, id, status, 0); err != nil {
			t.Fatal(err)
		}
	}

	named := image(0)
	report(TargetMedia, named, Evidence{Image: &EvidenceImage{ID: named}})
	behindCopy := image(0)
	namedCopy := image(behindCopy)
	report(TargetMedia, namedCopy, Evidence{Image: &EvidenceImage{ID: namedCopy}})
	namedOriginal := image(0)
	copyOfNamed := image(namedOriginal)
	report(TargetMedia, namedOriginal, Evidence{Image: &EvidenceImage{ID: namedOriginal}})
	inMessage := image(0) // its message was purged; the evidence keeps the id
	report(TargetMessage, 41, Evidence{Message: &EvidenceMessage{ID: 41, MediaID: inMessage}})
	report(TargetMessage, 42, Evidence{Message: &EvidenceMessage{ID: 42, Body: "words only"}})
	report(TargetUser, owner, Evidence{User: &EvidenceUser{ID: owner, Name: "eve"}})
	dismissed, actioned, plain := image(0), image(0), image(0)
	closed(dismissed, StatusDismissed)
	closed(actioned, StatusActioned)

	needed, err := database.Collect[uint64](ctx, db, `SELECT id FROM media WHERE id IN (`+MediaReportsNeed+`) ORDER BY id`)
	if want := []uint64{named, behindCopy, namedCopy, namedOriginal, copyOfNamed, inMessage}; err != nil || !slices.Equal(needed, want) {
		t.Errorf("needed = %v, %v; want %v", needed, err, want)
	}
	free, err := database.Collect[uint64](ctx, db, `SELECT id FROM media WHERE id NOT IN (`+MediaReportsNeed+`) ORDER BY id`)
	if want := []uint64{dismissed, actioned, plain}; err != nil || !slices.Equal(free, want) {
		t.Errorf("not needed = %v, %v; want %v", free, err, want)
	}
}

// MediaReportsNeed runs under the write lock, in the retention job and in
// every account delete (internal/janitor). Reports are never deleted, so
// it must look up only the open ones, through their own index: reading
// every report of a type took the job's pick from 12 ms to 21 ms with
// 200,000 closed reports (docs/perf/README.md).
func TestMediaReportsNeedReadsOnlyOpenReports(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	rows, err := db.QueryContext(ctx, `EXPLAIN QUERY PLAN SELECT id FROM media WHERE id IN (`+MediaReportsNeed+`)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	lookups := 0
	for rows.Next() {
		var id, parent, unused int
		var step string
		if err := rows.Scan(&id, &parent, &unused, &step); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, step)
		if words := strings.Fields(step); len(words) > 1 && words[1] == "reports" {
			lookups++
			if !strings.Contains(step, "idx_reports_open") {
				t.Errorf("reads reports without the open reports index: %s", step)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if lookups != 2 {
		t.Errorf("%d lookups in reports, want 2 (media and message reports); plan:\n%s", lookups, strings.Join(plan, "\n"))
	}
}

// The erase keeps a banned email's hash until its ban ends (internal
// janitor); sign-up asks this lookup, so only a hash whose ban still runs
// may refuse it (finding F104).
func TestIsEmailBannedOnlyWhileTheBanRuns(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	for _, row := range []struct {
		hash  string
		until time.Time
	}{
		{"running", time.Now().Add(time.Hour)},
		{"ended", time.Now().Add(-time.Minute)},
	} {
		if _, err := db.ExecContext(ctx, `INSERT INTO banned_emails (email_hash, expires_at) VALUES (?, ?)`, []byte(row.hash), database.Time(row.until)); err != nil {
			t.Fatal(err)
		}
	}
	for hash, want := range map[string]bool{"running": true, "ended": false, "unknown": false} {
		got, err := r.IsEmailBanned(ctx, []byte(hash))
		if err != nil || got != want {
			t.Errorf("IsEmailBanned(%s) = %v, %v; want %v", hash, got, err, want)
		}
	}
}
