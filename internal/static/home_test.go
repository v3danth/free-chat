package static

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// realWeb is the client the repo ships, so these tests read the home page
// people get and not a stand-in.
const realWeb = "../../web"

var ldBlock = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

// ldTypes parses every JSON-LD block of page and returns each thing in
// them by its @type.
func ldTypes(t *testing.T, page string) map[string]map[string]any {
	t.Helper()
	things := map[string]map[string]any{}
	add := func(thing map[string]any) {
		kind, _ := thing["@type"].(string)
		things[kind] = thing
	}
	for _, m := range ldBlock.FindAllStringSubmatch(page, -1) {
		var block map[string]any
		if err := json.Unmarshal([]byte(m[1]), &block); err != nil {
			t.Fatalf("JSON-LD does not parse: %v\n%s", err, m[1])
		}
		graph, ok := block["@graph"].([]any)
		if !ok {
			add(block)
			continue
		}
		for _, g := range graph {
			add(g.(map[string]any))
		}
	}
	return things
}

// homePages serves the real home page both ways it is served: module by
// module (development) and bundled (a live site).
func homePages(t *testing.T, publicURL string) map[string]string {
	t.Helper()
	bundled, err := NewBundled(realWeb, WithPublicURL(publicURL))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"dev":     get(New(realWeb, WithPublicURL(publicURL)), "/", nil).Body.String(),
		"bundled": get(bundled, "/", nil).Body.String(),
	}
}

// A reader that runs no script (a link preview, a search engine's first
// pass) must still get the headline, the pitch and the links.
func TestHomePageHasItsWordsInTheHTML(t *testing.T) {
	for mode, page := range homePages(t, "") {
		if n := strings.Count(page, "<h1>"); n != 1 || !strings.Contains(page, "<h1>Flirt on your terms.</h1>") {
			t.Errorf("%s: want the one headline in the HTML, found %d <h1>", mode, n)
		}
		for _, want := range []string{
			`<meta name="rating" content="adult">`,
			`<li>A private chat opens only when you answer the knock.</li>`, `adults 18 and over`,
			`<a href="/chat-with-strangers">`, `<a href="/omegle-alternative">`, `<a href="/text-chat">`, `<a href="/terms">`, `<a href="/privacy">`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: home page lacks %s", mode, want)
			}
		}
		if strings.Contains(page, "Y99") {
			t.Errorf("%s: home page names another site", mode)
		}
	}
}

func TestHomePageStructuredData(t *testing.T) {
	for mode, page := range homePages(t, "https://drift.example/") {
		things := ldTypes(t, page)
		for _, kind := range []string{"WebApplication", "Organization", "WebSite"} {
			if things[kind]["name"] != "Drift" {
				t.Errorf("%s: %s name = %v, want Drift", mode, kind, things[kind]["name"])
			}
		}
		for _, kind := range []string{"Organization", "WebSite"} {
			if got := things[kind]["url"]; got != "https://drift.example/" {
				t.Errorf("%s: %s url = %v", mode, kind, got)
			}
			// Nothing that does not exist: no logo file, no social profiles.
			for _, invented := range []string{"logo", "sameAs"} {
				if _, ok := things[kind][invented]; ok {
					t.Errorf("%s: %s has %s", mode, kind, invented)
				}
			}
		}
		if n := strings.Count(page, `<link rel="canonical" href="https://drift.example/">`); n != 1 {
			t.Errorf("%s: want one canonical link from PUBLIC_URL, found %d", mode, n)
		}
	}
}

// Anyone can point a domain at the server, so the page never calls the
// request's host its own (the rule internal/site follows too).
func TestHomePageWithoutPublicURLNeverUsesTheHost(t *testing.T) {
	bundled, err := NewBundled(realWeb)
	if err != nil {
		t.Fatal(err)
	}
	for mode, s := range map[string]*Server{"dev": New(realWeb), "bundled": bundled} {
		for _, path := range []string{"/", "/index.html"} {
			page := get(s, "http://drift.test"+path, nil).Body.String()
			if strings.Contains(page, "drift.test") || strings.Contains(page, `rel="canonical"`) {
				t.Errorf("%s %s: page has a canonical link or echoes the host", mode, path)
			}
			things := ldTypes(t, page)
			for _, kind := range []string{"Organization", "WebSite"} {
				if things[kind]["name"] != "Drift" {
					t.Errorf("%s %s: no %s", mode, path, kind)
				}
				if _, ok := things[kind]["url"]; ok {
					t.Errorf("%s %s: %s has a url without PUBLIC_URL", mode, path, kind)
				}
			}
		}
	}
}

func TestWithSiteHead(t *testing.T) {
	got, err := withSiteHead([]byte("<head>\n</head><body></body>"), `https://drift.example/"><x`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), `"><x`) {
		t.Errorf("address not escaped: %s", got)
	}
	if !strings.HasSuffix(string(got), "</script>\n</head><body></body>") {
		t.Errorf("tags must go at the end of the head: %s", got)
	}
	plain := []byte("<!doctype html><title>Drift</title>")
	if got, _ := withSiteHead(plain, "https://drift.example"); string(got) != string(plain) {
		t.Errorf("a page with no head changed: %s", got)
	}
	// Only the home page gets them, not every index.html under it.
	if isHomePage("/docs/") || isHomePage("/docs/index.html") || !isHomePage("/") || !isHomePage("/index.html") {
		t.Error("isHomePage")
	}
}
