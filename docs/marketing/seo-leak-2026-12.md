# What the 2024 Google Search leak teaches Drift

Written 2026-12-11. This goes further than the older note,
[seo-leak.md](seo-leak.md), and corrects it in two places (marked below).
The pages and decisions it refers to are in `internal/site`,
`web/index.html` and [go-to-market.md](../go-to-market.md), section 3.

How to read the labels: **[read]** means the claim was read on the source
page. **[memory]** means it comes from memory or a search summary, because
the page could not be opened. Nobody on this project opened the leaked
documents themselves; everything here comes from published write-ups.

## 1. What the leak is, and what it is not

- **What it is.** Documentation for Google's internal "Content Warehouse
  API". It was published in Google's own Elixir API client on GitHub in
  March 2024, most likely by Google's automated tooling, and removed on
  7 May 2024. It is about 2,500 pages, listing 2,596 modules and 14,014
  attributes (stored fields). [read: iPullRank, The Register]
- **Not source code.** It names fields and gives short descriptions. It
  does not show how any score is worked out.
- **No weights.** Nothing says how much a field counts, or whether it
  counts at all. Mike King, the main analyst: "We do not know how features
  are weighted." [read]
- **Real, but with a warning.** Google confirmed the documents are real
  and cautioned against "inaccurate assumptions about Search based on
  out-of-context, outdated, or incomplete information". It would not
  discuss single fields. [read: The Register, Search Engine Roundtable]
- **Stored is not the same as used.** A field may be live, a test, old, or
  only used for news, local or shopping results. Patrick Stox (Ahrefs):
  "Having some features or information stored does not mean they're used
  in ranking." [read]

One correction to the older note: it said the leak's authenticity "was
never fully confirmed". Google did confirm it. What stays unknown is use
and weight.

## 2. How strong is each claim?

| Claim | Strength | Why |
|---|---|---|
| The documents are real Google documentation | Well supported | Google confirmed it [read] |
| Google uses click data in ranking (NavBoost) | Well supported | Also in sworn testimony in the US v. Google trial, outside the leak [read, second-hand; the transcript was not read] |
| NavBoost keeps about 13 months of clicks and cannot help a page that has no clicks | Supported, not checked by us | From write-ups of the trial testimony [read: SE Ranking; memory: Search Engine Land] |
| A page's click-through rate directly moves its rank | Analyst's reading, disputed | Stox says nothing shows this; NavBoost "is made to predict which pages and features will be clicked" [read] |
| goodClicks, badClicks, lastLongestClicks mean "stayed" and "bounced back" | Analyst's reading | The names exist; the meanings are inferred [read] |
| siteAuthority is a site-wide quality score used in ranking | Analyst's reading | The field exists; how it is made or used is unknown. It is not shown to be a link score [read] |
| hostAge means every new site is held back (a "sandbox") | Analyst's reading, disputed | The description says it is used "to sandbox fresh spam in serving time". Stox reads that as a spam measure only [read] |
| Chrome visits feed ranking | Analyst's reading | A "site-level Chrome views" field exists; its use is not shown [read] |
| A title that matches the search helps (titlematchScore) | Analyst's reading | The field's stated purpose is to measure the match [read] |
| A site that sticks to one topic does better (siteFocusScore, siteRadius) | Analyst's reading | The descriptions exist; the effect is inferred [read] |
| Links from fresher, higher-tier pages count more | Analyst's reading | King's reading of a sourceType field [read] |
| Long pages are cut off at a token limit; short pages get an originality score | Analyst's reading | Fields are documented; the advice built on them is not [read] |
| A porn demotion exists | Analyst's reading | Listed by name with no detail. It adds nothing to Google's public SafeSearch pages [read] |
| Authors are a ranking signal | Speculation | Author fields exist; nothing shows ranking use [read] |
| Google pushes small sites down (smallPersonalSite) | Speculation | The field is described as a promotion score, with no definition [read] |
| What triggers the "nav", "SERP" and other demotions | Speculation | King marks his own explanations as guesses [read] |
| Whitelists for travel, Covid and elections; Chrome built to collect clicks | Not verified | From Rand Fishkin's post, which could not be opened [memory] |
| "Clicks are now stronger than links" | Speculation | With no weights, "strongest" cannot be read from the leak [read: Search Engine Journal] |

## 3. What Drift should do, in order

Each item names the file or page and the number to watch. "Search
Console" means Google Search Console, set up after the domain is chosen.
The page-view counter in `internal/site` (path plus referrer host only) is
planned in go-to-market.md section 5 and is not built yet.

1. **Give the home page real HTML.** `web/index.html` still has only
   `<div id="app"></div>` in the body and no canonical link
   (go-to-market.md, fixes 1 and 2). People who search the brand name land
   here, so it is the page where click signals start. This is ordinary
   good practice; the leak only makes it more urgent.
   *Measure:* `curl` the home page and see the H1 and pitch in the
   response; Search Console's URL Inspection shows the same text.

2. **Win the brand name before anything else.** A new site has no click
   history, and NavBoost only acts on results that are already shown and
   clicked [read: SE Ranking]. The one search Drift can win early is its
   own name. Build `/about`, add `Organization` and `WebSite` data to the
   home page (fix 10), and settle the name: Salesloft's "Drift" still owns
   "drift chat" (ceo-review-2026-12-10.md). Posters, creators and press
   all create brand searches. Evidence that brand searches lift other
   rankings is weak (one sponsored post); do this because it is the
   reachable win.
   *Measure:* Search Console impressions and position for searches that
   contain the brand name, weekly.

3. **Make the title match the search, and the first screen answer it.**
   In `internal/site/pages.go` each `Title` already starts with the search
   phrase ("Chat with strangers, free and without sign-up | Drift"). Do
   the same for every new page, and apply fix 6 ("Random text chat
   without the roulette"). The `Lede` must say at once what Drift is, so
   nobody goes back to Google.
   *Measure:* click-through rate per page and search in Search Console;
   share of landing views that open the form (`GET /auth/challenge`
   counts divided by page views, once the counter exists).

4. **Launch small and grow slowly.** `Sitemap()` in `internal/site/site.go`
   lists the home page, four landing pages, two legal pages and `/faces`.
   Keep it near that size at launch. Add `/safety`, `/omegle-alternative`
   and `/about` next, and one city page only when that city room has
   people in it. Google itself says a new site that publishes a lot at
   once is indexed slowly [read: Search Engine Roundtable, Nov 2026]. The
   hostAge reading points the same way, but is disputed.
   *Measure:* Search Console "Pages" report: indexed pages against
   "crawled, currently not indexed".

5. **Keep the indexed pages non-explicit and keep user content out of
   search.** Google says a site can be classed as explicit because of what
   users post, and that a blur which can be removed does not help
   [read: Google Search Central]. Drift has no public profile, room or
   photo pages, and `Robots()` blocks `/media/`, `/avatar/` and `/me`.
   Keep it so. Any future public page with user content needs moderation
   or `noindex` first.
   *Measure:* a test in `internal/site/site_test.go` that the sitemap
   lists only pages from `Pages()`, `/` and `/faces`; a manual `site:`
   search each month.

6. **Stay on one topic.** Every page in `Pages()` is about adults chatting
   with strangers safely. Do not add a general blog. The support for this
   (siteFocusScore) is an analyst's reading, but it costs nothing.
   *Measure:* review the sitemap when a page is added; each new page must
   name the Drift feature it describes.

7. **Earn a few links from pages that people visit.** The plan already
   has Show HN, Product Hunt and listings, with a target of 20 to 40
   linking domains by day 90. The leak's reading is that a link from a
   fresh, well-read page counts for more than many from dead ones. Do not
   chase volume.
   *Measure:* Search Console "Links" report; referrer hosts in the
   page-view counter.

8. **Put the answer early on each page.** Long pages may be cut off. The
   current pages are short and lead with the point. Keep new pages the
   same.
   *Measure:* none needed; check at review.

## 4. What Drift already does

- Four real landing pages in `internal/site/pages.go`, each about
  something Drift does, with titles that lead with the search phrase.
- Canonical links built from `PUBLIC_URL`, never from the request's Host
  header (`site.go`; `TestNoPublicURLNeverUsesTheHost`).
- A sitemap whose `lastmod` changes only when a page changes, and a
  `robots.txt` that keeps crawlers off the API, media and faces
  (`TestRobotsAndSitemap`).
- `<meta name="rating" content="adult">` on every page the sitemap lists
  (`TestEverySitemapPageSaysItIsForAdults`). This is a decided choice.
- No age gate in front of the public pages, so Googlebot can read them.
- Fast pages: Brotli, caching, self-hosted fonts, and prerender rules for
  the app (`TestPagesPrerenderTheApp`).
- Real 404s, a `noindex` header on staging (`httpx.NoIndex`), and the VPN
  block limited to sign-up so crawlers are not refused.
- The no-doorway rule, written down in go-to-market.md and
  growth/search-land-grab.md.

## 5. What not to do

- **Do not buy or fake clicks.** Click bots, "search for Drift and click
  us" campaigns and paid click panels are manipulation under Google's
  spam policies. Stox reports that click tests he has seen went "right
  back to normal".
- **Do not mass-produce city pages.** Google's doorway policy names
  "pages targeted at specific regions or cities that funnel users to one
  page". A city page is allowed here only when the city room is live and
  the page shows it. No country pages, no page per tag.
- **Do not use AI to write many pages at once.** That is scaled content
  abuse, and it also looks like "fresh spam" on a new host.
- **Do not buy an old or expired domain for its age.** The hostAge line
  is about spam, and Google has a policy against expired-domain abuse
  [memory]. Register the brand domain early because launch needs it, not
  for age. This softens the older note's "age may help".
- **Do not buy links or build link networks** to raise "siteAuthority".
  Nobody knows how that field is made.
- **Do not invent authors or expert bios.** Author fields are not shown
  to affect ranking, and fake people would break the trust the pages
  promise.
- **Do not change page dates without changing the page.** `Updated` in
  `pages.go` must stay honest.
- **Do not show Googlebot different content** from what people see. That
  is cloaking. Letting it past an age gate is fine; a different page is
  not.
- **Do not move a penalised idea to a subdomain or second site.** Google
  counts that as getting around its policies. The spare keyword domains
  should only redirect.
- **Do not add Google Analytics to "measure clicks".** The privacy page
  says no trackers.

## 6. Open questions

- Which fields are live in ranking, and with what weight? Nobody outside
  Google knows.
- Is any of it still current? The documentation is from early 2024.
- How long does a new adult-rated site take to settle? Google says "it
  can take a bit of time" and gives no number. Our guess is months.
- The adult tag is on every page. Google says the tag hides a page from
  SafeSearch users whatever it contains. The landing pages are not
  explicit, so Drift gives up SafeSearch traffic by choice. Should a
  future explicit area sit on its own subdomain, as Google advises for
  mixed sites? Not decided.
- Section 5 of the older note (whitelists) rests on Fishkin's post, which
  we could not read. Treat it as unverified until someone reads it.
- Do brand searches help other rankings? Plausible, weakly sourced.
- The trial details on NavBoost (13 months, sliced by country and device)
  were read second-hand. Check the testimony before quoting them.

## 7. Sources

Read on the page:

- https://ipullrank.com/google-algo-leak
- https://www.theregister.com/2024/05/29/internal_google_search_documents/
- https://www.seroundtable.com/google-confirmed-search-leak-37476.html
- https://www.seroundtable.com/google-search-data-leak-37462.html
- https://www.seroundtable.com/google-new-sites-time-value-42489.html
- https://ahrefs.com/blog/google-documents-leaked-seos-are-making-some-wild-assumptions
- https://www.searchenginejournal.com/google-search-leak-conflicting-signals-unanswered-questions/517669/
- https://www.searchenginejournal.com/google-data-leak-clarification/517711/
- https://www.searchenginejournal.com/google-validates-leak-igniting-questions-around-search-transparency/518006/
- https://www.searchenginejournal.com/google-new-site-ranking-algorithm/345342/
- https://www.searchenginejournal.com/similarweb-branded-seo-in-2025-spa/527378/ (sponsored post)
- https://seranking.com/blog/navboost/
- https://gizmodo.com/google-search-seo-leak-gatekeeps-internet-1851508410
- https://developers.google.com/search/docs/specialty/explicit/guidelines
- https://developers.google.com/search/docs/specialty/explicit/troubleshooting
- https://developers.google.com/search/docs/essentials/spam-policies
- https://developers.google.com/search/docs/fundamentals/creating-helpful-content

Not read (the site refused the request); claims from these are marked
[memory]:

- https://sparktoro.com/blog/an-anonymous-source-shared-thousands-of-leaked-google-search-api-documents-with-me-everyone-in-seo-should-see-them/
- https://searchengineland.com/google-search-document-leak-ranking-442617
- https://searchengineland.com/google-responds-to-leak-documentation-lacks-context-442705
- https://searchengineland.com/how-google-search-ranking-works-pandu-nayak-435395

[Back to the marketing plan](README.md)
