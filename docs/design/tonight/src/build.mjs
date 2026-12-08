// Builds the Tonight mockups. base.css and the icons are inlined into each
// page, and screens are put together only from the component macros below,
// so every frame uses the same parts a Figma file would.
//
//   node build.mjs        writes ../*.html
//
// Macros in pages/*.html:
//   {{i:name}}                      icon (only back, close, send and a few status marks)
//   {{f:name}}                      face file path
//   {{m:name size [square]}}        Mask
//   {{pc:name action}}              Person card (knock|open|women|men|members|nobody|gone)
//   {{top:page}}                    Top bar (tonight|lounge|chats|none)
//   {{tabs:page}}                   Tab bar (phone)
//   {{reach:value}}                 Reach bar, closed (anyone|women|men|members|nobody)
//   {{row:name|kind|preview|count|current}}  Chat row (kind: knock|unread|read|ended)
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';

const here = new URL('.', import.meta.url).pathname;
const out = new URL('../', import.meta.url).pathname;
const css = readFileSync(here + 'base.css', 'utf8');

// The app's own icons (web/core/dom.js): 24 grid, 1.8px stroke,
// currentColor. Buttons carry words; icons appear alone only for back,
// close and send.
const ICONS = {
  back: '<path d="M15 6l-6 6 6 6"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  send: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  check: '<path d="M5 12l4 4 10-10"/>',
  alert: '<circle cx="12" cy="12" r="9"/><path d="M12 7v6M12 16.5h.01"/>',
  eye: '<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
  play: '<path d="M8 5l11 7-11 7z"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
  down: '<path d="M6 9l6 6 6-6"/>',
  door: '<path d="M6 21V4h10v17M4 21h16M13 12h.01"/>',
  photo: '<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="9" cy="10" r="1.6"/><path d="M21 16l-5-5-8 8"/>',
};
const icon = (name, size = '') => `<svg class="icon ${size ? 'icon--' + size : ''}" viewBox="0 0 24 24" aria-hidden="true">${ICONS[name]}</svg>`;

// The cast. Gender is the server's value; label is the word people see.
const GENDER_WORD = { female: 'Woman', male: 'Man', 'non-binary': 'Non-binary', femboy: 'Femboy', couple: 'Couple', other: 'Other', unset: '' };
const PEOPLE = {
  silk_and_ash: ['female', 29, 'Here for good conversation, maybe more.', 'flirt, night owls'],
  amara: ['female', 32, 'Night shift brain. Say something interesting.', 'fwb, sexting'],
  leo: ['male', 31, 'Cooks too much pasta for one.', 'flirt, dates'],
  kenji: ['male', 34, 'Bookshop dates over bar dates.', 'dates'],
  zara: ['non-binary', 26, 'Up late, typing fast.', 'night owls'],
  velvet_rope: ['couple', 30, 'Two of us, curious and kind.', 'fwb'],
  noah: ['male', 29, 'Words first.', 'sexting'],
  lantern_eyes: ['female', 24, 'New in town. Show me the good bars.', 'dates, flirt'],
  mateo: ['male', 33, 'Ask me about my worst date.', 'flirt'],
  yuki: ['unset', 27, 'Here for the conversation.', 'night owls'],
  june_bug: ['femboy', 25, 'Soft voice, sharp jokes.', 'flirt'],
  sofia: ['female', 28, 'Pick a song, I will pick a drink.', 'dates'],
  night_owl: ['other', 35, 'Insomnia club president.', 'night owls'],
  maya: ['female', 29, 'Espresso at 9pm, regrets at 3am.', 'flirt'],
  theo: ['male', 36, 'Dad jokes, no kids.', 'dates'],
  ines: ['female', 31, 'Slow replies, good ones.', 'fwb'],
  rafe: ['male', 27, 'Gym, then books.', 'flirt'],
  priya: ['female', 26, 'Tell me a secret.', 'sexting'],
  ollie: ['male', 30, 'Cardiff, visiting.', 'dates'],
  wren: ['female', 34, 'Can not sleep. Entertain me.', 'night owls'],
};
const genderAge = (name) => { const [g, age] = PEOPLE[name]; return [GENDER_WORD[g], age].filter(Boolean).join(', '); };

const mask = (name, size = '40', shape = '') =>
  `<img class="mask mask--${size}${shape ? ' mask--square' : ''}" src="faces/${name}.svg" alt="" width="${size === 'fill' ? 160 : size}" height="${size === 'fill' ? 160 : size}">`;

// ACTIONS are the card's one button as the app labels it (knockButton in
// web/room/people.js): Knock, Open chat once a chat has started, or a
// dashed button whose words say why not.
const offButton = (words) => `<button class="button button--s button--off" type="button" aria-disabled="true">${words}</button>`;
const ACTIONS = {
  knock: () => `<button class="button button--s" type="button">Knock</button>`,
  open: () => `<button class="button button--s" type="button">Open chat</button>`,
  women: () => offButton('Takes knocks from women'),
  men: () => offButton('Takes knocks from men'),
  members: () => offButton('Takes knocks from members'),
  nobody: () => offButton('Not taking knocks'),
  gone: () => offButton('Not here now'),
};
const personCard = (name, action = 'knock') => {
  const [, , about] = PEOPLE[name];
  const off = !['knock', 'open'].includes(action);
  return `<article class="person-card${off ? ' person-card--off' : ''}" aria-label="${name}">
  <button class="person-card__face" type="button" aria-label="See ${name}'s card">${mask(name, 'fill', 'square')}</button>
  <div><p class="person-card__name">${name}</p><p class="person-card__sub">${genderAge(name)}</p></div>
  <p class="person-card__about">${about}</p>
  ${ACTIONS[action](name)}
</article>`;
};

const NAV = [['tonight', 'Tonight', 'tonight.html'], ['lounge', 'Lounge', 'lounge.html'], ['chats', 'Chats', 'chats.html']];
const CHAT_COUNT = 2;
const navLink = ([key, label, href], page) =>
  `<a href="${href}"${key === page ? ' aria-current="page"' : ''}>${label}${key === 'chats' ? ` <span class="count" aria-label="${CHAT_COUNT} need you">${CHAT_COUNT}</span>` : ''}</a>`;
const topBar = (page) => `<header class="top-bar">
  <div class="top-bar__left"><a class="brand" href="tonight.html">Drift<b>.</b></a>${page === 'none' ? '' : `<nav class="top-bar__nav desk-flex desk-only" aria-label="Main">${NAV.map((n) => navLink(n, page)).join('')}</nav>`}</div>
  <div class="top-bar__right"><button class="button me-button" type="button" aria-label="Me: silk_and_ash">${mask('silk_and_ash', '32')} silk_and_ash</button></div>
</header>`;
const tabBar = (page) => `<nav class="tab-bar phone-only" aria-label="Main">${NAV.map((n) => navLink(n, page)).join('')}</nav>`;

// REACH is each setting as the one sentence on top of Tonight (REACH in
// web/core/words.js).
const REACH = {
  anyone: 'Anyone can knock on you.',
  women: 'Only women can knock on you.',
  men: 'Only men can knock on you.',
  members: 'Only members can knock on you.',
  nobody: 'Nobody can knock on you. You are off Tonight.',
};
const reachBar = (value) => `<div class="reach-bar">
  <p class="reach-bar__text">${REACH[value]}</p>
  <button class="button button--s" type="button">Change</button>
</div>`;

// chatRow is one row of Chats as the app draws it (convoItem in
// web/room/chats.js): mask, name, one line and the red count. No state
// word and no time.
const chatRow = (name, kind, preview, count, current) => `<a class="chat-row chat-row--${kind}" href="chat.html"${current === 'current' ? ' aria-current="true"' : ''}>
  ${mask(name, '44')}
  <span class="chat-row__text"><span class="chat-row__name">${name}</span>
  <span class="chat-row__preview">${preview}</span></span>
  ${count ? `<span class="count">${count}</span>` : ''}
</a>`;

// A flow lane: "Title|screen>trigger>screen>trigger>screen". Screens are
// thumbnails from ../thumbs (written by shot.mjs); triggers label the arrows.
const lane = (spec) => {
  const [title, path] = spec.split('|');
  const items = path.split('>').map((part, i) => (i % 2 === 0
    ? `<figure class="flow-screen"><img src="thumbs/${part}.png" alt="${part} screen" width="120"><figcaption>${part}</figcaption></figure>`
    : `<p class="flow-arrow"><span>${part}</span></p>`));
  return `<section class="flow-lane"><h2 class="text-heading-m">${title}</h2><div class="flow-row">${items.join('')}</div></section>`;
};

const fill = (html) => html
  .replace(/\{\{lane:([^}]+)\}\}/g, (_, spec) => lane(spec))
  .replace(/\{\{i:(\w+)(?: (\w+))?\}\}/g, (_, n, s) => icon(n, s))
  .replace(/\{\{f:(\w+)\}\}/g, (_, n) => `faces/${n}.svg`)
  .replace(/\{\{m:(\w+) (\w+)(?: (square))?\}\}/g, (_, n, s, q) => mask(n, s, q))
  .replace(/\{\{ga:(\w+)\}\}/g, (_, n) => genderAge(n))
  .replace(/\{\{about:(\w+)\}\}/g, (_, n) => PEOPLE[n][2])
  .replace(/\{\{tags:(\w+)\}\}/g, (_, n) => PEOPLE[n][3])
  .replace(/\{\{pc:(\w+)(?: (\w+))?\}\}/g, (_, n, a) => personCard(n, a))
  .replace(/\{\{top:(\w+)\}\}/g, (_, p) => topBar(p))
  .replace(/\{\{tabs:(\w+)\}\}/g, (_, p) => tabBar(p))
  .replace(/\{\{reach:(\w+)\}\}/g, (_, v) => reachBar(v))
  .replace(/\{\{row:([^}]+)\}\}/g, (_, args) => chatRow(...args.split('|')));

for (const file of readdirSync(here + 'pages')) {
  const src = readFileSync(here + 'pages/' + file, 'utf8');
  const [, title] = src.match(/^<!--\s*(.+?)\s*-->/);
  const style = src.match(/<style>([\s\S]*?)<\/style>/)?.[1] ?? '';
  const body = fill(src.replace(/^<!--.*?-->\n/, '').replace(/<style>[\s\S]*?<\/style>\n?/, ''));
  writeFileSync(out + file, `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>${title}</title>
<style>
${css}
${style}
</style>
</head>
${body}
</html>
`);
  console.log('wrote', file);
}
