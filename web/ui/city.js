// Drift: the City row on My card. Drift guesses a city from the network,
// and the guess is often the wrong town or none, so a person may pick
// their own: only from the country they are in, which the server decides
// (GET /cities never lists another country's cities).

import { api } from '../core/api.js';
import { clearFormError, showFormError } from './controls.js';
import { debounce, h, toast } from '../core/dom.js';
import { reopenSocket } from '../core/socket.js';
import { state } from '../core/state.js';
import { asSentence, t } from '../core/words.js';
import { cityStatus, whereIAm } from '../room/tonight.js';

// SEARCH_WAIT_MS lets a word be typed before the server is asked.
const SEARCH_WAIT_MS = 200;

// cityRow is the row, or null when the server cannot place me. It shows
// the city and where it came from; Change opens a search in its place. A
// tap on a city saves at once, like every switch on the card. err is the
// card's error line.
export function cityRow(err) {
  if (!cityStatus(state.me)) return null;
  const row = h('div', { class: 'field city-field' });
  let country = whereIAm(state.places, state.me.country).countryName;

  // save stores the choice ('' is the guess) and reconnects: the server
  // places a person in their city's room when the socket connects.
  const save = async (city) => {
    clearFormError(err);
    try {
      state.me = await api('PATCH', '/me', { city });
      toast(t('saved'), false, 'setting');
      reopenSocket();
    } catch (ex) {
      showFormError(err, t('settingFailed', { why: asSentence(ex.message) }));
    }
    showClosed();
  };

  function showClosed() {
    const { city, source, was } = cityStatus(state.me);
    const note = { picked: 'cityPicked', guessed: 'cityGuessed', none: 'cityPick' }[source];
    row.replaceChildren(
      h('span', {}, t('city')),
      h('div', { class: 'city-row' },
        h('span', {}, h('b', { id: 'my-city' }, city || t('cityNone')), h('small', {}, t(note, { country }))),
        h('button', { class: 'btn sm', type: 'button', 'data-key': 'city-change', onclick: showSearch }, t('cityChange'))),
      was ? h('p', { class: 'fine', role: 'status' }, t('cityWas', { was })) : null);
  }

  function showSearch() {
    const found = h('div', { class: 'choice-list', role: 'radiogroup', 'aria-label': t('cityOnly', { country }) });
    const only = h('small', {}, t('cityOnly', { country }));
    const none = h('p', { class: 'fine', role: 'status', hidden: true });
    const box = h('input', { class: 'input', id: 'city-search', maxlength: 64, autocomplete: 'off', 'aria-label': t('citySearch', { country }) });
    let asked = 0;
    const search = async () => {
      const mine = ++asked;
      try {
        const answer = await api('GET', `/cities?q=${encodeURIComponent(box.value.trim())}`);
        if (mine !== asked) return; // a later search is already out
        country = answer.country_name || country;
        only.textContent = t('cityOnly', { country });
        box.setAttribute('aria-label', t('citySearch', { country }));
        found.replaceChildren(...answer.cities.map((name) => h('button', {
          class: 'choice', type: 'button', role: 'radio', 'aria-checked': String(name === state.me.city && state.me.city_picked), onclick: () => save(name),
        }, name)));
        none.hidden = answer.cities.length > 0;
        none.textContent = none.hidden ? '' : t('cityNoMatch', { country });
      } catch (ex) {
        if (mine === asked) showFormError(err, t('cityFailed', { why: asSentence(ex.message) }));
      }
    };
    box.addEventListener('input', debounce(search, SEARCH_WAIT_MS));
    row.replaceChildren(
      h('span', {}, t('city')), box, only, found, none,
      h('div', { class: 'actions', style: { justifyContent: 'flex-start' } },
        state.me.city_picked ? h('button', { class: 'btn sm ghost', type: 'button', 'data-key': 'city-guess', onclick: () => save('') }, t('cityUseGuess')) : null,
        h('button', { class: 'btn sm ghost', type: 'button', onclick: showClosed }, t('cancel'))));
    box.focus();
    search();
  }

  showClosed();
  return row;
}
