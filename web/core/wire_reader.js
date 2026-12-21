// Generated from internal/wire/schema.go by `go generate ./internal/wire`. Do not edit.

// Drift: the socket's reader, one function for each message
// (docs/perf/README.md, "Protobuf on the socket"). web/core/proto.js
// reads the same bytes from the schema's table, a field name at a time,
// which browsers run 2 to 3 times slower: here every object is written
// with its field names in the code, so the engine knows its shape.
//
// It differs from proto.js in one way: a field that arrives as the wrong
// kind (text where a number belongs) is skipped, not refused.

import { MalformedError } from './proto.js';

// Short ASCII text is built a letter at a time: TextDecoder costs more
// to call than a name or a short line costs to read.
const SHORT_TEXT = 48;

const utf8 = new TextDecoder();

// createReader returns framesFrom(bytes): every frame in one WebSocket
// message, in order, each with its type word. finishers maps a message's
// name to a function that turns its fields into the object the app uses.
export function createReader(finishers = {}) {
  // The bytes being read and the place in them. Shared by every reader:
  // reading is one call at a time and never yields.
  let buf = null;
  let at = 0;

  // Numbers are plain JS numbers, read with multiplication: an id is
  // past 32 bits, and a shift would cut it short.
  function varint() {
    let byte = buf[at++];
    if (byte < 128) return byte;
    let value = byte & 127;
    let scale = 128;
    do {
      byte = buf[at++];
      value += (byte & 127) * scale;
      scale *= 128;
    } while (byte >= 128);
    return value;
  }

  // lengthEnd reads a length and returns where its bytes end, which must
  // be inside the message that holds them.
  function lengthEnd(limit) {
    const size = varint();
    const end = at + size;
    if (!(end <= limit)) throw new MalformedError('a length runs past the end');
    return end;
  }

  function text(end) {
    const start = at;
    at = end;
    if (end - start <= SHORT_TEXT) {
      let out = '';
      let k = start;
      for (; k < end && buf[k] < 128; k++) out += String.fromCharCode(buf[k]);
      if (k === end) return out;
    }
    return utf8.decode(buf.subarray(start, end));
  }

  function signed() {
    const n = varint();
    return n % 2 ? -(n + 1) / 2 : n / 2;
  }

  function skip(wireType) {
    if (wireType === 0) varint();
    else if (wireType === 2) at = lengthEnd(buf.length);
    else if (wireType === 1) at += 8;
    else if (wireType === 5) at += 4;
    else throw new MalformedError('unknown wire type');
  }

  function ended(name, end) {
    if (at !== end) throw new MalformedError(name + ' runs past its end');
  }

  const finishImage = finishers.Image;
  function readImage(end) {
    const out = { media_id: 0, url: '' };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.media_id = varint(); break;
        case 18: out.url = text(lengthEnd(end)); break;
        case 26: out.thumb_url = text(lengthEnd(end)); break;
        case 32: out.once = varint() !== 0; break;
        case 40: out.animated = varint() !== 0; break;
        case 48: out.library = varint() !== 0; break;
        case 56: out.voice = varint() !== 0; break;
        case 64: out.duration_ms = varint(); break;
        default: skip(tag % 8);
      }
    }
    ended('Image', end);
    return finishImage ? finishImage(out) : out;
  }

  const finishChat = finishers.Chat;
  function readChat(end) {
    const out = { id: 0, room_id: 0, sender_id: 0, name: '' };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 16: out.room_id = varint(); break;
        case 24: out.sender_id = varint(); break;
        case 34: out.name = text(lengthEnd(end)); break;
        case 42: out.content = text(lengthEnd(end)); break;
        case 50: out.image = readImage(lengthEnd(end)); break;
        case 56: out.filtered = varint() !== 0; break;
        case 66: out.call = text(lengthEnd(end)); break;
        case 72: out.reply_to = varint(); break;
        default: skip(tag % 8);
      }
    }
    ended('Chat', end);
    return finishChat ? finishChat(out) : out;
  }

  const finishCard = finishers.Card;
  function readCard(end) {
    const out = { id: 0, name: '', age: 0, flags: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 18: out.name = text(lengthEnd(end)); break;
        case 26: out.gender = text(lengthEnd(end)); break;
        case 32: out.age = varint(); break;
        case 40: out.online_since = signed(); break;
        case 48: out.flags = varint(); break;
        case 58: (out.tags ?? (out.tags = [])).push(text(lengthEnd(end))); break;
        case 66: out.about = text(lengthEnd(end)); break;
        case 74: out.location = text(lengthEnd(end)); break;
        case 82: out.country = text(lengthEnd(end)); break;
        case 90: out.knocks_from = text(lengthEnd(end)); break;
        case 98: out.city = text(lengthEnd(end)); break;
        case 106: out.word = text(lengthEnd(end)); break;
        case 114: (out.orientation ?? (out.orientation = [])).push(text(lengthEnd(end))); break;
        case 122: out.flag = text(lengthEnd(end)); break;
        default: skip(tag % 8);
      }
    }
    ended('Card', end);
    return finishCard ? finishCard(out) : out;
  }

  const finishPresence = finishers.Presence;
  function readPresence(end) {
    const out = {};
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 10: out.card = readCard(lengthEnd(end)); break;
        case 16: out.left = varint(); break;
        default: skip(tag % 8);
      }
    }
    ended('Presence', end);
    return finishPresence ? finishPresence(out) : out;
  }

  const finishPeople = finishers.People;
  function readPeople(end) {
    const out = { people: [] };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 10: out.people.push(readCard(lengthEnd(end))); break;
        default: skip(tag % 8);
      }
    }
    ended('People', end);
    return finishPeople ? finishPeople(out) : out;
  }

  const finishRevealed = finishers.Revealed;
  function readRevealed(end) {
    const out = { id: 0, kind: '', role: '', name: '', age: 0, tags: [] };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 18: out.kind = text(lengthEnd(end)); break;
        case 26: out.role = text(lengthEnd(end)); break;
        case 34: out.name = text(lengthEnd(end)); break;
        case 42: out.gender = text(lengthEnd(end)); break;
        case 48: out.age = varint(); break;
        case 58: out.tags.push(text(lengthEnd(end))); break;
        case 66: out.about = text(lengthEnd(end)); break;
        case 74: out.location = text(lengthEnd(end)); break;
        case 82: out.country = text(lengthEnd(end)); break;
        case 88: out.has_photo = varint() !== 0; break;
        case 96: out.online_since = signed(); break;
        case 106: out.knocks_from = text(lengthEnd(end)); break;
        case 114: out.city = text(lengthEnd(end)); break;
        case 122: out.photo_url = text(lengthEnd(end)); break;
        case 128: out.photo_id = varint(); break;
        case 202: out.word = text(lengthEnd(end)); break;
        case 210: (out.orientation ?? (out.orientation = [])).push(text(lengthEnd(end))); break;
        case 218: out.flag = text(lengthEnd(end)); break;
        default: skip(tag % 8);
      }
    }
    ended('Revealed', end);
    return finishRevealed ? finishRevealed(out) : out;
  }

  const finishSelf = finishers.Self;
  function readSelf(end) {
    const out = { id: 0, kind: '', role: '', name: '', age: 0, tags: [], knocks_from: '', hide_gender: false, hide_city: false, read_receipts: false, calls: false, show_orientation: false };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 18: out.kind = text(lengthEnd(end)); break;
        case 26: out.role = text(lengthEnd(end)); break;
        case 34: out.name = text(lengthEnd(end)); break;
        case 42: out.gender = text(lengthEnd(end)); break;
        case 48: out.age = varint(); break;
        case 58: out.tags.push(text(lengthEnd(end))); break;
        case 66: out.about = text(lengthEnd(end)); break;
        case 74: out.location = text(lengthEnd(end)); break;
        case 82: out.country = text(lengthEnd(end)); break;
        case 88: out.has_photo = varint() !== 0; break;
        case 96: out.online_since = signed(); break;
        case 106: out.knocks_from = text(lengthEnd(end)); break;
        case 114: out.city = text(lengthEnd(end)); break;
        case 122: out.photo_url = text(lengthEnd(end)); break;
        case 128: out.photo_id = varint(); break;
        case 202: out.word = text(lengthEnd(end)); break;
        case 210: (out.orientation ?? (out.orientation = [])).push(text(lengthEnd(end))); break;
        case 218: out.flag = text(lengthEnd(end)); break;
        case 138: out.email = text(lengthEnd(end)); break;
        case 144: out.hide_gender = varint() !== 0; break;
        case 152: out.hide_city = varint() !== 0; break;
        case 160: out.read_receipts = varint() !== 0; break;
        case 168: out.calls = varint() !== 0; break;
        case 176: out.city_picked = varint() !== 0; break;
        case 186: out.city_was = text(lengthEnd(end)); break;
        case 194: out.city_country = text(lengthEnd(end)); break;
        case 224: out.show_orientation = varint() !== 0; break;
        case 232: out.risky = varint() !== 0; break;
        default: skip(tag % 8);
      }
    }
    ended('Self', end);
    return finishSelf ? finishSelf(out) : out;
  }

  const finishRoom = finishers.Room;
  function readRoom(end) {
    const out = { id: 0, name: '' };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 18: out.name = text(lengthEnd(end)); break;
        default: skip(tag % 8);
      }
    }
    ended('Room', end);
    return finishRoom ? finishRoom(out) : out;
  }

  const finishRateLimit = finishers.RateLimit;
  function readRateLimit(end) {
    const out = { limit: 0, window_seconds: 0, remaining: 0, reset_in_seconds: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.limit = signed(); break;
        case 16: out.window_seconds = signed(); break;
        case 24: out.remaining = signed(); break;
        case 32: out.reset_in_seconds = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('RateLimit', end);
    return finishRateLimit ? finishRateLimit(out) : out;
  }

  const finishPace = finishers.Pace;
  function readPace(end) {
    const out = { lines: 0, seconds: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.lines = signed(); break;
        case 16: out.seconds = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('Pace', end);
    return finishPace ? finishPace(out) : out;
  }

  const finishKnock = finishers.Knock;
  function readKnock(end) {
    const out = { id: 0, from: 0, content: '', ts: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 16: out.from = varint(); break;
        case 26: out.content = text(lengthEnd(end)); break;
        case 32: out.ts = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('Knock', end);
    return finishKnock ? finishKnock(out) : out;
  }

  const finishLetterTo = finishers.LetterTo;
  function readLetterTo(end) {
    const out = { id: 0, name: '', until: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 18: out.name = text(lengthEnd(end)); break;
        case 24: out.until = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('LetterTo', end);
    return finishLetterTo ? finishLetterTo(out) : out;
  }

  const finishBusy = finishers.Busy;
  function readBusy(end) {
    const out = { place_id: 0, from_utc: 0, to_utc: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.place_id = varint(); break;
        case 16: out.from_utc = signed(); break;
        case 24: out.to_utc = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('Busy', end);
    return finishBusy ? finishBusy(out) : out;
  }

  const finishICEServer = finishers.ICEServer;
  function readICEServer(end) {
    const out = { urls: '' };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 10: out.urls = text(lengthEnd(end)); break;
        case 18: out.username = text(lengthEnd(end)); break;
        case 26: out.credential = text(lengthEnd(end)); break;
        default: skip(tag % 8);
      }
    }
    ended('ICEServer', end);
    return finishICEServer ? finishICEServer(out) : out;
  }

  const finishDoorView = finishers.DoorView;
  function readDoorView(end) {
    const out = { with: 0, open: false };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.with = varint(); break;
        case 16: out.open = varint() !== 0; break;
        case 24: out.knocked_by_me = varint() !== 0; break;
        case 34: out.knock = readKnock(lengthEnd(end)); break;
        case 40: out.asked_by_me = varint() !== 0; break;
        case 48: out.asked_by_them = varint() !== 0; break;
        case 56: out.close = varint() !== 0; break;
        case 66: out.peer = readRevealed(lengthEnd(end)); break;
        case 72: out.away = varint() !== 0; break;
        case 82: out.card = readCard(lengthEnd(end)); break;
        default: skip(tag % 8);
      }
    }
    ended('DoorView', end);
    return finishDoorView ? finishDoorView(out) : out;
  }

  const finishHello = finishers.Hello;
  function readHello(end) {
    const out = { wire: 0, you: readSelf(at), rooms: [], rate_limit: readRateLimit(at), doors: [], in: [], first_room: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.wire = signed(); break;
        case 18: out.you = readSelf(lengthEnd(end)); break;
        case 26: out.rooms.push(readRoom(lengthEnd(end))); break;
        case 34: out.rate_limit = readRateLimit(lengthEnd(end)); break;
        case 42: out.pace = readPace(lengthEnd(end)); break;
        case 50: out.doors.push(readDoorView(lengthEnd(end))); break;
        case 58: (out.places ?? (out.places = [])).push(readRoom(lengthEnd(end))); break;
        case 66: (out.tag_rooms ?? (out.tag_rooms = [])).push(readRoom(lengthEnd(end))); break;
        case 72: out.in.push(varint()); break;
        case 74: {
          const list = out.in;
          const listEnd = lengthEnd(end);
          while (at < listEnd) list.push(varint());
          ended('in', listEnd);
          break;
        }
        case 80: out.first_room = varint(); break;
        case 90: (out.letter_to ?? (out.letter_to = [])).push(readLetterTo(lengthEnd(end))); break;
        case 98: out.busy = readBusy(lengthEnd(end)); break;
        case 104: out.staff_ready = varint() !== 0; break;
        case 112: out.keep_deleted_days = signed(); break;
        case 122: (out.call_ice ?? (out.call_ice = [])).push(readICEServer(lengthEnd(end))); break;
        case 128: out.direct = varint() !== 0; break;
        default: skip(tag % 8);
      }
    }
    ended('Hello', end);
    return finishHello ? finishHello(out) : out;
  }

  const finishRooms = finishers.Rooms;
  function readRooms(end) {
    const out = { rooms: [] };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 10: out.rooms.push(readRoom(lengthEnd(end))); break;
        default: skip(tag % 8);
      }
    }
    ended('Rooms', end);
    return finishRooms ? finishRooms(out) : out;
  }

  const finishPlaces = finishers.Places;
  function readPlaces(end) {
    const out = { places: [], tag_rooms: [] };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 10: out.places.push(readRoom(lengthEnd(end))); break;
        case 18: out.tag_rooms.push(readRoom(lengthEnd(end))); break;
        default: skip(tag % 8);
      }
    }
    ended('Places', end);
    return finishPlaces ? finishPlaces(out) : out;
  }

  const finishRoomPeople = finishers.RoomPeople;
  function readRoomPeople(end) {
    const out = { room_id: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.room_id = varint(); break;
        case 16: (out.ids ?? (out.ids = [])).push(varint()); break;
        case 18: {
          const list = (out.ids ?? (out.ids = []));
          const listEnd = lengthEnd(end);
          while (at < listEnd) list.push(varint());
          ended('ids', listEnd);
          break;
        }
        case 24: (out.in ?? (out.in = [])).push(varint()); break;
        case 26: {
          const list = (out.in ?? (out.in = []));
          const listEnd = lengthEnd(end);
          while (at < listEnd) list.push(varint());
          ended('in', listEnd);
          break;
        }
        case 32: (out.out ?? (out.out = [])).push(varint()); break;
        case 34: {
          const list = (out.out ?? (out.out = []));
          const listEnd = lengthEnd(end);
          while (at < listEnd) list.push(varint());
          ended('out', listEnd);
          break;
        }
        default: skip(tag % 8);
      }
    }
    ended('RoomPeople', end);
    return finishRoomPeople ? finishRoomPeople(out) : out;
  }

  const finishHistory = finishers.History;
  function readHistory(end) {
    const out = { room_id: 0, messages: [] };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.room_id = varint(); break;
        case 18: out.messages.push(readChat(lengthEnd(end))); break;
        default: skip(tag % 8);
      }
    }
    ended('History', end);
    return finishHistory ? finishHistory(out) : out;
  }

  const finishDM = finishers.DM;
  function readDM(end) {
    const out = { id: 0, from: 0, to: 0, ts: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 16: out.from = varint(); break;
        case 24: out.to = varint(); break;
        case 34: out.content = text(lengthEnd(end)); break;
        case 42: out.image = readImage(lengthEnd(end)); break;
        case 48: out.ts = signed(); break;
        case 56: out.knock = varint() !== 0; break;
        case 64: out.filtered = varint() !== 0; break;
        case 72: out.reply_to = varint(); break;
        default: skip(tag % 8);
      }
    }
    ended('DM', end);
    return finishDM ? finishDM(out) : out;
  }

  const finishDoor = finishers.Door;
  function readDoor(end) {
    const out = { with: readRevealed(at) };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 10: out.with = readRevealed(lengthEnd(end)); break;
        default: skip(tag % 8);
      }
    }
    ended('Door', end);
    return finishDoor ? finishDoor(out) : out;
  }

  const finishDoorClosed = finishers.DoorClosed;
  function readDoorClosed(end) {
    const out = { with: 0, reason: '' };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.with = varint(); break;
        case 18: out.reason = text(lengthEnd(end)); break;
        case 24: out.by_me = varint() !== 0; break;
        case 32: out.letter_until = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('DoorClosed', end);
    return finishDoorClosed ? finishDoorClosed(out) : out;
  }

  const finishCloser = finishers.Closer;
  function readCloser(end) {
    const out = { with: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.with = varint(); break;
        case 16: out.asked_by_me = varint() !== 0; break;
        case 24: out.asked_by_them = varint() !== 0; break;
        case 32: out.close = varint() !== 0; break;
        case 42: out.peer = readRevealed(lengthEnd(end)); break;
        default: skip(tag % 8);
      }
    }
    ended('Closer', end);
    return finishCloser ? finishCloser(out) : out;
  }

  const finishCall = finishers.Call;
  function readCall(end) {
    const out = { from: 0, call: '' };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.from = varint(); break;
        case 18: out.call = text(lengthEnd(end)); break;
        case 26: out.signal = text(lengthEnd(end)); break;
        default: skip(tag % 8);
      }
    }
    ended('Call', end);
    return finishCall ? finishCall(out) : out;
  }

  const finishDirect = finishers.Direct;
  function readDirect(end) {
    const out = { on: false };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.on = varint() !== 0; break;
        default: skip(tag % 8);
      }
    }
    ended('Direct', end);
    return finishDirect ? finishDirect(out) : out;
  }

  const finishSeen = finishers.Seen;
  function readSeen(end) {
    const out = { from: 0, message_id: 0, ts: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.from = varint(); break;
        case 16: out.message_id = varint(); break;
        case 24: out.ts = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('Seen', end);
    return finishSeen ? finishSeen(out) : out;
  }

  const finishLetter = finishers.Letter;
  function readLetter(end) {
    const out = { id: 0, name: '', content: '', sent_at: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 18: out.name = text(lengthEnd(end)); break;
        case 26: out.content = text(lengthEnd(end)); break;
        case 32: out.sent_at = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('Letter', end);
    return finishLetter ? finishLetter(out) : out;
  }

  const finishLetterSent = finishers.LetterSent;
  function readLetterSent(end) {
    const out = { deliver_at: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.deliver_at = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('LetterSent', end);
    return finishLetterSent ? finishLetterSent(out) : out;
  }

  const finishViewed = finishers.Viewed;
  function readViewed(end) {
    const out = { id: 0, by: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.id = varint(); break;
        case 16: out.by = varint(); break;
        default: skip(tag % 8);
      }
    }
    ended('Viewed', end);
    return finishViewed ? finishViewed(out) : out;
  }

  const finishRemoved = finishers.Removed;
  function readRemoved(end) {
    const out = { message_id: 0 };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 8: out.message_id = varint(); break;
        default: skip(tag % 8);
      }
    }
    ended('Removed', end);
    return finishRemoved ? finishRemoved(out) : out;
  }

  const finishNotice = finishers.Notice;
  function readNotice(end) {
    const out = { code: '', text: '' };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 10: out.code = text(lengthEnd(end)); break;
        case 18: out.text = text(lengthEnd(end)); break;
        case 24: out.until = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('Notice', end);
    return finishNotice ? finishNotice(out) : out;
  }

  const finishError = finishers.Error;
  function readError(end) {
    const out = { error: '' };
    while (at < end) {
      const tag = varint();
      switch (tag) {
        case 10: out.error = text(lengthEnd(end)); break;
        case 18: out.code = text(lengthEnd(end)); break;
        case 26: out.command = text(lengthEnd(end)); break;
        case 32: out.room_id = varint(); break;
        case 40: out.to = varint(); break;
        case 48: out.retry_in = signed(); break;
        default: skip(tag % 8);
      }
    }
    ended('Error', end);
    return finishError ? finishError(out) : out;
  }

  const finishAwake = finishers.Awake;
  function readAwake(end) {
    const out = {};
    while (at < end) {
      const tag = varint();
      switch (tag) {
        default: skip(tag % 8);
      }
    }
    ended('Awake', end);
    return finishAwake ? finishAwake(out) : out;
  }

  // A frame number this page does not know is skipped, so an old page
  // lives with a newer server.
  return function framesFrom(bytes) {
    buf = bytes;
    at = 0;
    const total = bytes.length;
    const frames = [];
    while (at < total) {
      const tag = varint();
      if (tag % 8 !== 2) { skip(tag % 8); continue; }
      const end = lengthEnd(total);
      let frame;
      let type;
      switch (tag) {
        case 10: frame = readChat(end); type = 'chat'; break;
        case 18: frame = readPresence(end); type = 'presence'; break;
        case 26: frame = readPeople(end); type = 'people'; break;
        case 34: frame = readHello(end); type = 'hello'; break;
        case 42: frame = readRooms(end); type = 'rooms'; break;
        case 50: frame = readPlaces(end); type = 'places'; break;
        case 58: frame = readRoomPeople(end); type = 'room_people'; break;
        case 66: frame = readHistory(end); type = 'history'; break;
        case 74: frame = readDM(end); type = 'dm'; break;
        case 82: frame = readDoor(end); type = 'door'; break;
        case 90: frame = readDoorClosed(end); type = 'door_closed'; break;
        case 98: frame = readCloser(end); type = 'closer'; break;
        case 106: frame = readCall(end); type = 'call'; break;
        case 114: frame = readCall(end); type = 'link'; break;
        case 122: frame = readDirect(end); type = 'direct'; break;
        case 130: frame = readSeen(end); type = 'seen'; break;
        case 138: frame = readLetter(end); type = 'letter'; break;
        case 146: frame = readLetterSent(end); type = 'letter_sent'; break;
        case 154: frame = readViewed(end); type = 'viewed'; break;
        case 162: frame = readViewed(end); type = 'captured'; break;
        case 170: frame = readRemoved(end); type = 'removed'; break;
        case 178: frame = readNotice(end); type = 'notice'; break;
        case 186: frame = readError(end); type = 'error'; break;
        case 194: frame = readAwake(end); type = 'awake'; break;
        default: at = end; continue;
      }
      if (frame.type === undefined) frame.type = type;
      frames.push(frame);
    }
    buf = null;
    return frames;
  };
}
