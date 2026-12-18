// Drift: the GIF picker, the third choice in a close chat's Share sheet.
// Trending first, then a search as you type, from the server's GIF
// library (GET /gifs). A pick is copied to Drift (POST /gifs/import) and
// sent like any photo, so the other side never loads anything from the
// library's servers.

import { api } from '../core/api.js';
import { debounce, h, toast } from '../core/dom.js';
import { closeButton, sheet } from '../ui/controls.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';

// Searching waits for a pause in typing, so each word costs one request
// against the library's hourly limit, not one per key.
const SEARCH_DELAY_MS = 300;

// openGifPicker is the GIF sheet for the chat title names. onSend gets the
// copied GIF, as it gets an uploaded photo. forRoom asks the server for
// the milder GIFs a public room may show; the server checks it again when
// the GIF is copied and when it is sent.
export function openGifPicker(onSend, title, { forRoom = false } = {}) {
  const room = forRoom ? '&room=1' : '';
  const grid = h('div', { class: 'gif-grid' });
  const status = h('div', { class: 'gif-status', role: 'status' });
  const credit = h('span', { class: 'gif-credit' });
  const more = h('div', { class: 'gif-more' });
  const input = h('input', { class: 'input', type: 'search', placeholder: t('gifSearch'), 'aria-label': t('gifSearch'), autocomplete: 'off', enterkeyhint: 'search' });
  const d = sheet(h('div', { class: 'gif-picker' },
    h('div', { class: 'gif-picker-head' }, input, closeButton('btn sm')),
    status, grid, more,
    h('div', { class: 'gif-picker-foot' }, h('span', {}, title), credit)));
  d.classList.add('tall');

  let query = '';
  let next = '';
  let loading = false;
  let seq = 0;
  let busy = false;

  // send copies one GIF at a time and closes the picker once it is sent.
  const send = async (tile, id) => {
    if (busy) return;
    busy = true;
    tile.classList.add('loading');
    try {
      onSend(await api('POST', '/gifs/import', forRoom ? { id, room: true } : { id }));
      d.close();
    } catch (ex) {
      toast(ex.message, true);
      tile.classList.remove('loading');
    } finally {
      busy = false;
    }
  };

  const tileOf = (g) => {
    const tile = h('button', {
      // Square tiles, each GIF cropped to fit: GIFs of every shape in one
      // grid otherwise overlap on a phone, and rows of two keep the arrows
      // simple.
      class: 'gif-tile', type: 'button', 'aria-label': g.title || t('gif'), onclick: () => send(tile, g.id),
    }, h('img', { src: g.preview_url, alt: '', loading: 'lazy', decoding: 'async', referrerpolicy: 'no-referrer' }));
    return tile;
  };

  const showStatus = (text, retry = false) => status.replaceChildren(...(text ? [h('p', {}, text),
    retry ? h('button', { class: 'btn sm', type: 'button', onclick: () => load(true) }, t('tryAgain')) : null] : []));

  const load = async (reset) => {
    if (loading && !reset) return;
    const mine = ++seq;
    loading = true;
    if (reset) {
      next = '';
      grid.replaceChildren(...Array.from({ length: 6 }, () => h('div', { class: 'gif-tile skeleton' })));
      showStatus('');
    }
    try {
      const page = await api('GET', `/gifs?q=${encodeURIComponent(query)}&next=${encodeURIComponent(next)}${room}`);
      if (mine !== seq) return;
      credit.textContent = page.provider === 'giphy' ? t('gifCredit') : '';
      next = page.next || '';
      const tiles = page.results.map(tileOf);
      if (reset) grid.replaceChildren(...tiles);
      else grid.append(...tiles);
      showStatus(grid.children.length ? '' : t('gifNone', { query }));
    } catch (ex) {
      if (mine !== seq) return;
      if (reset) grid.replaceChildren();
      if (ex.status === 404) {
        // No GIF library on this server: the GIF button beside the
        // message box goes, and stays gone for the visit.
        state.gifsOff = true;
        document.querySelectorAll('[data-key="attach-gif"]').forEach((el) => el.remove());
      }
      showStatus(ex.status === 404 ? t('gifOff') : t('gifDown'), ex.status !== 404);
    } finally {
      if (mine === seq) loading = false;
    }
  };

  // Arrows move between tiles, two to a row, as in a photo grid.
  const STEPS = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -2, ArrowDown: 2 };
  grid.addEventListener('keydown', (e) => {
    const step = STEPS[e.key];
    const tiles = [...grid.querySelectorAll('button.gif-tile')];
    const at = tiles.indexOf(document.activeElement);
    if (!step || at < 0) return;
    e.preventDefault();
    tiles[Math.min(tiles.length - 1, Math.max(0, at + step))].focus();
  });
  input.addEventListener('input', debounce(() => { query = input.value.trim(); load(true); }, SEARCH_DELAY_MS));
  // The next page loads as the end of the grid scrolls into view.
  const watcher = new IntersectionObserver((entries) => {
    if (entries[0].isIntersecting && next) load(false);
  });
  watcher.observe(more);
  d.addEventListener('close', () => { watcher.disconnect(); seq++; });
  load(true);
  setTimeout(() => input.focus());
}
