// Drift: the card kept on this device between visits, so a returning guest
// finds the form filled in and a member finds their email. Storage only;
// the enter screen decides what to do with it.

import { LAST_CARD_KEY, PROFILE_KEY, isKeyOf } from '../core/keys.js';
import { clearGalleryOf } from '../media/gallery.js';
import { readJSON, storedKeys, writeJSON, writeStore } from '../core/store.js';

// rememberProfile keeps the card for the next visit on this device. The
// account id says whose keys the card leaves behind (forgetEarlierGuest).
export function rememberProfile(me) {
  writeJSON(PROFILE_KEY, {
    id: me.id, kind: me.kind, name: me.name, gender: me.gender, word: me.word || '', age: me.age, tags: me.tags || [],
    location: me.location || '', about: me.about || '', email: me.email || '',
  });
  writeJSON(LAST_CARD_KEY, { name: me.name, gender: me.gender, word: me.word || '', age: me.age, tags: me.tags || [] });
}

// lastCard is the card last used on this browser, without the email.
// Leave keeps it, so whoever comes back finds the form filled in.
export const lastCard = () => readJSON(LAST_CARD_KEY);

export const savedProfile = () => readJSON(PROFILE_KEY);

// isSavedAccount says whether the card saved here is account id's. Only
// the account that signed in last writes what this browser keeps: a tab
// still holding an earlier account would otherwise write that account's
// chats back after a new sign-in removed them (finding F110).
export const isSavedAccount = (id) => savedProfile()?.id === id;

// forgetEarlierGuest removes what this browser kept for earlier, the card
// saved here before me, another account, signed in. Nobody can be that
// guest again: a guest has no password, and its login is gone from this
// browser, and from any other tab, which ends its session when me signs in
// (setSession). A guest who came back each day after the 24-hour login was
// a new account each time, and each one's chats stayed until Leave, until
// the browser's storage was full and new chats were no longer kept (review
// note 29). A member's keys stay: the member can sign in again, and a
// letter is never sent twice. A card saved by older builds has no id, so
// it says nothing about whose keys to remove.
export function forgetEarlierGuest(earlier, me) {
  if (earlier?.kind !== 'guest' || earlier.id == null || earlier.id === me.id) return;
  for (const key of storedKeys()) if (isKeyOf(key, earlier.id)) writeStore(key, null);
  clearGalleryOf(earlier.id);
}

// draftFromProfile prefills the enter card from the last visit on this
// device; a ?name= link still wins, since it names a new visitor.
export function draftFromProfile(saved, linkName) {
  const profile = saved || (linkName ? null : lastCard());
  return {
    mode: profile?.kind === 'member' && !linkName ? 'signin' : 'guest',
    name: linkName || profile?.name || '', tags: [...(profile?.tags || [])], agreed: false,
    age: profile?.age ? String(profile.age) : '', gender: profile?.gender || '', word: profile?.word || '', email: profile?.email || '', about: profile?.about || '',
  };
}

// returningAs is the saved card when the form still describes it, so the
// way back in reads "Continue as".
export function returningAs(d) {
  const saved = savedProfile();
  if (!saved) return null;
  const same = d.mode === 'signin'
    ? saved.kind === 'member' && d.email.trim() === saved.email
    : d.mode === 'guest' && saved.kind === 'guest' && d.name.trim() === saved.name;
  return same ? saved : null;
}
