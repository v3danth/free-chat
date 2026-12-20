package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/pow"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

const secret = "test-secret-test-secret-test-secret"

type fakeIPBans map[string]bool

func (f fakeIPBans) IsIPBanned(_ context.Context, h []byte) (bool, error) { return f[string(h)], nil }

type fakeGeo map[string]string

func (f fakeGeo) Country(ip string) string { return f[ip] }
func (fakeGeo) Place(string) geo.Place     { return geo.Place{} }

// fakePresence is the set of names in use right now, lower-cased.
type fakePresence map[string]bool

func (f fakePresence) IsNameInUse(name string) bool { return f[strings.ToLower(name)] }

func (fakePresence) OnlineUser(uint64) (user.User, bool) { return user.User{}, false }
func (fakePresence) SignOut(uint64)                      {}
func (fakePresence) Leave(uint64)                        {}
func (fakePresence) UpdateUser(user.User)                {}

// leavePresence is fakePresence that records whom Leave sent away.
type leavePresence struct {
	fakePresence
	left *[]uint64
}

func (p leavePresence) Leave(id uint64) { *p.left = append(*p.left, id) }

// signOutPresence is leavePresence that also records whom SignOut sent
// away, whose chats wait for them.
type signOutPresence struct {
	leavePresence
	signedOut *[]uint64
}

func (p signOutPresence) SignOut(id uint64) { *p.signedOut = append(*p.signedOut, id) }

// fakeEmailBans is the set of banned email hashes (auth.EmailBans).
type fakeEmailBans map[string]bool

func (f fakeEmailBans) IsEmailBanned(_ context.Context, h []byte) (bool, error) {
	return f[string(h)], nil
}

func newService() (*auth.Service, *usertest.Memory, fakeIPBans) {
	return newServiceWith(fakePresence{})
}

func newServiceWith(online auth.Presence) (*auth.Service, *usertest.Memory, fakeIPBans) {
	repo := usertest.NewMemory()
	bans := fakeIPBans{}
	words := filter.NewLive(filter.New(1000, []filter.Rule{{Word: "scam", Action: filter.Block}}))
	return auth.NewService(repo, auth.NewTokens(secret), bans, online, fakeGeo{"203.0.113.9": "IN"}, words, auth.Guards{}, secret), repo, bans
}

var home = auth.Origin{IP: "203.0.113.9"}

func profile(name string) user.Profile {
	return user.Profile{Name: name, Gender: user.GenderOther, Age: 21}
}

func TestGuestJoinsWithCountryAndResumes(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()

	s, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("ravi"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatalf("CreateGuest: %v", err)
	}
	if s.User.Country != "IN" || s.User.Kind != user.KindGuest {
		t.Fatalf("unexpected user: %+v", s.User)
	}
	u, err := svc.Resume(ctx, s.Token, home)
	if err != nil || u.ID != s.User.ID {
		t.Fatalf("Resume: %+v, %v", u, err)
	}
}

func TestNameSomeoneOnlineUsesIsRefused(t *testing.T) {
	svc, _, _ := newServiceWith(fakePresence{"alice": true})
	ctx := context.Background()
	if _, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("Alice"), Origin: home, Entry: agreed}); !errors.Is(err, auth.ErrNameInUse) {
		t.Fatalf("guest: want ErrNameInUse, got %v", err)
	}
	reg := auth.Registration{Profile: profile("alice"), Email: "a@example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	if _, err := svc.Register(ctx, reg); !errors.Is(err, auth.ErrNameInUse) {
		t.Fatalf("member: want ErrNameInUse, got %v", err)
	}
}

func TestClaimingALeftGuestNameEndsTheirSession(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	first, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("sam"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatalf("first guest: %v", err)
	}
	// sam left, so the name is free: whoever asks next gets it.
	second, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("SAM"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatalf("claim a left name: %v", err)
	}
	if _, err := svc.Resume(ctx, first.Token, home); !errors.Is(err, auth.ErrNameClaimed) {
		t.Fatalf("old owner: want ErrNameClaimed, got %v", err)
	}
	if _, err := svc.Resume(ctx, second.Token, home); err != nil {
		t.Fatalf("new owner keeps the session: %v", err)
	}
}

func TestRegisteringAGuestNameEndsTheGuestSession(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	guest, _ := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("kim"), Origin: home, Entry: agreed})
	reg := auth.Registration{Profile: profile("kim"), Email: "k@example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	if _, err := svc.Register(ctx, reg); err != nil {
		t.Fatalf("Register: %v", err)
	}
	// A member holds the name now, and a guest can no longer join with
	// it, so the guest is told to pick another (review note 65).
	if _, err := svc.Resume(ctx, guest.Token, home); !errors.Is(err, auth.ErrNameOwned) {
		t.Fatalf("guest after member claim: want ErrNameOwned, got %v", err)
	}
}

// A member's name is theirs while the account exists: a guest cannot join
// with it while the member is away, nor after the member deleted the
// account and can still keep it (review note 65).
func TestGuestCannotTakeAnAwayMembersName(t *testing.T) {
	svc, users, _ := newService()
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("Asha"), Email: "a@example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	m, err := svc.Register(ctx, reg)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	join := func() error {
		_, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("ASHA"), Origin: home, Entry: agreed})
		return err
	}
	if err := join(); !errors.Is(err, user.ErrNameTaken) {
		t.Fatalf("a guest with an away member's name: %v, want ErrNameTaken", err)
	}
	if err := users.SetDeleted(m.ID, new(time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := join(); !errors.Is(err, user.ErrNameTaken) {
		t.Fatalf("a guest with a deleted member's name: %v, want ErrNameTaken", err)
	}
}

// A member's name also keeps away names that only look like it, so nobody
// can pass as the member: "BiII" (capital I's) and "Bill_" for "Bill".
// Digits stay digits, so "Bi11" is a name of its own.
func TestGuestCannotTakeALookAlikeOfAMembersName(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("Bill"), Email: "b@example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	if _, err := svc.Register(ctx, reg); err != nil {
		t.Fatalf("Register: %v", err)
	}
	for _, name := range []string{"BiII", "Bill_"} {
		_, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile(name), Origin: home, Entry: agreed})
		if !errors.Is(err, user.ErrNameTaken) {
			t.Errorf("a guest called %q beside the member Bill: %v, want ErrNameTaken", name, err)
		}
	}
	if _, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("Bi11"), Origin: home, Entry: agreed}); err != nil {
		t.Errorf("Bi11 has digits, so it is a name of its own, yet: %v", err)
	}
}

// guestBehindTheServicesBack makes a guest called name straight in the
// store, with a working token, as one who joined before members' names
// were kept for them: the service no longer lets such a guest in.
func guestBehindTheServicesBack(t *testing.T, users *usertest.Memory, name string) (user.User, string) {
	t.Helper()
	g, err := users.Create(context.Background(), user.User{Kind: user.KindGuest, Role: user.RoleUser, Profile: profile(name)})
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.NewTokens(secret).Issue(g)
	if err != nil {
		t.Fatal(err)
	}
	return g, token
}

// A member who signs in takes their name back from a guest using it: the
// guest's session ends, they leave at once rather than after the rejoin
// grace (nobody comes back to that name), and they are told the name is
// a member's (review note 65).
func TestMemberSignInTakesTheirNameBack(t *testing.T) {
	left := new([]uint64)
	svc, users, _ := newServiceWith(leavePresence{left: left})
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("Asha"), Email: "a@example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	if _, err := svc.Register(ctx, reg); err != nil {
		t.Fatalf("Register: %v", err)
	}
	g, token := guestBehindTheServicesBack(t, users, "asha")
	if _, err := svc.Resume(ctx, token, home); err != nil {
		t.Fatalf("the guest before the member signs in: %v", err)
	}
	if _, err := svc.Login(ctx, auth.Credentials{Email: "a@example.com", Password: "hunter22!", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !slices.Equal(*left, []uint64{g.ID}) {
		t.Fatalf("sent away %v, want the guest %d", *left, g.ID)
	}
	if _, err := svc.Resume(ctx, token, home); !errors.Is(err, auth.ErrNameOwned) {
		t.Fatalf("the guest after the member signed in: %v, want ErrNameOwned", err)
	}
}

// A guest who becomes a member takes the name from every other guest using
// it, as a new member's sign-up does, and keeps their own session.
func TestUpgradeTakesTheNameFromOtherGuests(t *testing.T) {
	left := new([]uint64)
	svc, users, _ := newServiceWith(leavePresence{left: left})
	ctx := context.Background()
	kim, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("kim"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatal(err)
	}
	other, token := guestBehindTheServicesBack(t, users, "KIM")
	id := auth.Identity{UserID: kim.User.ID, Kind: user.KindGuest, Name: "kim"}
	if _, err := svc.Upgrade(ctx, id, auth.Upgrade{Email: "k@example.com", Password: "hunter22!"}, home); err != nil {
		t.Fatalf("Upgrade: %v", err)
	}
	if !slices.Equal(*left, []uint64{other.ID}) {
		t.Fatalf("sent away %v, want the other guest %d", *left, other.ID)
	}
	if _, err := svc.Resume(ctx, token, home); !errors.Is(err, auth.ErrNameOwned) {
		t.Fatalf("the other guest: %v, want ErrNameOwned", err)
	}
	if _, err := svc.Resume(ctx, kim.Token, home); err != nil {
		t.Fatalf("the new member keeps the session: %v", err)
	}
}

// The email of a banned account erased while its ban ran cannot come back,
// by sign-up or by a guest's upgrade, in any case, until the ban ends
// (review note 64). Other emails are not affected.
func TestAnErasedBannedEmailCannotSignUpAgain(t *testing.T) {
	svc, _, _ := newService()
	svc.EmailBans = fakeEmailBans{string(svc.HashEmail("gone@example.com")): true}
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("back"), Email: "Gone@Example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	if _, err := svc.Register(ctx, reg); !errors.Is(err, auth.ErrBanned) {
		t.Fatalf("Register with the banned email: %v, want ErrBanned", err)
	}
	g, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("kit"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatal(err)
	}
	id := auth.Identity{UserID: g.User.ID, Kind: user.KindGuest, Name: "kit"}
	if _, err := svc.Upgrade(ctx, id, auth.Upgrade{Email: "GONE@example.com", Password: "hunter22!"}, home); !errors.Is(err, auth.ErrBanned) {
		t.Fatalf("Upgrade with the banned email: %v, want ErrBanned", err)
	}
	reg.Email = "new@example.com"
	if _, err := svc.Register(ctx, reg); err != nil {
		t.Fatalf("Register with another email: %v", err)
	}
}

// Whether an email was banned is answered only within the sign-up limits:
// each try uses one of the network's three accounts a day (finding F104).
func TestTheEmailBanIsAnsweredOnlyWithinTheSignUpLimit(t *testing.T) {
	svc, _, _ := newService()
	svc.EmailBans = fakeEmailBans{string(svc.HashEmail("gone@example.com")): true}
	ctx := context.Background()
	g, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("kit"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatal(err)
	}
	reg := auth.Registration{Profile: profile("back"), Email: "gone@example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	for i := range 3 {
		if _, err := svc.Register(ctx, reg); !errors.Is(err, auth.ErrBanned) {
			t.Fatalf("try %d: %v, want ErrBanned", i+1, err)
		}
	}
	if _, err := svc.Register(ctx, reg); !errors.Is(err, auth.ErrTooManyAccounts) {
		t.Fatalf("Register past the limit: %v, want ErrTooManyAccounts and no word on the email", err)
	}
	id := auth.Identity{UserID: g.User.ID, Kind: user.KindGuest, Name: "kit"}
	if _, err := svc.Upgrade(ctx, id, auth.Upgrade{Email: "gone@example.com", Password: "hunter22!"}, home); !isSignupRefusal(err) {
		t.Fatalf("Upgrade past the limit: %v, want ErrTooManyAccounts and no word on the email", err)
	}
}

// A home line, or a cheap server, gets a whole IPv6 /64 and can send from
// any address in it, so the sign-up limits count the /64: a new address
// in it brings no new accounts, and no new answers about emails (review
// note 79). The next /64 is another network.
func TestSignUpLimitsCountAnIPv6Network(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	register := func(i int, ip string) error {
		_, err := svc.Register(ctx, auth.Registration{
			Profile: profile("six" + strconv.Itoa(i)), Email: "six" + strconv.Itoa(i) + "@example.com",
			Password: "hunter22!", Origin: auth.Origin{IP: ip}, Entry: agreed,
		})
		return err
	}
	for i, ip := range []string{"2001:db8:5:6::1", "2001:db8:5:6::2", "2001:db8:5:6:ffff:ffff:ffff:ffff"} {
		if err := register(i, ip); err != nil {
			t.Fatalf("account %d from %s: %v", i+1, ip, err)
		}
	}
	if err := register(3, "2001:db8:5:6:abcd::9"); !errors.Is(err, auth.ErrTooManyAccounts) {
		t.Fatalf("a 4th account from another address of the /64: %v, want ErrTooManyAccounts", err)
	}
	guest, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("sixguest"), Origin: auth.Origin{IP: "2001:db8:5:6::77"}, Entry: agreed})
	if err != nil {
		t.Fatalf("a guest from the /64: %v", err)
	}
	id := auth.Identity{UserID: guest.User.ID, Kind: user.KindGuest, Name: "sixguest"}
	if _, err := svc.Upgrade(ctx, id, auth.Upgrade{Email: "six9@example.com", Password: "hunter22!"}, auth.Origin{IP: "2001:db8:5:6::78"}); !isSignupRefusal(err) {
		t.Fatalf("saving a card from the /64: %v, want ErrTooManyAccounts", err)
	}
	if err := register(4, "2001:db8:5:7::1"); err != nil {
		t.Fatalf("the next /64 is another network: %v", err)
	}
}

// Guests have only the looser limit, SignupsPerWindow cards in 10 minutes, and it
// counts an IPv6 /64 too (review note 79).
func TestGuestCardsCountAnIPv6Network(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	var err error
	for i := range auth.SignupsPerWindow + 1 {
		ip := "2001:db8:9:9::" + strconv.FormatInt(int64(i+1), 16)
		_, err = svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("card" + strconv.Itoa(i)), Origin: auth.Origin{IP: ip}, Entry: agreed})
		if i < auth.SignupsPerWindow && err != nil {
			t.Fatalf("card %d from %s: %v", i+1, ip, err)
		}
	}
	if !errors.Is(err, auth.ErrTooManySignups) {
		t.Fatalf("one card past the limit from the /64: %v, want ErrTooManySignups", err)
	}
}

// A test server raises the limit (SIGNUPS_PER_NETWORK), so a team or a run
// of test bots behind one address is not refused after five cards.
func TestTheSignupLimitCanBeRaised(t *testing.T) {
	const allowed = auth.SignupsPerWindow + 3
	words := filter.NewLive(filter.New(1000, nil))
	svc := auth.NewService(usertest.NewMemory(), auth.NewTokens(secret), fakeIPBans{}, fakePresence{}, fakeGeo{}, words, auth.Guards{NetworkSignups: allowed}, secret)
	var err error
	for i := range allowed + 1 {
		_, err = svc.CreateGuest(context.Background(), auth.GuestSignup{Profile: profile("raised" + strconv.Itoa(i)), Origin: home, Entry: agreed})
		if i < allowed && err != nil {
			t.Fatalf("card %d of %d allowed: %v", i+1, allowed, err)
		}
	}
	if !errors.Is(err, auth.ErrTooManySignups) {
		t.Fatalf("one card past the raised limit: %v, want ErrTooManySignups", err)
	}
}

// Sign-in tries count an IPv6 /64 too, so one network cannot try
// passwords across many emails by moving to a new address every time
// (review note 79).
func TestSignInTriesCountAnIPv6Network(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	try := func(i int, ip string) error {
		_, err := svc.Login(ctx, auth.Credentials{Email: "nobody" + strconv.Itoa(i) + "@example.com", Password: "a-guess", Origin: auth.Origin{IP: ip}, AcceptTerms: true})
		return err
	}
	for i := range auth.LoginsPerNetwork {
		ip := "2001:db8:7:7::" + strconv.FormatInt(int64(i+1), 16)
		if err := try(i, ip); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("try %d from %s: %v, want ErrInvalidCredentials", i+1, ip, err)
		}
	}
	if err := try(auth.LoginsPerNetwork, "2001:db8:7:7::ff"); !errors.Is(err, auth.ErrTooManyLogins) {
		t.Fatalf("one try past the limit from the /64: %v, want ErrTooManyLogins", err)
	}
	if err := try(auth.LoginsPerNetwork+1, "2001:db8:7:8::1"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("the next /64 is another network: %v, want ErrInvalidCredentials", err)
	}
}

// An email is known by one hash whatever its case or the spaces around
// it, so the kept hash matches however the person types it again.
func TestHashEmailIgnoresCaseAndSpaces(t *testing.T) {
	svc, _, _ := newService()
	want := svc.HashEmail("gone@example.com")
	for _, email := range []string{"Gone@Example.COM", "  gone@example.com\t"} {
		if got := svc.HashEmail(email); string(got) != string(want) {
			t.Errorf("HashEmail(%q) differs from the lower-case email's", email)
		}
	}
	if string(svc.HashEmail("other@example.com")) == string(want) {
		t.Error("two emails share a hash")
	}
	if string(svc.HashEmail("gone@example.com")) == string(svc.HashIP("gone@example.com")) {
		t.Error("an email hashes like an IP address of the same text")
	}
}

func TestBannedProfileWordsRejected(t *testing.T) {
	svc, _, _ := newService()
	p := profile("ravi")
	p.About = "total scam"
	if _, err := svc.CreateGuest(context.Background(), auth.GuestSignup{Profile: p, Origin: home, Entry: agreed}); err == nil {
		t.Fatal("blocked word in about must be rejected")
	}
}

func TestRegisterAndLogin(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("alice"), Email: "a@example.com", Password: "hunter22!", Origin: home, Entry: agreed}

	if _, err := svc.Register(ctx, reg); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("ALICE"), Email: "b@example.com", Password: "hunter22!", Origin: home, Entry: agreed}); !errors.Is(err, user.ErrNameTaken) {
		t.Fatalf("member names are unique: %v", err)
	}
	if _, err := svc.Login(ctx, auth.Credentials{Email: reg.Email, Password: reg.Password, Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	for _, c := range []auth.Credentials{
		{Email: reg.Email, Password: "wrong-pass", Origin: home, AcceptTerms: true},
		{Email: "nobody@example.com", Password: reg.Password, Origin: home, AcceptTerms: true},
	} {
		if _, err := svc.Login(ctx, c); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("Login(%s): want ErrInvalidCredentials, got %v", c.Email, err)
		}
	}
}

func TestResumeRejectsEndedSessions(t *testing.T) {
	svc, repo, bans := newService()
	ctx := context.Background()
	s, _ := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("ghost"), Origin: home, Entry: agreed})

	// A ban revokes the token (version bump) and blocks the account.
	until := time.Now().Add(time.Hour)
	if err := repo.SetBan(ctx, s.User.ID, &until); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Resume(ctx, s.Token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("revoked token: want ErrSessionEnded, got %v", err)
	}

	// A banned network cannot resume or join, even with a fresh profile.
	s2, _ := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("other"), Origin: home, Entry: agreed})
	bans[string(svc.HashIP(home.IP))] = true
	if _, err := svc.Resume(ctx, s2.Token, home); !errors.Is(err, auth.ErrBanned) {
		t.Fatalf("banned IP resume: %v", err)
	}
	if _, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("new"), Origin: home, Entry: agreed}); !errors.Is(err, auth.ErrBanned) {
		t.Fatalf("banned IP join: %v", err)
	}

	repo.Delete(s2.User.ID)
	if _, err := svc.Resume(ctx, s2.Token, auth.Origin{IP: "198.51.100.1"}); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("deleted account: %v", err)
	}
	if _, err := svc.Resume(ctx, "not-a-jwt", home); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("garbage token: %v", err)
	}
}

func TestEnsureAdminIsIdempotent(t *testing.T) {
	svc, repo, _ := newService()
	ctx := context.Background()
	for range 2 {
		if err := svc.EnsureAdmin(ctx, "me@example.com", "long-password", "admin"); err != nil {
			t.Fatalf("EnsureAdmin: %v", err)
		}
	}
	u, err := repo.GetByEmail(ctx, "me@example.com")
	if err != nil || u.Role != user.RoleAdmin || u.Kind != user.KindMember {
		t.Fatalf("admin = %+v, %v", u, err)
	}
}

// agreed is an entry form with the terms box ticked; these tests run
// without a proof of work (Guards{} has none).
var agreed = auth.Entry{AcceptTerms: true}

func TestGuestEndpointContract(t *testing.T) {
	svc, _, _ := newService()
	mux := http.NewServeMux()
	auth.Routes(mux, svc, httpx.NewIPResolver(false, nil))

	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/auth/guest", strings.NewReader(body))
		req.RemoteAddr = "203.0.113.9:5555"
		mux.ServeHTTP(rec, req)
		return rec
	}

	rec := post(`{"name":"rahul.k","gender":"male","age":30,"intent":"night_owl","location":"Delhi","accept_terms":true}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got struct {
		Token string         `json:"token"`
		User  map[string]any `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Token == "" || got.User["name"] != "rahul.k" || got.User["country"] != "IN" || got.User["location"] != "Delhi" {
		t.Fatalf("unexpected session view: %s", rec.Body)
	}
	for _, leaked := range []string{"password_hash", "ip_hash", "token_version"} {
		if _, ok := got.User[leaked]; ok {
			t.Fatalf("%s must never be serialized", leaked)
		}
	}

	for _, bad := range []string{`{`, `{"name":"x","gender":"male","age":30}`, `{"name":"bob","gender":"male","age":16}`} {
		if rec := post(bad); rec.Code != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want 400", bad, rec.Code)
		}
	}
}

func TestCreateStaff(t *testing.T) {
	svc, repo, _ := newService()
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("mod_alex"), Email: "alex@example.com", Password: "a-good-password", Entry: agreed}

	if _, err := svc.CreateStaff(ctx, reg, user.RoleUser); err == nil {
		t.Fatal("a plain user role must be refused")
	}
	u, err := svc.CreateStaff(ctx, reg, user.RoleModerator)
	if err != nil || u.Role != user.RoleModerator || u.Kind != user.KindMember {
		t.Fatalf("CreateStaff: %+v, %v", u, err)
	}
	if _, err := svc.Login(ctx, auth.Credentials{Email: "alex@example.com", Password: "a-good-password", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("staff cannot log in: %v", err)
	}
	staff, _ := repo.ListStaff(ctx)
	if len(staff) != 1 || staff[0].ID != u.ID {
		t.Fatalf("ListStaff: %+v", staff)
	}
}

func TestLoginAttemptsAreLimited(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("member1"), Email: "m@example.com", Password: "right-password", Origin: home, Entry: agreed}); err != nil {
		t.Fatal(err)
	}
	wrong := auth.Credentials{Email: "m@example.com", Password: "wrong-password", Origin: home, AcceptTerms: true}
	for i := range auth.LoginsPerEmail {
		if _, err := svc.Login(ctx, wrong); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	right := wrong
	right.Password = "right-password"
	if _, err := svc.Login(ctx, right); !errors.Is(err, auth.ErrTooManyLogins) {
		t.Fatalf("one attempt past the email limit must be refused, even with the right password: %v", err)
	}
	// Another email from the same IP still works (the IP limit is higher).
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("member2"), Email: "n@example.com", Password: "right-password", Origin: home, Entry: agreed}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, auth.Credentials{Email: "n@example.com", Password: "right-password", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("other email: %v", err)
	}
}

type fakeAnonymizers map[string]bool

func (f fakeAnonymizers) IsAnonymous(ip string) bool { return f[ip] }

// guardedService has a real proof of work (8 bits, fast to solve) and
// treats 198.51.100.7 as a VPN.
func guardedService() (*auth.Service, *usertest.Memory) {
	repo := usertest.NewMemory()
	words := filter.NewLive(filter.New(1000, nil))
	guards := auth.Guards{Anonymizers: fakeAnonymizers{"198.51.100.7": true}, Proofs: pow.NewIssuer([]byte("k"), 8, time.Minute), BlockAutomated: true}
	return auth.NewService(repo, auth.NewTokens(secret), fakeIPBans{}, fakePresence{}, fakeGeo{}, words, guards, secret), repo
}

func solved(t *testing.T, svc *auth.Service) auth.Proof {
	t.Helper()
	c, err := svc.Challenge(context.Background(), time.Now(), "203.0.113.1")
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; ; n++ {
		if s := strconv.Itoa(n); pow.Solves(c.Token, s, c.Difficulty) {
			return auth.Proof{Challenge: c.Token, Nonce: s}
		}
	}
}

func TestEntryChecks(t *testing.T) {
	svc, repo := guardedService()
	ctx := context.Background()
	tests := []struct {
		name   string
		entry  func() auth.Entry
		origin auth.Origin
		want   error
	}{
		{"terms not ticked", func() auth.Entry { return auth.Entry{Proof: solved(t, svc)} }, home, auth.ErrTerms},
		{"no proof", func() auth.Entry { return auth.Entry{AcceptTerms: true} }, home, pow.ErrMissing},
		{"honeypot filled", func() auth.Entry { return auth.Entry{AcceptTerms: true, Proof: solved(t, svc), Honeypot: "x"} }, home, pow.ErrInvalid},
		{"the page saw a driven browser", func() auth.Entry { return auth.Entry{AcceptTerms: true, Proof: solved(t, svc), Automated: true} }, home, pow.ErrInvalid},
		{"headless Chrome by name", func() auth.Entry {
			return auth.Entry{AcceptTerms: true, Proof: solved(t, svc), UserAgent: "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0.0.0 Safari/537.36"}
		}, home, pow.ErrInvalid},
		{"VPN", func() auth.Entry { return auth.Entry{AcceptTerms: true, Proof: solved(t, svc)} }, auth.Origin{IP: "198.51.100.7"}, auth.ErrAnonymous},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("g" + strconv.Itoa(i)), Origin: tt.origin, Entry: tt.entry()})
			if !errors.Is(err, tt.want) {
				t.Fatalf("CreateGuest = %v, want %v", err, tt.want)
			}
		})
	}

	proof := solved(t, svc)
	s, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("ok"), Origin: home, Entry: auth.Entry{AcceptTerms: true, Proof: proof}})
	if err != nil {
		t.Fatalf("good entry: %v", err)
	}
	if u, _ := repo.GetByID(ctx, s.User.ID); u.TermsVersion != user.TermsVersion {
		t.Errorf("terms version = %q, want %q", u.TermsVersion, user.TermsVersion)
	}
	if _, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("again"), Origin: home, Entry: auth.Entry{AcceptTerms: true, Proof: proof}}); !errors.Is(err, pow.ErrInvalid) {
		t.Errorf("reused proof: %v, want ErrInvalid", err)
	}
	// A session that moves onto a VPN is refused on its next request.
	if _, err := svc.Resume(ctx, s.Token, auth.Origin{IP: "198.51.100.7"}); !errors.Is(err, auth.ErrAnonymous) {
		t.Errorf("Resume from VPN: %v, want ErrAnonymous", err)
	}
}

// BenchmarkResume is the whole check a signed-in request pays: the token,
// the account, the IP hash and the bans.
func BenchmarkResume(b *testing.B) {
	svc, _, _ := newService()
	ctx := context.Background()
	s, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("bench"), Origin: home, Entry: auth.Entry{AcceptTerms: true}})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := svc.Resume(ctx, s.Token, home); err != nil {
			b.Fatal(err)
		}
	}
}

// A network a ban came from lately gets a harder sign-up proof of work
// (finding F123); others get the usual one.
func TestTheProofOfWorkIsHarderOnAWatchedNetwork(t *testing.T) {
	repo := usertest.NewMemory()
	words := filter.NewLive(filter.New(1000, nil))
	var svc *auth.Service
	guards := auth.Guards{Proofs: pow.NewIssuer([]byte("k"), 8, time.Minute),
		Watched: func(_ context.Context, h []byte) bool { return string(h) == string(svc.NetHash("2001:db8:1:2::9")) }}
	svc = auth.NewService(repo, auth.NewTokens(secret), fakeIPBans{}, fakePresence{}, fakeGeo{}, words, guards, secret)
	ctx := context.Background()
	for ip, want := range map[string]int{"2001:db8:1:2::77": 8 + auth.WatchedBits, "2001:db8:1:3::1": 8, "203.0.113.1": 8} {
		c, err := svc.Challenge(ctx, time.Now(), ip)
		if err != nil || c.Difficulty != want {
			t.Errorf("challenge from %s: %d bits (%v), want %d", ip, c.Difficulty, err, want)
		}
	}
}

// A new card keeps the network it was made on, so a ban can watch it.
func TestANewCardKeepsItsNetwork(t *testing.T) {
	svc, _, _ := newService()
	g, err := svc.CreateGuest(context.Background(), auth.GuestSignup{Profile: profile("newcard"), Origin: auth.Origin{IP: "2001:db8:1:2::77"}, Entry: agreed})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.User.NetHash) == 0 || string(g.User.NetHash) != string(svc.NetHash("2001:db8:1:2::1")) {
		t.Error("a new card does not keep the network it was made on")
	}
}

// isSignupRefusal is either sign-up limit: both refuse without a word on
// the email, which is what the email-ban tests care about.
func isSignupRefusal(err error) bool {
	return errors.Is(err, auth.ErrTooManyAccounts) || errors.Is(err, auth.ErrTooManySignups)
}

// A right password gives its try back: a member who signs in and out
// all day never meets the strict limits, while guesses still do.
func TestRightPasswordsUseNoTries(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("often"), Email: "often@example.com", Password: "right-password", Origin: home, Entry: agreed}); err != nil {
		t.Fatal(err)
	}
	right := auth.Credentials{Email: "often@example.com", Password: "right-password", Origin: home, AcceptTerms: true}
	for i := range auth.LoginsPerNetwork * 2 {
		if _, err := svc.Login(ctx, right); err != nil {
			t.Fatalf("sign-in %d with the right password: %v", i+1, err)
		}
	}
	wrong := right
	wrong.Password = "a-guess"
	for range auth.LoginsPerEmail {
		_, _ = svc.Login(ctx, wrong) // the guesses only spend tries
	}
	if _, err := svc.Login(ctx, right); !errors.Is(err, auth.ErrTooManyLogins) {
		t.Fatalf("after %d guesses: %v, want ErrTooManyLogins", auth.LoginsPerEmail, err)
	}
}
