// Drift: how a person describes their gender, who they are into, and the
// flag their face wears (docs/design/gender-and-pride.md). The card shows
// Woman, Man and Other; Other opens the whole list, grouped and
// searchable, with room for a word of their own.

import { h } from '../core/dom.js';
import { FLAGS, GENDER_LIST, GENDERS, ORIENTATIONS, OWN_WORD_GROUPS, t, wordLabel } from '../core/words.js';
import { labelledSwitch, sheet, switchRow } from './controls.js';

// SHORT_GENDERS are the choices on the card itself; everything else is
// behind Other.
const SHORT_GENDERS = { female: GENDERS.female, male: GENDERS.male };

// genderPicker is the card's I am field: Woman, Man and Other. pick is
// the choice so far ({ gender, word }); onPick gets the new one. Other
// shows the word picked from the list once there is one.
export function createGenderPicker(pick, onPick) {
  const group = h('div', { class: 'chips', role: 'group', 'aria-label': t('gender') });
  const draw = (current) => {
    const isShort = Object.hasOwn(SHORT_GENDERS, current.gender) && !current.word;
    const chips = Object.entries(SHORT_GENDERS).map(([value, label]) => h('button', {
      type: 'button', class: 'chip', 'data-v': value, 'aria-pressed': String(isShort && current.gender === value),
      onclick: () => choose({ gender: value, word: '' }),
    }, label));
    const otherLabel = !isShort && current.gender ? wordLabel(current.word) || GENDERS[current.gender] : t('genderOther');
    chips.push(h('button', {
      type: 'button', class: 'chip', 'data-v': 'other', 'aria-pressed': String(!isShort && Boolean(current.gender)), 'aria-haspopup': 'dialog',
      onclick: () => openGenderList(current, null, choose),
    }, otherLabel));
    group.replaceChildren(...chips);
  };
  const choose = (next) => {
    draw(next);
    onPick(next);
  };
  draw(pick);
  return group;
}

// openGenderList is the whole list. onlyGroup keeps it to one filter group,
// for someone changing their word after signing up (their group is fixed).
export function openGenderList(current, onlyGroup, onPick) {
  const groups = GENDER_LIST.filter((g) => !onlyGroup || g.group === onlyGroup);
  const rows = [];
  const pickRow = (gender, word) => {
    onPick({ gender, word });
    list.closest('dialog').close();
  };
  const list = h('div', { class: 'gender-list', role: 'radiogroup', 'aria-label': t('genderListTitle') });
  for (const g of groups) {
    const head = h('p', { class: 'gender-group' }, g.label);
    list.append(head);
    for (const [word, label] of Object.entries(g.words)) {
      const row = h('button', {
        type: 'button', class: 'gender-row', role: 'radio', 'data-word': word,
        'aria-checked': String(current.word === word || (!current.word && current.gender === g.group && word === firstWord(g))),
        onclick: () => pickRow(g.group, word),
      }, label);
      row.head = head;
      rows.push(row);
      list.append(row);
    }
  }
  const search = h('input', {
    class: 'input', type: 'search', placeholder: t('genderSearch'), 'aria-label': t('genderSearch'),
    oninput: () => showMatches(rows, search.value),
  });
  const own = ownWordField(current, onlyGroup, (gender, word) => pickRow(gender, word));
  sheet(h('div', { class: 'dlg gender-sheet' }, h('h3', {}, t('genderListTitle')), search, list, own));
}

const firstWord = (g) => Object.keys(g.words)[0];

// showMatches hides the rows that do not hold the search, and a group's
// name once none of its rows is left.
function showMatches(rows, query) {
  const q = query.trim().toLowerCase();
  const heads = new Map();
  for (const row of rows) {
    row.hidden = q !== '' && !row.textContent.toLowerCase().includes(q);
    heads.set(row.head, heads.get(row.head) || !row.hidden);
  }
  for (const [head, any] of heads) head.hidden = !any;
}

// ownWordField is Not listed: a word of one's own, and which filter it
// shows the person in (asked only here, since a listed word knows its
// group). Someone changing their word keeps their group.
function ownWordField(current, onlyGroup, onUse) {
  const listed = GENDER_LIST.some((g) => Object.hasOwn(g.words, current.word));
  const input = h('input', {
    class: 'input', maxlength: 24, placeholder: t('ownWordPlaceholder'), 'aria-label': t('ownWordPlaceholder'),
    value: current.word && !listed ? current.word : '',
  });
  const canChooseGroup = !onlyGroup;
  if (onlyGroup && !Object.hasOwn(OWN_WORD_GROUPS, onlyGroup) && onlyGroup !== 'other') return null;
  let group = Object.hasOwn(OWN_WORD_GROUPS, current.gender) ? current.gender : '';
  const groups = h('div', { class: 'chips', role: 'radiogroup', 'aria-label': t('ownWordGroup') },
    ...Object.entries(OWN_WORD_GROUPS).map(([value, label]) => h('button', {
      type: 'button', class: 'chip', role: 'radio', 'data-v': value, 'aria-checked': String(value === group),
      onclick: (e) => {
        group = value;
        for (const b of e.currentTarget.parentElement.children) b.setAttribute('aria-checked', String(b.dataset.v === value));
      },
    }, label)));
  const problem = h('small', { class: 'field-error', role: 'alert', hidden: true });
  const use = h('button', {
    type: 'button', class: 'btn sm', onclick: () => {
      const word = input.value.trim().replace(/\s+/g, ' ');
      const chosen = onlyGroup || group;
      const reason = word.length < 2 ? t('ownWordShort') : !chosen ? t('ownWordNeedsGroup') : '';
      problem.hidden = !reason;
      problem.textContent = reason;
      if (!reason) onUse(chosen, word);
    },
  }, t('usePick'));
  return h('div', { class: 'own-word' }, h('p', { class: 'gender-group' }, t('ownWordHead')), input,
    canChooseGroup ? h('span', { class: 'fine' }, t('ownWordGroup')) : null, canChooseGroup ? groups : null, problem, use);
}

// prideFields is My card's part for who I am and who I am into: my gender
// word (inside my group), up to three orientation words and whether the
// card shows them, and a flag for my face. Each change saves at once,
// like a switch; save sends one change and resolves to the new me. Where
// being LGBTQ is a crime none of it is offered: the server would not show
// it there anyway (user.Card.Shielded), and a person there must not be
// led to think it is safe.
export function createPrideFields(me, save) {
  if (me.risky) return h('p', { class: 'fine pride-risky' }, t('riskyHidden'));
  const wordButton = h('button', {
    type: 'button', class: 'btn sm', 'aria-haspopup': 'dialog',
    onclick: () => openGenderList({ gender: me.gender, word: me.word || '' }, me.gender, async ({ word }) => {
      me = await save({ word });
      wordButton.textContent = wordLabel(me.word) || GENDERS[me.gender];
    }),
  }, wordLabel(me.word) || GENDERS[me.gender]);
  return h('div', { class: 'pride-fields' },
    h('div', { class: 'field' }, h('span', {}, t('myGenderWord')), h('small', { class: 'fine' }, t('myGenderWordHelp')), wordButton),
    orientationField(me.orientation || [], (orientation) => save({ orientation })),
    switchRow(t('showOrientation'), t('showOrientationHelp'), !!me.show_orientation, (on) => save({ show_orientation: on })),
    flagField(me.flag || '', (flag) => save({ flag })));
}

// orientationField is up to three words, as toggles; a fourth press says
// the limit instead of picking.
function orientationField(picked, onChange) {
  let chosen = [...picked];
  const note = h('small', { class: 'fine', 'aria-live': 'polite' });
  const chips = h('div', { class: 'chips', role: 'group', 'aria-label': t('orientationTitle') },
    ...Object.entries(ORIENTATIONS).map(([value, label]) => h('button', {
      type: 'button', class: 'chip', 'data-v': value, 'aria-pressed': String(chosen.includes(value)),
      onclick: (e) => {
        const on = chosen.includes(value);
        if (!on && chosen.length >= 3) { note.textContent = t('orientationMax'); return; }
        note.textContent = '';
        chosen = on ? chosen.filter((v) => v !== value) : [...chosen, value];
        e.currentTarget.setAttribute('aria-pressed', String(!on));
        onChange(chosen);
      },
    }, label)));
  return h('div', { class: 'field' }, h('span', {}, t('orientationTitle')), h('small', { class: 'fine' }, t('orientationHelp')), chips, note);
}

// flagField is the flag switch and, while it is on, the flags to pick
// from. Switching on wears the first flag until another is picked.
function flagField(current, onChange) {
  const flags = h('div', { class: 'chips', role: 'radiogroup', 'aria-label': t('flagFace'), hidden: !current },
    ...Object.entries(FLAGS).map(([value, label]) => h('button', {
      type: 'button', class: 'chip', role: 'radio', 'data-v': value, 'aria-checked': String(value === current),
      onclick: () => { markFlag(flags, value); onChange(value); },
    }, label)));
  const box = h('input', {
    type: 'checkbox', role: 'switch', class: 'switch', checked: Boolean(current),
    onchange: () => {
      flags.hidden = !box.checked;
      const flag = box.checked ? Object.keys(FLAGS)[0] : '';
      markFlag(flags, flag);
      onChange(flag);
    },
  });
  return h('div', { class: 'flag-field' }, labelledSwitch(t('flagFace'), t('flagFaceHelp'), box), flags);
}

const markFlag = (group, value) => {
  for (const b of group.children) b.setAttribute('aria-checked', String(b.dataset.v === value));
};
