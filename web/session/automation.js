// Drift: signs that a program, not a person, drives this browser. The
// entry form sends the answer with a sign-up and the server refuses one
// that says yes (internal/auth/automated.go).
//
// There are two kinds of sign. A sure sign is one a normal browser never
// shows, and one is enough. A weak sign is one a few real browsers show
// too (an odd screen size, a window with no frame), so one alone never
// counts: it takes two. A sign that many real browsers show (no plugins,
// a small window) is left out altogether. A wrongly refused person is a
// lost person, and a bot can fake any of these, so the list is kept to
// what costs real people nothing.

// Globals the automation tools leave behind in the page.
const TOOL_GLOBALS = ['callPhantom', '_phantom', '__nightmare', 'domAutomation', 'domAutomationController', '_selenium', '__webdriver_evaluate', '__driver_evaluate'];

// HEADLESS_SCREEN is the screen a headless Chrome reports when nobody
// set one. Real screens this size are long gone, but not impossible.
const HEADLESS_SCREEN = { width: 800, height: 600 };

// WEAK_SIGNS_NEEDED is how many weak signs make a refusal.
const WEAK_SIGNS_NEEDED = 2;

// hasSureSign reports a sign no normal browser shows.
// navigator.webdriver is the standard one: WebDriver, Playwright and
// Puppeteer all set it.
function hasSureSign(win, nav, shown) {
  if (nav.webdriver === true) return true;
  if (/HeadlessChrome|PhantomJS|SlimerJS/.test(nav.userAgent || '')) return true;
  if (TOOL_GLOBALS.some((name) => name in win)) return true;
  // chromedriver adds a document property named $cdc_ plus random letters.
  if (Object.keys(win.document || {}).some((key) => key.startsWith('$cdc_'))) return true;
  // Every real browser names at least one language, and has a screen.
  if (Array.isArray(nav.languages) && nav.languages.length === 0) return true;
  return shown.width === 0 || shown.height === 0;
}

// weakSigns counts the signs that some real browsers show too.
function weakSigns(win, nav, shown) {
  const signs = [
    // The headless default screen.
    shown.width === HEADLESS_SCREEN.width && shown.height === HEADLESS_SCREEN.height,
    // A window with content but no outer size: there is no real window.
    win.outerWidth === 0 && win.outerHeight === 0 && win.innerWidth > 0,
    // A phone by name with no touch screen: a desktop program wearing a
    // phone's name.
    /Android|iPhone|iPad/.test(nav.userAgent || '') && nav.maxTouchPoints === 0,
    // A screen with no room taken by anything (no taskbar, no menu bar)
    // that is also exactly the window: nothing around the page at all.
    shown.availWidth === shown.width && shown.availHeight === shown.height
      && win.outerWidth === win.innerWidth && win.outerHeight === win.innerHeight
      && win.innerWidth === shown.width && win.innerHeight === shown.height && !isPhone(nav),
  ];
  return signs.filter(Boolean).length;
}

// isPhone is true where a page filling the whole screen is normal.
const isPhone = (nav) => nav.maxTouchPoints > 0;

// looksAutomated reports whether this browser looks driven by a program:
// one sure sign, or two weak ones.
export function looksAutomated(win = globalThis) {
  const nav = win.navigator || {};
  const shown = win.screen || {};
  return hasSureSign(win, nav, shown) || weakSigns(win, nav, shown) >= WEAK_SIGNS_NEEDED;
}
