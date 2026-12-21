// Drift: Tonight, the home tab: who can knock on you, then the people in
// your city as big mask cards, and the country below
// when the city is quiet (room/tonight.js has the rules). The pane is
// built once and then kept: a presence event changes one card
// (refreshPerson), not all of them. Blocking lives here too: it starts
// from a person and removes them from every pane. A card opens the
// person's profile, and a profile leads on to the next person (browse.js).

import { sendBlock, sendUnblock } from '../ui/blocks.js';
import { closeOwnDialog, dialog } from '../ui/controls.js';
import { $, focusedKey, h, icon, refocus, toast, whenIdle } from '../core/dom.js';
import { forgetMentionNames } from '../ui/mentions.js';
import { banUser, fetchMutes, kickUser, muteEnd, muteUser, unmuteUser } from '../desk/moderation.js';
import { canReport, countryName, pictureStyle, staffBadge, staffRole, whoName } from '../ui/person.js';
import { reachBar } from '../ui/reach.js';
import { redrawChatsSoon, renderSide } from '../core/redraw.js';
import { openReport } from '../ui/report.js';
import { isAdmin, isStaff, movePlace, screen, state } from '../core/state.js';
import { genderAge, genderLabel, orientationText, STAFF_ROLES, t } from '../core/words.js';
import { hasDoor, isStarted, saveArchive } from './convos.js';
import { BROWSE, browseOrder, neighbour, placeIn, stepFrom } from './browse.js';
import { createMachine } from '../core/machine.js';
import { forgetWayBack, isPeopleShowing, openChatFrom, refreshCounts, showChat, showView } from './layout.js';
import { phoneLike, swipeToBrowse } from './swipe.js';
import { QUIET, busyHours, hereCount, placeLine, tonightList, whereIAm } from './tonight.js';
import { countTap } from '../core/events.js';
import { NICKNAME_MAX, nicknameOf, setNickname } from '../core/nicknames.js';
import { endCallWith } from './callhooks.js';
import { clock } from '../core/time.js';

// peopleCards maps id -> card element in the pane on screen; peopleStale
// marks changes made while the pane was hidden.
const peopleCards = new Map();
let peopleStale = false;

// A big city has thousands of cards, and building them all at once froze
// a phone for most of a second. The pane builds the first screenful at
// once and the rest in slices while the browser is idle. A slice works
// for about one frame (SLICE_MS). Smaller slices cost more in total:
// after every slice the browser lays out the whole grid again.
// peopleQueue maps the ids still to build to their section, in the order
// they are listed; a card is built from state when its turn comes, so it
// is never stale.
const FIRST_CARDS = 60;
const SLICE_MS = 16;
const FILL_SLICE = 200;
const peopleQueue = new Map();
let queueTask = false;

// layout is the pane on screen: where I am, whether cards carry a city,
// which sections it shows (empty ones too), whether the city is quiet,
// each non-empty section's strip by key, and the count beside each
// heading ({ n, el }) by key.
let layout = { where: whereIAm([], ''), hasCities: false, keys: [], quiet: true, strips: new Map(), counts: new Map() };

const isRefused = (card) => knockRefusal(card, state.convos.get(card.id)) !== '';

// currentList is what Tonight lists right now, from state.
const currentList = () => tonightList([...state.online.values()], whereIAm(state.places, state.me?.country),
  { isRefused, showHidden: isStaff() });

// hereNowCount counts me too: "3 here now" with two others in the place.
const hereNowCount = () => hereCount([...state.online.values()], whereIAm(state.places, state.me?.country), isStaff());

// refreshHereCount puts the count on Tonight up to date. Presence comes in
// bursts and the count reads everyone, so it runs at most once a frame.
let countFrame = 0;
export function refreshHereCount() {
  if (countFrame) return;
  countFrame = requestAnimationFrame(() => {
    countFrame = 0;
    const here = $('#here-count');
    if (here) here.textContent = t('hereNowN', { n: hereNowCount() });
  });
}

// sectionTitle heads a section below the first.
function sectionTitle(key, where) {
  if (key === 'country') return t('alsoUp', { place: where.countryName });
  return t('restOfWorld');
}

// sectionHead heads a section below the first: a line above it, its name
// and how many are in it, so one section does not run into the next.
function sectionHead(section, where) {
  const el = h('span', { class: 'section-count' }, String(section.people.length));
  layout.counts.set(section.key, { n: section.people.length, el });
  return h('h3', { class: 'section-title' }, h('span', {}, sectionTitle(section.key, where)), el);
}

// countSection moves a section's count by one card in or out.
function countSection(key, by) {
  const count = layout.counts.get(key);
  if (!count) return;
  count.n += by;
  count.el.textContent = String(count.n);
}

// busyLine says when the place is busiest, only from real counts: the
// server sends busy once it has a week of them.
function busyLine() {
  const busy = busyHours(state.busy, state.places, Date.now());
  return busy ? h('p', { class: 'busy-line' }, t('busiest', busy)) : null;
}

export function peoplePane() {
  peopleCards.clear();
  peopleQueue.clear();
  peopleStale = false;
  const where = whereIAm(state.places, state.me?.country);
  const { place, sections } = currentList();
  layout = {
    where, hasCities: Boolean(where.city) && place === where.city, keys: sections.map((x) => x.key),
    quiet: sections[0].people.length < QUIET, strips: new Map(), counts: new Map(),
  };
  const count = hereNowCount();
  const wrap = h('div', { class: 'people tonight', onclick: onTonightClick },
    reachBar(() => renderSide()),
    h('div', { class: 'tonight-head' },
      h('h2', {}, place ? t('tonightIn', { place }) : t('tonight')),
      h('span', { class: 'live-dot', id: 'here-count' }, t('hereNowN', { n: count }))),
    busyLine());
  sections.forEach((section, i) => {
    if (i > 0) wrap.append(sectionHead(section, where));
    if (!section.people.length) {
      wrap.append(h('p', { class: 'empty' }, place && i === 0 && sections.length > 1 ? t('quietIn', { place }) : t('nobodyTonight')));
      return;
    }
    const strip = h('div', { class: 'strip', 'data-section': section.key });
    layout.strips.set(section.key, strip);
    for (const card of section.people) peopleQueue.set(card.id, section.key);
    wrap.append(strip);
  });
  appendQueuedCards((built) => built === FIRST_CARDS);
  return wrap;
}

// appendQueuedCards builds queued cards until isEnough(count built) says
// stop, adds them to their sections, and leaves the rest for idle time.
function appendQueuedCards(isEnough) {
  let built = 0;
  for (const [id, key] of peopleQueue) {
    if (isEnough(built)) break;
    peopleQueue.delete(id);
    const card = state.online.get(id);
    const strip = layout.strips.get(key);
    if (!card || !strip) continue;
    const el = personCard(card);
    peopleCards.set(id, el);
    strip.append(el);
    built++;
  }
  if (peopleQueue.size && !queueTask) {
    queueTask = true;
    whenIdle(appendQueuedSlice);
  }
}

// appendQueuedSlice is one idle step. A pane that was replaced in the
// meantime is dropped: the pane on screen has its own queue.
function appendQueuedSlice() {
  queueTask = false;
  const anyStrip = layout.strips.values().next().value;
  if (!anyStrip?.isConnected) {
    peopleQueue.clear();
    return;
  }
  const end = performance.now() + SLICE_MS;
  appendQueuedCards(() => performance.now() > end);
}

// fillPeopleTo builds queued cards until the pane is tall enough to show
// scrollTop, so a rebuilt pane can keep the reader where they were.
export function fillPeopleTo(pane, scrollTop) {
  while (peopleQueue.size && pane.scrollHeight < scrollTop + pane.clientHeight) {
    appendQueuedCards((built) => built === FILL_SLICE);
  }
}

// markPeopleStale asks for one rebuild of the pane the next time it shows,
// after a change too wide for refreshPerson (a reconnect's new room).
export function markPeopleStale() {
  peopleStale = true;
}

// isPeoplePaneBuilt: the Tonight pane is in the page, shown or hidden.
const isPeoplePaneBuilt = () => screen.is('room') && Boolean(document.querySelector('#side .tonight'));

// isPeoplePaneCurrent: the Tonight pane is built and missed no change,
// so showing it again needs no rebuild.
export const isPeoplePaneCurrent = () => !peopleStale && isPeoplePaneBuilt();

// hasStalePeople: the pane missed changes and is on screen again.
export const hasStalePeople = () => peopleStale && isPeopleShowing();

// sectionFor is the section a card belongs in on the pane on screen, or
// null when it is not listed there. It mirrors tonightList for one card,
// so a presence event costs no pass over everyone. A section that was
// empty when the pane was built has no strip; refreshPerson rebuilds then.
function sectionFor(card) {
  if (!card || (card.knocks_from === 'nobody' && !isStaff())) return null;
  const { where, hasCities, keys, quiet } = layout;
  const shown = (key) => (keys.includes(key) ? key : null);
  if (keys.length === 1 && keys[0] === 'all') return 'all';
  if (hasCities && card.city === where.city) return 'city';
  if (hasCities && card.country === where.country) return quiet ? 'country' : null;
  if (!hasCities && card.country === where.country) return 'city';
  return shown('all');
}

// refreshPerson brings what shows one person in line with state: their
// card on Tonight, and the Knock on their card sheet when it is open. The
// sheet can be open over any tab, also where Tonight is not built.
export function refreshPerson(id) {
  if (sheetPersonId() === id) refreshSheetKnock();
  refreshPersonCard(id);
}

// refreshPersonCard brings one person's card in line with state: a join
// adds it on top of its section (newest first; people who turn me away go
// to the end), a leave or a move out of the section removes it, any other
// change redraws just that card. A change the pane has no place for (the
// first card in an empty section) rebuilds the pane. A Tonight pane that
// is built but hidden (on the Lounge tab) is kept current the same way:
// its DOM changes cost nothing until it shows, and switching back then
// needs no rebuild. Only a pane that is not built at all (Chats on screen,
// or the room not open) is marked for a rebuild.
// keepFocusNear moves focus off a card about to leave the pane to the card
// beside it, or the strip it was in, so a keyboard user browsing Tonight
// is not thrown to the top of the page when someone leaves.
function keepFocusNear(card) {
  if (!card?.contains(document.activeElement)) return;
  const next = card.nextElementSibling ?? card.previousElementSibling;
  const target = next?.querySelector('button, [tabindex]') ?? card.closest('[data-section]');
  if (target && !target.matches('button, [tabindex]')) target.tabIndex = -1;
  target?.focus({ preventScroll: true });
}

function refreshPersonCard(id) {
  if (!isPeoplePaneBuilt()) {
    peopleStale = true;
    return;
  }
  const card = state.online.get(id);
  const key = sectionFor(card);
  const old = peopleCards.get(id);
  const oldKey = old?.parentElement?.dataset.section ?? peopleQueue.get(id);
  if (oldKey && oldKey === key) {
    if (old) {
      const el = personCard(card);
      peopleCards.set(id, el);
      const key = focusedKey(old);
      old.replaceWith(el);
      refocus(el, key);
    }
    return;
  }
  const oldStrip = old?.parentElement;
  if (oldKey) countSection(oldKey, -1);
  keepFocusNear(old);
  old?.remove();
  peopleCards.delete(id);
  peopleQueue.delete(id);
  // The last card out of a section changes the pane's shape: an empty
  // section says so in words, so the pane is built again.
  if (oldKey && !oldStrip?.children.length && ![...peopleQueue.values()].includes(oldKey)) {
    renderSide();
    return;
  }
  if (!key) return;
  const strip = layout.strips.get(key);
  if (!strip) {
    renderSide();
    return;
  }
  countSection(key, 1);
  if (isRefused(card) && [...peopleQueue.values()].includes(key)) {
    peopleQueue.set(id, key); // built in its turn, at the end
    return;
  }
  const el = personCard(card);
  peopleCards.set(id, el);
  if (isRefused(card)) strip.append(el);
  else strip.prepend(el);
}

// cardPicture is how a card shows someone: presence never carries a photo,
// so the photo comes from the chat where both chose to get closer.
const cardPicture = (card, c) => pictureStyle({ ...card, photo_url: c?.peer.photo_url });

// knockLabel names the button that leads to a chat with someone.
const knockLabel = (c) => (c && isStarted(c) ? t('open') : t('knock'));

// knockRefusal is why I may not knock on them now, or '' when I may: they
// left (card is missing; the server delivers only to people online), or
// their knock setting turns me away. It mirrors the server's check, so
// nobody writes a knock that bounces. A chat already started needs no
// knock: it opens even after they leave. "Only women" and "Only men" go by
// the gender I signed up with, which the server checks too.
function knockRefusal(card, c) {
  if (c && isStarted(c)) return '';
  if (!card) return t('notHere');
  if (isAdmin()) return ''; // an admin's first line opens the chat: no knock, no setting
  const mine = state.me?.gender;
  switch (card.knocks_from) {
    case 'nobody': return t('noKnocks');
    case 'members': return state.me?.kind === 'member' ? '' : t('membersKnock');
    case 'women': return mine === 'female' ? '' : t('womenKnock');
    case 'men': return mine === 'male' ? '' : t('menKnock');
    default: return '';
  }
}

// knockButton leads to a chat with someone. When their setting turns me
// away it stays in place, off, and its label says why.
function knockButton(card, c, cls, onclick, key = null) {
  const refusal = knockRefusal(card, c);
  if (refusal) {
    return h('button', { class: `${cls} knock-off`, type: 'button', 'data-key': key, disabled: true, 'aria-disabled': 'true', title: refusal }, refusal);
  }
  return h('button', { class: cls, type: 'button', 'data-key': key, onclick }, knockLabel(c));
}

// onTonightClick is the one click listener for every card on Tonight. With
// thousands online, one listener on the list instead of one per card makes
// building the list cheaper. A card has no button of its own: a press
// anywhere on it opens the person's profile, always. The profile's one
// white button leads to the chat, whether that is a first knock, a knock
// of theirs to answer or a talk under way. (For a while a card with a
// chat or a knock opened the chat instead, which threw anyone going
// through Tonight out of it as soon as somebody knocked.)
function onTonightClick(e) {
  const id = Number(e.target.closest('.pcard')?.dataset.person);
  if (id) openPerson(id);
}

// CARD_NOTES names where a started chat stands, on its person's card.
const CARD_NOTES = { incoming: 'cardKnockedYou', outgoing: 'cardKnockSent' };

// cardNote is the one quiet line under a card's facts: that they knocked,
// that my knock waits, that we are talking, or why I may not knock. Most
// cards have none.
function cardNote(card, c) {
  if (c && isStarted(c)) return h('span', { class: 'card-note on' }, t(CARD_NOTES[c.phase] ?? 'chatting'));
  const refusal = knockRefusal(card, c);
  return refusal ? h('span', { class: 'card-note' }, refusal) : null;
}

// personCard is one person on Tonight: the mask, the name, "Woman, 29"
// and their one line. Nothing else: Knock, tags and the rest are on the
// profile. The mask is the card's button, for the keyboard and for screen
// readers; a press on the words below it does the same.
function personCard(card) {
  const c = state.convos.get(card.id);
  const role = staffRole(card);
  return h('div', { class: 'pcard', 'data-person': card.id },
    h('button', {
      type: 'button', class: 'photo', 'aria-label': role ? `${card.name}, ${STAFF_ROLES[role]}` : card.name, 'data-key': `card-${card.id}`,
      style: cardPicture(card, c),
    }, role ? staffBadge(role, 'pill staff') : null),
    h('div', { class: 'info' },
      h('span', { class: 'name' }, whoName(card, 'span', {}, { badge: false })),
      h('span', { class: 'sub' }, genderAge(card)),
      card.about ? h('span', { class: 'about' }, card.about) : null,
      cardNote(card, c)));
}

// browseIds is everyone Tonight lists now, in its order: the people a
// profile leads on to. The pane on screen is the order the person saw, so
// it is read from there: each section's cards, then the ones still waiting
// to be built. People who joined in the same second sort one way and are
// added another, so sorting again could step to someone else than the
// card below. Without a pane (a profile opened from a room line while
// Chats is up) the order is worked out from state.
function browseIds() {
  if (!isPeoplePaneCurrent()) return browseOrder(currentList().sections);
  const waiting = [...peopleQueue];
  return layout.keys.flatMap((key) => [
    ...Array.from(layout.strips.get(key)?.children ?? [], (el) => Number(el.dataset.person)),
    ...waiting.filter(([, section]) => section === key).map(([id]) => id),
  ]).filter((id) => state.online.has(id)); // a card may outlive its person by a frame
}

// browse follows where the person is while looking through profiles
// (BROWSE in browse.js). browsedAt is the open profile's place in the
// order when it was drawn, from 0, kept for a profile whose person leaves.
const browse = createMachine('browse', BROWSE, 'list');
let browsedAt = 0;

// hintShown is set once a profile has said how to swipe, so the line shows
// on the first profile of a visit only.
let hintShown = false;

// openPerson shows someone's profile: a full page on a phone, a dialog on
// a larger screen. Swipe up or down (or Next, Previous, the arrow keys)
// goes through everyone Tonight lists without closing it; swipe left
// opens the box to say hi. Nothing is sent by a swipe.
export function openPerson(id, fallbackName) {
  countTap('card_open');
  if (!state.online.has(id)) { toast(`${fallbackName || 'They'} left.`); return; }
  browse.send('open');
  const d = dialog(profileSheet(id));
  d.classList.add('profile');
  d.tabIndex = -1;
  fitProfile(d);
  d.addEventListener('keydown', onProfileKey);
  // Back, Escape, a press outside and every button that leaves the
  // profile end here; the way on to the chat has moved on already.
  d.addEventListener('close', () => { if (browse.is('profile') && !$('#person-sheet')) browse.send('close'); });
  swipeToBrowse(d, { up: () => stepProfile(1), down: () => stepProfile(-1), left: () => sayHi(sheetPersonId()) });
}

// PROFILE_KEYS are the keys that go through profiles.
const PROFILE_KEYS = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 };

function onProfileKey(e) {
  const step = PROFILE_KEYS[e.key];
  if (!step || e.target.closest('input, textarea, select')) return;
  e.preventDefault();
  stepProfile(step);
}

// stepProfile moves the open profile on to the person step places away in
// Tonight's order. At either end, and for someone Tonight does not list,
// it stays where it is.
function stepProfile(step) {
  const sheet = $('#person-sheet');
  const next = sheet && stepFrom(browseIds(), Number(sheet.dataset.person), step, browsedAt);
  if (next == null || !browse.send('step')) return;
  countTap('profile_step');
  const fresh = profileSheet(next);
  fresh.classList.add(step > 0 ? 'from-below' : 'from-above');
  sheet.replaceWith(fresh);
  const d = fresh.closest('dialog');
  fitProfile(d);
  d.scrollTop = 0;
  // The button that was pressed went with the old profile. Focus stays
  // inside the dialog, or the arrow keys would stop reaching it.
  fresh.querySelector(`[data-key="${step > 0 ? 'profile-next' : 'profile-previous'}"]:not([disabled])`)?.focus();
  if (!d.contains(document.activeElement)) d.focus();
}

// fitProfile marks a profile that fits its page: it does not scroll, so
// the finger is free for swipes. A taller one (staff tools, many tags)
// scrolls instead, and keeps Next and Previous. The sheet's own height is
// read, since the slide-in moves it and would count as overflow.
function fitProfile(d) {
  d.classList.toggle('fits', d.firstElementChild.offsetHeight <= d.clientHeight);
}

// sayHi leaves the profile for the chat with id: the box for a first
// knock, their knock to answer, or the talk under way. Back from that
// chat returns to the profile, whatever was said meanwhile, so the person
// can go on to the next one; if they left, it returns to Tonight. Opening
// another chat from there forgets the way back.
function sayHi(id) {
  if (id == null || knockRefusal(state.online.get(id), state.convos.get(id)) || !browse.send('write')) return;
  $('#person-sheet')?.closest('dialog').close();
  openChatFrom(id, () => backToProfile(id), () => { if (browse.is('chat')) browse.send('lost'); });
}

// backToProfile is Back from a chat that a profile opened. A profile
// opened meanwhile from the chat's own header has taken over (browse is
// no longer in chat), and then Back leads to the list as from any chat.
function backToProfile(id) {
  if (!browse.is('chat')) return;
  showView('people');
  if (!state.online.has(id)) { browse.send('lost'); return; }
  browse.send('back');
  openPerson(id);
}

// profileSheet is the content of id's profile: the way back and where I
// am in the list, the face, the facts, the one line, the tags, one white
// Knock, and Block and Report quiet below it, never beside it. Staff also
// get the moderation buttons, with Unmute in place of Mute for someone
// muted. The Knock follows state while the profile is open
// (refreshSheetKnock).
function profileSheet(id) {
  const card = state.online.get(id);
  const c = state.convos.get(id);
  // An open chat may know the gender a stranger cannot see, and its word.
  const known = { ...card, gender: c?.peer.gender || card.gender, word: c?.peer.word || card.word };
  const facts = [genderLabel(known.gender) && genderAge(known), orientationText(card), placeLine(card, state.me?.country, countryName), card.kind === 'member' ? 'member' : ''].filter(Boolean);
  // closing runs an action once the profile is out of the way.
  const closing = (run) => (e) => { closeOwnDialog(e); run(); };

  const canModerate = isStaff() && card.role === 'user';
  // Mute waits, off, until the server says who is muted (showMuteAction).
  const muteSlot = canModerate && h('button', { class: 'btn sm', type: 'button', disabled: true, 'aria-busy': 'true' }, t('mute30'));
  const modBox = canModerate && h('div', { class: 'mod-box' },
    h('b', {}, t('desk')),
    h('div', { class: 'actions', style: { justifyContent: 'flex-start' } },
      h('button', { class: 'btn sm', type: 'button', onclick: closing(() => kickUser(card)) }, t('kick')),
      muteSlot,
      h('button', { class: 'btn sm danger', type: 'button', onclick: closing(() => banUser(card, { ip: false, reason: 'from card' })) }, t('ban24')),
      h('button', { class: 'btn sm danger', type: 'button', onclick: closing(() => banUser(card, { ip: true, reason: 'from card' })) }, t('banIP'))));

  const ids = browseIds();
  const place = placeIn(ids, id);
  if (place) browsedAt = place.at - 1;
  const stepButton = (step, label, key) => h('button', {
    class: 'icon-btn bare', type: 'button', 'aria-label': t(label), title: t(label), 'data-key': key,
    disabled: neighbour(ids, id, step) == null, onclick: () => stepProfile(step),
  }, h('span', { class: step > 0 ? 'turn-down' : 'turn-up' }, icon('back')));
  const hint = !hintShown && phoneLike() && place && place.of > 1 ? h('p', { class: 'fine profile-hint' }, t('profileHint')) : null;
  if (hint) hintShown = true;

  const sheet = h('div', { class: 'dlg person-sheet', id: 'person-sheet', 'data-person': id },
    h('div', { class: 'profile-top' },
      h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('back'), title: t('back'), onclick: closeOwnDialog }, icon('back')),
      place ? h('span', { class: 'fine profile-place', role: 'status' }, t('placeOf', place)) : null,
      place ? h('span', { class: 'profile-steps' }, stepButton(-1, 'previousPerson', 'profile-previous'), stepButton(1, 'nextPerson', 'profile-next')) : null),
    h('div', { class: 'sheet-photo', style: cardPicture(card, c) }),
    h('h3', {}, whoName(card)),
    h('p', { class: 'facts-line' }, facts.join(' · ')),
    card.about ? h('p', { class: 'about' }, card.about) : null,
    card.tags?.length ? h('p', { class: 'fine' }, card.tags.join(', ')) : null,
    sheetKnock(id),
    hint,
    h('div', { class: 'quiet-actions' },
      h('button', { class: 'btn ghost sm', type: 'button', 'data-key': `nickname-${id}`, onclick: closing(() => openNickname(card)) }, nicknameOf(id) ? t('nicknameChange') : t('nicknameAdd')),
      h('button', { class: 'btn ghost sm', type: 'button', onclick: closing(() => blockPerson(id, card.name)) }, t('blockName', { name: card.name })),
      canReport(card) ? h('button', { class: 'btn ghost sm', type: 'button', onclick: closing(() => openReport('user', id)) }, t('reportName', { name: card.name })) : null,
      c?.peer.photo_url && c.peer.photo_id
        ? h('button', { class: 'btn ghost sm', type: 'button', 'data-key': `report-photo-${id}`, onclick: closing(() => openReport('media', c.peer.photo_id)) }, t('reportPhoto'))
        : null),
    modBox);
  if (muteSlot) showMuteAction(muteSlot, card, closing);
  return sheet;
}

// sheetKnock is the Knock on id's card sheet, drawn from state as it is
// now, so the first draw and every redraw go one way. Like a close button,
// it finds its dialog when pressed, so a redrawn one needs nothing from
// openPerson.
function sheetKnock(id) {
  const knockFromSheet = () => sayHi(id);
  return knockButton(state.online.get(id), state.convos.get(id), 'btn primary wide', knockFromSheet, `sheet-knock-${id}`);
}

// sheetPersonId is whose card sheet is open, or null. The sheet has an
// element id, so asking costs one lookup per presence event, not a pass
// over thousands of cards.
function sheetPersonId() {
  const sheet = $('#person-sheet');
  return sheet ? Number(sheet.dataset.person) : null;
}

// refreshSheetKnock draws the Knock on the open card sheet again from
// state. The sheet stays open while they change who can knock, knock on
// me, leave or come back, and while my connection drops and returns; a
// stale Knock would offer a knock the server refuses, or stay off after
// they open up.
export function refreshSheetKnock() {
  const id = sheetPersonId();
  if (id == null) return;
  const sheet = $('#person-sheet');
  const focus = focusedKey(sheet);
  sheet.querySelector(`[data-key="sheet-knock-${id}"]`)?.replaceWith(sheetKnock(id));
  refocus(sheet, focus);
}

// muteAction is the staff Mute on a card sheet or, for someone muted,
// Unmute with until when, as on the desk's people list. Only the muted get
// Unmute: the server would tell anyone else that a mute was lifted.
function muteAction(card, end, closing) {
  if (!end) return h('button', { class: 'btn sm', type: 'button', 'data-key': `mute-${card.id}`, onclick: closing(() => muteUser(card)) }, t('mute30'));
  return h('span', { class: 'mute-action' },
    h('button', { class: 'btn sm', type: 'button', 'data-key': `unmute-${card.id}`, onclick: closing(() => unmuteUser(card)) }, t('unmute')),
    h('span', { class: 'tag muted-until' }, t('mutedUntil', { time: clock(end / 1000) })));
}

// showMuteAction puts Mute or Unmute in the waiting slot once the server
// says who is muted. It asks each time a sheet opens, and Mute waits for
// the answer: another moderator or the spam guard can mute at any time,
// and Mute on someone muted for 24 hours would cut the mute to 30 minutes.
// When the list cannot load, a toast says so and Mute shows.
async function showMuteAction(slot, card, closing) {
  const mutes = await fetchMutes();
  slot.replaceWith(muteAction(card, muteEnd(mutes, card), closing));
}

// openNickname gives someone a nickname only this browser knows (see
// core/nicknames.js). Their real name stays beside it everywhere.
function openNickname(card) {
  const input = h('input', { class: 'input', name: 'nickname', maxlength: NICKNAME_MAX, value: nicknameOf(card.id), placeholder: card.name, autocomplete: 'off', autofocus: true });
  const save = (value) => {
    setNickname(card.id, value);
    d.close();
    renderSide();
    redrawChatsSoon();
  };
  const d = dialog(h('form', { class: 'dlg', onsubmit: (e) => { e.preventDefault(); save(input.value); } },
    h('h3', {}, t('nicknameTitle', { name: card.name })),
    h('p', { class: 'fine' }, t('nicknameHelp')),
    h('label', { class: 'field' }, h('span', {}, t('nickname')), input),
    h('div', { class: 'actions' },
      nicknameOf(card.id) ? h('button', { class: 'btn ghost', type: 'button', onclick: () => save('') }, t('nicknameRemove')) : null,
      h('button', { class: 'btn ghost', type: 'button', onclick: () => d.close() }, t('cancel')),
      h('button', { class: 'btn primary', type: 'submit' }, t('save')))));
}

// blockPerson blocks from a menu or a card, where the choice was made
// on purpose. fallbackName is the name the caller shows; a card sheet
// stays open after they leave, and then only the sheet still knows it.
export function blockPerson(peerId, fallbackName) {
  if (blockAndForget(peerId, {}, fallbackName)) toast(t('blocked'));
}

// LEAVE_UNDO_MS is how long Undo can bring back a chat left with Leave and
// block: the design's 10 seconds. The server keeps the chat 15 seconds
// (defaultBlockUndo in internal/chat/blocks.go), so this must stay below
// that.
const LEAVE_UNDO_MS = 10000;

// leftChats maps each person just left with Leave and block to { chat,
// kept, me, timer }: their live chat and its kept copy, held in memory
// only while Undo can bring them back, and who left them. The copy on the
// device is removed at once, so a page closed meanwhile keeps nothing.
const leftChats = new Map();

// leaveAndBlock is the way out of a chat: Leave in the header, then one
// tap on "Leave and block". It is done at once, but for LEAVE_UNDO_MS the
// toast's Undo brings the chat back as it was, so a slip costs nothing.
// (Before, Undo lifted only the block, and the chat was gone.)
export function leaveAndBlock(peerId) {
  const chat = state.convos.get(peerId);
  const kept = state.archive.get(peerId);
  const person = blockAndForget(peerId, { undo: true });
  if (!person) return;
  // The toast goes first, so it is gone before the chat it would bring back.
  toast(t('panicDone', { name: person.name }), false, `panic-${peerId}`, { label: t('undo'), run: () => undoLeave(person) }, LEAVE_UNDO_MS);
  clearTimeout(leftChats.get(peerId)?.timer);
  leftChats.set(peerId, { chat, kept, me: state.me.id, timer: setTimeout(() => leftChats.delete(peerId), LEAVE_UNDO_MS) });
}

// undoLeave takes a Leave and block back: the block is lifted and the chat
// is put back as it was. When the server can no longer keep it (either
// page reloaded, they left, or the time ran out), its door_closed then
// ends the chat that came back, with its messages kept. Toasts outlive a
// session, so a toast from someone who has since left Drift does nothing
// for the next person to sign in here.
function undoLeave(person) {
  const left = leftChats.get(person.id);
  if (!left || left.me !== state.me?.id || !sendUnblock(person, { undo: Boolean(left.chat && hasDoor(left.chat)) })) return;
  clearTimeout(left.timer);
  leftChats.delete(person.id);
  if (left.chat) state.convos.set(person.id, left.chat);
  if (left.kept) state.archive.set(person.id, left.kept);
  saveArchive();
  showChat(person.id);
}

// blockAndForget tells the server and forgets them here: their chat, its
// kept copy, and their card. Their name stays in the blocked list, the
// way back if it was a mistake. It returns who, or null when the socket
// was down and nothing changed. opts goes to sendBlock. fallbackName is
// the name to keep when no list here has them any more (they left, and
// there was no chat): the blocked list must say whom to unblock.
function blockAndForget(peerId, opts = {}, fallbackName = '?') {
  const name = state.online.get(peerId)?.name ?? state.convos.get(peerId)?.peer.name ?? state.archive.get(peerId)?.peer.name ?? fallbackName;
  const person = { id: peerId, name };
  if (!sendBlock(person, opts)) return null;
  endCallWith(peerId);
  state.online.delete(peerId);
  forgetMentionNames();
  forgetChat(peerId);
  return person;
}

// forgetChat takes their chat off this device, the kept copy too, and
// closes it if it is on screen. It tells the server nothing, so it is for
// a chat the server no longer holds: an ended chat must be removable
// without a block (owner, 2026-12-18), and a block forgets the chat too.
export function forgetChat(peerId) {
  state.convos.delete(peerId);
  state.archive.delete(peerId);
  saveArchive();
  forgetWayBack(peerId);
  movePlace('close', peerId);
  renderSide();
  refreshCounts();
}
