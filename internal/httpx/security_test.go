package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	h := SecurityHeaders(ContentSecurityPolicy("https://drift.example"), true)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/terms", nil))
	want := map[string]string{
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "same-origin",
		"X-Content-Type-Options": "nosniff",
		// F159: other sites cannot embed or probe Drift's files, cannot
		// keep a handle on its window, and unused features are off.
		"Cross-Origin-Resource-Policy": "same-origin",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Permissions-Policy":           "camera=(), geolocation=(), payment=(), usb=(), display-capture=(), browsing-topics=()",
		// The CORS policy is the browser's default: nobody else may read.
		"Access-Control-Allow-Origin": "",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, part := range []string{"default-src 'self'", "connect-src 'self' wss://drift.example", "frame-ancestors 'none'",
		"object-src 'none'", "base-uri 'none'", "form-action 'self'", "img-src 'self' blob: data:", "font-src 'self'"} {
		if !strings.Contains(csp, part) {
			t.Errorf("policy missing %q: %s", part, csp)
		}
	}
	// Whole keywords: 'wasm-unsafe-eval' (compiling WebAssembly, for the
	// face detector) is allowed; JavaScript eval and inline scripts are not.
	for _, banned := range []string{"'unsafe-inline'", "'unsafe-eval'", "'unsafe-hashes'"} {
		if strings.Contains(csp, banned) {
			t.Errorf("policy allows %s: %s", banned, csp)
		}
	}
	if !strings.Contains(csp, "script-src 'self' 'wasm-unsafe-eval';") {
		t.Errorf("scripts must come only from this origin: %s", csp)
	}
}

func TestSocketOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://drift.example/": "wss://drift.example",
		"http://localhost:8080":  "ws://localhost:8080",
		"":                       "",
	} {
		if got := socketOrigin(in); got != want {
			t.Errorf("socketOrigin(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNoStore(t *testing.T) {
	rec := httptest.NewRecorder()
	NoStore(func(http.ResponseWriter, *http.Request) {})(rec, httptest.NewRequest(http.MethodGet, "/me", nil))
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
}

// Only the cache: "storage" would also wipe the device number that
// recognises a banned browser. The wrapper sends it on a refusal too.
func TestClearSiteCache(t *testing.T) {
	rec := httptest.NewRecorder()
	refuse := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }
	AlwaysClearSiteCache(refuse)(rec, httptest.NewRequest(http.MethodPost, "/auth/logout", nil))
	if got := rec.Result().Header.Get("Clear-Site-Data"); got != `"cache"` {
		t.Errorf(`Clear-Site-Data = %q, want "cache"`, got)
	}
}

// HSTS goes out only when the site is served over HTTPS.
func TestStrictTransportSecurity(t *testing.T) {
	for _, https := range []bool{true, false} {
		h := SecurityHeaders("default-src 'self'", https)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		got := rec.Header().Get("Strict-Transport-Security")
		if want := map[bool]string{true: "max-age=31536000", false: ""}[https]; got != want {
			t.Errorf("https=%v: Strict-Transport-Security = %q, want %q", https, got, want)
		}
	}
}

func TestNoIndex(t *testing.T) {
	rec := httptest.NewRecorder()
	NoIndex(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Fatalf("X-Robots-Tag = %q", got)
	}
}

// F159: the two page-only headers go on a page, and to a client that
// does not say what it wants, and not on a script, an image or an API call.
func TestPageOnlyHeaders(t *testing.T) {
	h := SecurityHeaders("default-src 'self'", true)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for dest, onPage := range map[string]bool{"": true, "document": true, "script": false, "image": false, "empty": false, "websocket": false} {
		req := httptest.NewRequest("GET", "/", nil)
		if dest != "" {
			req.Header.Set("Sec-Fetch-Dest", dest)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		for _, name := range []string{"Permissions-Policy", "Cross-Origin-Opener-Policy"} {
			if got := rec.Header().Get(name) != ""; got != onPage {
				t.Errorf("Sec-Fetch-Dest %q: %s sent = %v, want %v", dest, name, got, onPage)
			}
		}
		// These guard every kind of answer.
		for _, name := range []string{"Content-Security-Policy", "Cross-Origin-Resource-Policy", "X-Content-Type-Options"} {
			if rec.Header().Get(name) == "" {
				t.Errorf("Sec-Fetch-Dest %q: %s is missing", dest, name)
			}
		}
	}
}

// F159: a write sent by another site's page is refused; reads, the site's
// own writes and clients that are not browsers go through.
func TestRefuseCrossSiteWrites(t *testing.T) {
	guard := RefuseCrossSiteWrites("https://drift.example")
	h := SecurityHeaders("default-src 'self'", true)(guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	cases := []struct {
		name, method string
		headers      map[string]string
		want         int
	}{
		{"another site posts", "POST", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"a sister subdomain posts", "POST", map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "https://x.drift.example"}, http.StatusForbidden},
		{"an old browser, another site", "DELETE", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"the site's own page posts", "POST", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "https://drift.example"}, http.StatusNoContent},
		{"an old browser, the site's own page", "POST", map[string]string{"Origin": "https://drift.example"}, http.StatusNoContent},
		{"behind a proxy that rewrote Host", "POST", map[string]string{"Origin": "https://drift.example", "Host": "10.0.0.7:8080"}, http.StatusNoContent},
		{"a bot or the load test", "POST", nil, http.StatusNoContent},
		{"a sandboxed page (Origin: null)", "POST", map[string]string{"Origin": "null"}, http.StatusForbidden},
		{"the same host on plain HTTP, old browser", "POST", map[string]string{"Origin": "http://drift.example"}, http.StatusNoContent},
		{"a typed address or bookmark", "POST", map[string]string{"Sec-Fetch-Site": "none"}, http.StatusNoContent},
		{"another site reads", "GET", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, http.StatusNoContent},
		{"another site asks first (preflight)", "OPTIONS", map[string]string{"Origin": "https://evil.example", "Access-Control-Request-Method": "POST"}, http.StatusNoContent},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "https://drift.example/api/v1/reports", nil)
		for k, v := range c.headers {
			if k == "Host" {
				req.Host = v
				continue
			}
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
		// Refused or not, no answer ever opens the API to another site,
		// and a refusal still carries the protections.
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s: Access-Control-Allow-Origin = %q, want none", c.name, got)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: the answer lost its security headers", c.name)
		}
	}
}

// headerOnly is a response that keeps its headers and drops the rest, so
// the benchmark measures the middleware and not a recorder.
type headerOnly struct{ header http.Header }

func (w headerOnly) Header() http.Header       { return w.header }
func (headerOnly) Write(p []byte) (int, error) { return len(p), nil }
func (headerOnly) WriteHeader(int)             {}

// BenchmarkSecuredRequest is the cost every request pays before its
// handler runs. The owner's limit for F159 was 100 ns added to a request.
func BenchmarkSecuredRequest(b *testing.B) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	headers := SecurityHeaders(ContentSecurityPolicy("https://drift.example"), true)
	guard := RefuseCrossSiteWrites("https://drift.example")
	get := httptest.NewRequest("GET", "https://drift.example/app.js", nil)
	get.Header.Set("Sec-Fetch-Dest", "script")
	page := httptest.NewRequest("GET", "https://drift.example/", nil)
	page.Header.Set("Sec-Fetch-Dest", "document")
	post := httptest.NewRequest("POST", "https://drift.example/api/v1/reports", nil)
	post.Header.Set("Sec-Fetch-Site", "same-origin")
	post.Header.Set("Origin", "https://drift.example")
	oldPost := httptest.NewRequest("POST", "https://drift.example/api/v1/reports", nil)
	oldPost.Header.Set("Origin", "https://drift.example")
	for _, c := range []struct {
		name string
		h    http.Handler
		r    *http.Request
	}{
		{"bare/get", next, get},
		{"headers/get", headers(next), get},
		{"headers+guard/get", headers(guard(next)), get},
		{"headers+guard/page", headers(guard(next)), page},
		{"headers+guard/post", headers(guard(next)), post},
		{"headers+guard/post-old-browser", headers(guard(next)), oldPost},
	} {
		b.Run(c.name, func(b *testing.B) {
			w := headerOnly{header: make(http.Header, 16)}
			b.ReportAllocs()
			for b.Loop() {
				clear(w.header)
				c.h.ServeHTTP(w, c.r)
			}
		})
	}
}
