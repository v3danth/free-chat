package site

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/static"
)

func serve(t *testing.T, cfg Config) func(path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	if err := Routes(mux, cfg); err != nil {
		t.Fatal(err)
	}
	return getter(mux)
}

// getter makes GET requests to h for a client that sends any Host it likes.
func getter(h http.Handler) func(path string) *httptest.ResponseRecorder {
	return func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "drift.test"
		h.ServeHTTP(rec, req)
		return rec
	}
}

var ldScript = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

var placeholder = regexp.MustCompile(`\{(operator|contact|jurisdiction|retention|keep_deleted)\}`)

func TestEveryPageRenders(t *testing.T) {
	get := serve(t, Config{Operator: "Drift Ltd", Contact: "hello@drift.test", Jurisdiction: "England and Wales", Retention: 7 * 24 * time.Hour})
	for _, p := range Pages() {
		t.Run(p.Path, func(t *testing.T) {
			rec := get(p.Path)
			body := rec.Body.String()
			if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("status %d, type %s", rec.Code, rec.Header().Get("Content-Type"))
			}
			// html/template writes ' and + as character references, so
			// the page is compared as a reader sees it.
			shown := html.UnescapeString(body)
			for _, want := range []string{"<title>" + p.Title + "</title>", `<link rel="canonical" href="` + p.Path + `">`, "<h1>" + p.H1 + "</h1>"} {
				if !strings.Contains(shown, want) {
					t.Errorf("missing %s", want)
				}
			}
			if placeholder.MatchString(body) {
				t.Error("a placeholder was left unfilled")
			}
			m := ldScript.FindStringSubmatch(body)
			var ld map[string]any
			if m == nil || json.Unmarshal([]byte(m[1]), &ld) != nil {
				t.Errorf("structured data missing or not JSON: %v", m)
			}
			if len(p.Title) > 70 || len(p.Description) > 170 {
				t.Errorf("title %d or description %d characters is too long for search results", len(p.Title), len(p.Description))
			}
		})
	}
}

func TestLegalPagesShowMissingDetails(t *testing.T) {
	body := serve(t, Config{Retention: 24 * time.Hour})("/terms").Body.String()
	if !strings.Contains(body, "[to be added]") || !strings.Contains(body, "after 1 day") {
		t.Error("an empty operator detail must show as [to be added]")
	}
}

// The privacy page once said the browser keeps "your session and a few
// settings", while it kept up to 30 past chats there (review note 12).
// The numbers come from web/room/convos.js and web/room/letters.js, not
// from DATA_RETENTION, so the test sets retention to 1 day: "7 days" can
// then only come from the browser section.
func TestPrivacyNamesWhatTheBrowserKeeps(t *testing.T) {
	body := serve(t, Config{Retention: 24 * time.Hour})("/privacy").Body.String()
	start := strings.Index(body, "<h2>Stored in your browser</h2>")
	if start < 0 {
		t.Fatal("the privacy page has no Stored in your browser section")
	}
	section, _, _ := strings.Cut(body[start:], "</section>")
	for _, want := range []string{
		"private chats", "up to 30", "last 100 messages", "7 days", "letters you received",
		"nicknames", "people you blocked", "view-once photos you opened", "sound settings",
		"blur and view-once switches", "chat you had open", "random number", "Leave Drift", "earlier visits",
		// The browser's own cache keeps a face for everyone the person saw,
		// named in its address (internal/avatar caches faces for a year).
		"faces of the people you saw", "name in the web address", "where your browser can",
		// What a guest kept goes when another account signs in after it
		// (review note 29), all but the faces in the browser's cache, which
		// a new sign-in does not empty (finding F115).
		"signs in on this browser after a guest, what it kept for that guest is removed",
		"The faces that guest saw are the exception",
		// The card comes back filled in after Leave, by the owner's choice,
		// but never the email (finding F119).
		"name, age, gender and tags you last used", "Your email is not kept after Leave Drift",
		// The device id is kept in three places, one a cookie (finding F121).
		"three places, one of them a cookie",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("Stored in your browser does not say %q", want)
		}
	}
}

// The privacy page promised that a similar device on a banned network is
// banned until the first ban ends, which can be forever (review note 9).
// Only the same browser gets that now; a similar device gets at most 7
// days (moderation autoBanTerms), and the page must say so. A similar
// device also counts only in the first 7 days of the ban, and never again
// for an account a moderator unbanned (review note 31).
func TestPrivacySaysASimilarDeviceBanIsShort(t *testing.T) {
	body := serve(t, Config{Retention: 24 * time.Hour})("/privacy").Body.String()
	start := strings.Index(body, "Two device signals")
	if start < 0 {
		t.Fatal("the privacy page does not name the device signals")
	}
	item, _, _ := strings.Cut(body[start:], "</li>")
	for _, want := range []string{
		"On the same browser, the new account is banned automatically until the first ban ends",
		"On a similar device from the same network, in the first 7 days of that ban, it is banned automatically for at most 7 days",
		"a moderator sees that ban",
		"a similar device never bans that account again",
	} {
		if !strings.Contains(item, want) {
			t.Errorf("the device signals item does not say %q", want)
		}
	}
}

// Deleting an account switches it off, so its owner can bring it back,
// rather than removing it (internal/janitor.Accounts). The page must say
// what goes at once, what stays and how it comes back, and how long a
// deleted account is kept as DELETED_ACCOUNT_DAYS says: not set yet while
// it is 0 (docs/account-deletion.md). A deleted member's name stays
// taken, from guests too (review note 65).
// Nothing erases a member who stops coming, so a member account is kept
// until its owner deletes it or asks (tests-docs TD-2).
func TestPrivacySaysWhatDeletingAnAccountDoes(t *testing.T) {
	keepingSection := func(keep time.Duration) string {
		t.Helper()
		body := serve(t, Config{Retention: 24 * time.Hour, KeepDeleted: keep})("/privacy").Body.String()
		start := strings.Index(body, "<h2>How long we keep it</h2>")
		if start < 0 {
			t.Fatal("the privacy page has no How long we keep it section")
		}
		section, _, _ := strings.Cut(body[start:], "</section>")
		return section
	}
	unset := keepingSection(0)
	for _, want := range []string{
		"Member accounts: kept until you delete yours in Me (see A deleted account below) or ask us to.",
		"switched off at once", "your photos, voice notes and letters (sent and received) are deleted at once",
		"A photo or voice note that a report still needs is kept, hidden, for the moderators",
		"signing in with your email and password brings it back", "If you forget your password, it cannot come back",
		"Nobody else can take its name, not even a guest, and its email stays taken meanwhile.",
		// Review note 64: what a ban leaves once the account is erased.
		"we keep a keyed hash of its email until the ban ends", "we ban the network it signed up from for at most 7 days",
		"is not set yet", "before Drift opens to the public",
	} {
		if !strings.Contains(unset, want) {
			t.Errorf("How long we keep it does not say %q", want)
		}
	}
	for _, stale := range []string{"kept until you ask us to delete yours", "kept while you use them", "Its name and email stay taken", "No new member can take its name"} {
		if strings.Contains(unset, stale) {
			t.Errorf("How long we keep it still says %q", stale)
		}
	}
	set := keepingSection(28 * 24 * time.Hour)
	if !strings.Contains(set, "A deleted account is erased for good 28 days after it was deleted.") || strings.Contains(set, "not set yet") {
		t.Error("with DELETED_ACCOUNT_DAYS=28 the page does not say 28 days")
	}
}

// The privacy page said images are deleted after the retention, but for
// members only the originals behind blurred photos were, so their other
// photos, voice notes and GIFs stayed until the account was deleted
// (server-accounts F5). The janitor now deletes every image nothing needs
// once it was uploaded or last sent before the cutoff (internal/janitor,
// PurgeMedia), and the page names what it keeps: the card photo, and what
// a report still needs.
func TestPrivacySaysHowLongImagesAreKept(t *testing.T) {
	body := serve(t, Config{Retention: 24 * time.Hour})("/privacy").Body.String()
	start := strings.Index(body, "<h2>How long we keep it</h2>")
	if start < 0 {
		t.Fatal("the privacy page has no How long we keep it section")
	}
	section, _, _ := strings.Cut(body[start:], "</section>")
	for _, want := range []string{
		"Messages and letters: deleted automatically after 1 day.",
		"Photos, voice notes and GIFs: deleted automatically 1 day after they were uploaded or last sent, whichever is later.",
		"Your card photo is kept while it is on your card",
		"one that a report still needs is kept until the moderators decide",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("How long we keep it does not say %q", want)
		}
	}
	if stale := "Messages, letters and images: deleted automatically after"; strings.Contains(section, stale) {
		t.Errorf("How long we keep it still says %q", stale)
	}
}

// The privacy page said face blurring runs on our server and fonts come
// from Google. Both stopped being true: faces are blurred in the browser
// with a detector Drift serves (web/media/blur.js), and the fonts are
// Drift's own (web/style.css; the CSP allows fonts only from Drift).
func TestPrivacyNamesOnlyTheOtherServicesUsed(t *testing.T) {
	body := serve(t, Config{Retention: 24 * time.Hour})("/privacy").Body.String()
	start := strings.Index(body, "<h2>Other services involved</h2>")
	if start < 0 {
		t.Fatal("the privacy page has no Other services involved section")
	}
	section, _, _ := strings.Cut(body[start:], "</section>")
	if want := "Face blurring runs in your browser, on your device"; !strings.Contains(section, want) {
		t.Errorf("Other services involved does not say %q", want)
	}
	// The old sentences exactly, so a true sentence that shares a few
	// words with them can still be written.
	for _, stale := range []string{
		"Face blurring runs on our own server; photos are never sent elsewhere to be blurred.",
		"Fonts are loaded from Google Fonts, so your browser contacts Google to download them.",
	} {
		if strings.Contains(body, stale) {
			t.Errorf("the privacy page still says %q", stale)
		}
	}
}

func TestRobotsAndSitemap(t *testing.T) {
	get := serve(t, Config{PublicURL: "https://drift.example"})
	robots := get("/robots.txt").Body.String()
	for _, want := range []string{"Disallow: /media/", "Disallow: /avatar/", "Disallow: /healthz", "Sitemap: https://drift.example/sitemap.xml"} {
		if !strings.Contains(robots, want) {
			t.Errorf("robots.txt missing %q", want)
		}
	}
	sitemap := get("/sitemap.xml").Body.String()
	for _, p := range append(Pages(), Page{Path: "/"}) {
		if !strings.Contains(sitemap, "<loc>https://drift.example"+p.Path+"</loc>") {
			t.Errorf("sitemap missing %s", p.Path)
		}
	}
	if want := "<loc>https://drift.example/</loc><lastmod>" + newestUpdate(Pages()) + "</lastmod>"; !strings.Contains(sitemap, want) {
		t.Errorf("sitemap home page wants %q", want)
	}
}

// webRoot is the web client, which cmd/server serves beside these pages:
// the app at / and the faces page at /faces.
var webRoot = filepath.Join("..", "..", "web")

var sitemapLoc = regexp.MustCompile(`<loc>([^<]+)</loc>`)

const publicBase = "https://drift.example"

// publicMux serves every public page the way cmd/server/main.go does:
// Routes, the web client at / (internal/static) and FacesPage at /faces.
func publicMux(t *testing.T) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	if err := Routes(mux, Config{PublicURL: publicBase}); err != nil {
		t.Fatal(err)
	}
	mux.Handle("GET /", static.New(webRoot, static.WithPublicURL(publicBase)))
	mux.HandleFunc("GET /faces", FacesPage(webRoot, publicBase))
	return mux
}

// sitemapPaths is the path of every page the served sitemap lists.
func sitemapPaths(t *testing.T, get func(string) *httptest.ResponseRecorder) []string {
	t.Helper()
	locs := sitemapLoc.FindAllStringSubmatch(get("/sitemap.xml").Body.String(), -1)
	if len(locs) == 0 {
		t.Fatal("the sitemap lists no pages")
	}
	paths := make([]string, len(locs))
	for i, loc := range locs {
		paths[i] = strings.TrimPrefix(loc[1], publicBase)
	}
	return paths
}

// Every page the sitemap lists must say it is for adults
// (docs/go-to-market.md). Only /terms was checked, and /faces never had
// the tag (finding F82). The pages come from three places, so each is
// fetched from the handler cmd/server/main.go serves it with: Routes, the
// web client at / (internal/static), and FacesPage at /faces.
func TestEverySitemapPageSaysItIsForAdults(t *testing.T) {
	get := getter(publicMux(t))
	for _, path := range sitemapPaths(t, get) {
		rec := get(path)
		switch {
		case rec.Code != http.StatusOK:
			t.Errorf("%s: status %d", path, rec.Code)
		case !strings.Contains(rec.Body.String(), `<meta name="rating" content="adult">`):
			t.Errorf("%s does not say it is for adults (meta rating)", path)
		}
	}
}

// homeSnippets finds what search results and link previews show of the
// home page: its description, og:description and structured data.
var homeSnippets = regexp.MustCompile(`<meta (?:name|property)="(?:og:)?description" content="([^"]*)"|"description":"([^"]*)"`)

// leavePromise is a promise that a card goes when you leave.
var leavePromise = regexp.MustCompile(`(?i)\b(gone|deleted|disappears|erased)\b[^.]*\b(when|once) you leave\b`)

// Leave Drift only signs the device out; a guest card stays until the
// janitor deletes it DATA_RETENTION after the last visit. The enter card
// stopped saying "gone when you leave" (finding F80), but the home page's
// search snippet still said it, from web/index.html.
func TestHomePageNeverSaysACardGoesWhenYouLeave(t *testing.T) {
	page := getter(static.New(webRoot))("/").Body.String()
	snippets := homeSnippets.FindAllStringSubmatch(page, -1)
	if len(snippets) == 0 {
		t.Fatal("the home page has no description")
	}
	for _, m := range snippets {
		if text := m[1] + m[2]; leavePromise.MatchString(text) {
			t.Errorf("the home page promises a card goes when you leave: %q", text)
		}
	}
}

// The Host header is the caller's to choose; without PUBLIC_URL nothing
// may echo it, and there is no sitemap to point anywhere.
func TestNoPublicURLNeverUsesTheHost(t *testing.T) {
	get := serve(t, Config{})
	for _, path := range []string{"/robots.txt", "/chat-with-strangers"} {
		if body := get(path).Body.String(); strings.Contains(body, "drift.test") {
			t.Errorf("%s echoes the request host", path)
		}
	}
	if strings.Contains(get("/robots.txt").Body.String(), "Sitemap:") {
		t.Error("robots.txt names a sitemap that is not served")
	}
	if code := get("/sitemap.xml").Code; code != http.StatusNotFound {
		t.Errorf("sitemap without PUBLIC_URL = %d, want 404", code)
	}
	withURL := serve(t, Config{PublicURL: "https://drift.example"})("/anonymous-chat").Body.String()
	if !strings.Contains(withURL, `<link rel="canonical" href="https://drift.example/anonymous-chat">`) {
		t.Error("canonical link must use PUBLIC_URL")
	}
}

// Public pages ask Chrome to prerender the app on hover, and stay fresh
// for a returning visitor while refetched in the background.
func TestPagesPrerenderTheApp(t *testing.T) {
	get := serve(t, Config{})
	page := get("/chat-with-strangers")
	if cc := page.Header().Get("Cache-Control"); !strings.Contains(cc, "stale-while-revalidate") {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if got := page.Header().Get("Speculation-Rules"); got != `"/speculation-rules.json"` {
		t.Fatalf("Speculation-Rules = %q", got)
	}
	rules := get("/speculation-rules.json")
	var parsed struct {
		Prerender []struct {
			Eagerness string `json:"eagerness"`
		} `json:"prerender"`
	}
	if ct := rules.Header().Get("Content-Type"); ct != "application/speculationrules+json" {
		t.Fatalf("rules Content-Type = %q", ct)
	}
	if err := json.Unmarshal(rules.Body.Bytes(), &parsed); err != nil || len(parsed.Prerender) != 1 || parsed.Prerender[0].Eagerness != "moderate" {
		t.Fatalf("rules = %s, %v", rules.Body, err)
	}
}

// A ban watches the network the account was made on (finding F123), and
// the privacy page says so.
func TestPrivacyNamesTheNetworkWatch(t *testing.T) {
	body := serve(t, Config{Retention: 24 * time.Hour})("/privacy").Body.String()
	for _, want := range []string{"network your account was made on", "watched for 7 days", "waits 30 minutes",
		// The extra traits in the print's parts (finding F124).
		"taskbar or dock", "calendar and number system", "rounds a few sums",
		// The render print, and that it bans only with two parts (finding F129).
		"render print", "hidden picture", "graphics chip", "silent test sound", "fonts are installed",
		"same render print together with two of the three parts"} {
		if !strings.Contains(body, want) {
			t.Errorf("the privacy page does not say %q", want)
		}
	}
}
