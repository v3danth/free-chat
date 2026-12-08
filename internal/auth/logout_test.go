package auth_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/httpx"
)

// Leave must end the session on the server too: a token copied from a
// shared computer would otherwise work for its whole 24 hours.
func TestLogoutRevokesEveryToken(t *testing.T) {
	svc, _, _ := newService()
	mux := http.NewServeMux()
	auth.Routes(mux, svc, httpx.NewIPResolver(false, nil))
	ctx := context.Background()
	s, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("ravi"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatal(err)
	}

	logout := func(token string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.RemoteAddr = "203.0.113.9:5555"
		mux.ServeHTTP(rec, req)
		return rec
	}
	rec := logout(s.Token)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d %s", rec.Code, rec.Body)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	// The browser's cache keeps a face, named in its address, for everyone
	// the person saw; Leave empties it, and only it.
	if csd := rec.Header().Get("Clear-Site-Data"); csd != `"cache"` {
		t.Errorf(`Clear-Site-Data = %q, want "cache"`, csd)
	}
	if _, err := svc.Resume(ctx, s.Token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("token after logout: %v, want session ended", err)
	}
	rec = logout(s.Token)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("second logout with the old token = %d, want 401", rec.Code)
	}
	if csd := rec.Header().Get("Clear-Site-Data"); csd != `"cache"` {
		t.Errorf(`a refused logout: Clear-Site-Data = %q, want "cache": the page leaves anyway`, csd)
	}
}

// Register says when an email is taken (there is no email check to send a
// neutral answer to), and an account is kept, so a network may make only
// three a day: a bot farm on one clean address gets no further.
func TestRegisterIsLimitedPerNetwork(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	var err error
	for i := range 4 {
		_, err = svc.Register(ctx, auth.Registration{
			Profile: profile(fmt.Sprintf("member%d", i)), Email: fmt.Sprintf("m%d@example.com", i),
			Password: "hunter22!", Origin: home, Entry: agreed,
		})
		if i < 3 && err != nil {
			t.Fatalf("sign-up %d: %v", i, err)
		}
	}
	if !errors.Is(err, auth.ErrTooManyAccounts) {
		t.Fatalf("4th account: %v, want too many accounts", err)
	}
}

// Turning two-step on and an admin's two-step reset end every session, but
// the person signs straight back in, so their chats wait as after a
// dropped connection; only Leave ends them at once (finding F102).
func TestEndSessionsLeavesTheChatsWaiting(t *testing.T) {
	left, signedOut := new([]uint64), new([]uint64)
	svc, _, _ := newServiceWith(signOutPresence{leavePresence{left: left}, signedOut})
	ctx := context.Background()
	staff, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("mod"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.EndSessions(ctx, staff.User.ID); err != nil {
		t.Fatalf("EndSessions: %v", err)
	}
	if _, err := svc.Resume(ctx, staff.Token, home); err == nil {
		t.Fatal("the token still works after EndSessions")
	}
	if len(*left) != 0 || !slices.Equal(*signedOut, []uint64{staff.User.ID}) {
		t.Fatalf("EndSessions: left %v, signed out %v; want the chats waiting (SignOut only)", *left, *signedOut)
	}

	leaver, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("kim"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Logout(ctx, leaver.User.ID); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if !slices.Equal(*left, []uint64{leaver.User.ID}) || len(*signedOut) != 1 {
		t.Fatalf("Logout: left %v, signed out %v; want the chats ended (Leave)", *left, *signedOut)
	}
}
