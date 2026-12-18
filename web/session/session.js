// Drift: the session in this tab: starting it after sign-in, ending it on
// Leave, a kick or an expired login, and telling the other tabs. It sits
// low in the import graph so the top bar and the frame handlers can end a
// session without importing the screens.

import { api } from '../core/api.js';
import { clearToasts } from '../core/dom.js';
import { PLACE_KEY, TOKEN_KEY, isAccountKey } from '../core/keys.js';
import { clearGallery } from '../media/gallery.js';
import { draftFromProfile, forgetEarlierGuest, rememberProfile, savedProfile } from './profile.js';
import { renderEnter, resumeSession } from '../core/redraw.js';
import { closeSocket } from '../core/socket.js';
import { enterDraft, movePlace, photos, state } from '../core/state.js';
import { forgetWayBack } from '../room/layout.js';
import { closeDialogs } from '../ui/controls.js';
import { readStore, storedKeys, writeStore } from '../core/store.js';

// Tabs share one login, and the server keeps one socket per person, so two
// live tabs would keep replacing each other. The tab used last takes the
// connection; the others step aside until asked back.
export const tabChannel = 'BroadcastChannel' in window ? new BroadcastChannel('drift.tabs') : null;

// setSession starts the session of me in this tab. The card is saved
// before the earlier guest's keys go, so a tab still holding that guest
// finds the card no longer its own and keeps nothing back (saveArchive).
// The other tabs hear last, once the login and the card are saved: one
// holding another account ends its session (app.js), as tabs share one
// login (findings F110 and F112).
export function setSession(token, me) {
  const earlier = savedProfile();
  state.token = token;
  state.me = me;
  writeStore(TOKEN_KEY, token);
  rememberProfile(me);
  forgetEarlierGuest(earlier, me);
  tabChannel?.postMessage({ signedIn: me.id });
}

// savedToken is the login this browser keeps, which every tab shares.
export const savedToken = () => readStore(TOKEN_KEY);

// dropToken forgets the login in this tab, and on this device while the
// saved login is still this tab's. A tab holding an older account must not
// remove the login another account saved since: a guest has no password,
// so that guest could never come back (finding F113).
export function dropToken() {
  if (savedToken() === state.token) writeStore(TOKEN_KEY, null);
  state.token = null;
}

// endSession stops the session in this tab. A kick or an expired login
// keeps the card and past chats so coming back is one tap; pressing Leave
// (forget) wipes them from this device and from every other tab. keepLogin
// is for a refusal that is about the network, not the login (a VPN, a
// banned network): the login stays, with Try again (finding F114).
export function endSession(message, { forget = false, keepLogin = false } = {}) {
  if (forget && state.me) {
    signOut();
    forgetDevice();
    tabChannel?.postMessage('left');
  }
  closeSocket();
  if (!keepLogin) dropToken();
  state.me = null;
  state.online.clear();
  state.convos.clear();
  state.archive = new Map();
  state.feed = [];
  movePlace('close');
  forgetWayBack();
  state.mentions = 0;
  state.unseenFeed = 0;
  state.spent = new Set();
  state.openedByThem.clear();
  photos.clear();
  closeDialogs();
  clearToasts();
  location.hash = '';
  if (!keepLogin) forgetPlace();
  renderEnter(message, keepLogin ? resumeSession : null);
}

// forgetPlace drops the tab and open chat this tab saved for a reload
// (room/layout.js). They belong to the session that ended, and the next
// sign-in here, maybe by someone else, must not open its chat. A login
// kept for Try again comes back to them, as after a reload.
function forgetPlace() {
  try { sessionStorage.removeItem(PLACE_KEY); } catch { /* no storage */ }
}

// signOut asks the server to cancel every token this account holds, so a
// token copied from this device stops working too. Leaving never waits for
// it: the device forgets the token either way, and a failure only means
// the old token runs out on its own within 24 hours. api() reads the token
// before its first await, so the call still carries it once it is dropped.
function signOut() {
  api('POST', '/auth/logout').catch(() => { /* offline or already ended: nothing to do */ });
}

// forgetDevice removes what this browser kept about everyone who used it
// here, for people on a shared computer: the card, and every account's
// chats, letters, nicknames, blocked people and opened view-once photos.
// The device id and the settings stay (keys.js, isAccountKey).
function forgetDevice() {
  for (const key of storedKeys()) if (isAccountKey(key)) writeStore(key, null);
  clearGallery(); // every account's photos, as their chats above
  Object.assign(enterDraft, draftFromProfile(null, null));
}
