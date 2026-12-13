// Drift: the order profiles are looked through. A profile opened from
// Tonight leads on to the next person with a swipe, so the order must be
// the one Tonight shows: its sections top to bottom, each as listed.
// Pure, so it is tested without a page (tools/e2e/unit/browse.test.mjs).

// browseOrder is everyone Tonight lists, by id, in the order it shows them.
export function browseOrder(sections) {
  return sections.flatMap((section) => section.people.map((card) => card.id));
}

// neighbour is who comes step places after id (-1 is the one before), or
// null at either end and for someone Tonight does not list. The ends do
// not wrap: after the last person there is nobody new to see.
export function neighbour(ids, id, step) {
  const at = ids.indexOf(id);
  if (at < 0) return null;
  return ids[at + step] ?? null;
}

// placeIn says where id is in the order, counting from 1 ("3 of 24"), or
// null for someone Tonight does not list.
export function placeIn(ids, id) {
  const at = ids.indexOf(id);
  return at < 0 ? null : { at: at + 1, of: ids.length };
}

// BROWSE is the life of looking through profiles, drawn in
// docs/chat-states.md: list (no profile open), profile (one is open), and
// chat (the message box was opened from a profile, and Back returns to
// it). A card always opens the profile, whatever chat or knock there is
// with the person, so a knock never stops anyone going through Tonight.
export const BROWSE = {
  list: { open: 'profile' },
  profile: { open: 'profile', step: 'profile', close: 'list', write: 'chat' },
  chat: { back: 'profile', lost: 'list', open: 'profile' },
};

// stepFrom is who a step leads to from the profile of id, which was at
// place lastAt (from 0) when it was drawn. Someone who left while their
// profile was open is no longer in ids: the list closed up behind them,
// so the next person now stands at their place and the one before is one
// place up. Without this, Next and Previous went dead on a profile whose
// person had left.
export function stepFrom(ids, id, step, lastAt) {
  if (ids.includes(id)) return neighbour(ids, id, step);
  const at = step > 0 ? lastAt + step - 1 : lastAt + step;
  return ids[at] ?? null;
}
