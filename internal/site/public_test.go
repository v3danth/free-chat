package site

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

// A sitemap that lists a page nobody wrote, or leaves one out, sends
// search engines to the wrong place. It lists the home page, Pages() and
// the face maker, and nothing else (docs/go-to-market.md, section 3).
func TestSitemapListsOnlyThePublicPages(t *testing.T) {
	want := []string{"/", "/faces"}
	for _, p := range Pages() {
		want = append(want, p.Path)
	}
	got := sitemapPaths(t, getter(publicMux(t)))
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("sitemap lists %v, want %v", got, want)
	}
}

// A lastmod is honest when it is the day the page's words last changed.
// That cannot be checked from here, but two lies can: a day that is not in
// the calendar, and a day that has not come yet.
func TestSitemapDatesAreRealDays(t *testing.T) {
	today := time.Now().UTC()
	for _, p := range Pages() {
		if problem := updatedProblem(p.Updated, today); problem != "" {
			t.Errorf("%s: Updated %q %s", p.Path, p.Updated, problem)
		}
	}
	sitemap := Sitemap(publicBase, Pages())
	for _, p := range landing() {
		if want := "<loc>" + publicBase + p.Path + "</loc><lastmod>" + p.Updated + "</lastmod>"; !strings.Contains(sitemap, want) {
			t.Errorf("sitemap wants %q", want)
		}
	}
}

// updatedProblem says what is wrong with a page's Updated day, or "".
// The newest day on earth is one ahead of UTC, so a page dated today by
// its writer's clock is not in the future.
func updatedProblem(updated string, today time.Time) string {
	day, err := time.Parse(time.DateOnly, updated)
	if err != nil {
		return "is not a real YYYY-MM-DD day"
	}
	if day.After(today.AddDate(0, 0, 1)) {
		return "is in the future"
	}
	return ""
}

// A check that passes every date proves nothing, so the check is checked.
func TestUpdatedProblemRefusesWrongDays(t *testing.T) {
	today := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	for updated, wantProblem := range map[string]bool{
		"2026-12-11": false,
		"2026-12-12": false, // today already, east of UTC
		"2026-11-19": false,
		"2026-02-31": true,
		"2026-04-31": true,
		"2026-13-01": true,
		"2026-12-13": true,
		"2099-12-31": true,
		"11-12-2026": true,
		"":           true,
	} {
		if got := updatedProblem(updated, today); (got != "") != wantProblem {
			t.Errorf("updatedProblem(%q) = %q, want a problem: %v", updated, got, wantProblem)
		}
	}
}

// Two landing pages that tell the same thing in the same words are one
// page under two addresses, which is what a doorway page is. Each
// paragraph and list item belongs to one page; a page that needs another's
// story names that page instead of retelling it.
func TestLandingPagesDoNotRepeatEachOther(t *testing.T) {
	home := map[string]string{}
	for _, p := range landing() {
		for _, s := range p.Sections {
			for _, text := range slices.Concat(s.Body, s.Items) {
				for _, sentence := range sentences(text) {
					if other, taken := home[sentence]; taken && other != p.Path {
						t.Errorf("%s repeats %s: %q", p.Path, other, sentence)
					}
					home[sentence] = p.Path
				}
			}
		}
	}
}

// sentences splits text at full stops, leaving out pieces too short to be
// a claim of their own ("No camera").
func sentences(text string) []string {
	var out []string
	for _, s := range strings.Split(text, ". ") {
		if s = strings.TrimSuffix(strings.TrimSpace(s), "."); len(strings.Fields(s)) >= 6 {
			out = append(out, s)
		}
	}
	return out
}

// A question asked on two pages has one true answer. Two wordings of what
// a guest must give cannot both be the rule.
func TestSameQuestionHasTheSameAnswerOnEveryPage(t *testing.T) {
	answers, asked := map[string]string{}, map[string]string{}
	for _, p := range landing() {
		for _, qa := range p.FAQ {
			if answer, seen := answers[qa.Q]; seen && answer != qa.A {
				t.Errorf("%q is answered differently on %s and %s", qa.Q, asked[qa.Q], p.Path)
			}
			answers[qa.Q], asked[qa.Q] = qa.A, p.Path
		}
	}
}

var (
	headTitle       = regexp.MustCompile(`<title>([^<]*)</title>`)
	headDescription = regexp.MustCompile(`<meta name="description" content="([^"]*)">`)
	headCanonical   = regexp.MustCompile(`<link rel="canonical" href="([^"]*)">`)
	h1Open          = regexp.MustCompile(`<h1[\s>]`)
)

// knownSnippetGaps are checks a page fails today for a reason outside this
// package: /faces is web/faces.html, sent from disk as it is, so it has no
// canonical link (the file cannot know PUBLIC_URL) and its description is
// short. An entry that starts passing fails the test, so the list cannot
// outlive the gap.
var knownSnippetGaps = map[string][]string{
	"/faces": {"canonical", "description length"},
}

// Search engines show a title up to about 60 characters and a description
// of about 120 to 160; two pages with the same one look like copies. Each
// page the sitemap lists is fetched as a visitor gets it and checked for
// one h1, a canonical link under PUBLIC_URL, and a title and description
// of its own within those limits (docs/go-to-market.md, section 3).
func TestEverySitemapPageHasItsOwnSearchSnippet(t *testing.T) {
	get := getter(publicMux(t))
	titles, descriptions := map[string]string{}, map[string]string{}
	for _, path := range sitemapPaths(t, get) {
		t.Run(path, func(t *testing.T) {
			body := get(path).Body.String()
			title := onlyMatch(t, headTitle, body, "title")
			description := onlyMatch(t, headDescription, body, "description")
			canonical := headCanonical.FindAllStringSubmatch(body, -1)
			problems := map[string]string{}
			if n := len(h1Open.FindAllString(body, -1)); n != 1 {
				problems["h1"] = strconv.Itoa(n) + " h1 headings, want exactly 1"
			}
			if len(canonical) != 1 || canonical[0][1] != publicBase+path {
				problems["canonical"] = fmt.Sprintf("canonical = %v, want one link to %s", canonical, publicBase+path)
			}
			if n := utf8.RuneCountInString(title); n == 0 || n > 60 {
				problems["title length"] = fmt.Sprintf("title is %d characters, want 1 to 60: %q", n, title)
			}
			if n := utf8.RuneCountInString(description); n < 120 || n > 160 {
				problems["description length"] = fmt.Sprintf("description is %d characters, want 120 to 160: %q", n, description)
			}
			if other, taken := titles[title]; taken {
				problems["title of its own"] = "title is the same as on " + other
			}
			if other, taken := descriptions[description]; taken {
				problems["description of its own"] = "description is the same as on " + other
			}
			titles[title], descriptions[description] = path, path

			for _, gap := range knownSnippetGaps[path] {
				if _, open := problems[gap]; !open {
					t.Errorf("%s now passes: take it out of knownSnippetGaps", gap)
				}
				t.Logf("known gap: %s", problems[gap])
				delete(problems, gap)
			}
			for _, problem := range problems {
				t.Error(problem)
			}
		})
	}
}

// onlyMatch is the text of the one place tag matches in body, as a reader
// sees it; a page with none or several fails.
func onlyMatch(t *testing.T, tag *regexp.Regexp, body, name string) string {
	t.Helper()
	m := tag.FindAllStringSubmatch(body, -1)
	if len(m) != 1 {
		t.Errorf("%d %s tags, want exactly 1", len(m), name)
		return ""
	}
	return html.UnescapeString(m[0][1])
}

// everyNetwork is a BLOCK_ANONYMIZERS list that calls every address a VPN
// or a hosting provider.
type everyNetwork struct{}

func (everyNetwork) IsAnonymous(string) bool { return true }

type noIPBans struct{}

func (noIPBans) IsIPBanned(context.Context, []byte) (bool, error) { return false, nil }

type nobodyOnline struct{}

func (nobodyOnline) IsNameInUse(string) bool             { return false }
func (nobodyOnline) OnlineUser(uint64) (user.User, bool) { return user.User{}, false }
func (nobodyOnline) SignOut(uint64)                      {}
func (nobodyOnline) Leave(uint64)                        {}
func (nobodyOnline) UpdateUser(user.User)                {}

type nowhere struct{}

func (nowhere) Country(string) string  { return "" }
func (nowhere) Place(string) geo.Place { return geo.Place{} }

// Googlebot and link-preview bots come from data centres, the same
// networks BLOCK_ANONYMIZERS refuses. The block belongs to sign-up, sign-in
// and signed-in requests (internal/auth); a public page, robots.txt or the
// sitemap that answered 403 to a hosting address would drop Drift out of
// search (docs/go-to-market.md, Technical SEO checklist). The mux here has
// the public pages beside the sign-up routes, as cmd/server/main.go has,
// with a block that refuses every address: sign-up is refused, the public
// pages are not.
func TestPublicPagesAreServedToBlockedNetworks(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	mux := publicMux(t)
	words := filter.NewLive(filter.New(1000, nil))
	svc := auth.NewService(usertest.NewMemory(), auth.NewTokens(secret), noIPBans{}, nobodyOnline{}, nowhere{},
		words, auth.Guards{Anonymizers: everyNetwork{}}, secret)
	auth.Routes(mux, svc, httpx.NewIPResolver(false, nil))
	// 203.0.113.7 is a documentation address, standing in for a crawler's
	// data centre.
	from := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "203.0.113.7:4040"
		mux.ServeHTTP(rec, req)
		return rec
	}

	guest := `{"name":"crawler","gender":"other","age":30,"accept_terms":true}`
	if rec := from(http.MethodPost, "/auth/guest", guest); rec.Code != http.StatusForbidden {
		t.Fatalf("sign-up from a blocked network = %d %s, want 403: the block is not on, so this test proves nothing", rec.Code, rec.Body)
	}
	paths := []string{"/robots.txt", "/sitemap.xml"}
	paths = append(paths, sitemapPaths(t, getter(mux))...)
	for _, path := range paths {
		if rec := from(http.MethodGet, path, ""); rec.Code != http.StatusOK {
			t.Errorf("GET %s from a blocked network = %d, want 200", path, rec.Code)
		}
	}
}
