// Drift: every key the client keeps in browser storage, in one place.
// Renaming one loses what people kept on their device. Every key starts
// with "drift.", which is how Leave finds them all (isAccountKey). The
// privacy page (internal/site/legal.go, "Stored in your browser") says
// what they hold, so it changes with them.

// The login and the card outlive the tab, so closing it and coming back is
// one tap.
export const TOKEN_KEY = 'drift.token';
export const PROFILE_KEY = 'drift.profile';

// Past chats and letters are kept per account, on this device only.
export const chatsKey = (userId) => `drift.chats.${userId}`;
export const lettersKey = (userId) => `drift.letters.${userId}`;
// nicknamesKey holds the nicknames this account gave people, on this
// device only (core/nicknames.js).
export const nicknamesKey = (userId) => `drift.nicknames.${userId}`;
// spentKey holds the view-once messages this account has opened, so a
// reload shows them as opened without asking the server again.
export const spentKey = (userId) => `drift.spent.${userId}`;
// blockedKey holds the people this account blocked, so they can be unblocked.
export const blockedKey = (userId) => `drift.blocked.${userId}`;

// PLACE_KEY is in sessionStorage, one per browser tab: the tab and the
// open chat, so a reload comes back to them (room/layout.js). Ending the
// session clears it.
export const PLACE_KEY = 'drift.place';

// DEVICE_KEY holds this browser's random id (core/device.js).
export const DEVICE_KEY = 'drift.device';
// SOUNDS_KEY holds the sound settings (ui/sounds.js).
export const SOUNDS_KEY = 'drift.sounds';
// SEND_PREFS_KEY remembers the blur and view-once switches on this device.
export const SEND_PREFS_KEY = 'drift.sendPrefs';
// ROOM_GIFS_KEY is false when GIFs in rooms should not play by themselves
// on this device (room/roomgifs.js).
export const ROOM_GIFS_KEY = 'drift.roomGifs';
// LAST_CARD_KEY holds the name, age, gender and tags last used here, so
// the enter card comes back filled in after Leave (the owner's choice).
// Never the email: that one names a real person.
export const LAST_CARD_KEY = 'drift.lastCard';

// BROWSER_KEYS belong to this browser, not to anyone who used it, so Leave
// keeps them: the device id must outlive an account to catch a banned
// person who comes back, and settings say nothing about anyone.
const BROWSER_KEYS = new Set([DEVICE_KEY, SOUNDS_KEY, SEND_PREFS_KEY, ROOM_GIFS_KEY, LAST_CARD_KEY]);

// isAccountKey says whether Leave removes key. Every Drift key but
// BROWSER_KEYS counts, for every account and not only the one signed in:
// a guest who comes back after the 24-hour login is a new account, and the
// old one's chats would otherwise stay for good. Keys older builds wrote
// (notes, promises, photos sent) count too, and so does any key added
// later unless it is listed above. Naming the keys to remove instead let
// the notes key slip out of the list when nicknames came.
export const isAccountKey = (key) => key.startsWith('drift.') && !BROWSER_KEYS.has(key);

// isKeyOf says whether key holds something of account userId alone: its
// chats, letters, nicknames, blocked list or opened photos, or what older
// builds kept per account. A guest's go when another account signs in
// after it (session/profile.js, forgetEarlierGuest).
export const isKeyOf = (key, userId) => isAccountKey(key) && key.endsWith(`.${userId}`);
