# Fingerprinting for bans: research (2026-12-08)

This is research, not legal advice. A lawyer should check the law section before launch. Items marked "(not checked)" came from memory and were not confirmed by a search this session. Check them before you rely on them.

## Review changes in this version

- Repo facts were checked against `web/core/device.js`. They are correct. The platform trait reads `navigator.userAgentData.platform` first and falls back to `navigator.platform`.
- Firefox: since Firefox 145 (Nov 2025), some fingerprinting protection is on in normal windows too, not only in private windows and Strict mode (not checked).
- Chrome: the claim that IP Protection was dropped is softened. Google's Oct 2025 update retired most Privacy Sandbox APIs. Whether IP Protection for incognito is still planned is not confirmed (not checked).
- Private-window detection through the storage quota is mostly fixed in Chrome since about 2020 (not checked). Recommendation 4 now treats it as a weak and unreliable hint.
- The battery signal is not dead everywhere. Chrome still has the Battery API, but it gives almost no stable information.
- devicePixelRatio and zoom: this is confirmed for Chrome and Firefox on desktop. Safari page zoom may not change it (not checked).
- BIPA lists retina, iris, fingerprint, voiceprint, and hand or face geometry. Typing rhythm is not clearly covered. It is still risky under GDPR as biometric data.
- Art. 22 applies only to decisions with legal or "similarly significant" effects. A ban from a paid or important service may qualify, so the advice stays the same.

## The question

Can Drift fingerprint everything, collecting every signal a browser gives out, so that banned people cannot come back?

Short answer: no, and it would not help much.
- Browsers now add noise to the strongest signals or hide them. This hits hardest on the iPhone, Brave and Firefox, which are the browsers privacy-minded evaders use.
- On real sites, only about a third of prints are unique. Many innocent people would share a print with a banned person.
- In the EU and UK, every signal you read must be "strictly necessary", or you need consent. Collecting everything fails that test.

What does help:
- a print made of separate parts that are scored, not one hash
- a few cheap, stable signals
- a device id kept in more than one place
- network signals
- friction after a ban
- review by a moderator

## What Drift has today

- **Device id.** A random UUID kept in localStorage (`web/core/device.js:16-23`). It is strong, but only within one browser profile. A private window, clearing site data or using a different browser gives a new id. A match bans the new account until the old ban ends.
- **Print.** One SHA-256 hash over 9 coarse traits (`device.js:28-38`): screen size (sides sorted), colorDepth, devicePixelRatio, time zone, languages, hardwareConcurrency, deviceMemory, platform (from userAgentData.platform, or navigator.platform as a fallback) and maxTouchPoints. Canvas and audio are left out on purpose (`device.js:25-26`).
- **Server.** `internal/device/device.go` stores keyed hashes only.
  - A print match on its own only shows up in `GET /admin/evasion` (`Suspects`: last 7 days, at most 200 rows).
  - A print match plus the same ip_hash, within the first 7 days of a moderator's ban, gives an automatic ban of at most `MaxIPBan` (7 days). That ban names the account it matched (`internal/moderation/service.go:570-585`).
  - Staff are exempt. A new kind of match falls back to the short ban.
- **Network.** IP bans, VPN blocking, IPv6 /64 grouping.
- **Privacy page.** `internal/site/legal.go:93` names the traits. Any new signal must update that text and SPEC.md section 3 in the same change.

Weak points:
1. It is all or nothing. If one trait changes, the whole hash changes. In Chrome and Firefox on desktop, devicePixelRatio changes with page zoom (Ctrl+ or Ctrl-), so zooming alone breaks the print. This is a real false-negative bug.
2. The id lives only in localStorage, so clearing that one store resets it.
3. Changing the print's inputs makes existing bans stop matching. Add new signals as a new kind of hash and leave the existing print as it is.

## Every signal

How to read the tables:
- **Unique:** low means under about 3 bits, medium about 3 to 7 bits, high more than 7 bits. These are rough figures from EFF Panopticlick and AmIUnique.
- **Stable:** whether the value stays the same for weeks.
- **S or C:** S means the server sees it. C means client JavaScript has to read it.
- **Spoof:** how easy it is to fake or change. "Easy" means an extension, a private window or a setting is enough.

### Seen by the server

| Signal | How unique | How stable | Chrome / Safari / Firefox / Brave | Cost | Spoof |
|---|---|---|---|---|---|
| IP address (S) | high | low to medium (mobile CGNAT rotates it; home IPs last days to weeks) | Same in all four. Safari iCloud Private Relay hides it for paid users. | free | easy (VPN, mobile data) |
| ASN / ISP, city (S) | low to medium | high | same in all four | cheap (offline database) | medium |
| User-Agent (S) | low now | changes with each browser update | Frozen in Chrome and Safari. Firefox RFP sends a generic one. Brave copies Chrome's. | free | easy |
| UA Client Hints: model, platform version (S or C) | medium; the Android model is strong | medium | Chromium only (Chrome, Edge, Brave; Brave limits them). None in Safari or Firefox. | free | easy |
| Accept-Language (S) | low to medium | high | same in all four; RFP sends en-US | free | easy |
| Header order, Sec-Fetch, GPC (S) | low | high | tells browser families apart | free | hard for people |
| TLS JA4 (S) | low for people: it names the browser, not the person | medium | one value per browser version | cheap if HAProxy passes it on | hard for people, easy for bots (uTLS, curl_cffi) |
| HTTP/2 fingerprint (S) | low | medium | per browser | cheap | hard for people |
| TCP/OS fingerprint, p0f or JA4T (S) | low (OS family only) | high | per OS; a VPN hides it | medium (needs raw SYN data) | hard |

### Read by client JavaScript

| Signal | How unique | How stable | Chrome / Safari / Firefox / Brave | Cost | Spoof |
|---|---|---|---|---|---|
| Canvas render hash | high (about 8 bits, the top signal in AmIUnique) | medium; driver and OS updates change it | Chrome: real value. Safari 26: noise, on by default. Firefox: noise in private windows and Strict, and partly in normal windows since 145 (not checked). Brave: noise per site and session. | 5 to 20 ms | easy |
| WebGL renderer and vendor | medium to high | high | Chrome: real GPU on Windows and Android. Safari: "Apple GPU" on every iPhone. Firefox and Brave: rounded or hidden. | cheap | medium |
| WebGL parameters and extension list | medium | high | small changes in Firefox and Brave | cheap | medium |
| WebGL render hash | high | medium | noise in Safari, Brave and Firefox FPP | 20 to 50 ms | easy |
| WebGPU adapter info and limits | medium | high | Chrome yes. Safari 26 yes. Firefox 141+ on Windows (not checked). | cheap | medium |
| Audio (OfflineAudioContext) hash | medium (about 5 bits) | high | noise in Safari and Brave | 10 to 50 ms | easy |
| Installed fonts | high on desktop, weak on phones | high | Chrome: full. Safari and Firefox FPP: system fonts only. Brave: limited. | 50 to 200 ms | medium |
| Screen size, colorDepth | medium | medium (monitors change) | Safari 26 may report reduced values (not checked) | free | easy |
| devicePixelRatio | low | low on desktop (changes with zoom in Chrome and Firefox) | same in all four | free | easy |
| availWidth / availHeight (taskbar or dock size) | low to medium | high | Firefox RFP rounds it | free | easy |
| Time zone, Intl locale, calendar | low to medium | high | RFP sets UTC | free | easy |
| navigator.languages | low to medium | high | Brave reduces the list | free | easy |
| hardwareConcurrency, deviceMemory | low | high | Brave randomises them. Safari and Firefox FPP cap the core count. Safari and Firefox have no deviceMemory. | free | easy |
| platform, maxTouchPoints, pointer and hover | low | high | same in all four | free | easy |
| Media queries (reduced motion, contrast, color-gamut, dynamic-range, forced-colors) | low each, 3 to 5 bits together | high (leave out prefers-color-scheme, which flips with auto dark mode) | same in all four | free | easy |
| Math precision (tan, sinh, expm1) | low (JS engine and CPU family) | high | same in all four | free | hard |
| Speech voices list | medium to high on desktop | high | Chrome and Safari: full list. Firefox RFP: reduced. | cheap (async) | medium |
| Media devices count (no labels) | low | medium | Safari and Brave hide some of it | cheap | easy |
| Codecs, DRM key systems | low to medium | medium | per browser | cheap | hard |
| Storage quota bucket, private-mode flag | 0 to 2 bits | medium | Chrome made incognito quota look normal around 2020; detection is unreliable now (not checked) | cheap | n/a |
| Feature detection (which APIs exist) | low to medium (gives the browser version) | low | per version | cheap | hard |
| Extension probing | medium | medium | Chrome MV3 and Firefox random extension URLs limit it | medium | medium |
| Plugins / mimeTypes | almost zero (the list has been fixed since 2022) | high | fixed in all four | free | n/a, a dead signal |
| Battery API | near zero (level and charging state change all the time) | none | Chrome only; removed from Firefox and never in Safari | n/a | n/a, a dead signal |
| Sensor calibration error (phones) | was high | high | needs permission on iOS and is mostly fixed now | medium | hard |
| Typing rhythm, mouse and touch movement | medium to high per person | medium | works in all four | costly | hard |
| Writing style (stylometry) | medium to high | high | works in all four | costly, and needs message text | medium |
| Supercookies (HSTS, favicon, ETag cache) | storage tricks, not prints | until cleared | partitioned per site in modern browsers | cheap | easy to clear |

Key research numbers:
- **Uniqueness depends on who you measure.** Panopticlick (2010) found 83.6% of browsers unique. AmIUnique (2016) found 89.4% on desktop and 81% on mobile. A study of about 2 million real users on a big French site (Gomez-Boix 2018) found only 33.6% unique, and far fewer on mobile.
- **Prints drift.** FP-STALKER (2018) found that many prints change within days to weeks. Linking the changed parts with weighted rules still tracked browsers for about 50 days or more on average. Lesson: store the parts separately and score them. Do not use one hash. (The exact share that changes, about 45%, was not checked.)
- **Do not add up bits.** Google's WWW 2024 study of tens of millions of Chrome browsers found that adding each API's entropy greatly overstates the total, because the signals are correlated.
- **FingerprintJS on stability.** With the open-source version, exact-match hashes become unstable after about 4 weeks. The paid version lasts longer because it adds server signals, stored ids and fuzzy matching.

## What browsers block

- **Chrome.** It froze the UA string (Chrome 101 to 113). Detail now comes only through Client Hints, which a site must ask for. In Oct 2025 Google retired most of Privacy Sandbox. Chrome adds no fingerprint noise by default and does not hide the IP in normal windows. Whether IP Protection for incognito will still ship is unclear (not checked). Chrome is the easiest browser to fingerprint, and incognito changes almost none of these values.
- **Safari.** Advanced Fingerprinting Protection started in Private Browsing in Safari 17. Since Safari 26 / iOS 26 (Sept 2025) it is on for all browsing by default. It adds noise to canvas, WebGL and audio, and it reduces screen and device data. Reports differ on how much of this applies to first-party scripts like Drift's. Every iOS browser runs on WebKit, so Chrome on an iPhone looks like Safari. Two iPhones of the same model and iOS version are close to identical: the GPU shows as "Apple GPU", the fonts are the same, and screen sizes fall into only about 10 to 15 groups.
- **Firefox.** It blocks known fingerprinting scripts by default. Full fingerprinting protection (canvas noise, fewer fonts, a capped core count) is on in private windows and in ETP Strict. Since Firefox 145 (Nov 2025), a smaller set of protections is also on in normal windows (not checked). The resistFingerprinting setting (used by Tor Browser and Mullvad Browser) makes all users look the same: UTC time zone, en-US, rounded window size and a generic UA.
- **Brave.** "Farbling" adds noise to canvas, WebGL and audio, and randomises the core count. The noise changes per site and per session, so a print will not match after a restart.

What this means for Drift: canvas, WebGL and audio hashes change from session to session on Safari, Brave and often Firefox. Those hashes would help only on stock Chrome, which is the browser where the device id already works best. On iPhones, a print alone cannot tell people apart.

## What the law allows

- **EU (ePrivacy Art. 5(3) and GDPR).** EDPB Guidelines 2/2023 (final version Oct 2024) say that a script reading screen, fonts, canvas or WebGL counts as "gaining access" to the device. That needs consent unless it is strictly necessary for a service the user asked for. Security that the user asked for can fit that exemption, but you must argue it signal by signal. A random security id fits best. A wide print fits worst. Under GDPR the basis is legitimate interest (Art. 6(1)(f); recitals 47 and 49 name fraud prevention and network security). It needs:
  - a written legitimate interests assessment
  - data minimisation
  - short retention
  - a right to object
  - probably a DPIA, because this is an 18+ sexual service, it tracks people across sessions, and it can exclude them automatically
- **Automated decisions (Art. 22).** This applies to decisions with legal or similarly significant effects, and a ban may count. Do not ban on a fuzzy match alone. Keep a human in the loop and offer an appeal.
- **Signals the server gets anyway** (IP, User-Agent, TLS and HTTP traits) do not involve reading the device. Only GDPR applies to them, so they carry the lowest risk.
- **UK (PECR and UK GDPR).** In Dec 2024 the ICO called Google's ad fingerprinting change "irresponsible". The ICO's guidance on storage and access technologies says fingerprinting is covered. It lists security and fraud prevention as likely to be strictly necessary. The Data (Use and Access) Act 2025 adds consent exceptions with a "sole purpose" condition: if the data is also used for anything else, consent is needed. Commencement regulations decide when these exceptions apply.
- **India (DPDP Act 2023, Rules notified Nov 2025).** There is no general legitimate-interest basis. Use clear, itemised notice and consent at sign-up. Most duties apply about 18 months after the Rules, so around May 2027.
- **US.** CCPA counts "probabilistic identifiers" and IP addresses as personal information. Security and integrity is an allowed purpose. Disclose what you collect and how long you keep it. Under FTC Act s.5 the code must match the privacy page. Illinois BIPA covers retina, iris, fingerprint, voiceprint, and hand or face geometry. It does not clearly cover typing rhythm, and it does not cover device prints. Typing rhythm can still be biometric data under GDPR.
- **Native apps.** Apple bans fingerprinting even with consent (App Store user privacy rules). Use DeviceCheck or App Attest instead. DeviceCheck keeps 2 bits per device for each developer, and they survive a reinstall. On Android, use Play Integrity plus the app set ID.
- **The privacy page must say:**
  - what is collected (by category)
  - that it is used only for safety, never for ads or analytics, and never sold
  - the legal basis
  - a concrete retention period that matches the code
  - that a moderator reviews matches, and how to appeal
  - the user's rights, and that deletion may be refused while a ban is active
  - a contact
  - that no third party does the fingerprinting

## How people evade bans and what real apps do

How banned users come back, easiest first:

| Method | Effort | Beats device id | Beats print | Beats IP / VPN ban |
|---|---|---|---|---|
| Private window | none | yes | usually no (Safari 26 and Firefox private may change it) | no |
| Clear data or switch browser | low | yes | partly | no |
| Wi-Fi to mobile data, router restart | low | no | no | yes |
| VPN or proxy | low | no | no | Drift blocks known VPNs; home-IP proxies get through |
| Another device | medium | yes | yes | depends on the network |
| Factory reset or new phone | medium to high | yes | mostly no on a phone of the same model | depends |
| Antidetect browsers plus home proxies | high, and paid | yes | yes | yes |
| Emulators or cloud phones | high | yes | yes | yes |

The paid tools at the bottom are mostly used by spammers and scammers, not by one angry user.

What real apps do:
- **Twitch.** "Suspicious User Detection" (2021) flags likely evaders. Their messages are either shown to moderators only or marked for monitoring. It does not ban them automatically. This is the model to copy.
- **Reddit.** A ban evasion filter for each community sends likely evaders to a mod queue, with a confidence setting (not checked).
- **Discord.** Phone verification plus IP and account linking.
- **Tinder and dating apps.** Phone number, selfie checks, device and payment signals (not checked).
- **Omegle-style chats.** Mostly IP bans and cookies, which is why they were easy to evade. Omegle closed in Nov 2023 (not checked).
- **Industry pattern.** Combine IP, device and behaviour. No single signal is enough.
- **Fingerprint Pro (paid).** It claims 99.5% accuracy, but that is the vendor's own figure. It is near certain only while its stored id survives. In private mode it falls back to probabilistic matching, which is less accurate. The open-source version is far weaker. Turnstile stops bots, not banned humans.

## Recommendation

Do not fingerprint everything. Here is a ranked list of what to add:

1. **Fix the print first.** Send separate keyed hashes for each group of traits: screen, locale (time zone and languages) and hardware (cores, memory, touch, platform). Score how many groups agree. Drop devicePixelRatio or round it, because zoom breaks the print today. Ship this as a new kind of hash so existing bans keep matching. A partial match ("3 of 4 groups") only feeds `/admin/evasion`, never the automatic ban. Cost: days.
2. **Keep the device id in several places.** Store it in localStorage, IndexedDB and a first-party HttpOnly cookie, and put it back wherever it was deleted. It is still "a random number your browser keeps for Drift", so the privacy page stays true. This catches people who clear only one store. "Clear site data" and private windows still wipe all of them. Cost: hours.
3. **Add friction after a ban instead of more surveillance.** New devices on a network that recently produced a ban get:
   - harder PoW
   - a cooldown
   - limits on photos and DMs
   - messages held until a moderator looks

   This works against almost every evasion method. Cost: low.
4. **Treat a private-window hint as weak.** Quota-based detection no longer works reliably in Chrome. Do not block private windows. If a check does fire, count "private window + new account + print or network match" as a little more evidence in the moderator queue, never as proof. Cost: low.
5. **Add a few cheap, stable signals, each as its own part:**
   - availWidth and availHeight
   - a bucket of media query results (leave out color-scheme)
   - Intl calendar and numbering system
   - Math precision
   - on Chromium only, Client Hints model and platformVersion
   - the WebGL renderer string, stored as a part (useful on Windows and Android, useless on iPhone)

   Each one needs a line on the privacy page. Cost: days.
6. **Use server-side network signals as soft votes.** Use ASN and city, plus JA4 and the HTTP/2 fingerprint from HAProxy. Use them to spot bots and scripted sign-ups, never as an id. Cost: low to medium.
7. **Consider later, only if 1 to 6 are not enough:** optional phone verification (it costs money and anonymity), or a paid device-ID service (it needs a vendor disclosure and a DPIA).

Never do these:
- **Canvas, audio or WebGL render hashes as a match key.** Safari, Brave and Firefox add noise, so the hash often changes from visit to visit. It would add legal risk and break the "coarse settings" promise for little gain.
- **Font or extension probing.** It is invasive, slow and desktop only, and it is hard to call strictly necessary.
- **Typing rhythm, writing style or face matching.** These are biometric or special-category data. Writing style needs message bodies, which the repo rules forbid logging.
- **Supercookie tricks** (HSTS, favicon, ETag). They are partitioned now and look hostile.
- **Battery API and plugins.** Dead signals.
- **Third-party fingerprint scripts loaded in secret.**

Keep the rule that a weak match is a hint, never a ban by itself. The numbers support it:
- Only about 34% of prints are unique on a real site.
- Mobile prints are far less unique.
- On iOS 26, many people in one city can share one combination of iPhone model, iOS version, time zone and language. The exact count is an estimate, not measured.
- Many prints drift within weeks.

So even a richer print will often point at an innocent person, and false bans hurt a women-first app the most. The existing exception stays as it is, with no wider scope: a print plus the same network can give a short automatic ban of at most `MaxIPBan` (7 days), inside the 7-day window. No kind of match except the device id may ban for longer than `MaxIPBan`. A partial match never bans.

## Owner's decisions (2026-12-10)

- Strongest free fingerprinting, with automatic bans. The render print
  (canvas, WebGL, audio, fonts) is built (finding F129). It bans on
  arrival only together with two of the three print parts, from any
  network, for at most 7 days, and a moderator sees and can lift it.
  Alone it is a hint. Questions 1 to 4 and 6 stay as built: iPhones rely
  on friction and moderators; the device id is kept in three places; the
  signals are the ones the privacy page lists; post-ban friction covers
  the address or IPv6 /64; device data follows the retention schedule.
- The JA4 TLS print is not possible on Render, which ends TLS before
  Drift sees it. It waits for our own HAProxy (docs/deploy).
- Question 7: drafts of the legitimate interests assessment and the DPIA
  are in docs/legal/, for the owner or a lawyer to approve.
- Questions 5 and 8 (phone checks, paid services) are on hold.

## Open questions for the owner

1. Do you accept that iPhone users cannot be told apart by print, and rely on friction and moderators for them?
2. Is a first-party cookie plus an IndexedDB copy of the device id acceptable?
3. Which new signals do you approve? Each one changes the privacy page wording.
4. Should post-ban friction (harder PoW, held messages) apply to the whole network, or only to the /64 or IP?
5. Would you ever offer optional phone verification, for example as a badge or as a step only for flagged users?
6. What retention period should apply to the print parts? The privacy page and the code must match.
7. Who writes and signs off the legitimate interests assessment and the DPIA before an EU or UK launch?
8. Is a budget for a paid device-ID service or an IP-intelligence feed ever on the table?

## Sources

- EFF Cover Your Tracks: https://coveryourtracks.eff.org/ ; Eckersley 2010: https://coveryourtracks.eff.org/static/browser-uniqueness.pdf
- AmIUnique: https://amiunique.org/ ; Laperdrix 2016: https://hal.science/hal-01285470
- Gomez-Boix 2018: https://hal.science/hal-01718234
- FP-STALKER 2018: https://hal.science/hal-01652021
- Google WWW 2024: https://arxiv.org/html/2403.15607v1 , https://research.google/pubs/assessing-web-fingerprinting-risk/
- PoPETs 2026 entropy: https://petsymposium.org/popets/2026/popets-2026-0102.php
- Survey: https://arxiv.org/html/2411.12045v1
- Server-side fingerprinting (UCSD, WWW 2026): https://www.sysnet.ucsd.edu/~voelker/pubs/server-fp-www26.pdf
- FingerprintJS stability: https://github.com/fingerprintjs/fingerprintjs/discussions/675
- ThumbmarkJS: https://github.com/thumbmarkjs/thumbmarkjs
- JA4: https://blog.apnic.net/2023/11/22/ja4-network-fingerprinting/ , https://blog.cloudflare.com/ja4-signals/
- Akamai TLS: https://www.akamai.com/blog/security/bots-tampering-with-tls-to-avoid-detection
- Bots via TLS: https://arxiv.org/html/2602.09606
- fingerproxy: https://www.github.com/wi1dcard/fingerproxy
- Safari 26: https://9to5mac.com/2025/07/29/with-ios-26-safari-will-counter-one-of-the-webs-most-invasive-tracking-methods/ , https://www.macrumors.com/guide/ios-26-safari-features/ , https://www.bgr.com/1962665/ios-26-advanced-tracking-fingerprinting-protections-google/ , https://discuss.privacyguides.net/t/news-from-wwdc25-webkit-in-safari-26-beta/28226.md , https://datadome.co/threat-research/end-of-fingerprinting-how-browser-privacy-reshaping-bot-detection/
- Firefox: https://firefox-source-docs.mozilla.org/toolkit/components/antitracking/anti-tracking/etp-matrix/ , https://bugzilla.mozilla.org/show_bug.cgi?id=1858181 , https://support.mozilla.org/en-US/kb/firefox-protection-against-fingerprinting , https://github.com/arkenfox/user.js/wiki/3.3-Overrides-%5BTo-RFP-or-Not%5D
- Chrome: https://privacysandbox.google.com/overview/status , https://privacysandbox.google.com/blog/update-on-plans-for-privacy-sandbox-technologies , https://www.theregister.com/2025/04/22/google_privacy_sandbox/ , https://searchengineland.com/google-officially-shuts-down-privacy-sandbox-463561
- EDPB 2/2023: https://edpb.europa.eu/system/files/2024-10/edpb_guidelines_202302_technical_scope_art_53_eprivacydirective_v2_en_0.pdf
- ICO: https://ico.org.uk/about-the-ico/media-centre/news-and-blogs/2024/12/our-response-to-google-s-policy-change-on-fingerprinting , https://privacymatters.dlapiper.com/2025/01/googles-u-turn-on-device-fingerprinting-icos-response-and-subsequent-guidance/ , https://marketinglaw.osborneclarke.com/advertising-regulation/new-exceptions-explained-in-ico-final-guidance-on-storage-and-access-technologies-could-online-advertising-be-next/
- India DPDP: https://pib.gov.in/PressReleasePage.aspx?PRID=2190655 , https://www.azbpartners.com/?p=87811
- Apple: https://developer.apple.com/app-store/user-privacy-and-data-use/ , https://developer.apple.com/forums/thread/821066 , https://www.theregister.com/2024/05/07/apple_fingerprinting_rules/
- Fingerprint Pro accuracy: https://docs.fingerprint.com/docs/identification-accuracy-and-confidence , https://fingerprint.com/blog/fingerprintjs-fingerprint-pro-device-identification-accuracy-explained/
- Platforms: https://techcrunch.com/2021/11/30/twitch-flag-banned-users-from-channel , https://discord.com/safety/identity-authenticity-policy-explainer-march-2024 , https://www.unit21.ai/trust-safety-dictionary/ban-evasion
- Antidetect tools: https://geekflare.com/privacy/best-antidetect-browsers/ , https://oxylabs.io/blog/antidetect-browsers , https://pixelscan.net/blog/how-to-get-around-a-reddit-permanent-ban/

Note on this review: the repo facts were checked against /Users/vedanths/Projects/free-chat/web/core/device.js. No web search was run in this review pass. New corrections from memory are marked "(not checked)" and must be confirmed before anyone relies on them.
