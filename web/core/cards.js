// Drift: cards in their short form (internal/chat/protocol.go,
// compactCard), as the people list and presence notices carry them: each
// card is an array in a fixed order, which made a newcomer's hello less
// than half the size. cardFromCompact turns one back into a Card object.

const MEMBER = 1;
const HAS_PHOTO = 2;
const MODERATOR = 4;
const ADMIN = 8;

const roleOf = (flags) => {
  if (flags & ADMIN) return 'admin';
  if (flags & MODERATOR) return 'moderator';
  return 'user';
};

// cardFromCompact rebuilds a Card. Fields the server leaves out of a Card
// when empty (gender when hidden, about, location, country, has_photo,
// online_since, knocks_from, city) stay absent here too.
export function cardFromCompact(a) {
  const [id, name, gender, age, onlineSince, flags, tags = null, about, location, country, knocksFrom, city] = a;
  const card = { id, kind: flags & MEMBER ? 'member' : 'guest', role: roleOf(flags), name, age, tags };
  if (gender) card.gender = gender;
  if (onlineSince) card.online_since = onlineSince;
  if (flags & HAS_PHOTO) card.has_photo = true;
  if (about) card.about = about;
  if (location) card.location = location;
  if (country) card.country = country;
  if (knocksFrom) card.knocks_from = knocksFrom;
  if (city) card.city = city;
  return card;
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
