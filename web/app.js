// Drift: browser client. Plain ES modules, no build step. The contract
// with the server is SPEC.md. Text from the network is only ever rendered
// with textContent, never as HTML.
//
// This module only boots: it registers the drawers lower modules reach
// through redraw.js, wires the page-wide listeners, and resumes a saved
// login.

import './core/errors.js';
import { api } from './core/api.js';
import { toast } from './core/dom.js';
import { renderEnter } from './session/enter.js';
import { FEATURES } from './core/features.js';
import { onRefusal } from './core/machine.js';
import { showConnection } from './session/offline.js';
import { wantsCurtain, watchAttention } from './media/private-image.js';
import { registerDrawers } from './core/redraw.js';
import { renderSignedIn, startRoom, stepAside } from './session/screens.js';
import { dropToken, endSession, savedToken, tabChannel } from './session/session.js';
import { conn, screen, state } from './core/state.js';
import { t } from './core/words.js';
import { redrawChatsSoon } from './room/chats.js';
import { saveArchive } from './room/convos.js';
import { isRoomVisible, isViewing, renderTabs } from './room/layout.js';
import { hasStalePeople, refreshHereCount, refreshPerson } from './room/people.js';
import { renderSide } from './room/shell.js';
import { keepOfflinePage } from './core/offlinepage.js';
import { showReading } from './core/reading.js';

// Easier reading applies before anything is drawn, so the page never jumps.
showReading();

registerDrawers({ renderEnter, renderSignedIn, renderSide, redrawChatsSoon, refreshPerson, refreshHereCount, resumeSession: boot });

onRefusal((move) => toast(t('stateBug', { move }), true));
conn.watch(showConnection);

// Another account signing in, in another tab, ends this tab's session
// on any screen: tabs share one login, and the new sign-in has just removed
// what an earlier guest kept here (findings F110 and F112).
tabChannel?.addEventListener('message', (e) => {
  if (e.data === 'connected' && screen.is('room', 'desk') && !conn.is('closed')) stepAside();
  else if (e.data === 'left' && state.token) endSession(t('leftRoom'));
  else if (e.data?.signedIn && state.me && e.data.signedIn !== state.me.id) endSession(t('otherAccount'));
});

window.addEventListener('pagehide', saveArchive);

// Coming back to the tab clears the mentions you can now see.
document.addEventListener('visibilitychange', () => {
  if (isRoomVisible() && state.mentions) {
    state.mentions = 0;
    renderTabs();
  }
});

// Only a tab that holds the connection follows the address: the tab that
// stepped aside would draw a room with no connection behind it.
window.addEventListener('hashchange', () => { if (state.token && state.me && screen.is('room', 'desk')) renderSignedIn(); });
if (FEATURES.privacyCurtain) watchAttention((here) => document.body.toggleAttribute('data-away', !here && wantsCurtain()));

// A tab coming back catches up on what changed while it was hidden.
document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    saveArchive(); // phones may never fire pagehide for a background tab
    return;
  }
  if (hasStalePeople()) renderSide();
  const c = state.convos.get(state.active);
  if (c && isViewing(state.active)) {
    c.unread = 0;
    redrawChatsSoon();
  }
});

// boot resumes the login saved in this browser. Only a refusal of the
// login itself (401: expired, revoked, banned) drops it, and its reason is
// shown. A network error, or a refusal of the network (403: a VPN, a
// banned network), keeps it, and the enter screen offers Try again to
// resume it, since the login is still good: a guest has no password, so a
// dropped login is the end of that guest (finding F114). The saved login
// is read afresh each time, as a reload would: Try again after another
// tab signed in, maybe as a new guest, must come back as that one, not as
// an earlier guest whose chats the new sign-in removed (finding F116).
async function boot() {
  state.token = savedToken();
  if (!state.token) { renderEnter(); return; }
  // index.html holds the enter screen as plain HTML for readers that run no
  // script. Someone signed in must not see it flash while /me loads.
  document.getElementById('app').replaceChildren();
  try {
    state.me = await api('GET', '/me');
    startRoom();
  } catch (ex) {
    if (ex.status === 401) {
      dropToken();
      renderEnter(ex.message);
      return;
    }
    renderEnter(ex.message, boot);
  }
}

// A public page may prerender this one when someone hovers its link
// (internal/site, Speculation-Rules), so the modules are already loaded
// when they click. Booting waits until the page is really shown: a saved
// login must never connect, or show its owner online, on a hover.
function start() {
  boot();
  keepOfflinePage();
}

if (document.prerendering) document.addEventListener('prerenderingchange', start, { once: true });
else start();
