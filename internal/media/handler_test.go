package media

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

// multipartUpload is a request carrying one "image" part of size bytes.
func multipartUpload(t *testing.T, size int) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("image", "a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte{0xff}, size)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/media/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

// A file over the limit must be answered 413 "image is too large", as the
// spec says, so the person knows to pick a smaller one. Found in the
// security review: readUpload turned ReadCapped's ErrTooLarge into
// ErrMissingFile (400 "an image file is required") for every file over the
// limit.
func TestUploadOverTheLimitIsTooLarge(t *testing.T) {
	h := handler{cfg: RoutesConfig{MaxUpload: 1 << 10}}
	_, err := h.readUpload(httptest.NewRecorder(), multipartUpload(t, 2<<10))
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("upload over the limit: %v, want ErrTooLarge", err)
	}
}

func TestUploadUnderTheLimitIsRead(t *testing.T) {
	h := handler{cfg: RoutesConfig{MaxUpload: 1 << 10}}
	raw, err := h.readUpload(httptest.NewRecorder(), multipartUpload(t, 1<<10))
	if err != nil || len(raw) != 1<<10 {
		t.Fatalf("upload at the limit: %d bytes, %v", len(raw), err)
	}
}

// noIPBans bans no address.
type noIPBans struct{}

func (noIPBans) IsIPBanned(context.Context, []byte) (bool, error) { return false, nil }

// nobodyOnline is presence with nobody connected, so every request reads
// the users table.
type nobodyOnline struct{}

func (nobodyOnline) IsNameInUse(string) bool             { return false }
func (nobodyOnline) OnlineUser(uint64) (user.User, bool) { return user.User{}, false }
func (nobodyOnline) SignOut(uint64)                      {}
func (nobodyOnline) Leave(uint64)                        {}
func (nobodyOnline) UpdateUser(user.User)                {}

// stepsOn is the staff second step (auth.TwoStep), on for the ids in it.
// No code is ever asked for: the test issues its token directly.
type stepsOn map[uint64]bool

func (s stepsOn) IsOn(_ context.Context, id uint64) (bool, error) { return s[id], nil }
func (stepsOn) Check(context.Context, uint64, string) error       { return errors.New("no codes here") }

// Opening someone else's image is a staff power, so it follows the rule
// of every staff route (auth.Service.IsStaffReady): with STAFF_TWO_STEP, a
// moderator's password alone, before two-step is on, opens nobody else's
// image (F57).
func TestOpenOwnNeedsStaffTwoStep(t *testing.T) {
	ctx := context.Background()
	svc, m := newTestService(t) // the image of user 1
	users, tokens, steps := usertest.NewMemory(), auth.NewTokens(strings.Repeat("s", 32)), stepsOn{}
	authSvc := auth.NewService(users, tokens, noIPBans{}, nobodyOnline{}, geo.None{}, filter.NewLive(filter.New(100, nil)),
		auth.Guards{TwoStep: steps, StaffTwoStep: true}, "k")
	email := "mod@example.com"
	for _, u := range []user.User{
		{Kind: user.KindMember, Role: user.RoleUser, Profile: user.Profile{Name: "owner", Gender: user.GenderFemale, Age: 25}},
		{Kind: user.KindMember, Role: user.RoleModerator, Profile: user.Profile{Name: "mod", Gender: user.GenderMale, Age: 30}, Email: &email},
	} {
		if _, err := users.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	mod, err := users.GetByEmail(ctx, email)
	if err != nil || mod.ID == m.OwnerID {
		t.Fatalf("moderator %+v, %v; must not own the image", mod, err)
	}
	token, err := tokens.Issue(mod)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Routes(mux, svc, authSvc, func(*http.Request) string { return "" }, RoutesConfig{})
	open := func() int {
		req := httptest.NewRequest(http.MethodGet, mediapath.OwnURL(m.ID, mediapath.Full), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := open(); code != http.StatusNotFound {
		t.Fatalf("moderator before two-step opened someone's image: %d, want 404", code)
	}
	steps[mod.ID] = true
	if code := open(); code != http.StatusOK {
		t.Fatalf("moderator with two-step on: %d, want 200", code)
	}
}
