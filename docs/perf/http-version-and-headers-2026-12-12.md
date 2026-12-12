# HTTP version and headers: what is best for Drift (2026-12-12)

Asked by the owner on 2026-12-12: which HTTP version gives the best
performance, and which header settings.

This page is research and a reading of Drift's own config. Nothing here
was load tested. Each line says where it comes from. "To test" means it
needs a real server with HAProxy; the test machine has none.

## The short answer

| Question | Answer |
|---|---|
| Pages and files | HTTP/2, as today |
| The chat socket | Its own HTTP/1.1 connection. Today HAProxy puts it inside the HTTP/2 connection by default; one line turns that off |
| HTTP/3 | Not now. A real gain on phone networks for the first page, but it costs CPU and the socket cannot use it |
| HAProxy to Drift | HTTP/1.1 on localhost, as today |
| Headers | Caching is already right. The security policy is half of every response's headers; keep it, and send the page-only headers on pages only |

## 1. Where Drift stands

| Hop | Version today |
|---|---|
| Browser to HAProxy, pages and files | HTTP/2, or HTTP/1.1 for old browsers (`alpn h2,http/1.1`) |
| Browser to HAProxy, the chat socket | inside the HTTP/2 connection in Chrome 91+, Firefox and Safari 26+ (see section 2); HTTP/1.1 elsewhere |
| HAProxy to Drift | HTTP/1.1, no TLS, localhost |
| On Render | Render's edge speaks HTTP/2 to browsers and HTTP/1.1 to Drift. Nothing can be set |

Response header sizes, measured on the local server:

| Response | Header bytes | Of that, the security policy |
|---|---|---|
| The page `/` | 593 | 290 |
| `/app.js` | 605 | 290 |
| `/style.css` | 644 | 290 |
| `/privacy` | 689 | 290 |
| `/healthz` | 517 | 290 |

## 2. The chat socket and HTTP/2

A WebSocket used to always open its own HTTP/1.1 connection. That has
changed:

- Chrome (since 91), Firefox and Safari (since 26.0) can open a WebSocket
  inside an HTTP/2 connection that is already there, when the server says
  it may (RFC 8441).
- HAProxy says so by default since 2.4. So on Drift's own box, most
  sockets already share one connection with the page's files.
- Every load test of Drift used plain HTTP/1.1 sockets. The shared path
  has never been tested here.

Why sharing is a risk for a chat:

- **One lost packet stalls everything on the connection.** The socket
  waits behind a file download, and the other way round.
- **Safari 26 has open bugs on this path:** a socket that fails when a
  request to the same server runs at the same moment, sockets that fail
  with Private Relay on iOS 26.1, and a socket that hangs after the tab
  comes back from the background. iOS 26.0 also got HTTP 400 behind some
  load balancers (fixed in 26.1).
- **A field report:** a GitLab user saw Chrome stall with many tabs after
  HAProxy began to carry sockets over HTTP/2.

What sharing saves: one TCP and TLS handshake for each visit, and one
connection's memory in HAProxy.

**Recommendation: give the socket its own connection.** One line in
HAProxy's `global` section:

```
h2-workaround-bogus-websocket-clients
```

Browsers then open the socket as HTTP/1.1, which is the path Drift was
measured on. Pages and files stay on HTTP/2. To test on the server:
HAProxy's memory for each person with and without the line.

## 3. HTTP/3

What it gives (published numbers, none for a page as small as Drift's):

- A faster first connection, most on slow phone networks: Cloudflare
  measured time to first byte 176 ms against 201 ms; Wix measured the
  connection up to 33% faster and the largest paint up to 20% better.
- No stall across streams when a packet is lost.

What it costs:

- **CPU.** Google put QUIC at about twice the CPU of TLS over TCP. Fastly
  got it level with careful tuning. The work moves from the kernel into
  HAProxy.
- **The socket cannot use it.** Only Safari 26 can open a WebSocket over
  HTTP/3, and HAProxy 3.4 cannot carry one. So each person would hold two
  connections: QUIC for the page and TCP for the chat.
- **The first visit is HTTP/2 anyway**, unless the domain has an HTTPS DNS
  record that names HTTP/3.
- HAProxy does not move a connection when a phone changes from Wi-Fi to
  mobile data, which is one of HTTP/3's main selling points.
- It needs Ubuntu 26.04 (OpenSSL 3.5.2 or newer) and UDP port 443 open.

**Recommendation: not now.** Drift is one page that browsers keep for a
year after the first visit, and the chat stays on TCP. The gain is one
faster first page load; the cost is CPU on a box where CPU is the limit.
Worth a test on the real server later, for the landing pages, because a
faster first paint helps search ranking. The lines to add then:

```
bind quic4@:443 ssl crt /etc/haproxy/certs/ alpn h3
bind quic6@:443 ssl crt /etc/haproxy/certs/ alpn h3
http-response set-header alt-svc "h3=\":443\";ma=900"
```

On Render, the edge in front (Cloudflare) already offered HTTP/3 on one
host we checked. Render does not document it and has no setting for it.

## 4. HAProxy to Drift

Stay with HTTP/1.1 on localhost. HAProxy's manual says HTTP/2 to the
server is tied to one visitor's session by default, so it shares little,
and the socket would need HTTP/1.1 anyway. No measurement was found that
shows a gain on localhost.

HAProxy's HTTP/2 settings (`tune.h2.*`, `tune.bufsize`): the manual says
to leave each one at its default, and Drift's page uses a handful of
streams. Nothing to change.

## 5. TLS handshake

| Item | Finding | Do |
|---|---|---|
| OCSP stapling | Let's Encrypt ended it on 2025-08-06 | nothing; Drift's config has none |
| Certificate type | An ECDSA certificate is about 400 bytes smaller than RSA, and the chain is a third smaller | certbot makes ECDSA by default; check on the server with `openssl x509 -noout -text` |
| Post-quantum key share | 1,216 bytes from the browser, so the first message is two packets: about 4% slower handshake on desktop, 9% on Android | keep; it is the safe choice and browsers send it anyway |
| Certificate compression | new in HAProxy 3.4, on `auto` | nothing |
| 0-RTT (early data) | saves a round trip on a return visit, but a request can be replayed, and iOS 26.5 had a bug with it | no |

## 6. Headers

Already right (from [browser-research-2026-12.md](browser-research-2026-12.md)):
hashed files are kept for a year and marked `immutable`, the page
revalidates with an ETag, public pages use `stale-while-revalidate`,
text is packed with Brotli at build time, and updates use dictionary
compression in Chrome and Firefox.

New findings:

- **The security policy is sent in full on every response, in every HTTP
  version.** HTTP/2 and HTTP/3 can shrink a repeated header to one or two
  bytes, but HAProxy's encoder does not do that for response headers
  (read from its source). So 290 of about 600 header bytes repeat each
  time.
  - Drift keeps the policy on every response all the same. It protects
    more than pages: a worker script and an image opened on its own are
    covered by the policy on their own response.
  - A page load is about six responses, once; after that the files come
    from the browser's cache. The cost is about 1.7 KB for each first
    visit.
- **Headers that only mean something on a page go on pages only.**
  `Permissions-Policy` and `Cross-Origin-Opener-Policy` (added today,
  F159) are 135 bytes. Browsers say what a request is for
  (`Sec-Fetch-Dest`), so Drift sends the two only for a page, and to
  clients that do not say.
- **HSTS preload.** With `includeSubDomains; preload` and the domain on
  the browsers' list, even the very first visit skips the plain HTTP
  redirect. Removal takes months, so it waits for the domain to be
  chosen. The owner decides.
- **zstd.** Safari reads it since 26.3, so all three browsers do. Brotli
  at build time is still smaller for files; nothing to change.
- **Early Hints.** Safari allows only `preconnect` in them. Drift's files
  are on the same origin and the page is served from memory. No.
- **The HTTPS DNS record** matters only with HTTP/3.

## 7. To do

| # | What | Where | State |
|---|---|---|---|
| 1 | Give the socket its own connection | `deploy/haproxy.cfg` | done in the file; to test on the server |
| 2 | Page-only headers on pages only | `internal/httpx/security.go` | done (F159) |
| 3 | Check the certificate is ECDSA | the server | when there is a server |
| 4 | HTTP/3 for the landing pages | `deploy/haproxy.cfg` | later, with a test |
| 5 | HSTS preload | `internal/httpx/security.go` | the owner decides, after the domain |

## Could not be confirmed

- A measured gain or loss for a socket inside HTTP/2 against its own
  connection.
- HAProxy's CPU for each byte over QUIC against TCP.
- An HTTP/3 measurement for a page of about 40 KB on a phone.
- Which versions Render's edge uses for sockets, and to Drift.

## Sources

- docs.haproxy.org/3.4/configuration.html
- github.com/haproxy/haproxy (v3.4.0: `src/hpack-enc.c`, `src/qpack-enc.c`, `src/h3.c`, `INSTALL`)
- chromestatus.com/feature/6251293127475200 and /5080537855688704
- developer.apple.com/documentation/safari-release-notes/safari-26-release-notes
- bugs.webkit.org: 298616, 302823, 302561, 308073
- bugzilla.mozilla.org: 1867006, 1815545, 1876271
- gitlab.com/gitlab-org/gitlab/-/issues/579007
- blog.cloudflare.com/http-3-vs-http-2 and /pq-2025
- research.google/pubs/the-quic-transport-protocol-design-and-internet-scale-deployment
- fastly.com/blog/measuring-quic-vs-tcp-computational-efficiency
- pulse.internetsociety.org/en/blog/measuring-http-3-real-world-performance
- letsencrypt.org/2025/08/06/ocsp-service-has-reached-end-of-life
- hstspreload.org
- render.com/docs/web-services
- github.com/mdn/browser-compat-data (8.1.13)
