// Drift: moderator actions. The same kick, mute, ban and remove buttons sit
// on a person's card, in the room feed and on the desk, so the requests,
// their durations, their confirms and their messages are defined once here,
// with who is muted, which the card and the desk both need to offer Unmute.

import { api } from '../core/api.js';
import { confirmDialog } from '../ui/controls.js';
import { toast } from '../core/dom.js';
import { asSentence, t } from '../core/words.js';

const MUTE_MINUTES = 30;
const BAN_MINUTES = 1440;
// MAX_BAN_MINUTES is the server's longest timed ban (maxDuration in
// internal/moderation/handler.go). Only a permanent ban ends later.
const MAX_BAN_MINUTES = 525600;

const post = (path, body) => api('POST', path, body || {});

// moderate sends one action and says how it went in a toast. It returns
// whether the action landed, so the desk can redraw only on success.
async function moderate(send, doneText) {
  try {
    await send();
    toast(doneText);
    return true;
  } catch (ex) {
    toast(asSentence(ex.message), true);
    return false;
  }
}

// Each action takes the person ({ id, name }) so its message can name them.
export const kickUser = (person) => moderate(() => post(`/admin/users/${person.id}/kick`), t('kicked', person));
export const muteUser = (person) => moderate(() => post(`/admin/users/${person.id}/mute`, { minutes: MUTE_MINUTES }), t('muted', person));
export const unmuteUser = (person) => moderate(() => post(`/admin/users/${person.id}/unmute`), t('unmuted', person));
export const unbanUser = (person) => moderate(() => post(`/admin/users/${person.id}/unban`), t('unbanned', person));

// fetchMutes asks who is muted now: a map from each muted id to when the
// mute ends (ms). Mutes are staff-only, so they come from /admin/mutes,
// never from the cards. When the list cannot load, a toast says so and it
// returns null, so the caller can keep what it had.
export async function fetchMutes() {
  try {
    const mutes = await api('GET', '/admin/mutes');
    return new Map(mutes.map((m) => [m.user_id, Date.parse(m.until)]));
  } catch (ex) {
    toast(t('loadFailed', { what: 'who is muted', why: asSentence(ex.message) }), true, 'mutes');
    return null;
  }
}

// muteEnd is when person's mute ends (ms), or 0 when they are not muted.
// A list kept on screen for a while can hold a mute that has run out
// since, and Unmute on that would tell them a mute was lifted.
export function muteEnd(mutes, person) {
  const end = mutes?.get(person.id) ?? 0;
  return end > Date.now() ? end : 0;
}

// banUser bans for a day; with ip their internet connection is banned
// too. A ban cannot be undone from where it is made, so it asks first and
// returns false when the moderator backs out.
export async function banUser(person, { ip, reason }) {
  const confirmed = await confirmDialog({
    title: t('banTitle', person),
    help: t(ip ? 'banIPHelp' : 'banHelp'),
    confirmLabel: t(ip ? 'banIPConfirm' : 'banConfirm', person),
  });
  if (!confirmed) return false;
  return moderate(() => post(`/admin/users/${person.id}/ban`, { minutes: BAN_MINUTES, ip, reason }), t('banned', person));
}

// banLengthTo is the length a ban request needs to end at end (ms): its
// minutes, or permanent past the longest timed ban, since only a
// permanent ban ends that late.
function banLengthTo(end) {
  const minutes = Math.ceil((end - Date.now()) / 60_000);
  return minutes > MAX_BAN_MINUTES ? { permanent: true } : { minutes };
}

// banLike gives person the ban of the banned account they match (suspect
// is a row of GET /admin/evasion). Drift bans a similar device for at
// most 7 days by itself, because it may be a stranger with the same
// phone; a moderator who sees it is the same person makes it last as
// long as the first ban. It asks first and returns false when the
// moderator backs out, like banUser. The length is worked out after the
// confirm, so the time the confirm was open cannot make the ban end later.
export async function banLike(person, suspect) {
  const words = { name: person.name, banned: suspect.banned_name };
  const confirmed = await confirmDialog({
    title: t('banLikeTitle', words),
    help: t('banLikeHelp', words),
    confirmLabel: t('banConfirm', person),
  });
  if (!confirmed) return false;
  const body = { ...banLengthTo(Date.parse(suspect.banned_until)), ip: false, reason: `same device as banned ${suspect.banned_name}` };
  return moderate(() => post(`/admin/users/${person.id}/ban`, body), t('bannedLike', words));
}

export const removeMessage = (id) => moderate(() => post(`/admin/messages/${id}/remove`), t('messageRemoved'));
export const removeMedia = (id) => moderate(() => post(`/admin/media/${id}/remove`), t('photoRemoved'));

// dismissReports closes every report on one thing with one message.
export const dismissReports = (ids) => moderate(
  () => Promise.all(ids.map((id) => post(`/admin/reports/${id}/dismiss`))),
  ids.length === 1 ? t('reportDismissed') : t('reportsDismissed', { n: ids.length }));
