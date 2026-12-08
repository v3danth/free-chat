package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

// fakeAccounts switches accounts off and on in the in-memory users, as
// janitor.Accounts does in the database, and remembers whose.
type fakeAccounts struct {
	users    *usertest.Memory
	deleted  []uint64
	restored []uint64
}

func (f *fakeAccounts) Delete(_ context.Context, id uint64) error {
	f.deleted = append(f.deleted, id)
	now := time.Now()
	return f.users.SetDeleted(id, &now)
}

func (f *fakeAccounts) Restore(_ context.Context, id uint64) error {
	f.restored = append(f.restored, id)
	return f.users.SetDeleted(id, nil)
}

// accountServer serves the account calls over a fresh service.
type accountServer struct {
	t        *testing.T
	svc      *auth.Service
	users    *usertest.Memory
	accounts *fakeAccounts
	mux      *http.ServeMux
}

func newAccountServer(t *testing.T) *accountServer {
	svc, users, _ := newService()
	accounts := &fakeAccounts{users: users}
	svc.Accounts = accounts
	mux := http.NewServeMux()
	auth.Routes(mux, svc, httpx.NewIPResolver(false, nil))
	auth.AccountRoutes(mux, svc, httpx.NewIPResolver(false, nil))
	return &accountServer{t: t, svc: svc, users: users, accounts: accounts, mux: mux}
}

// send sends body to method path as the holder of token and returns the
// whole answer, headers included.
func (a *accountServer) send(method, path, token, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.RemoteAddr = "203.0.113.9:5555"
	a.mux.ServeHTTP(rec, req)
	return rec
}

// call is send, with the answer decoded into a map (nil for an empty
// answer).
func (a *accountServer) call(method, path, token, body string) (int, map[string]any) {
	a.t.Helper()
	rec := a.send(method, path, token, body)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			a.t.Fatalf("%s %s: %v in %s", method, path, err, rec.Body)
		}
	}
	return rec.Code, out
}

func (a *accountServer) guest(name string) auth.Session {
	a.t.Helper()
	s, err := a.svc.CreateGuest(context.Background(), auth.GuestSignup{Profile: profile(name), Origin: home, Entry: agreed})
	if err != nil {
		a.t.Fatal(err)
	}
	return s
}

func (a *accountServer) member(name, email string) auth.Session {
	a.t.Helper()
	ctx := context.Background()
	if _, err := a.svc.Register(ctx, auth.Registration{Profile: profile(name), Email: email, Password: "hunter22!", Origin: home, Entry: agreed}); err != nil {
		a.t.Fatal(err)
	}
	s, err := a.svc.Login(ctx, auth.Credentials{Email: email, Password: "hunter22!", Origin: home, AcceptTerms: true})
	if err != nil {
		a.t.Fatal(err)
	}
	return s
}

// A guest who signs up keeps their id, name and card, and their token
// still works; they can sign in with the new email after.
func TestUpgradeKeepsTheGuest(t *testing.T) {
	a := newAccountServer(t)
	g := a.guest("ravi")
	code, self := a.call(http.MethodPost, "/auth/upgrade", g.Token, `{"email":" Ravi@Example.com ","password":"hunter22!"}`)
	if code != http.StatusOK || self["id"] != float64(g.User.ID) || self["kind"] != "member" || self["name"] != "ravi" || self["email"] != "ravi@example.com" {
		t.Fatalf("upgrade = %d %v", code, self)
	}
	ctx := context.Background()
	if u, err := a.svc.Resume(ctx, g.Token, home); err != nil || u.Kind != user.KindMember {
		t.Fatalf("the guest token after upgrade: %+v, %v", u, err)
	}
	if s, err := a.svc.Login(ctx, auth.Credentials{Email: "ravi@example.com", Password: "hunter22!", Origin: home, AcceptTerms: true}); err != nil || s.User.ID != g.User.ID {
		t.Fatalf("login after upgrade: %+v, %v", s.User, err)
	}
	if code, _ := a.call(http.MethodPost, "/auth/upgrade", g.Token, `{"email":"other@example.com","password":"hunter22!"}`); code != http.StatusConflict {
		t.Fatalf("upgrading a member = %d, want 409", code)
	}
}

func TestUpgradeRefusals(t *testing.T) {
	a := newAccountServer(t)
	a.member("asha", "asha@example.com")
	g := a.guest("kit")
	for _, tc := range []struct {
		body string
		code int
		msg  string
	}{
		{`{"email":"asha@example.com","password":"hunter22!"}`, http.StatusConflict, user.ErrEmailTaken.Msg},
		{`{"email":"not an email","password":"hunter22!"}`, http.StatusBadRequest, ""},
		{`{"email":"kit@example.com","password":"short"}`, http.StatusBadRequest, ""},
	} {
		code, out := a.call(http.MethodPost, "/auth/upgrade", g.Token, tc.body)
		if code != tc.code || (tc.msg != "" && out["error"] != tc.msg) {
			t.Errorf("%s: %d %v, want %d %q", tc.body, code, out, tc.code, tc.msg)
		}
	}
}

// A guest who took a member's name while that member was away, before
// members' names were kept for them, cannot make it theirs for good.
func TestUpgradeRefusesAMembersName(t *testing.T) {
	a := newAccountServer(t)
	a.member("asha", "asha@example.com")
	_, token := guestBehindTheServicesBack(t, a.users, "Asha")
	if code, out := a.call(http.MethodPost, "/auth/upgrade", token, `{"email":"g@example.com","password":"hunter22!"}`); code != http.StatusConflict || out["error"] != user.ErrNameTaken.Msg {
		t.Fatalf("upgrade with a member's name = %d %v", code, out)
	}
}

// A new password needs the old one, ends every session, and hands back a
// fresh token.
func TestChangePassword(t *testing.T) {
	a := newAccountServer(t)
	m := a.member("asha", "asha@example.com")
	if code, out := a.call(http.MethodPost, "/me/password", m.Token, `{"old_password":"wrong-one","new_password":"newpass99"}`); code != http.StatusForbidden {
		t.Fatalf("wrong old password = %d %v, want 403", code, out)
	}
	if code, _ := a.call(http.MethodPost, "/me/password", m.Token, `{"old_password":"hunter22!","new_password":"short"}`); code != http.StatusBadRequest {
		t.Fatalf("a short new password = %d, want 400", code)
	}
	code, out := a.call(http.MethodPost, "/me/password", m.Token, `{"old_password":"hunter22!","new_password":"newpass99"}`)
	if code != http.StatusOK || out["token"] == "" || out["user"].(map[string]any)["id"] != float64(m.User.ID) {
		t.Fatalf("change = %d %v", code, out)
	}
	ctx := context.Background()
	if _, err := a.svc.Resume(ctx, m.Token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("old token after a password change: %v, want session ended", err)
	}
	if _, err := a.svc.Resume(ctx, out["token"].(string), home); err != nil {
		t.Fatalf("new token: %v", err)
	}
	if _, err := a.svc.Login(ctx, auth.Credentials{Email: "asha@example.com", Password: "newpass99", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("login with the new password: %v", err)
	}
	g := a.guest("kit")
	if code, _ := a.call(http.MethodPost, "/me/password", g.Token, `{"old_password":"x","new_password":"newpass99"}`); code != http.StatusForbidden {
		t.Fatalf("a guest changing a password = %d, want 403", code)
	}
}

// Deleting needs the account's own name typed (case does not matter), and
// ends the session. Like Leave, it empties the browser's cache, which
// keeps a face, named in its address, for everyone the person saw; but
// only once the account is switched off, since after a refusal they are
// still signed in.
func TestDeleteAccount(t *testing.T) {
	a := newAccountServer(t)
	g := a.guest("Ravi")
	rec := a.send(http.MethodDelete, "/me", g.Token, `{"name":"rav"}`)
	if rec.Code != http.StatusBadRequest || len(a.accounts.deleted) != 0 {
		t.Fatalf("a wrong name = %d, deleted %v", rec.Code, a.accounts.deleted)
	}
	if csd := rec.Result().Header.Get("Clear-Site-Data"); csd != "" {
		t.Errorf("a refused delete: Clear-Site-Data = %q, want none: they are still signed in", csd)
	}
	rec = a.send(http.MethodDelete, "/me", g.Token, `{"name":"rAVI"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if csd := rec.Result().Header.Get("Clear-Site-Data"); csd != `"cache"` {
		t.Errorf(`Clear-Site-Data = %q, want "cache"`, csd)
	}
	if !slices.Equal(a.accounts.deleted, []uint64{g.User.ID}) {
		t.Fatalf("deleted %v", a.accounts.deleted)
	}
	if _, err := a.svc.Resume(context.Background(), g.Token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("token after delete: %v", err)
	}
}

// A password change can pass its bearer check just before the owner
// deletes the account on another device, and finish after the delete.
// It must not leave the switched-off account a session that works: the
// change is refused and the old password stays, and even a token signed
// at the account's version after the delete gets nobody in.
func TestPasswordChangeFinishingAfterDeleteStaysOff(t *testing.T) {
	a := newAccountServer(t)
	m := a.member("asha", "asha@example.com")
	checked := auth.IdentityOf(m.User) // the bearer check, before the delete
	if code, _ := a.call(http.MethodDelete, "/me", m.Token, `{"name":"asha"}`); code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	ctx := context.Background()
	s, err := a.svc.ChangePassword(ctx, checked, auth.PasswordChange{Old: "hunter22!", New: "newpass99"})
	if err == nil {
		_, resumed := a.svc.Resume(ctx, s.Token, home)
		t.Fatalf("a password change after the delete went through, and its token resumes with %v", resumed)
	}
	_, err = a.svc.Login(ctx, auth.Credentials{Email: "asha@example.com", Password: "hunter22!", Origin: home, AcceptTerms: true})
	if e, ok := apperr.As(err); !ok || e.Code != "account_deleted" {
		t.Fatalf("signing in with the old password: %v, want account_deleted", err)
	}
	stored, err := a.users.GetByID(ctx, m.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.NewTokens(secret).Issue(stored)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.Resume(ctx, token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("a token at the deleted account's version: %v, want session ended", err)
	}
}

// Save my card can finish after its guest card was deleted the same way.
// It must change nothing: a deleted guest that became a member would
// have a password that brings it back, and would escape the guest sweep.
func TestSaveMyCardFinishingAfterDeleteChangesNothing(t *testing.T) {
	a := newAccountServer(t)
	g := a.guest("kit")
	checked := auth.IdentityOf(g.User)
	if code, _ := a.call(http.MethodDelete, "/me", g.Token, `{"name":"kit"}`); code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	ctx := context.Background()
	if _, err := a.svc.Upgrade(ctx, checked, auth.Upgrade{Email: "kit@example.com", Password: "hunter22!"}, home); err == nil {
		t.Fatal("Save my card after the delete went through")
	}
	if stored, err := a.users.GetByID(ctx, g.User.ID); err != nil || stored.Kind != user.KindGuest || stored.Email != nil {
		t.Fatalf("the deleted guest after Save my card: %+v, %v; want a guest with no email", stored, err)
	}
}

// A deleted account is kept for its owner, so its name and email stay
// taken; a new account or a saved card with that email is told the
// account was deleted and that signing in brings it back.
func TestDeletedAccountKeepsItsNameAndEmail(t *testing.T) {
	a := newAccountServer(t)
	m := a.member("asha", "asha@example.com")
	if code, _ := a.call(http.MethodDelete, "/me", m.Token, `{"name":"asha"}`); code != http.StatusNoContent {
		t.Fatalf("a member deleting = %d", code)
	}
	g := a.guest("kit")
	code, out := a.call(http.MethodPost, "/auth/upgrade", g.Token, `{"email":"ASHA@example.com","password":"hunter22!"}`)
	if code != http.StatusConflict || out["error"] != auth.ErrEmailDeleted.Msg {
		t.Fatalf("saving a card with the deleted account's email = %d %v", code, out)
	}
	register := func(name, email, ip string) error {
		_, err := a.svc.Register(context.Background(), auth.Registration{Profile: profile(name), Email: email, Password: "hunter22!", Origin: auth.Origin{IP: ip}, Entry: agreed})
		return err
	}
	if err := register("asha_two", "asha@example.com", "198.51.100.1"); !errors.Is(err, auth.ErrEmailDeleted) {
		t.Fatalf("a new account with the deleted account's email: %v, want ErrEmailDeleted", err)
	}
	if err := register("Asha", "new@example.com", "198.51.100.2"); !errors.Is(err, user.ErrNameTaken) {
		t.Fatalf("a new account with the deleted account's name: %v, want ErrNameTaken", err)
	}
}

// Signing in to a deleted account says when it was deleted, only after
// the right password, so a stranger learns nothing; it brings the account
// back only when asked (Keep my account), and then it is as it was.
func TestSignInBringsADeletedAccountBack(t *testing.T) {
	a := newAccountServer(t)
	m := a.member("asha", "asha@example.com")
	if code, _ := a.call(http.MethodDelete, "/me", m.Token, `{"name":"asha"}`); code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	ctx := context.Background()
	wrong := auth.Credentials{Email: "asha@example.com", Password: "not-hers-at-all", Origin: home, AcceptTerms: true, Restore: true}
	if _, err := a.svc.Login(ctx, wrong); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("a wrong password for a deleted account: %v, want invalid credentials", err)
	}
	stored, err := a.users.GetByID(ctx, m.User.ID)
	if err != nil || !stored.IsDeleted() {
		t.Fatalf("stored = %+v, %v", stored, err)
	}

	code, out := a.call(http.MethodPost, "/auth/login", "", `{"email":"asha@example.com","password":"hunter22!","accept_terms":true}`)
	atText, _ := out["at"].(string)
	at, _ := time.Parse(time.RFC3339Nano, atText)
	if code != http.StatusForbidden || out["code"] != "account_deleted" || !at.Equal(*stored.DeletedAt) {
		t.Fatalf("sign-in to a deleted account = %d %v; want account_deleted at %v", code, out, stored.DeletedAt)
	}
	if len(a.accounts.restored) != 0 {
		t.Fatalf("restored %v without being asked", a.accounts.restored)
	}

	code, out = a.call(http.MethodPost, "/auth/login", "", `{"email":"asha@example.com","password":"hunter22!","accept_terms":true,"restore":true}`)
	if code != http.StatusOK || out["user"].(map[string]any)["id"] != float64(m.User.ID) {
		t.Fatalf("Keep my account = %d %v", code, out)
	}
	if !slices.Equal(a.accounts.restored, []uint64{m.User.ID}) {
		t.Fatalf("restored %v, want %d", a.accounts.restored, m.User.ID)
	}
	if _, err := a.svc.Resume(ctx, out["token"].(string), home); err != nil {
		t.Fatalf("the new session: %v", err)
	}
	if _, err := a.svc.Login(ctx, auth.Credentials{Email: "asha@example.com", Password: "hunter22!", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("a plain sign-in once it is back: %v", err)
	}
}

// Once DELETED_ACCOUNT_DAYS is set, the janitor erases a deleted account
// that long after the delete, and Keep my account stops working. The
// sign-in card must say when, or the page promises a way back the server
// does not keep (web-client F6). At 0 the account waits for good, and the
// answer names no date.
func TestDeletedSignInSaysWhenTheAccountIsErased(t *testing.T) {
	for _, keep := range []time.Duration{0, 28 * 24 * time.Hour} {
		a := newAccountServer(t)
		a.svc.KeepDeleted = keep
		m := a.member("asha", "asha@example.com")
		if code, _ := a.call(http.MethodDelete, "/me", m.Token, `{"name":"asha"}`); code != http.StatusNoContent {
			t.Fatalf("delete = %d", code)
		}
		stored, err := a.users.GetByID(context.Background(), m.User.ID)
		if err != nil {
			t.Fatal(err)
		}
		code, out := a.call(http.MethodPost, "/auth/login", "", `{"email":"asha@example.com","password":"hunter22!","accept_terms":true}`)
		if code != http.StatusForbidden || out["code"] != "account_deleted" {
			t.Fatalf("keep %v: sign-in to a deleted account = %d %v", keep, code, out)
		}
		eraseText, named := out["erase_at"].(string)
		if keep == 0 {
			if named {
				t.Fatalf("erase_at %q while DELETED_ACCOUNT_DAYS is 0, which never erases", eraseText)
			}
			continue
		}
		eraseAt, _ := time.Parse(time.RFC3339Nano, eraseText)
		if want := stored.DeletedAt.Add(keep); !eraseAt.Equal(want) {
			t.Fatalf("keep %v: erase_at = %q, want %v (%v)", keep, eraseText, want, out)
		}
	}
}

// Sign-in asks for a code only once two-step is on, and staff the admin
// makes start without it. So a deleted moderator without it comes back
// with the password alone, and their staff tools stay locked until it is
// on (STAFF_TWO_STEP), as docs/account-deletion.md says (tests-docs TD-5).
func TestDeletedStaffWithoutTwoStepComeBackWithThePasswordAlone(t *testing.T) {
	ctx := context.Background()
	svc, users := newGuardedService(auth.Guards{TwoStep: fakeTwoStep{on: map[uint64]bool{}}, StaffTwoStep: true})
	accounts := &fakeAccounts{users: users}
	svc.Accounts = accounts
	mod, err := svc.CreateStaff(ctx, auth.Registration{Profile: profile("mod_sam"), Email: "sam@example.com", Password: "a-good-password"}, user.RoleModerator)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAccount(ctx, auth.IdentityOf(mod), "mod_sam"); err != nil {
		t.Fatal(err)
	}
	back, err := svc.Login(ctx, auth.Credentials{Email: "sam@example.com", Password: "a-good-password", Origin: home, AcceptTerms: true, Restore: true})
	if err != nil || !slices.Equal(accounts.restored, []uint64{mod.ID}) || back.User.Role != user.RoleModerator {
		t.Fatalf("the password alone: %v, restored %v, role %q; want the moderator back", err, accounts.restored, back.User.Role)
	}
	if ready, err := svc.IsStaffReady(ctx, back.User); err != nil || ready {
		t.Fatalf("staff tools ready = %v, %v before two-step is on", ready, err)
	}
}

// A deleted account comes back only past every check a sign-in makes:
// staff with two-step on give their code first, and a ban still refuses.
func TestDeletedAccountComesBackOnlyPastEveryCheck(t *testing.T) {
	ctx := context.Background()
	steps := fakeTwoStep{on: map[uint64]bool{}}
	svc, users := newGuardedService(auth.Guards{TwoStep: steps})
	accounts := &fakeAccounts{users: users}
	svc.Accounts = accounts
	mod, err := svc.CreateStaff(ctx, auth.Registration{Profile: profile("mod_sam"), Email: "sam@example.com", Password: "a-good-password"}, user.RoleModerator)
	if err != nil {
		t.Fatal(err)
	}
	steps.on[mod.ID] = true
	if err := svc.DeleteAccount(ctx, auth.IdentityOf(mod), "mod_sam"); err != nil {
		t.Fatal(err)
	}
	creds := auth.Credentials{Email: "sam@example.com", Password: "a-good-password", Origin: home, AcceptTerms: true, Restore: true}
	if _, err := svc.Login(ctx, creds); !errors.Is(err, auth.ErrCodeNeeded) {
		t.Fatalf("no code: %v, want ErrCodeNeeded before anything about the account", err)
	}
	creds.Code = "222222"
	if _, err := svc.Login(ctx, creds); err == nil {
		t.Fatal("a wrong code brought the account back")
	}
	if len(accounts.restored) != 0 {
		t.Fatalf("restored %v before the code was right", accounts.restored)
	}
	creds.Code = "111111"
	if _, err := svc.Login(ctx, creds); err != nil || !slices.Equal(accounts.restored, []uint64{mod.ID}) {
		t.Fatalf("the right code: %v, restored %v", err, accounts.restored)
	}

	m, err := svc.Register(ctx, auth.Registration{Profile: profile("kit"), Email: "kit@example.com", Password: "hunter22!", Origin: home, Entry: agreed})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAccount(ctx, auth.IdentityOf(m), "kit"); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour)
	if err := users.SetBan(ctx, m.ID, &until); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Login(ctx, auth.Credentials{Email: "kit@example.com", Password: "hunter22!", Origin: home, AcceptTerms: true, Restore: true})
	if !errors.Is(err, auth.ErrBanned) || len(accounts.restored) != 1 {
		t.Fatalf("a banned deleted account: %v, restored %v; want banned, not brought back", err, accounts.restored)
	}
	if e, ok := apperr.As(err); !ok || e.Code == "account_deleted" {
		t.Fatalf("a banned account must not learn it was deleted first: %v", err)
	}
}

// A password check after sign-in, for a new password, counts against the
// same per-email limit as sign-in, whatever case the email was typed in
// at sign-up: two limits would give a guesser twice the tries (finding
// F108).
func TestPasswordTriesShareTheSignInLimit(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("asha"), Email: "Asha@Example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	u, err := svc.Register(ctx, reg)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		_, err := svc.Login(ctx, auth.Credentials{Email: "asha@example.com", Password: "wrong-one", Origin: home, AcceptTerms: true})
		if errors.Is(err, auth.ErrTooManyLogins) {
			break
		}
		if i == 20 {
			t.Fatalf("sign-in never limited: %v", err)
		}
	}
	id := auth.Identity{UserID: u.ID, Kind: user.KindMember, Name: "asha"}
	if _, err := svc.ChangePassword(ctx, id, auth.PasswordChange{Old: "hunter22!", New: "another-one1"}); !errors.Is(err, auth.ErrTooManyLogins) {
		t.Fatalf("a new password once sign-in is limited: %v, want ErrTooManyLogins", err)
	}
}
