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
      notes: [...document.querySelectorAll('#toasts .toast')].map((el) => ({ ...box(el), bad: el.classList.contains('bad') })),
      me: box(document.querySelector('.me-pill')),
      leftEdge: tabs?.offsetParent ? box(tabs).right : box(document.querySelector('.topbar .brand')).right,
      bar: box(document.querySelector('.topbar')),
      screen: window.innerWidth,
      screenHeight: window.innerHeight,
      scrolls: document.documentElement.scrollWidth > window.innerWidth,
    };
  }, [index, LONGEST_NAME, myName]);
}

function checkPlaced(where, m) {
  const [first, ...rest] = m.notes;
  assert(first, `${where}: no note showed`);
  assert(first.left >= m.leftEdge && first.right <= m.me.left, `${where}: the note (${first.left} to ${first.right}) is over the brand or tabs (end ${m.leftEdge}) or Me (starts ${m.me.left})`);
  // An error shows all its words, so on a narrow screen it may grow down
  // out of the bar (docs/design/accessibility.md); it still starts in the
  // bar and stays on screen. Every other note stays inside the bar.
  const lowest = first.bad ? m.screenHeight : m.bar.bottom + 1;
  assert(first.top >= m.bar.top && first.top < m.bar.bottom && first.bottom <= lowest, `${where}: the note (${first.top} to ${first.bottom}) is outside the bar (${m.bar.top} to ${m.bar.bottom})`);
  assert(Math.abs((first.left + first.right) / 2 - m.screen / 2) <= 2, `${where}: the note is not in the middle (${first.left} to ${first.right} of ${m.screen})`);
  for (const n of [first, ...rest]) assert(n.left >= 0 && n.right <= m.screen, `${where}: a note runs off the screen (${n.left} to ${n.right} of ${m.screen})`);
  for (const n of rest) assert(n.right <= m.me.left || n.top >= m.me.bottom, `${where}: the second note covers Me`);
  assert(!m.scrolls, `${where}: the page scrolls sideways`);
}

export default [
  test('notes: the longest names and sentences stay in the bar (errors may grow down), in the middle, off Me', ['NOTE-1'], async (t) => {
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

  test('notes: a note closes the way it opened, as a copy nothing can find or tap; motion off closes at once', ['NOTE-2', 'NOTE-3', 'NOTE-4'], async (t) => {
    const a = await t.person({ label: 'Cy' });
    // closeAndWatch shows a note, closes it, and says what the page held
    // right after and once the closing animation is over.
    const closeAndWatch = (again) => a.page.evaluate(async (again) => {
      const dom = await import('/core/dom.js');
      dom.clearToasts();
      dom.toast('Saved', false, 'k', null, 60000);
      await new Promise((done) => { requestAnimationFrame(done); });
      const was = document.querySelector('#toasts .toast').getBoundingClientRect();
      dom.closeToast('k');
      if (again) dom.toast('Saved again', false, 'k', null, 60000);
      const look = () => ({
        notes: [...document.querySelectorAll('#toasts .toast')].map((el) => el.textContent),
        copies: [...document.querySelectorAll('.toasts-out .toast')].map((el) => {
          const box = el.getBoundingClientRect();
          return { words: el.textContent, taps: getComputedStyle(el).pointerEvents, hidden: el.closest('[aria-hidden="true"]') !== null, key: el.dataset.key ?? null, moved: Math.abs(box.left + box.width / 2 - (was.left + was.width / 2)) + Math.abs(box.top - was.top) };
        }),
        marked: document.body.classList.contains('has-note'),
      });
      const atOnce = look();
      await new Promise((done) => { setTimeout(done, 400); });
      return { atOnce, after: look() };
    }, again);

    t.step('closed: the note is gone at once; a copy shrinks away where it was, takes no taps and is not read out (NOTE-2)');
    let seenNow = await closeAndWatch(false);
    assert(seenNow.atOnce.notes.length === 0 && !seenNow.atOnce.marked, `the note itself stayed: ${JSON.stringify(seenNow.atOnce)}`);
    const [copy] = seenNow.atOnce.copies;
    assert(copy && copy.words === 'Saved', `no closing copy: ${JSON.stringify(seenNow.atOnce)}`);
    assert(copy.taps === 'none' && copy.hidden && copy.key === null, `the copy can be tapped, read out or found by its key: ${JSON.stringify(copy)}`);
    assert(copy.moved < 12, `the copy is not where the note was: off by ${copy.moved}px`);
    assert(seenNow.after.copies.length === 0, 'the closing copy stayed on screen');

    t.step('a new note under the same key while the old one closes is a new note, and it stays (NOTE-3)');
    seenNow = await closeAndWatch(true);
    assert(seenNow.atOnce.notes.length === 1 && seenNow.atOnce.notes[0].includes('Saved again'), `want only the new note: ${JSON.stringify(seenNow.atOnce)}`);
    assert(seenNow.after.notes.length === 1 && seenNow.after.copies.length === 0, `the new note did not stay alone: ${JSON.stringify(seenNow.after)}`);

    t.step('with motion turned off there is no copy (NOTE-4)');
    await a.page.emulateMedia({ reducedMotion: 'reduce' });
    seenNow = await closeAndWatch(false);
    assert(seenNow.atOnce.notes.length === 0 && seenNow.atOnce.copies.length === 0, `with motion off something lingered: ${JSON.stringify(seenNow.atOnce)}`);
  }),
];
