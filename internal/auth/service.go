package auth

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/mac"
	"github.com/v3danth/free-chat/internal/pow"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/switches"
	"github.com/v3danth/free-chat/internal/user"
)

var (
	ErrInvalidCredentials = apperr.New(apperr.Unauthorized, "invalid credentials")
	ErrSessionEnded       = apperr.New(apperr.Unauthorized, "session ended, please join again")
	ErrBanned             = apperr.New(apperr.Forbidden, "you are banned")
	ErrTooManySignups     = apperr.New(apperr.RateLimited, "too many new profiles from your network, try again later")
	ErrTooManyLogins      = apperr.New(apperr.RateLimited, "too many sign-in attempts, try again in a few minutes")
	ErrTooManyAccounts    = apperr.New(apperr.RateLimited, "too many new accounts from your network today, try again tomorrow")
	ErrNameInUse          = apperr.New(apperr.Conflict, "someone here is using that name")
	ErrNameClaimed        = apperr.New(apperr.Unauthorized, "someone took your name while you were away, pick another")
	ErrNameOwned          = apperr.New(apperr.Unauthorized, "that name belongs to a member, pick another")
	ErrAnonymous          = apperr.New(apperr.Forbidden, "Drift does not allow VPNs, proxies or Tor. Turn it off and try again")
	ErrTerms              = apperr.New(apperr.Invalid, "please agree to the terms of use and privacy policy")
	ErrCodeNeeded         = apperr.NewCoded(apperr.Unauthorized, "code_needed", "enter the 6-digit code from your authenticator app")
	ErrTwoStepNeeded      = apperr.NewCoded(apperr.Forbidden, "two_step_needed", "turn on two-step sign-in first: open Me, then Two-step sign-in")
	ErrEmailDeleted       = apperr.New(apperr.Conflict, "this email belongs to an account that was deleted. Sign in with it to bring the account back")
)

// accountDeleted answers a right password for an account its owner
// deleted on at: the sign-in card says when, and offers to bring it back
// (Credentials.Restore). With keep set (DELETED_ACCOUNT_DAYS) it also says
// when the janitor erases it for good, the last day that still works.
func accountDeleted(at time.Time, keep time.Duration) error {
	e := &apperr.Error{Kind: apperr.Forbidden, Code: "account_deleted", At: at,
		Msg: "you deleted this account. Sign in again and choose to keep it to bring it back"}
	if keep > 0 {
		e.EraseAt = at.Add(keep)
	}
	return e
}

// dummyHash lets Login spend the same bcrypt time whether or not the email
// exists, so response timing does not reveal registered emails.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)

// Anonymizers knows VPN, proxy, Tor and hosting networks.
type Anonymizers interface {
	IsAnonymous(ip string) bool
}

// Guards are the checks every visitor passes on the way in. A nil field
// switches that check off (tests, local tools).
type Guards struct {
	// Anonymizers refuses anonymous networks at sign-up, sign-in and on
	// every resumed request, so a ban cannot be dodged with a VPN.
	Anonymizers Anonymizers
	// Proofs checks the proof of work a sign-up carries.
	Proofs *pow.Issuer
	// EmailDomains limits new accounts to mainstream providers; nil
	// takes any address.
	EmailDomains EmailDomains
	// CalmSignups is how many sign-ups in 10 minutes need no harder proof
	// of work (0 means DefaultCalmSignups). A test server sets it high.
	CalmSignups int
	// NetworkSignups is how many new cards one network may make in 10
	// minutes (0 means SignupsPerWindow). A test server raises it, so a
	// team behind one address, or a run of test bots, is not refused.
	NetworkSignups int
	// TwoStep checks staff codes; nil turns the second step off.
	TwoStep TwoStep
	// StaffTwoStep makes staff turn the second step on before any staff
	// tool works. Off only for a test server.
	StaffTwoStep bool
	// Switches can pause new accounts and guest cards; nil never pauses.
	Switches *switches.Board
	// BlockAutomated refuses a sign-up from a browser driven by a program
	// (isAutomated). Off for the browser tests, which are such browsers.
	BlockAutomated bool
	// Watched says whether a ban came from a network lately
	// (moderation WatchNetwork); nil watches none. A new card from there
	// gets a harder proof of work (finding F123).
	Watched func(ctx context.Context, netHash []byte) bool
}

// WatchedBits is how much harder the sign-up proof of work is on a
// network a ban came from lately: 4 bits, 16 times the work, about 8 s
// on a phone at the default, as at the top of a surge.
const WatchedBits = 4

// NetHash is the keyed hash of the network ip counts in (limitNetwork),
// kept with a new account so a ban can watch where it came from.
func (s *Service) NetHash(ip string) []byte {
	if ip == "" {
		return nil
	}
	return s.HashIP(limitNetwork(ip))
}

// TwoStep is the second sign-in step staff take (internal/twostep).
type TwoStep interface {
	IsOn(ctx context.Context, userID uint64) (bool, error)
	Check(ctx context.Context, userID uint64, code string) error
}

// Entry is what the entry form sends besides the profile: agreement to
// the terms and the human check.
type Entry struct {
	AcceptTerms bool
	Proof       Proof
	// Honeypot is a field people never see; only a bot fills it in.
	Honeypot string
	// Automated is the page's own finding that a program drives the
	// browser (web/session/automation.js), and UserAgent the name the
	// browser gave; see isAutomated.
	Automated bool
	UserAgent string
}

// Proof is a solved pow challenge.
type Proof = pow.Proof

type IPBans interface {
	IsIPBanned(ctx context.Context, ipHash []byte) (bool, error)
}

// EmailBans knows the emails of banned accounts that were erased for good
// while the ban ran, by their keyed hash (HashEmail), until each ban ends.
type EmailBans interface {
	IsEmailBanned(ctx context.Context, emailHash []byte) (bool, error)
}

// Presence answers who is here right now. A name belongs to whoever is
// online with it, or dropped off after a real visit less than the rejoin
// grace ago and may still come back; only a name nobody holds may change
// hands.
type Presence interface {
	IsNameInUse(name string) bool
	// OnlineUser is the live copy of a connected user's row. The hub keeps
	// it as current as the table: profile, settings and role changes
	// refresh it, mutes set it, bans disconnect.
	OnlineUser(id uint64) (user.User, bool)
	// SignOut closes the user's live connection and retires the copy of
	// their row that OnlineUser serves, so a revoked token stops working at
	// once rather than when the socket drops. Their chats wait for them, as
	// after a dropped connection: a new password's tab comes straight back.
	SignOut(id uint64)
	// Leave is SignOut after the person pressed Leave: their chats end at
	// once, since nobody is coming back to them.
	Leave(id uint64)
	// UpdateUser replaces the live copy of a connected user's row and
	// tells everyone their card changed; a no-op for someone offline.
	UpdateUser(u user.User)
}

// Identity is a resumed, live caller.
type Identity struct {
	UserID uint64
	Kind   user.Kind
	Role   user.Role
	Name   string
	// User is the row Resume read for this request, so a handler that
	// needs it does not read it again.
	User user.User
}

func IdentityOf(u user.User) Identity {
	return Identity{UserID: u.ID, Kind: u.Kind, Role: u.Role, Name: u.Profile.Name, User: u}
}

type Session struct {
	Token string
	User  user.User
}

// Origin is where a request came from, resolved at the HTTP boundary.
type Origin struct {
	IP string
}

type GuestSignup struct {
	Profile user.Profile
	Origin  Origin
	Entry   Entry
}

type Registration struct {
	Profile  user.Profile
	Email    string
	Password string
	Origin   Origin
	Entry    Entry
}

type Credentials struct {
	Email       string
	Password    string
	Origin      Origin
	AcceptTerms bool
	// Code is the authenticator code; only staff with two-step on need it.
	Code string
	// Restore brings back an account its owner deleted: they chose Keep
	// my account after sign-in said it was deleted.
	Restore bool
}

type Service struct {
	// Accounts deletes accounts and brings them back. Set before the
	// server starts (cmd/server).
	Accounts Accounts
	// KeepDeleted is how long a deleted account waits for its owner
	// before the janitor erases it (DELETED_ACCOUNT_DAYS), so the sign-in
	// card can say by when Keep my account still works; 0 never erases
	// it. Set before the server starts (cmd/server).
	KeepDeleted time.Duration
	// EmailBans refuses a new member whose email belongs to a banned
	// account erased while its ban ran. Set before the server starts
	// (cmd/server); nil checks nothing (tests, local tools).
	EmailBans EmailBans

	users    user.Repository
	tokens   Tokens
	ipBans   IPBans
	presence Presence
	geo      geo.Locator
	words    *filter.Live
	guards   Guards
	// ipKey is the raw server secret, as before the shared mac package, so
	// IP hashes already stored (users, bans, banned devices) still match.
	ipKey   *mac.Key
	signups *ratelimit.Limiter
	// Sign-in attempts, per network (limitNetwork) and per email: both are
	// checked before the (deliberately slow) password comparison.
	loginsByIP    *ratelimit.Limiter
	loginsByEmail *ratelimit.Limiter
	// membersByIP caps new accounts per network per day. Guests come and
	// go; an account is kept, so a bot farm on one clean address must not
	// be able to make hundreds of them.
	membersByIP *ratelimit.Limiter
	// signups counts sign-ups across the site, to raise the proof of work
	// during a surge from many addresses at once.
	signupsSeen signupCounter
}

func NewService(users user.Repository, tokens Tokens, ipBans IPBans, presence Presence, locator geo.Locator, words *filter.Live, guards Guards, ipKey string) *Service {
	return &Service{
		users:         users,
		tokens:        tokens,
		ipBans:        ipBans,
		presence:      presence,
		geo:           locator,
		words:         words,
		guards:        guards,
		ipKey:         mac.New([]byte(ipKey)),
		signups:       ratelimit.New(ratelimit.Config{Rate: networkSignups(guards), Window: 10 * time.Minute}),
		loginsByIP:    ratelimit.New(ratelimit.Config{Rate: LoginsPerNetwork, Window: 10 * time.Minute}),
		membersByIP:   ratelimit.New(ratelimit.Config{Rate: 3, Window: 24 * time.Hour}),
		loginsByEmail: ratelimit.New(ratelimit.Config{Rate: LoginsPerEmail, Window: 10 * time.Minute}),
	}
}

// The sign-up and sign-in limits per 10 minutes. Strict, the owner's
// choice (2026-12-10): mobile carriers can put many people behind one
// IPv4 address, so watch for refusals after launch. A right password
// gives its sign-in try back, so only guesses use these up.
const (
	SignupsPerWindow = 5 // new cards from one network, unless Guards.NetworkSignups says otherwise
	LoginsPerNetwork = 6 // sign-in tries from one network
	LoginsPerEmail   = 3 // sign-in tries on one email
)

// networkSignups is the sign-up limit g asks for, or the owner's default
// when it asks for none, so a Guards built without one (tests, tools)
// keeps the strict limit.
func networkSignups(g Guards) int {
	if g.NetworkSignups > 0 {
		return g.NetworkSignups
	}
	return SignupsPerWindow
}

// HashIP is a keyed hash, so stored values cannot be reversed by
// brute-forcing the IPv4 space.
func (s *Service) HashIP(ip string) []byte {
	var sum [mac.Size]byte
	s.ipKey.Tag(&sum, []byte(ip))
	return sum[:]
}

// HashEmail is the keyed hash an email is known by once its account is
// gone (EmailBans), the same whatever its case or the spaces around it.
func (s *Service) HashEmail(email string) []byte {
	return s.HashIP("email:" + strings.ToLower(strings.TrimSpace(email)))
}

// Challenge is a fresh proof of work for the entry form, from ip: harder
// in a sign-up surge, and harder on a network a ban came from lately.
func (s *Service) Challenge(ctx context.Context, now time.Time, ip string) (pow.Challenge, error) {
	if s.guards.Proofs == nil {
		return pow.Challenge{}, nil
	}
	extra := surgeBits(s.signupsSeen.recent(now), s.guards.CalmSignups)
	if s.guards.Watched != nil && s.guards.Watched(ctx, s.NetHash(ip)) {
		extra += WatchedBits
	}
	return s.guards.Proofs.IssueHarder(now, extra), nil
}

// SurgeBits is how many bits the sign-up proof of work is raised right
// now; above 0 means a sign-up surge, which the alerts watch.
func (s *Service) SurgeBits(now time.Time) int {
	return surgeBits(s.signupsSeen.recent(now), s.guards.CalmSignups)
}

// checkEntry is the gate shared by both sign-ups: the terms box, the
// hidden field, the automated-browser check and the proof of work. A bot
// gets the same answer for each, so it cannot tell which one caught it.
func (s *Service) checkEntry(e Entry) error {
	if !e.AcceptTerms {
		return ErrTerms
	}
	if e.Honeypot != "" || s.guards.BlockAutomated && isAutomated(e) {
		return pow.ErrInvalid
	}
	if s.guards.Proofs == nil {
		return nil
	}
	return s.guards.Proofs.Verify(e.Proof.Challenge, e.Proof.Nonce, time.Now())
}

// checkEmailBan refuses an email whose account was banned, then erased
// for good while the ban ran: the erase must not end the ban (review note
// 64). Callers ask it only after allowNewMember, since each answer says
// whether an email was banned: past the limit, that network learns
// nothing more.
func (s *Service) checkEmailBan(ctx context.Context, email string) error {
	if s.EmailBans == nil {
		return nil
	}
	banned, err := s.EmailBans.IsEmailBanned(ctx, s.HashEmail(email))
	if err != nil {
		return fmt.Errorf("check email ban: %w", err)
	}
	if banned {
		return ErrBanned
	}
	return nil
}

// allowNewMember is the per-network gate for a new account from ip: the
// sign-up limit every card has, then the tighter daily cap on accounts. A
// refused account still counts toward a surge.
func (s *Service) allowNewMember(ip string) error {
	s.signupsSeen.add(time.Now())
	key := s.limitKey(ip)
	if !s.signups.Allow(key) {
		return ErrTooManySignups
	}
	if !s.membersByIP.Allow(key) {
		return ErrTooManyAccounts
	}
	return nil
}

// limitKey is the rate-limiter key for a request from ip: the network it
// counts in (limitNetwork), hashed so the limiter holds no address.
func (s *Service) limitKey(ip string) uint64 {
	return bucket(s.HashIP(limitNetwork(ip)))
}

// checkEmailProvider applies the provider rule to a new member's email.
// Sign-in never checks it, so an account made before the rule still works.
func (s *Service) checkEmailProvider(email string) error {
	if s.guards.EmailDomains != nil && !s.guards.EmailDomains.Allows(email) {
		return ErrEmailProvider
	}
	return nil
}

func (s *Service) CreateGuest(ctx context.Context, g GuestSignup) (Session, error) {
	if err := s.guards.Switches.Check(switches.Guests); err != nil {
		return Session{}, err
	}
	if err := s.checkEntry(g.Entry); err != nil {
		return Session{}, err
	}
	ipHash, err := s.admit(ctx, g.Origin)
	if err != nil {
		return Session{}, err
	}
	s.signupsSeen.add(time.Now()) // refused ones count toward a surge too
	if !s.signups.Allow(s.limitKey(g.Origin.IP)) {
		return Session{}, ErrTooManySignups
	}
	profile, err := s.screenedFreeName(ctx, g.Profile)
	if err != nil {
		return Session{}, err
	}
	u, err := s.users.Create(ctx, user.User{
		Kind:         user.KindGuest,
		Role:         user.RoleUser,
		Profile:      profile,
		Country:      s.geo.Country(g.Origin.IP),
		IPHash:       ipHash,
		NetHash:      s.NetHash(g.Origin.IP),
		TermsVersion: user.TermsVersion,
	})
	if err != nil {
		return Session{}, err
	}
	if err := s.claimName(ctx, u); err != nil {
		return Session{}, err
	}
	return s.session(u)
}

// screenedFreeName screens a new profile and refuses a name that someone
// here answers to, online or briefly away, so nobody can join as a person
// who is in the room or about to come back to it. It also refuses a name
// a member owns, online or not, deleted or not: a member's name is theirs
// while the account exists (review note 65). Checked before the password
// is hashed, so a taken name costs no bcrypt time.
func (s *Service) screenedFreeName(ctx context.Context, p user.Profile) (user.Profile, error) {
	profile, err := p.Screened(s.words.Load().Screen)
	if err != nil {
		return user.Profile{}, err
	}
	if s.presence.IsNameInUse(profile.Name) {
		return user.Profile{}, ErrNameInUse
	}
	owned, err := s.users.IsMemberName(ctx, profile.Name)
	if err != nil {
		return user.Profile{}, fmt.Errorf("check member name: %w", err)
	}
	if owned {
		return user.Profile{}, user.ErrNameTaken
	}
	return profile, nil
}

// claimName makes u the only one to answer to its name: a new card takes
// a name its old owner left behind past the rejoin grace, and a member
// signing in takes their own name back from a guest using it. Those guests
// lose their sessions and leave at once, as they cannot come back to that
// name, and they are told why when they try (see sessionEndReason).
func (s *Service) claimName(ctx context.Context, u user.User) error {
	guests, err := s.users.RevokeGuestsNamed(ctx, u.Profile.Name, u.ID)
	if err != nil {
		return fmt.Errorf("revoke guests named like user %d: %w", u.ID, err)
	}
	for _, id := range guests {
		s.presence.Leave(id)
	}
	return nil
}

func (s *Service) Register(ctx context.Context, reg Registration) (user.User, error) {
	if err := s.guards.Switches.Check(switches.Signups); err != nil {
		return user.User{}, err
	}
	if err := s.checkEntry(reg.Entry); err != nil {
		return user.User{}, err
	}
	if err := s.checkEmailProvider(reg.Email); err != nil {
		return user.User{}, err
	}
	ipHash, err := s.admit(ctx, reg.Origin)
	if err != nil {
		return user.User{}, err
	}
	if err := s.allowNewMember(reg.Origin.IP); err != nil {
		return user.User{}, err
	}
	if err := s.checkEmailBan(ctx, reg.Email); err != nil {
		return user.User{}, err
	}
	profile, err := s.screenedFreeName(ctx, reg.Profile)
	if err != nil {
		return user.User{}, err
	}
	u, err := s.createMember(ctx, profile, reg.Email, reg.Password, user.RoleUser, s.geo.Country(reg.Origin.IP), ipHash, s.NetHash(reg.Origin.IP))
	if err != nil {
		return user.User{}, s.explainTakenEmail(ctx, reg.Email, err)
	}
	if u, err = s.withCurrentTerms(ctx, u); err != nil {
		return user.User{}, err
	}
	if err := s.claimName(ctx, u); err != nil {
		return user.User{}, err
	}
	return u, nil
}

var errStaffRole = apperr.New(apperr.Invalid, "staff role must be moderator or admin")

// CreateStaff makes a moderator or admin account. Only the admin calls it
// (the route checks); staff cannot sign themselves up.
func (s *Service) CreateStaff(ctx context.Context, reg Registration, role user.Role) (user.User, error) {
	if !role.AtLeast(user.RoleModerator) {
		return user.User{}, errStaffRole
	}
	return s.createMember(ctx, reg.Profile, reg.Email, reg.Password, role, "", nil, nil)
}

func (s *Service) Login(ctx context.Context, c Credentials) (Session, error) {
	if !c.AcceptTerms {
		return Session{}, ErrTerms
	}
	if _, err := s.admit(ctx, c.Origin); err != nil {
		return Session{}, err
	}
	// Both limits count every attempt, so neither one can be used to probe
	// whether the other is exhausted. A right password gives its try back
	// below: the limits are strict, and only guesses should use them up.
	ipKey, emailKey := s.limitKey(c.Origin.IP), bucket(s.HashEmail(c.Email))
	byIP, byEmail := s.loginsByIP.Allow(ipKey), s.loginsByEmail.Allow(emailKey)
	if !byIP || !byEmail {
		return Session{}, ErrTooManyLogins
	}
	u, err := s.users.GetByEmail(ctx, c.Email)
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		return Session{}, err
	}

	hash := dummyHash
	if err == nil && u.PasswordHash != nil {
		hash = []byte(*u.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(c.Password)) != nil || err != nil {
		return Session{}, ErrInvalidCredentials
	}
	if u.BannedAt(time.Now()) {
		return Session{}, ErrBanned
	}
	// A right password gives its try back once the staff code passes, or
	// when no code was sent yet (the page then asks for it). A wrong code
	// keeps it, so neither a password nor a code can be guessed for free.
	err = s.checkSecondStep(ctx, u, c.Code)
	if err == nil || errors.Is(err, ErrCodeNeeded) {
		s.loginsByIP.Refund(ipKey)
		s.loginsByEmail.Refund(emailKey)
	}
	if err != nil {
		return Session{}, err
	}
	if u.IsDeleted() {
		if !c.Restore {
			return Session{}, accountDeleted(*u.DeletedAt, s.KeepDeleted)
		}
		if u, err = s.restore(ctx, u); err != nil {
			return Session{}, err
		}
	}
	if u.TermsVersion != user.TermsVersion {
		if u, err = s.withCurrentTerms(ctx, u); err != nil {
			return Session{}, err
		}
	}
	// A guest may be using this name: one who joined while the member was
	// away, before members' names were kept for them, or before staff were
	// made with it (CreateStaff). The member takes it back (review note 65).
	if err := s.claimName(ctx, u); err != nil {
		return Session{}, err
	}
	return s.session(u)
}

// checkSecondStep asks staff who turned two-step on for their code. It
// runs after the password, so a code is never checked for a stranger.
func (s *Service) checkSecondStep(ctx context.Context, u user.User, code string) error {
	if s.guards.TwoStep == nil || !u.Role.AtLeast(user.RoleModerator) {
		return nil
	}
	on, err := s.guards.TwoStep.IsOn(ctx, u.ID)
	if err != nil || !on {
		return err
	}
	if code == "" {
		return ErrCodeNeeded
	}
	return s.guards.TwoStep.Check(ctx, u.ID, code)
}

// IsStaffReady reports whether u may use staff tools: u is staff and, with
// StaffTwoStep, has turned the second step on, so a password alone never
// reaches them. It is the one rule for every staff power: the staff routes
// (requireRole), room calls on the socket (internal/chat) and opening
// anyone's image (internal/media). Only staff cost a database read.
func (s *Service) IsStaffReady(ctx context.Context, u user.User) (bool, error) {
	if !u.Role.AtLeast(user.RoleModerator) {
		return false, nil
	}
	if !s.guards.StaffTwoStep || s.guards.TwoStep == nil {
		return true, nil
	}
	return s.guards.TwoStep.IsOn(ctx, u.ID)
}

// withCurrentTerms records that u agreed to the current terms and returns
// u updated to match. Sign-up and sign-in both require the terms box, so
// both keep the stored version current.
func (s *Service) withCurrentTerms(ctx context.Context, u user.User) (user.User, error) {
	if err := s.users.AcceptTerms(ctx, u.ID, user.TermsVersion); err != nil {
		return user.User{}, fmt.Errorf("record terms for user %d: %w", u.ID, err)
	}
	u.TermsVersion = user.TermsVersion
	return u, nil
}

// Resume turns a bearer token into the live user. It is the single check
// used by HTTP and WebSocket: the token must verify, the account must still
// exist and not be deleted, the token must not be revoked, and neither the
// account nor the network may be banned. A delete revokes every token, but
// a write that finished after it (a password change) could sign a token at
// the new version, so a deleted account is refused whatever its token.
func (s *Service) Resume(ctx context.Context, token string, origin Origin) (user.User, error) {
	id, version, err := s.tokens.verify(token)
	if err != nil {
		return user.User{}, err
	}
	// Someone online is answered from memory: reading their row was the
	// last database round trip on every signed-in request. Everyone else,
	// and the socket connecting itself, reads the table.
	u, online := s.presence.OnlineUser(id)
	if !online {
		u, err = s.users.GetByID(ctx, id)
		if errors.Is(err, user.ErrNotFound) {
			return user.User{}, ErrSessionEnded
		}
		if err != nil {
			return user.User{}, err
		}
	}
	if u.TokenVersion != version {
		return user.User{}, s.sessionEndReason(ctx, u)
	}
	if u.IsDeleted() {
		return user.User{}, ErrSessionEnded
	}
	if u.BannedAt(time.Now()) {
		return user.User{}, ErrBanned
	}
	if _, err := s.admit(ctx, origin); err != nil {
		return user.User{}, err
	}
	return u, nil
}

// Logout revokes every token the user holds. Without it a token taken from
// a shared computer keeps working for its whole 24 hours after Leave.
// Nobody is coming back to their chats, so those end at once.
func (s *Service) Logout(ctx context.Context, userID uint64) error {
	return s.endSessions(ctx, userID, s.presence.Leave)
}

// EndSessions revokes every token the user holds, but their chats wait for
// them, as after a dropped connection. Turning two-step sign-in on and an
// admin's two-step reset use it: the person signs straight back in, and
// ending their chats at once would lose them (finding F102).
func (s *Service) EndSessions(ctx context.Context, userID uint64) error {
	return s.endSessions(ctx, userID, s.presence.SignOut)
}

// endSessions revokes userID's tokens, then closes their connection with
// signOut, which decides what becomes of their chats.
func (s *Service) endSessions(ctx context.Context, userID uint64, signOut func(uint64)) error {
	if err := s.users.RevokeTokens(ctx, userID); err != nil {
		return fmt.Errorf("revoke tokens of user %d: %w", userID, err)
	}
	signOut(userID)
	return nil
}

// sessionEndReason explains a revoked token. A guest whose name a member
// took back, or a newer guest took while they were away, must pick a new
// one; anything else (a ban, a role change) just asks them to join again.
func (s *Service) sessionEndReason(ctx context.Context, u user.User) error {
	if u.Kind != user.KindGuest {
		return ErrSessionEnded
	}
	owned, err := s.users.IsMemberName(ctx, u.Profile.Name)
	if err != nil {
		return fmt.Errorf("check member name for user %d: %w", u.ID, err)
	}
	if owned {
		return ErrNameOwned
	}
	claimed, err := s.users.IsGuestNameClaimedSince(ctx, u.Profile.Name, u.ID)
	if err != nil {
		return fmt.Errorf("check name claim for user %d: %w", u.ID, err)
	}
	if claimed {
		return ErrNameClaimed
	}
	return ErrSessionEnded
}

// EnsureAdmin creates the configured admin member, or promotes the member
// that already owns the email. Used once at startup.
func (s *Service) EnsureAdmin(ctx context.Context, email, password, name string) error {
	u, err := s.users.GetByEmail(ctx, email)
	switch {
	case err == nil:
		if u.Role == user.RoleAdmin {
			return nil
		}
		return s.users.SetRole(ctx, u.ID, user.RoleAdmin)
	case !errors.Is(err, user.ErrNotFound):
		return err
	}
	// The bootstrap name may be reserved for everyone else ("admin").
	profile := user.Profile{Name: name, Gender: user.GenderOther, Age: 18}
	_, err = s.createMember(ctx, profile, email, password, user.RoleAdmin, "", nil, nil)
	return err
}

func (s *Service) createMember(ctx context.Context, p user.Profile, email, password string, role user.Role, country string, ipHash, netHash []byte) (user.User, error) {
	hash, err := hashPassword(password)
	if err != nil {
		return user.User{}, err
	}
	return s.users.Create(ctx, user.User{
		Kind:         user.KindMember,
		Role:         role,
		Profile:      p,
		Country:      country,
		Email:        &email,
		PasswordHash: &hash,
		IPHash:       ipHash,
		NetHash:      netHash,
	})
}

// admit rejects banned networks and returns the origin's IP hash.
func (s *Service) admit(ctx context.Context, o Origin) ([]byte, error) {
	h := s.HashIP(o.IP)
	banned, err := s.ipBans.IsIPBanned(ctx, h)
	if err != nil {
		return nil, err
	}
	if banned {
		return nil, ErrBanned
	}
	if s.guards.Anonymizers != nil && s.guards.Anonymizers.IsAnonymous(o.IP) {
		return nil, ErrAnonymous
	}
	return h, nil
}

func (s *Service) session(u user.User) (Session, error) {
	token, err := s.tokens.Issue(u)
	if err != nil {
		return Session{}, err
	}
	return Session{Token: token, User: u}, nil
}

// limitNetwork is the network the sign-up and sign-in limits count ip
// in: the address itself for IPv4, its /64 for IPv6. A home line, or a
// cheap server, gets a whole IPv6 /64 and can send from any address in
// it, so counting each address let one network make accounts, and try
// passwords, without end (review note 79). What is stored and banned
// stays the whole address (admit). An address that does not parse
// counts as it is.
func limitNetwork(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap().WithZone("")
	if a.Is4() {
		return a.String()
	}
	return netip.PrefixFrom(a, 64).Masked().String()
}

// bucket folds an IP hash into a rate-limiter key.
func bucket(h []byte) uint64 {
	var k uint64
	for _, b := range h[:8] {
		k = k<<8 | uint64(b)
	}
	return k
}
