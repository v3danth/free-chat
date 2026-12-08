// Drift: who is in each room this device is in, from the server's
// room_people frames. The @ list and the mention highlight offer only the
// people in the room a line is in (docs/room-people.md); before this the
// page knew only who was online. The server sends a room's full list on
// joining it, then who came in and who went out. The main room has no
// list: everyone online is in it.

// rooms maps a room id to the set of user ids in it.
const rooms = new Map();

// setRoomPeople takes a room's full list, sent on joining it.
export function setRoomPeople(roomId, ids) {
  rooms.set(roomId, new Set(ids));
}

// changeRoomPeople takes who came into a room and who went out. A change
// for a room without a list is dropped: it can only be for a room this
// device has just left, and a later join brings a fresh list.
export function changeRoomPeople(roomId, cameIn, wentOut) {
  const ids = rooms.get(roomId);
  if (!ids) return;
  for (const id of cameIn) ids.add(id);
  for (const id of wentOut) ids.delete(id);
}

// forgetRoomPeople drops a room's list when this device leaves the room
// or the room closes: the server stops sending its changes.
export function forgetRoomPeople(roomId) {
  rooms.delete(roomId);
}

// forgetPersonInRooms drops someone from every list when they go offline
// or a block hides them. Nothing says when a hidden person leaves a room,
// so a stale entry could come back with them; lifting the block makes the
// server send them again for the rooms both are in.
export function forgetPersonInRooms(userId) {
  for (const ids of rooms.values()) ids.delete(userId);
}

// forgetAllRoomPeople clears every list on hello: the server sends each
// room's list again as it puts the device back in its rooms.
export function forgetAllRoomPeople() {
  rooms.clear();
}

// onlineIn is the cards of the people in a room who are online, taken
// from online (id to card). A room whose list has not come yet has nobody
// in it, so the page never offers someone from outside the room.
export function onlineIn(roomId, online) {
  const cards = [];
  for (const id of rooms.get(roomId) ?? []) {
    const card = online.get(id);
    if (card) cards.push(card);
  }
  return cards;
}
