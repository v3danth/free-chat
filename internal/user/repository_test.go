package user

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

func member(name, email string) User {
	hash := "x"
	return User{Kind: KindMember, Role: RoleUser, Email: &email, PasswordHash: &hash,
		Profile: Profile{Name: name, Gender: GenderOther, Age: 30}}
}

func guest(name string) User {
	return User{Kind: KindGuest, Role: RoleUser, Profile: Profile{Name: name, Gender: GenderMale, Age: 20}}
}

// TestNamesAndEmailsMatchLikeTheHub checks that member names and emails
// are unique ignoring case (and names ignoring accents), as the hub
// compares them, while guests may share a name.
func TestNamesAndEmailsMatchLikeTheHub(t *testing.T) {
	ctx := context.Background()
	r := NewRepository(dbtest.Open(t))

	asha, err := r.Create(ctx, member("Séc", "sec@example.com"))
	if err != nil || asha.ID == 0 || asha.Profile.Tags == nil || asha.CreatedAt.IsZero() {
		t.Fatalf("Create = %+v, %v", asha, err)
	}
	if _, err := r.Create(ctx, member("sec", "other@example.com")); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("a member name that differs only by case and accent: %v, want ErrNameTaken", err)
	}
	if _, err := r.Create(ctx, member("Someone", "SEC@Example.com")); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("the same email in other case: %v, want ErrEmailTaken", err)
	}
	if got, err := r.GetByEmail(ctx, "SEC@EXAMPLE.COM"); err != nil || got.ID != asha.ID {
		t.Fatalf("GetByEmail ignoring case = %+v, %v", got, err)
	}

	g1, err := r.Create(ctx, guest("Ravi"))
	if err != nil {
		t.Fatal(err)
	}
	g2, err := r.Create(ctx, guest("ravi"))
	if err != nil {
		t.Fatalf("two guests may share a name: %v", err)
	}
	if claimed, err := r.IsGuestNameClaimedSince(ctx, "RAVI", g1.ID); err != nil || !claimed {
		t.Fatalf("IsGuestNameClaimedSince = %v, %v", claimed, err)
	}
	if revoked, err := r.RevokeGuestsNamed(ctx, "Rávi", g2.ID); err != nil || !slices.Equal(revoked, []uint64{g1.ID}) {
		t.Fatalf("RevokeGuestsNamed = %v, %v; want the older guest, so the caller can send them off", revoked, err)
	}
	old, _ := r.GetByID(ctx, g1.ID)
	kept, _ := r.GetByID(ctx, g2.ID)
	if old.TokenVersion != 1 || kept.TokenVersion != 0 {
		t.Fatalf("token versions old=%d kept=%d; only the older guest loses the name", old.TokenVersion, kept.TokenVersion)
	}
}

// A member's name is theirs while the account exists, deleted or not, so
// no guest can join as them (review note 65). Names match as the hub
// matches them; a guest's name belongs to no one.
func TestIsMemberName(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	asha, err := r.Create(ctx, member("Asha", "asha@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Create(ctx, guest("Ravi")); err != nil {
		t.Fatal(err)
	}
	check := func(name string, want bool) {
		t.Helper()
		if owned, err := r.IsMemberName(ctx, name); err != nil || owned != want {
			t.Fatalf("IsMemberName(%q) = %v, %v; want %v", name, owned, err, want)
		}
	}
	check("\u00c1SHA", true)
	check("Ravi", false)
	check("Nobody", false)
	if _, err := db.ExecContext(ctx, `UPDATE users SET deleted_at = CURRENT_TIMESTAMP WHERE id = ?`, asha.ID); err != nil {
		t.Fatal(err)
	}
	check("asha", true)
}

// TestBansAndMutesKeepTheirTime checks times round-trip as UTC whatever
// the machine's zone, and a ban revokes tokens while lifting it does not.
func TestBansAndMutesKeepTheirTime(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("IST", 5*3600+1800)
	t.Cleanup(func() { time.Local = old })
	ctx := context.Background()
	r := NewRepository(dbtest.Open(t))
	u, err := r.Create(ctx, guest("kit"))
	if err != nil {
		t.Fatal(err)
	}

	until := time.Now().Add(90 * time.Minute).Truncate(time.Second)
	if err := r.SetBan(ctx, u.ID, &until); err != nil {
		t.Fatal(err)
	}
	if err := r.SetMute(ctx, u.ID, &until); err != nil {
		t.Fatal(err)
	}
	got, _ := r.GetByID(ctx, u.ID)
	if got.BannedUntil == nil || !got.BannedUntil.Equal(until) || !got.MutedUntil.Equal(until) || got.TokenVersion != 1 {
		t.Fatalf("after ban: banned=%v muted=%v tokens=%d, want %v and 1", got.BannedUntil, got.MutedUntil, got.TokenVersion, until)
	}
	if !got.BannedAt(time.Now()) {
		t.Fatal("ban not running")
	}
	if err := r.SetBan(ctx, u.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.GetByID(ctx, u.ID); got.BannedUntil != nil || got.TokenVersion != 1 {
		t.Fatalf("after unban: %v, tokens %d", got.BannedUntil, got.TokenVersion)
	}
	if err := r.SetBan(ctx, 999, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ban a missing user: %v", err)
	}
	if err := r.TouchMany(ctx, []uint64{u.ID}); err != nil {
		t.Fatal(err)
	}
}

// A deleted account is kept: its row still reads (sign-in needs it to
// bring the account back), its name and email stay taken, and it leaves
// the staff list until its owner brings it back.
func TestDeletedAccountsStayButLeaveTheStaffList(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	mod, err := r.Create(ctx, member("mod_sam", "sam@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SetRole(ctx, mod.ID, RoleModerator); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, `UPDATE users SET deleted_at = ? WHERE id = ?`, when.Format(time.DateTime), mod.ID); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetByEmail(ctx, "sam@example.com")
	if err != nil || !got.IsDeleted() || !got.DeletedAt.Equal(when) {
		t.Fatalf("GetByEmail = %+v, %v; want the row, deleted at %v", got.DeletedAt, err, when)
	}
	if _, err := r.Create(ctx, member("mod_sam", "new@example.com")); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("a deleted member's name: %v, want ErrNameTaken", err)
	}
	if _, err := r.Create(ctx, member("someone", "sam@example.com")); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("a deleted member's email: %v, want ErrEmailTaken", err)
	}
	if staff, err := r.ListStaff(ctx); err != nil || len(staff) != 0 {
		t.Fatalf("ListStaff = %+v, %v; a deleted moderator is not staff anyone can turn to", staff, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET deleted_at = NULL WHERE id = ?`, mod.ID); err != nil {
		t.Fatal(err)
	}
	if staff, err := r.ListStaff(ctx); err != nil || len(staff) != 1 || staff[0].IsDeleted() {
		t.Fatalf("ListStaff after the account came back = %+v, %v", staff, err)
	}
}

// A new password or a saved card that reaches the database after the
// account was deleted changes nothing: either would hand the switched-off
// account a way back in other than Keep my account.
func TestDeletedAccountsTakeNoNewPasswordOrEmail(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	m, err := r.Create(ctx, member("asha", "asha@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	g, err := r.Create(ctx, guest("kit"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET deleted_at = CURRENT_TIMESTAMP WHERE id IN (?, ?)`, m.ID, g.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.SetPassword(ctx, m.ID, "new-hash"); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetPassword on a deleted member: %v, want ErrNotFound", err)
	}
	if err := r.UpgradeGuest(ctx, g.ID, "kit@example.com", "new-hash"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpgradeGuest on a deleted guest: %v, want ErrNotFound", err)
	}
	stored, err := r.GetByID(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if *stored.PasswordHash != "x" || stored.TokenVersion != 0 {
		t.Errorf("the deleted member after SetPassword: password %q, token version %d; want both unchanged", *stored.PasswordHash, stored.TokenVersion)
	}
	if stored, err = r.GetByID(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	if stored.Kind != KindGuest || stored.Email != nil {
		t.Errorf("the deleted guest after UpgradeGuest: kind %s, has an email %v; want a guest with none", stored.Kind, stored.Email != nil)
	}
}
