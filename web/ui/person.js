// Drift: how a person is drawn anywhere in the app: their face or photo,
// their name, their flag. Gender colour and photos follow the privacy
// rules here, so no pane can show more than the viewer may see.

import { h, icon } from '../core/dom.js';
import { faceURL } from '../core/face.js';
import { redrawChatsSoon, refreshPerson } from '../core/redraw.js';
import { FEATURES } from '../core/features.js';
import { photos, state } from '../core/state.js';
import { FLAGS, GENDERS, STAFF_ROLES } from '../core/words.js';
import { nicknameOf } from '../core/nicknames.js';

// faceOf is someone's masked face; everyone has one. The mask takes the
// gender's colour, so it is built from the gender this viewer knows right
// now, which changes when an open chat reveals a hidden gender. A person
// who wears a flag has it instead, if the server sent it (never from a
// country where that could out them).
function faceOf(person) {
  const flag = Object.hasOwn(FLAGS, person.flag ?? '') ? person.flag : '';
  return faceURL(person.name, Object.hasOwn(GENDERS, person.gender ?? '') ? person.gender : 'unset', flag);
}

// The halo is a gender's colour round the face: blue for men, pink for
// women. It follows the gender this viewer may see, so a hidden gender,
// or one without a colour of its own, shows none.
const HALOS = Object.freeze({ male: 'blue', female: 'pink' });
export const haloOf = (person) => (Object.hasOwn(HALOS, person?.gender ?? '') ? HALOS[person.gender] : null);

// messageHalo is the halo a message shows: the sender's, while the flag is on.
export const messageHalo = (person) => (FEATURES.messageHalos && haloOf(person)) || null;

// pictureStyle shows the best image the viewer may see: a member's photo
// once a door has opened (or their own), otherwise the masked face.
// Photos have no public URL, so the first draw shows the face while the
// photo loads with the session token, then the person is drawn again.
export function pictureStyle(person) {
  const photo = person.photo_url && photos.peek(person.photo_url);
  if (person.photo_url && !photo) showPhotoWhenLoaded(person);
  return { backgroundImage: `url("${photo || faceOf(person)}")` };
}

// showPhotoWhenLoaded redraws a person once their photo has been fetched,
// since pictureStyle could only offer the face on the first draw.
function showPhotoWhenLoaded(person) {
  photos.get(person.photo_url).then(() => {
    if (person.id != null) refreshPerson(person.id);
    redrawChatsSoon();
  }, () => { /* expired ticket or removed photo: the face stays */ });
}

export function avatar(person, size = 32) {
  const style = pictureStyle(person);
  return h('span', {
    class: 'avatar',
    'aria-hidden': 'true',
    'data-halo': haloOf(person),
    // The halo is part of the key: a moved node must not keep an old glow.
    'data-picture': `${size} ${haloOf(person) || ''} ${style.backgroundImage}`,
    style: { width: `${size}px`, height: `${size}px`, ...style },
  });
}

// keepPictures moves already-painted pictures from the old tree into its
// rebuilt replacement. Panes are redrawn on every message; a fresh element
// decodes its photo again and flashes blank, a moved one keeps its paint.
// Nodes carrying the same data-picture render identically, so any match
// can stand in. Mutates newRoot in place: it is about to be swapped in.
export function keepPictures(oldRoot, newRoot) {
  const painted = Map.groupBy(oldRoot.querySelectorAll('[data-picture]'), (el) => el.dataset.picture);
  for (const fresh of newRoot.querySelectorAll('[data-picture]')) {
    const old = painted.get(fresh.dataset.picture)?.shift();
    if (old) fresh.replaceWith(old);
  }
}

// countryName is a country code as a word ("NG" is "Nigeria"), from the
// browser's own list, so no table of names ships with the app. A code the
// browser does not know stays off the sheet.
let regionNames = null;
export function countryName(code) {
  if (!/^[A-Z]{2}$/.test(code)) return '';
  regionNames ??= new Intl.DisplayNames(['en'], { type: 'region', fallback: 'none' });
  return regionNames.of(code) || '';
}

// Flags are SVG images keyed by ISO country code, never emoji. A screen
// reader hears the country's name, not two letters.
export function flag(cc) {
  if (!/^[A-Z]{2}$/.test(cc || '')) return null;
  const name = countryName(cc) || cc;
  return h('img', {
    class: 'flag', alt: name, title: name, loading: 'lazy', width: 18, height: 13,
    src: `/flags/${cc.toLowerCase()}.svg`, // bundled from flag-icons (MIT), see web/flags/LICENSE
  });
}

// shownGender colours a name only for someone you have an open chat with,
// so nobody can scan the room and pick out who is a woman.
function shownGender(person) {
  return state.convos.get(person.id)?.phase === 'open' ? person.gender : null;
}

// staffRole is a moderator's or admin's role, and null for everyone else.
export const staffRole = (person) => (Object.hasOwn(STAFF_ROLES, person.role ?? '') ? person.role : null);

// canReport says whether the page offers Report for someone. An admin
// cannot be reported: the server refuses it (moderation.ErrReportAdmin),
// so no screen offers it.
export const canReport = (person) => person?.role !== 'admin';

// staffBadge marks staff with a shield and the role's name, so being staff
// never rests on the name colour alone (colour-blind people, screen
// readers). The desk uses the same badge; a card's photo shows it as a
// pill (cls), where the name row has no room for it.
export function staffBadge(role, cls = 'tag staff') {
  return h('span', { class: cls }, icon('shield', 12), STAFF_ROLES[role]);
}

// whoName is a person's name. Staff names take the staff colour and badge
// everywhere, so people can tell who speaks for Drift; anyone else's is
// coloured by gender only where shownGender allows it. A caller that shows
// the badge elsewhere passes badge: false. The name has a span of its own
// (name-text), so a place with one row for it can cut a long name short
// while the badge after it stays whole (style.css).
export function whoName(person, tag = 'span', props = {}, { badge = true } = {}) {
  const role = staffRole(person);
  const nick = person.id != null ? nicknameOf(person.id) : '';
  // A nickname is the user's own label; the real name stays beside it.
  const name = nick ? [nick, ' ', h('span', { class: 'real-name' }, person.name)] : [person.name];
  return h(tag, { class: 'who-name', 'data-gender': role ? null : shownGender(person), 'data-role': role, ...props },
    h('span', { class: 'name-text' }, ...name), badge && role && staffBadge(role));
}
