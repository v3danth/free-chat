// Drift: cards as the people list, presence notices and waiting chats
// carry them (internal/wire Card, chat.compactCard): the kind, role and
// photo are packed into one number, flags, and empty fields are not
// sent. cardFromWire turns one back into the Card the app reads.

const MEMBER = 1;
const HAS_PHOTO = 2;
const MODERATOR = 4;
const ADMIN = 8;

const roleOf = (flags) => {
  if (flags & ADMIN) return 'admin';
  if (flags & MODERATOR) return 'moderator';
  return 'user';
};

// cardFromWire makes what arrived a Card: kind, role and has_photo come
// out of flags, and a card with no tags has tags null. Fields the server
// leaves out when empty (gender when hidden, about, location, country,
// online_since, knocks_from, city) stay absent.
//
// It changes the object it is given and keeps flags on it. A new object
// for each card cost 5 to 9% more in every browser, and the people list
// is a thousand cards (docs/perf/README.md, "Protobuf on the socket").
export function cardFromWire(w) {
  const { flags } = w;
  w.kind = flags & MEMBER ? 'member' : 'guest';
  w.role = roleOf(flags);
  if (flags & HAS_PHOTO) w.has_photo = true;
  if (w.tags === undefined) w.tags = null;
  return w;
}

// meFromCard is me after my own card changed (a presence update). The
// card's role counts unless the card may be the mask: the server shows
// staff whose two-step sign-in is not on yet as a user (shownUser in
// internal/chat/client.go), and the Desk must not go with it, since it
// asks them to turn two-step on (finding F95). Once two-step is on
// (staffReady) the card is the truth, so a role an admin takes away counts
// at once (finding F111). The photo address stays mine while I have one.
export function meFromCard(me, card, staffReady) {
  const role = staffReady || card.role !== 'user' ? card.role : me.role;
  return { ...me, ...card, role, photo_url: card.has_photo ? me.photo_url : undefined };
}
