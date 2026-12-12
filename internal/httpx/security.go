package httpx

import (
	"net/http"
	"strings"

	"github.com/v3danth/free-chat/internal/apperr"
)

// gifHosts serve the previews in the GIF picker. The browser loads them
// directly, so they must be allowed as images; imported GIFs are served by
// Drift itself.
const gifHosts = "https://*.giphy.com"

// ContentSecurityPolicy is the policy every response carries. Scripts,
// styles, fonts, workers and connections may only come from Drift itself,
// so injected markup cannot load or run anything. Images also allow blob:
// (private photos are drawn from fetched blobs) and data:.
//
// The JSON-LD blocks in index.html and the site pages need no hash: a
// <script type="application/ld+json"> is data, which browsers never run,
// so script-src does not apply to it.
//
// publicURL adds the socket's origin to connect-src. Newer browsers already
// count same-host ws: and wss: as 'self'; older ones (Safari before 15.4)
// need it spelled out. Without a public URL (development) 'self' is used.
func ContentSecurityPolicy(publicURL string) string {
	connect := "'self'"
	if socket := socketOrigin(publicURL); socket != "" {
		connect += " " + socket
	}
	// 'wasm-unsafe-eval' lets pages compile WebAssembly, which the face
	// detector for photo blur needs (web/media/blur.js); it still allows
	// scripts only from this origin, and no eval of strings. media-src
	// allows blob: for voice notes, fetched with the session token and
	// played from memory, like photos (web/media/voice.js).
	return "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; img-src 'self' blob: data: " + gifHosts +
		"; media-src 'self' blob:; font-src 'self'; connect-src " + connect +
		"; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'"
}

// socketOrigin turns https://drift.example into wss://drift.example.
func socketOrigin(publicURL string) string {
	origin := strings.TrimRight(publicURL, "/")
	if rest, ok := strings.CutPrefix(origin, "https://"); ok {
		return "wss://" + rest
	}
	if rest, ok := strings.CutPrefix(origin, "http://"); ok {
		return "ws://" + rest
	}
	return ""
}

// permissions turns off the browser features Drift never uses, for the
// page and for anything framed in it, so injected markup cannot ask for
// the camera or the visitor's place. The microphone (voice notes, calls)
// and the clipboard keep the browser's default: this origin only.
const permissions = "camera=(), geolocation=(), payment=(), usb=(), display-capture=(), browsing-topics=()"

// SecurityHeaders sets the browser protections on every response: the
// content policy, no framing (clickjacking), no MIME sniffing, and no
// full URLs leaking to other sites in the Referer header. Three more keep
// other sites away: they cannot embed Drift's files or read them through
// a side channel (Cross-Origin-Resource-Policy), cannot keep a handle on
// a Drift window they opened (Cross-Origin-Opener-Policy), and unused
// device features are off (Permissions-Policy). With https (the public
// address is https://), browsers are also told to use HTTPS only for the
// next year (HSTS), so nobody can be talked down to plain HTTP; browsers
// ignore that header on a plain HTTP page, such as development.
//
// There is no Access-Control-Allow-Origin on purpose. Drift's page and
// its API share one origin, so the right CORS policy is the browser's
// default: no other site may read an answer.
func SecurityHeaders(policy string, https bool) func(http.Handler) http.Handler {
	// Every request runs this, so the values are built once and shared:
	// Header.Set would allocate a fresh slice per header per request. The
	// slices have capacity 1, so a later Add copies instead of writing here.
	csp, deny, sameOrigin, nosniff := []string{policy}, []string{"DENY"}, []string{"same-origin"}, []string{"nosniff"}
	features := []string{permissions}
	var hsts []string
	if https {
		hsts = []string{"max-age=31536000"}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h["Content-Security-Policy"] = csp
			h["X-Frame-Options"] = deny
			h["Referrer-Policy"] = sameOrigin
			h["X-Content-Type-Options"] = nosniff
			h["Cross-Origin-Resource-Policy"] = sameOrigin
			if isForAPage(r) {
				h["Cross-Origin-Opener-Policy"] = sameOrigin
				h["Permissions-Policy"] = features
			}
			if hsts != nil {
				h["Strict-Transport-Security"] = hsts
			}
			next.ServeHTTP(w, r)
		})
	}
}

// isForAPage reports whether the answer may be shown as a page. Two of
// the headers only mean something there, and they are 135 bytes that a
// script, an image or an API answer would carry for nothing; HAProxy
// sends every header in full each time. A browser says what a request is
// for; a client that does not say is treated as asking for a page.
func isForAPage(r *http.Request) bool {
	dest := r.Header["Sec-Fetch-Dest"]
	return len(dest) == 0 || dest[0] == "document"
}

// RefuseCrossSiteWrites answers 403 to a POST, PUT, PATCH or DELETE that a
// browser sent from another site's page. Sign-in travels in a header that
// another site cannot set, so this is not about stolen sessions: it stops
// a hostile page from making its visitors' browsers sign up, report or
// log in here from their own addresses. GET is always let through (the
// socket checks its own origin), and so is a request with no browser
// headers, such as the bots and the load test.
//
// publicURL is trusted by name as well, for a proxy that rewrites Host.
//
// net/http's CrossOriginProtection applies the same rule; this one is
// written out because that one parses the Origin as a URL for a browser
// without Sec-Fetch-Site (an allocation and 300 ns), and every request
// passes here.
func RefuseCrossSiteWrites(publicURL string) func(http.Handler) http.Handler {
	trusted := strings.TrimRight(publicURL, "/")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isCrossSiteWrite(r, trusted) {
				Error(w, errCrossSite)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// isCrossSiteWrite reports whether r changes something and was sent by a
// browser from a page of another site. A browser from 2023 on says so
// itself (Sec-Fetch-Site); for an older one the Origin's host is compared
// with the Host the request was sent to.
func isCrossSiteWrite(r *http.Request, trusted string) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	origin := ""
	if o := r.Header["Origin"]; len(o) > 0 {
		origin = o[0]
	}
	if origin != "" && origin == trusted {
		return false
	}
	if site := r.Header["Sec-Fetch-Site"]; len(site) > 0 {
		// "none" is a person's own action: an address typed, a bookmark.
		return site[0] != "same-origin" && site[0] != "none"
	}
	if origin == "" {
		return false
	}
	_, host, _ := strings.Cut(origin, "://")
	return host != r.Host
}

var errCrossSite = apperr.New(apperr.Forbidden, "this request came from another site")

// NoIndex keeps search engines off every page, for a staging server: a
// second copy of the site in search results would compete with the real
// one and leak test data.
func NoIndex(next http.Handler) http.Handler {
	noindex := []string{"noindex, nofollow"}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header()["X-Robots-Tag"] = noindex
		next.ServeHTTP(w, r)
	})
}

// NoStore keeps a response out of every cache. Signed-in answers carry
// personal data (GET /me has the email) or a token, which must never be
// kept by a shared proxy or the browser's disk cache. A handler that needs
// a different policy sets its own after this.
func NoStore(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

// ClearSiteCache asks the browser to empty this site's HTTP cache when
// this answer arrives (Clear-Site-Data). Leave and deleting an account
// need it: the cache keeps a face for everyone the person saw, with their
// name in its address, which the next person on a shared computer could
// read. Only the cache: local storage keeps the device number that
// recognises a banned browser. A browser that does not know the header
// ignores it. Call it before the status is written.
func ClearSiteCache(w http.ResponseWriter) {
	w.Header().Set("Clear-Site-Data", `"cache"`)
}

// AlwaysClearSiteCache is ClearSiteCache on every answer of next, a
// refusal too. Leave uses it, since the page leaves whatever the server
// says.
func AlwaysClearSiteCache(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ClearSiteCache(w)
		next(w, r)
	}
}
