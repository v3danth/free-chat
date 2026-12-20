// The page's signs of a driven browser (web/session/automation.js).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { looksAutomated } from '../../../web/session/automation.js';

const CHROME = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36';
const PHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';

// laptop is an ordinary desktop browser: a window smaller than the
// screen, a taskbar, one language, no touch.
const laptop = (over = {}) => ({
  navigator: { userAgent: CHROME, webdriver: false, languages: ['en-GB'], maxTouchPoints: 0, ...over.navigator },
  screen: { width: 1440, height: 900, availWidth: 1440, availHeight: 860, ...over.screen },
  outerWidth: 1200, outerHeight: 800, innerWidth: 1200, innerHeight: 720,
  document: over.document || {},
  ...over.window,
});

// phone is an ordinary phone: the page fills the screen, and it has touch.
const phone = () => laptop({
  navigator: { userAgent: PHONE, maxTouchPoints: 5 },
  screen: { width: 390, height: 844, availWidth: 390, availHeight: 844 },
  window: { outerWidth: 390, outerHeight: 844, innerWidth: 390, innerHeight: 844 },
});

test('an ordinary laptop and an ordinary phone are not automated', () => {
  assert.equal(looksAutomated(laptop()), false);
  assert.equal(looksAutomated(phone()), false);
  // Safari and old browsers have no webdriver property at all, and some
  // browsers give no languages list.
  assert.equal(looksAutomated(laptop({ navigator: { webdriver: undefined, languages: undefined } })), false);
  // A page with nothing but a navigator (an odd embedded browser) passes.
  assert.equal(looksAutomated({ navigator: { userAgent: CHROME } }), false);
});

test('each sure sign is enough on its own', () => {
  const sure = {
    'navigator.webdriver': laptop({ navigator: { webdriver: true } }),
    'a headless name': laptop({ navigator: { userAgent: CHROME.replace('Chrome/', 'HeadlessChrome/') } }),
    'a PhantomJS global': laptop({ window: { callPhantom() {} } }),
    'a Nightmare global': laptop({ window: { __nightmare: {} } }),
    'chromedriver\'s document property': laptop({ document: { $cdc_asdjflasutopfhvcZLmcfl_: {} } }),
    'no language at all': laptop({ navigator: { languages: [] } }),
    'a screen of no size': laptop({ screen: { width: 0, height: 0 } }),
  };
  for (const [name, win] of Object.entries(sure)) assert.equal(looksAutomated(win), true, name);
});

test('one weak sign alone never refuses a real person', () => {
  const weak = {
    'an 800 by 600 screen': laptop({ screen: { width: 800, height: 600, availWidth: 800, availHeight: 560 } }),
    'a window with no outer size': laptop({ window: { outerWidth: 0, outerHeight: 0 } }),
    'a phone name with no touch': laptop({ navigator: { userAgent: PHONE } }),
    'a page that is the whole screen (a kiosk, full screen)': laptop({
      screen: { width: 1440, height: 900, availWidth: 1440, availHeight: 900 },
      window: { outerWidth: 1440, outerHeight: 900, innerWidth: 1440, innerHeight: 900 },
    }),
  };
  for (const [name, win] of Object.entries(weak)) assert.equal(looksAutomated(win), false, name);
});

test('two weak signs together refuse', () => {
  // The headless default: an 800 by 600 screen that the page fills.
  assert.equal(looksAutomated(laptop({
    screen: { width: 800, height: 600, availWidth: 800, availHeight: 600 },
    window: { outerWidth: 800, outerHeight: 600, innerWidth: 800, innerHeight: 600 },
  })), true);
  // A desktop program wearing a phone's name, in a window with no frame.
  assert.equal(looksAutomated(laptop({ navigator: { userAgent: PHONE }, window: { outerWidth: 0, outerHeight: 0 } })), true);
});
