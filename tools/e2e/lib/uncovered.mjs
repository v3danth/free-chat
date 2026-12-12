// Why a move in docs/test-plan.md has no test yet. The runner prints this
// beside every id no test covers.

const SAME_RUNG = 'a closer frame that repeats the current rung; the server sends none in normal use';

export const NOT_COVERED = {
  'SCREEN-6': 'needs a staff account that signs in on #desk; the fake staff session starts signed in',
  'SCREEN-11': 'the desk redraws itself only on a hash change to #desk while it shows; no screen does that',
  'CONN-2': 'nothing ends a session before its socket starts: the room connects as soon as it shows',
  'CONN-4': 'needs the first socket of a visit to fail after /me said yes; the test browser cannot refuse one socket alone',
  'CONN-5': 'needs Leave in the few milliseconds between connect and hello',
  'CONN-17': 'needs Leave in the few milliseconds a reconnect takes',
  'CHAT-4': 'the server sends the reply before door, so a knocker always moves on message (CHAT-5)',
  'CHAT-8': 'the replier\'s own message arrives before door, so incoming moves on message (CHAT-9)',
  'CHAT-18': 'the server sends one leave per person; a second never comes',
  'LADDER-1': SAME_RUNG,
  'LADDER-4': 'both press Get closer at the same moment; two browsers cannot be made to race reliably',
  'LADDER-5': SAME_RUNG,
  'LADDER-7': SAME_RUNG,
  'LADDER-9': SAME_RUNG,
  'LETTER-13': 'a letter takes LETTER_DELAY (60 s in the suite) to arrive, so the check is in Go: TestBannedWritersLetters and TestDueHoldsBackABannedWritersLetters (internal/letters), TestBanDropsLettersOnTheirWay (internal/moderation)',
  'CALL-16': 'the test browser\'s fake microphones cannot be unplugged',
  'CALL-17': 'needs a browser without setSinkId; soundChoices is unit tested, and the missing list is one feature check in callsound.js',
  'CITY-9': 'the test server places every address in one country; TestAPickedCityDoesNotFollowAbroad in internal/chat covers it',
  'DIRECT-7': 'a data channel also closes by itself when the other page goes or the chat ends, so a browser test cannot tell that from the page closing it; the hooks are endLinkWith in frames.js and blocks.js',
  'DIRECT-8': 'needs the link to die between a send and its confirmation, a few milliseconds two browsers cannot be made to hit',
  'PEOPLE-19': 'the server sends busy only after a week of hourly counts; the line is covered by the unit test in tools/e2e/unit (busyHours)',
};
