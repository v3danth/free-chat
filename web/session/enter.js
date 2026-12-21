// Drift: the enter screen. One card with three tabs: Guest (name, age and
// "I am"; a free name is already filled in), Sign in, and Create account.
// A new card ticks a box to say they are 18+ and agree to the Terms of
// Service (docs/design/login/README.md). The sign-up proof of work solves
// while the card is filled in.

import { api } from '../core/api.js';
import { clearFormError, createFormMachine, errorState, showFormError, tagEditor, withBusyButton } from '../ui/controls.js';
import { isFormLocked } from '../core/forms.js';
import { $, h, icon } from '../core/dom.js';
import { pictureStyle } from '../ui/person.js';
import { createProofs } from './pow.js';
import { looksAutomated } from './automation.js';
import { cardProblems, fieldForServerError, problemNote, serverMessage } from './entrycheck.js';
import { returningAs, savedProfile } from './profile.js';
import { startRoom } from './screens.js';
import { setSession } from './session.js';
import { enterDraft, screen } from '../core/state.js';
import { brand } from '../ui/topbar.js';
import { HERO_POINTS, HOME_LINKS, t } from '../core/words.js';
import { createGenderPicker } from '../ui/identity.js';
import { countTap } from '../core/events.js';
import { fullDate } from '../core/time.js';

// proofs solves the sign-up proof of work ahead of time (see pow.js).
const proofs = createProofs();

// SUGGESTED_NAMES fill an empty name box: short, unisex, easy to say. A
// two-digit number after an underscore (names have no spaces) makes a
// taken one unlikely; the server says if it is.
const SUGGESTED_NAMES = ['Nova', 'Juno', 'Wren', 'Remy', 'Sasha', 'Indie', 'Rio', 'Kit', 'Marlo', 'Sol', 'Lark', 'Onyx', 'Quinn', 'Sky', 'Ash', 'Echo', 'Moss', 'Pax'];

// suggestedName picks one name; random is passed in so tests can pin it.
export function suggestedName(random) {
  const name = SUGGESTED_NAMES[Math.floor(random() * SUGGESTED_NAMES.length)];
  return `${name}_${10 + Math.floor(random() * 90)}`;
}

// MODES are the three ways in, in tab order.
const MODES = { guest: 'tabGuest', signin: 'tabSignIn', join: 'tabJoin' };

// renderEnter shows the way in, with message above the button. resume,
// when given, is a way back into a saved login that could not be checked
// (the network failed at boot): the message and Try again head the form,
// since that, not a new card, is what the person came back for.
export function renderEnter(message, resume = null) {
  if (!screen.send('enter')) return;
  const d = enterDraft;
  if (!d.name) d.name = suggestedName(Math.random);
  // A member kept on this device signs in, with the email filled in.
  const saved = savedProfile();
  if (saved?.kind === 'member') { d.mode = 'signin'; d.email ||= saved.email || ''; }
  proofs.warm();
  // The card is what the Guest, Sign in and Create account tabs control. A
  // form may not take the tabpanel role, so it stays a form, named by the
  // tab that is open.
  const form = h('form', { class: 'make-card', id: 'enter-card', novalidate: true });
  const card = createFormMachine('enter card', form);
  // Switching tabs redraws the card only; what was typed stays in the draft.
  const draw = (note) => {
    form.dataset.mode = d.mode;
    form.setAttribute('aria-labelledby', `enter-tab-${d.mode}`);
    form.replaceChildren(...cardFields(d, form, card.machine, note, resume, draw).filter(Boolean));
    card.show();
  };
  draw(message);
  $('#app').replaceChildren(enterPage(form));
  focusFirst(form, d, resume);
}

// stepTabs moves between the enter tabs with the arrow keys, Home and End,
// and picks the one it lands on.
function stepTabs(e) {
  const all = [...e.currentTarget.querySelectorAll('[role="tab"]')];
  const at = all.indexOf(e.target);
  const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: all.length - 1 }[e.key];
  if (at < 0 || to == null) return;
  e.preventDefault();
  const next = all[(to + all.length) % all.length];
  next.click();
  document.getElementById(next.id)?.focus();
}

// focusFirst puts the cursor where the person starts typing.
function focusFirst(form, d, resume) {
  const first = resume ? '.error-state button'
    : d.mode === 'signin' ? (d.email ? 'input[name=password]' : 'input[name=email]') : 'input[name=age]';
  form.querySelector(first)?.focus();
}

// cardFields is the content of the card for the chosen tab.
function cardFields(d, form, machine, message, resume, draw) {
  // The card's own box holds only calm notes: the one it opens with ("You
  // left the room.") and a switched-off account's way back. A refusal
  // goes to the island at the top, like every other one.
  const err = h('div', { class: 'error-text note', role: 'status' }, resume ? '' : message || '');
  const bind = (key, attrs) => h('input', { class: 'input', value: d[key], ...attrs, oninput: (e) => { d[key] = e.target.value; attrs.oninput?.(e); } });
  const signin = d.mode === 'signin';
  const returning = returningAs(d);
  const label = signin ? (returning ? t('welcomeBack', { name: returning.name }) : t('signIn'))
    : d.mode === 'join' ? t('createAccount') : returning ? t('continueAs', { name: returning.name }) : t('enter');
  const submit = h('button', { class: 'btn primary wide', type: 'submit' }, label);
  // The editor adds to d.tags in place, so tags survive a tab switch.
  // Only the guest card has it; a new member adds tags in My card.
  const tags = d.mode === 'guest' ? tagEditor(d.tags) : null;
  const honeypot = h('input', { class: 'hp', name: 'website', tabindex: '-1', autocomplete: 'off', 'aria-hidden': 'true' });
  // keep is set by Keep my account and holds until the email changes: the
  // sign-in that follows brings that account back, even when staff must
  // first type a fresh code.
  let keep = false;
  // keepAccount signs in again to bring the account back. A staff code
  // works once, so staff type the next one and then sign in.
  const keepAccount = () => {
    keep = true;
    const code = form.querySelector('input[name=code]');
    if (!code) { form.requestSubmit(); return; }
    code.value = '';
    err.replaceChildren(h('span', {}, t('keepNextCode')));
    code.focus();
  };

  form.onsubmit = async (e) => {
    e.preventDefault();
    clearFormError();
    tags?.value();
    if (showProblems(form, cardProblems(d, currentPassword()))) { machine.send('invalid'); return; }
    if (!machine.send('send')) return;
    countTap(`enter_send_${d.mode}`);
    try {
      const res = await ENTER[d.mode](d, honeypot.value, keep);
      countTap(`enter_done_${d.mode}`);
      d.needsCode = false;
      machine.send('done');
      setSession(res.token, res.user);
      startRoom();
    } catch (ex) {
      machine.send('refused');
      if (ex.code === 'code_needed' && !d.needsCode) {
        // Staff with two-step on: the password was right, now the code.
        // The box goes in place: a redraw would empty the password.
        d.needsCode = true;
        err.before(code());
        form.querySelector('input[name=code]').focus();
        return;
      }
      if (ex.code === 'account_deleted') {
        // The password was right, but its owner switched the account off.
        // It comes back only when they say so, and only until the server
        // erases it, when DELETED_ACCOUNT_DAYS is set.
        err.replaceChildren(h('span', {}, t('deletedOn', { date: fullDate(ex.at) }), ex.eraseAt ? ` ${t('erasedOn', { date: fullDate(ex.eraseAt) })}` : null),
          h('button', { class: 'btn sm', type: 'button', onclick: keepAccount }, t('keepAccount')));
        return;
      }
      const field = fieldForServerError(ex.message);
      const text = serverMessage(ex.message);
      if (field && showProblems(form, { [field]: text })) return;
      showFormError(text);
    }
  };
  // Typing in a field, or picking, clears that field's message and puts
  // the card back to editing.
  const fixing = (field) => {
    clearProblem(form, field);
    if (machine.is('invalid', 'refused')) machine.send('edit');
  };
  form.oninput = (e) => fixing(e.target.closest('[data-field]')?.dataset.field);

  // A tab list is one Tab stop; arrows move between the tabs and pick, as
  // the WAI-ARIA tabs pattern has it.
  const tabs = h('div', { class: 'enter-tabs', role: 'tablist', 'aria-label': t('enterWays'), onkeydown: stepTabs },
    ...Object.entries(MODES).map(([mode, word]) => h('button', {
      type: 'button', role: 'tab', 'aria-selected': String(d.mode === mode), 'data-mode': mode,
      id: `enter-tab-${mode}`, 'aria-controls': 'enter-card', tabindex: d.mode === mode ? '0' : '-1',
      onclick: () => {
        if (d.mode === mode || isFormLocked(machine.state)) return;
        countTap(`enter_tab_${mode}`);
        if (!machine.is('editing')) machine.send('edit');
        d.mode = mode;
        draw();
        focusFirst(form, d, null);
      },
    }, t(word))));

  const email = () => h('label', { class: 'field', 'data-field': 'email' }, h('span', {}, t('email')), bind('email', { name: 'email', type: 'email', autocomplete: signin ? 'username' : 'email', required: true, placeholder: t('emailPh'), oninput: () => { keep = false; } }));
  const password = () => h('label', { class: 'field', 'data-field': 'password' }, h('span', {}, t('password')), h('input', { class: 'input', name: 'password', type: 'password', minlength: 8, autocomplete: signin ? 'current-password' : 'new-password', required: true }));
  const links = () => [
    h('a', { href: '/terms', target: '_blank', rel: 'noopener' }, t('terms')), t('andWord'),
    h('a', { href: '/privacy', target: '_blank', rel: 'noopener' }, t('privacy')), '.'];

  // Only staff who turned two-step on are asked, after a right password.
  const code = () => h('label', { class: 'field', 'data-field': 'code' }, h('span', {}, t('twoStepCode')),
    h('input', { class: 'input', name: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 7, required: true, placeholder: '123 456' }));

  if (signin) {
    return [tabs, resume && errorState(message, withBusyButton(resume)), email(), password(), d.needsCode && code(), err, submit,
      h('p', { class: 'fine agree' }, t('signInAgree'), ...links()),
      h('p', { class: 'fine' }, t('forStaff'))];
  }

  // The mask changes with the name and with "I am".
  const preview = h('span', { class: 'avatar', 'aria-hidden': 'true', style: { width: '56px', height: '56px' } });
  const showPreview = () => Object.assign(preview.style, pictureStyle({ name: d.name, gender: d.gender }));
  showPreview();
  const agree = h('div', { class: 'field', 'data-field': 'agree' }, h('label', { class: 'agree-box' },
    h('input', { type: 'checkbox', name: 'agree', checked: d.agreed, onchange: (e) => { d.agreed = e.target.checked; } }),
    h('span', { class: 'fine agree' }, t('agreeBox'), ...links())));
  return [tabs,
    resume && errorState(message, withBusyButton(resume)),
    h('p', { class: 'fine mode-help' }, d.mode === 'join' ? t('joinHelp') : t('guestHelp')),
    h('div', { class: 'card-face' }, preview,
      h('label', { class: 'field', 'data-field': 'name' }, h('span', {}, t('name')), bind('name', { name: 'name', maxlength: 32, required: true, autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', oninput: showPreview })),
      h('label', { class: 'field age', 'data-field': 'age' }, h('span', {}, t('age')), bind('age', { name: 'age', type: 'number', min: 18, max: 99, required: true, inputmode: 'numeric', placeholder: '18+' }))),
    h('div', { class: 'field', 'data-field': 'gender' }, h('span', {}, t('gender')),
      createGenderPicker(d, ({ gender, word }) => { d.gender = gender; d.word = word; showPreview(); fixing('gender'); })),
    // A new account fits one screen without the Bio and the tags; they
    // are in My card. A guest writes them here: one optional line, the
    // same one My card edits, read on the card and the profile.
    d.mode === 'join' ? null : h('label', { class: 'field', 'data-field': 'about' }, h('span', {}, t('bioOptional')), bind('about', { name: 'about', maxlength: 140, autocomplete: 'off', placeholder: t('aboutPh') })),
    d.mode === 'join' ? h('div', { class: 'pair' }, email(), password()) : h('div', { class: 'field' }, h('span', {}, t('tagsOptional')), tags.el),
    honeypot, agree, err, submit];
}

// showProblems puts each message under its field and moves the cursor to
// the first one. It reports whether there was anything to show. It clears
// only the messages it made: the tag hint looks like one, but the tag box
// owns it and needs it for the next refused tag.
function showProblems(form, problems) {
  form.querySelectorAll('[data-error]').forEach((el) => el.remove());
  form.querySelectorAll('[aria-invalid]').forEach((el) => el.removeAttribute('aria-invalid'));
  let first = null;
  const shown = [];
  for (const [field, message] of Object.entries(problems)) {
    const host = form.querySelector(`[data-field="${field}"]`);
    if (!host) continue;
    const control = host.querySelector('input, button');
    control.setAttribute('aria-invalid', 'true');
    control.setAttribute('aria-describedby', `error-${field}`);
    // Name and age share a row; their messages go on the line below it.
    (host.closest('.card-face') ?? host).append(h('small', { class: 'field-error', id: `error-${field}`, 'data-error': field }, icon('alert', 14), message));
    first ??= control;
    shown.push(message);
  }
  // On a phone the wrong field can be off screen: the top of the page
  // says what to fix, in the same place as every other note.
  if (first) showFormError(problemNote(shown));
  first?.focus();
  return first !== null;
}

// clearProblem removes one field's message once it is being fixed. The
// note at the top goes too: it names the first problem, which is now
// wrong, and an error note stays until closed. The other fields keep
// their own messages.
function clearProblem(form, field) {
  if (!field) return;
  form.querySelector(`[data-error="${field}"]`)?.remove();
  form.querySelector(`[data-field="${field}"] [aria-invalid]`)?.removeAttribute('aria-invalid');
  clearFormError();
}

// profileBody is the card the server is asked to make.
const profileBody = (d, honeypot) => ({ name: d.name.trim(), gender: d.gender, word: d.word || '', age: Number(d.age), tags: d.tags, about: d.mode === 'guest' ? d.about.trim() : '', accept_terms: true, website: honeypot, automated: looksAutomated() });

// login asks for a session with an email and password. restore brings
// back an account its owner deleted (Keep my account).
const login = (d, password, restore = false) => api('POST', '/auth/login', { email: d.email.trim(), password, accept_terms: true, code: currentCode(), restore });

// ENTER sends each tab's form. A new account answers without a session,
// so it signs in straight after.
const ENTER = {
  guest: async (d, honeypot) => api('POST', '/auth/guest', { ...profileBody(d, honeypot), proof: (await proofs.take()) || {} }),
  signin: (d, _honeypot, restore) => login(d, currentPassword(), restore),
  join: async (d, honeypot) => {
    const password = currentPassword();
    await api('POST', '/auth/register', { ...profileBody(d, honeypot), email: d.email.trim(), password, proof: (await proofs.take()) || {} });
    return login(d, password);
  },
};

// currentPassword reads the password box on screen. It is never kept in
// the draft, which outlives the session.
const currentPassword = () => $('form.make-card input[name=password]')?.value ?? '';

// currentCode is the two-step code on screen; staff only.
const currentCode = () => $('form.make-card input[name=code]')?.value.trim() ?? '';

// enterPage is the landing page around the card: one headline, one line,
// and the links search engines and new visitors read. web/index.html
// holds the same page without the card, so it can be read before, or
// without, this script; keep the two the same.
function enterPage(form) {
  return h('div', { class: 'enter' },
    h('header', { class: 'topbar' }, brand()),
    h('main', { class: 'enter-main' },
      h('section', { class: 'hero' },
        h('h1', {}, t('heroTonight')),
        h('p', {}, t('heroTonightP')),
        h('ul', { class: 'hero-points' }, HERO_POINTS.map((point) => h('li', {}, point)))),
      form),
    h('footer', { class: 'seo-foot' },
      h('h2', {}, t('seoTitle')),
      h('p', {}, t('seoP')),
      h('nav', { class: 'seo-links', 'aria-label': t('seoLinks') },
        HOME_LINKS.map(([href, label]) => h('a', { href }, label)))));
}
