package site

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func serve(t *testing.T, cfg Config) func(path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	if err := Routes(mux, cfg); err != nil {
		t.Fatal(err)
	}
	return func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "drift.test"
		mux.ServeHTTP(rec, req)
		return rec
	}
}

var ldScript = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

var placeholder = regexp.MustCompile(`\{(operator|contact|jurisdiction|retention)\}`)

func TestEveryPageRenders(t *testing.T) {
	get := serve(t, Config{Operator: "Drift Ltd", Contact: "hello@drift.test", Jurisdiction: "England and Wales", Retention: 7 * 24 * time.Hour})
	for _, p := range Pages() {
		t.Run(p.Path, func(t *testing.T) {
			rec := get(p.Path)
			body := rec.Body.String()
			if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("status %d, type %s", rec.Code, rec.Header().Get("Content-Type"))
			}
			for _, want := range []string{"<title>" + escape(p.Title) + "</title>", `<link rel="canonical" href="` + p.Path + `">`, "<h1>" + escape(p.H1) + "</h1>"} {
				if !strings.Contains(body, want) {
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

func escape(s string) string { return strings.ReplaceAll(s, "'", "&#39;") }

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
	} {
		if !strings.Contains(section, want) {
			t.Errorf("Stored in your browser does not say %q", want)
		}
	}
}

// The privacy page promised that a similar device on a banned network is
// banned until the first ban ends, which can be forever (review note 9).
// Only the same browser gets that now; a similar device gets at most 7
// days (moderation autoBanTerms), and the page must say so.
func TestPrivacySaysASimilarDeviceBanIsShort(t *testing.T) {
	body := serve(t, Config{Retention: 24 * time.Hour})("/privacy").Body.String()
	start := strings.Index(body, "Two device signals")
	if start < 0 {
		t.Fatal("the privacy page does not name the device signals")
	}
	item, _, _ := strings.Cut(body[start:], "</li>")
	for _, want := range []string{
		"On the same browser, the new account is banned automatically until the first ban ends",
		"On a similar device from the same network, it is banned automatically for at most 7 days",
		"a moderator sees that ban",
	} {
		if !strings.Contains(item, want) {
			t.Errorf("the device signals item does not say %q", want)
		}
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
	if !strings.Contains(get("/terms").Body.String(), `<meta name="rating" content="adult">`) {
		t.Error("public pages must say they are for adults")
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
