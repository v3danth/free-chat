// Notes (toasts) live in the top bar. These tests hold the worst cases to
// that: the longest name the server allows (32 characters), a long
// sentence, a word with no break, two notes at once, on the narrowest
// phone and on wide screens, also when my own name is the longest.

import { assert } from '../lib/check.mjs';
import { test } from '../lib/suite.mjs';

const LONGEST_NAME = 'Maximiliana_Wolfeschlegelstein32';
const WIDTHS = [320, 375, 1024, 1280];
const CASES = ['short', 'long name with See', 'long name with Undo', 'long error', 'no break', 'two at once'];

// showAndMeasure shows one case in the page and returns where everything
// landed. The cases are built in the page: its content security policy
// refuses code passed in as text.
function showAndMeasure(page, index, myName) {
  return page.evaluate(async ([index, name, myName]) => {
    const dom = await import('/core/dom.js');
    const label = document.querySelector('.me-pill .label');
    label.dataset.was ??= label.textContent;
    label.textContent = myName || label.dataset.was;
    dom.clearToasts();
    [
      () => dom.toast('Saved'),
      () => dom.toast(`${name} knocked`, false, 'k', { label: 'See', run() {} }),
      () => dom.toast(`${name} blocked. Chat gone.`, false, 'u', { label: 'Undo', run() {} }),
      () => dom.toast('Cricket Lovers Of The Whole World closed. Back in The Room. You can send again in 42 seconds.', true),
      () => dom.toast('Supercalifragilisticexpialidocious'.repeat(4), true),
      () => { dom.toast(`${name} wants to get closer.`, false, 'a', { label: 'See', go() {} }); dom.toast('You are muted for 10 minutes.', true); },
    ][index]();
    await new Promise((done) => setTimeout(done, 700)); // the opening animation
    const box = (el) => { const r = el.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }; };
    const tabs = document.querySelector('.top-tabs');
    return {
      notes: [...document.querySelectorAll('#toasts .toast')].map(box),
      me: box(document.querySelector('.me-pill')),
      leftEdge: tabs?.offsetParent ? box(tabs).right : box(document.querySelector('.topbar .brand')).right,
      bar: box(document.querySelector('.topbar')),
      screen: window.innerWidth,
      scrolls: document.documentElement.scrollWidth > window.innerWidth,
    };
  }, [index, LONGEST_NAME, myName]);
}

function checkPlaced(where, m) {
  const [first, ...rest] = m.notes;
  assert(first, `${where}: no note showed`);
  assert(first.left >= m.leftEdge && first.right <= m.me.left, `${where}: the note (${first.left} to ${first.right}) is over the brand or tabs (end ${m.leftEdge}) or Me (starts ${m.me.left})`);
  assert(first.top >= m.bar.top && first.bottom <= m.bar.bottom + 1, `${where}: the note (${first.top} to ${first.bottom}) is outside the bar (${m.bar.top} to ${m.bar.bottom})`);
  assert(Math.abs((first.left + first.right) / 2 - m.screen / 2) <= 2, `${where}: the note is not in the middle (${first.left} to ${first.right} of ${m.screen})`);
  for (const n of [first, ...rest]) assert(n.left >= 0 && n.right <= m.screen, `${where}: a note runs off the screen (${n.left} to ${n.right} of ${m.screen})`);
  for (const n of rest) assert(n.right <= m.me.left || n.top >= m.me.bottom, `${where}: the second note covers Me`);
  assert(!m.scrolls, `${where}: the page scrolls sideways`);
}

export default [
  test('notes: the longest names and sentences stay in the bar, in the middle, off Me', ['NOTE-1'], async (t) => {
    const a = await t.person({ label: 'Ann' });
    for (const width of WIDTHS) {
      await a.page.setViewportSize({ width, height: 700 });
      for (const myName of ['', LONGEST_NAME]) {
        for (const [index, name] of CASES.entries()) {
          checkPlaced(`${width}px, ${name}${myName ? ', my name the longest' : ''}`, await showAndMeasure(a.page, index, myName));
        }
      }
    }
  }),
];
