// Drift: the controls every screen shares: dialogs, sheets and confirms,
// busy buttons, error states, tabs, switches, chip groups, the tag editor
// and the composer submit. Built on dom.js, words.js and the FORM machine
// only, so any screen can use them.

import { liveRegion } from '../core/announce.js';
import { closeToast, h, icon, placeToasts, toast } from '../core/dom.js';
import { pushLayer } from '../core/back.js';
import { FORM, isFormLocked } from '../core/forms.js';
import { createMachine } from '../core/machine.js';
import { asSentence, t } from '../core/words.js';

// Suggestions only: people can type any tag (up to 3, 20 characters each).
// Adults-only community: common kink-scene terms between consenting adults.
// Six ideas keep the card short; any other tag can still be typed.
const TAG_IDEAS = ['just talk', 'dom', 'sub', 'switch', 'roleplay', 'kink curious'];
const MAX_TAGS = 3;
// TAG_SHAPE is the server's tag rule (user.ParseTags): letters, numbers,
// spaces, _ and -, at most 20.
const TAG_SHAPE = /^[\p{L}\p{M}\p{N}_ -]{1,20}$/u;

// Arrow keys move between the choices of any radio group (the knock
// setting, ringtones, cities, call devices), as screen reader users expect
// of role="radio" (WAI-ARIA APG). Focus moves; Space or Enter picks, since
// picking a city or a ringtone acts at once.
const RADIO_STEPS = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 };
document.addEventListener('keydown', (e) => {
  const step = RADIO_STEPS[e.key];
  const radio = step && e.target.closest?.('[role="radiogroup"] [role="radio"]');
  if (!radio) return;
  const all = [...radio.closest('[role="radiogroup"]').querySelectorAll('[role="radio"]:not(:disabled)')];
  e.preventDefault();
  all[(all.indexOf(radio) + step + all.length) % all.length]?.focus();
});

// dialog shows children in a modal that closes on a click outside it and
// removes itself once closed.
export function dialog(...children) {
  const opener = document.activeElement;
  const d = h('dialog', { onclose: () => { release(); placeToasts(); d.remove(); returnFocus(opener); } }, ...children, liveRegion());
  d.addEventListener('click', (e) => { if (e.target === d) d.close(); });
  nameDialog(d);
  document.body.append(d);
  d.showModal();
  placeToasts();
  // The phone back button closes the dialog instead of leaving Drift.
  const release = pushLayer(() => d.close(), () => d.open);
  return d;
}

// nameDialog gives a sheet the name a screen reader says when it opens:
// its first heading. A sheet with no heading (a photo viewer) is named by
// its maker with aria-label.
let dialogCount = 0;
function nameDialog(d) {
  if (d.hasAttribute('aria-label')) return;
  const heading = d.querySelector('h1, h2, h3, .sheet-head b');
  if (!heading) return;
  heading.id ||= `dialog-title-${++dialogCount}`;
  d.setAttribute('aria-labelledby', heading.id);
}

// returnFocus puts focus back where it was before a sheet opened, once
// it closes, so a keyboard user carries on from there (WCAG 2.4.3). The
// browser does this itself unless the opener was drawn again meanwhile, or
// was in a sheet that closed: then the control with the same data-key, or
// nothing, rather than the top of the page.
function returnFocus(opener) {
  setTimeout(() => {
    if (document.activeElement && document.activeElement !== document.body) return;
    if (document.querySelector('dialog[open]')) return;
    const target = opener?.isConnected ? opener
      : opener?.dataset?.key && document.querySelector(`[data-key="${CSS.escape(opener.dataset.key)}"]`);
    target?.focus({ preventScroll: true });
  });
}

// sheet is a dialog that rises from the bottom on phones (an action sheet)
// and sits in the middle on larger screens.
export function sheet(...children) {
  const d = dialog(...children);
  d.classList.add('sheet');
  return d;
}

// closeDialogs closes every open dialog. A session can end under an open
// sheet (a kick, a ban, Leave in another tab), and the sheet then stayed
// over the front page with buttons that act for nobody.
export function closeDialogs() {
  for (const d of document.querySelectorAll('dialog[open]')) d.close();
}

// A close button finds its dialog when pressed, so it can be built before
// the dialog that will hold it, or drawn again inside it later.
export const closeOwnDialog = (e) => e.currentTarget.closest('dialog').close();

export function closeButton(className = 'btn ghost', label = t('close')) {
  return h('button', { class: className, type: 'button', onclick: closeOwnDialog }, label);
}

// closeIconButton is the x in a sheet's header.
export function closeIconButton() {
  return h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('close'), onclick: closeOwnDialog }, icon('x'));
}

// confirmDialog asks before an action that is hard to undo. Focus starts
// on Cancel, so Enter alone never confirms; the danger button repeats the
// verb. It resolves true only when that button was pressed.
export function confirmDialog({ title, help, confirmLabel }) {
  return new Promise((resolve) => {
    let confirmed = false;
    const cancel = closeButton('btn', t('cancel'));
    const d = dialog(h('div', { class: 'dlg' },
      h('h3', {}, title),
      h('p', { class: 'fine' }, help),
      h('div', { class: 'actions' },
        cancel,
        h('button', { class: 'btn danger', type: 'button', onclick: () => { confirmed = true; d.close(); } }, confirmLabel))));
    d.addEventListener('close', () => resolve(confirmed));
    cancel.focus();
  });
}

// createFormMachine follows a form through FORM. The form shows its state
// as data-state, and submit (whichever button is current, since a card may
// redraw) is locked while the request is out.
export function createFormMachine(name, form) {
  const machine = createMachine(name, FORM, 'editing');
  const show = (state) => {
    form.dataset.state = state;
    const submit = form.querySelector('button[type=submit]');
    if (!submit) return;
    submit.disabled = isFormLocked(state);
    submit.toggleAttribute('aria-busy', state === 'sending');
  };
  machine.watch(show);
  show(machine.state);
  return { machine, show: () => show(machine.state) };
}

// withBusyButton runs an async action from a button and keeps the button
// disabled until it settles, so a double click cannot send it twice.
export function withBusyButton(action) {
  return async (e) => {
    const button = e.currentTarget;
    button.disabled = true;
    button.setAttribute('aria-busy', 'true');
    try {
      await action();
    } finally {
      button.disabled = false;
      button.removeAttribute('aria-busy');
    }
  };
}

// FORM_NOTE is the key of a form's refusal in the island, so a new reason
// takes the place of the last one and a fresh try takes it away.
const FORM_NOTE = 'form';

// showFormError says why a form did not go through, in the island at the
// top where every note shows, with its ! mark: nothing is said by colour
// alone, and no form keeps a box of its own for it (owner, 2026-12-12:
// "move all errors to the island"). The island sits over an open sheet.
export function showFormError(text) {
  toast(text, true, FORM_NOTE);
}

// clearFormError takes the reason away when the form is sent again: an
// old reason must not stand beside a new try.
export function clearFormError() {
  closeToast(FORM_NOTE);
}

// showFormFailure is showFormError for an error caught from a request or
// a decode. The server writes its reasons lower-case with no full stop
// ("too many uploads, try again in a few minutes"), so the message is
// made a sentence first.
export function showFormFailure(ex) {
  showFormError(asSentence(ex.message));
}

// toastError says a failure that belongs to no form, so it does not take
// the place of a form's reason and no later try clears it.
export function toastError(ex) {
  toast(asSentence(ex.message), true);
}

// withBusyForm is a form's onsubmit, the form version of withBusyButton.
// It keeps submit disabled while run works, so the form cannot send twice,
// and says why it did not go through: the message run returns, or the
// error it throws.
export function withBusyForm(submit, run) {
  let machine = null;
  return async (e) => {
    e.preventDefault();
    machine ??= createFormMachine('form', e.currentTarget).machine;
    if (!machine.send('send')) return;
    clearFormError();
    let reason;
    try {
      reason = (await run()) || '';
    } catch (ex) {
      reason = asSentence(ex.message);
    }
    if (reason) showFormError(reason);
    machine.send(reason ? 'refused' : 'done');
  };
}

// errorState says why a page could not load, with a way to try again.
export function errorState(message, onRetry) {
  return h('div', { class: 'error-state', role: 'alert' },
    h('p', {}, message),
    h('button', { class: 'btn sm', type: 'button', onclick: onRetry }, t('tryAgain')));
}

let formSheets = 0;

// formSheet is a one-field form in a sheet: a title, a line of help, the
// field, and Close beside submit. onSubmit returns, or resolves to, true
// to close the sheet, false to keep it open, or a message to keep it open
// and show why. Submit stays disabled until it settles, so a sheet that
// waits for the server cannot send twice.
export function formSheet({ title, help, field, submitLabel, onSubmit }) {
  const submit = h('button', { class: 'btn primary', type: 'submit' }, submitLabel);
  field.setAttribute('autofocus', ''); // focused inside showModal, never late
  // The field is named by the sheet's title and described by its help, so
  // a screen reader says more than the placeholder (WCAG 1.3.1, 3.3.2).
  const titleId = `form-title-${++formSheets}`;
  const title3 = h('h3', { id: titleId }, title);
  const helpText = h('p', { class: 'fine', id: `${titleId}-help` }, help);
  if (!field.hasAttribute('aria-label')) field.setAttribute('aria-labelledby', titleId);
  field.setAttribute('aria-describedby', helpText.id);
  const d = sheet(h('form', {
    class: 'dlg',
    onsubmit: withBusyForm(submit, async () => {
      const result = await onSubmit();
      if (result !== true) return result;
      d.close();
      return '';
    }),
  },
    title3,
    helpText,
    field,
    h('div', { class: 'actions' },
      closeButton(),
      submit)));
}

// tabButton is one of the main tabs, with an optional count badge. They
// are buttons in a nav marked with aria-current, not ARIA tabs: a tab
// needs a tab list, tab panels and arrow keys, and these switch whole
// views. spoken is the badge as a screen reader says it ("3 unread"); the
// badge itself ("@3") is hidden from it.
export function tabButton(label, selected, onPick, badge = null, spoken = '') {
  const button = h('button', { class: 'tab', type: 'button', onclick: onPick }, label);
  setTab(button, selected, badge, spoken);
  return button;
}

// setTab brings a tab made by tabButton in line with new facts, in place.
// The button itself must stay: a press is a pointer going down and up on
// the same element, and a button swapped for a new one in between gets
// no click. The main tabs change on every arrival and departure, so in a
// busy room a tap on a tab was lost now and then (seen in Firefox).
export function setTab(button, selected, badge = null, spoken = '') {
  if (selected !== (button.getAttribute('aria-current') === 'page')) {
    if (selected) button.setAttribute('aria-current', 'page');
    else button.removeAttribute('aria-current');
  }
  setBadge(button, '.badge', badge ? String(badge) : '', { class: 'badge', 'aria-hidden': 'true' });
  setBadge(button, '.badge-sr', badge && spoken ? `, ${spoken}` : '', { class: 'sr badge-sr' });
}

// setBadge puts text in the part of button matching sel, adding or
// removing the part as needed, and leaves it alone when it already says it.
function setBadge(button, sel, text, props) {
  const old = button.querySelector(sel);
  if ((old?.textContent ?? '') === text) return;
  if (!text) old.remove();
  else if (old) old.textContent = text;
  else button.append(h('span', props, text));
}

// radioChoices is a one-of-a-few setting drawn as a radio group, named by
// the element labelId; onPick gets the value picked. Arrow keys move
// between the choices (the keydown handler above).
export function radioChoices(labelId, choices, current, onPick) {
  const list = h('div', { class: 'choice-list', role: 'radiogroup', 'aria-labelledby': labelId });
  for (const [value, label] of choices) {
    list.append(h('button', {
      class: 'choice', type: 'button', role: 'radio', 'data-v': value, 'aria-checked': String(value === current),
      onclick: () => {
        for (const b of list.children) b.setAttribute('aria-checked', String(b.dataset.v === value));
        onPick(value);
      },
    }, label));
  }
  return list;
}

// switchRow is an on/off setting: a label, optional help, and a switch.
export function switchRow(label, help, checked, onChange) {
  return labelledSwitch(label, help,
    h('input', { type: 'checkbox', role: 'switch', class: 'switch', checked, onchange: (e) => onChange(e.target.checked) }));
}

// labelledSwitch wraps a switch the caller keeps hold of (to read or
// disable it later) in the same row as switchRow.
// help is words, or a <small> the caller changes later.
export function labelledSwitch(label, help, box) {
  const helpNode = help instanceof Node ? help : help ? h('small', {}, help) : null;
  return h('label', { class: 'switch-row' }, h('span', {}, h('b', {}, label), helpNode), box);
}

// chipGroup is a single choice among options ({ value: label }).
export function chipGroup(name, options, selected, onPick) {
  const group = h('div', { class: 'chips', role: 'group', 'aria-label': name });
  for (const [value, label] of Object.entries(options)) {
    group.append(h('button', {
      type: 'button', class: 'chip', 'aria-pressed': String(value === selected),
      onclick: () => {
        pickChip(group, value);
        onPick(value);
      },
      'data-v': value,
    }, label));
  }
  return group;
}

// pickChip marks value as the choice in a chipGroup, for a choice that
// changed without a tap (a failed save putting back the saved one).
export function pickChip(group, value) {
  for (const b of group.children) b.setAttribute('aria-pressed', String(b.dataset.v === value));
}

// tagEditor edits a list of free-form tags in place. value() also counts
// text typed but not yet added, so pressing submit never loses a tag.
export function tagEditor(tags) {
  const list = h('div', { class: 'tag-list' });
  const input = h('input', { class: 'input tag-input', maxlength: 20, placeholder: 'Type a tag and press Enter', 'aria-label': 'Add a tag' });
  const ideas = h('div', { class: 'tag-ideas' });
  const hint = h('small', { class: 'field-error tag-hint', role: 'alert', hidden: true });
  // add takes a tag as typed. A leading # is dropped (people write
  // hashtags); anything else the server would refuse stays out, with a
  // hint, instead of failing the whole card on Enter.
  const add = (raw) => {
    const tag = raw.trim().replace(/^#+/, '').trim().replace(/\s+/g, ' ');
    hint.hidden = true;
    if (!tag || tags.length >= MAX_TAGS || tags.some((x) => x.toLowerCase() === tag.toLowerCase())) return true;
    if (!TAG_SHAPE.test(tag)) {
      hint.textContent = 'Tags use letters, numbers, spaces, _ and -.';
      hint.hidden = false;
      return false;
    }
    tags.push(tag);
    draw();
    return true;
  };
  const draw = () => {
    list.replaceChildren(...tags.map((tag, i) => h('span', { class: 'tag-chip' }, tag,
      h('button', { type: 'button', 'aria-label': `Remove ${tag}`, onclick: () => { tags.splice(i, 1); draw(); } }, icon('x', 12)))));
    const full = tags.length >= MAX_TAGS;
    input.disabled = full;
    input.placeholder = full ? 'Three tags is the limit' : 'Type a tag and press Enter';
    ideas.replaceChildren(...TAG_IDEAS.filter((idea) => !tags.some((x) => x.toLowerCase() === idea)).map((idea) =>
      h('button', { type: 'button', class: 'chip sm', disabled: full, onclick: () => add(idea) }, `+ ${idea}`)));
  };
  input.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' || e.key === ',') { e.preventDefault(); if (add(input.value)) input.value = ''; }
    if (e.key === 'Backspace' && !input.value && tags.length) { tags.pop(); draw(); }
  });
  draw();
  return {
    el: h('div', { class: 'tag-editor' }, list, input, hint, ideas),
    value: () => { if (add(input.value)) input.value = ''; return [...tags]; },
  };
}

// fillText puts text in a box the way typing would. Setting .value from
// code fires no 'input' event, so trackTyping would keep Send hidden on a
// phone with words in the box.
export function fillText(input, text) {
  input.value = text;
  input.dispatchEvent(new Event('input'));
}

// trackTyping marks form "has-text" while input holds words, so a narrow
// screen can show the microphone in Send's place until there is something
// to send (style.css), as phone messengers do. Sending clears the box, so
// the mark is checked again after each submit.
export function trackTyping(form, input) {
  const sync = () => form.classList.toggle('has-text', input.value.trim() !== '');
  input.addEventListener('input', sync);
  form.addEventListener('submit', () => queueMicrotask(sync));
  sync();
}

// submitText is a composer's submit handler: it hands the trimmed text to
// onText and clears the input, unless onText returns false (nothing was
// sent, so the words stay). An empty submit does nothing.
export function submitText(input, onText) {
  return (e) => {
    e.preventDefault();
    const content = input.value.trim();
    if (!content) return;
    if (onText(content) !== false) input.value = '';
  };
}
