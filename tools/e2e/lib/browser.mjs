// The browser side: one Chromium for the run, and a "person" per test user.
// A person is a browser context with its own storage and its own made-up
// address (X-Forwarded-For), so two people never share a login or a
// sign-up limit. Every console error and page error a person's tabs hit
// is kept, and fails the test.

import { chromium, firefox, webkit } from 'playwright-core';
import { existsSync, readdirSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { pageWireScript } from './wire.mjs';

// chromiumPath finds the headless shell `npx playwright-core install
// --only-shell chromium` downloads, or null to let Playwright decide.
function chromiumPath() {
  const cache = join(homedir(), 'Library/Caches/ms-playwright');
  const linuxCache = join(homedir(), '.cache/ms-playwright');
  for (const dir of [cache, linuxCache]) {
    if (!existsSync(dir)) continue;
    const shell = readdirSync(dir).filter((d) => d.startsWith('chromium_headless_shell')).sort().pop();
    if (!shell) continue;
    for (const sub of ['chrome-headless-shell-mac-arm64', 'chrome-headless-shell-mac-x64', 'chrome-headless-shell-linux64']) {
      const bin = join(dir, shell, sub, 'chrome-headless-shell');
      if (existsSync(bin)) return bin;
    }
  }
  return null;
}

// A test browser never plays through the machine's speakers: rings, the
// fake microphone's beep and call audio took over the sound of whoever
// was working on the machine during a run (owner, 2026-12-13). Tests read
// the audio track's state, never the sound, so nothing is lost. QUIET is
// each engine's launch settings for that: Chromium and Firefox get no
// sound device at all. WebKit has no such setting, so silenceSound below
// keeps its pages quiet. The benchmark tools launch with these too.
export const QUIET = {
  chromium: { args: ['--mute-audio', '--disable-audio-output'] },
  firefox: { firefoxUserPrefs: { 'media.volume_scale': '0.0', 'media.cubeb.force_null_context': true } },
  webkit: {},
};

export async function launchBrowser({ headed = false } = {}) {
  const executablePath = headed ? undefined : chromiumPath() ?? undefined;
  return chromium.launch({ headless: !headed, executablePath, args: ['--disable-features=LocalNetworkAccessChecks', '--autoplay-policy=no-user-gesture-required', '--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', ...QUIET.chromium.args] });
}

// launchEngine starts Firefox or WebKit (Safari's engine) for the tests
// that cross browsers, with a fake microphone that needs no prompt, as
// launchBrowser does for Chromium.
export async function launchEngine(name) {
  if (name === 'firefox') {
    return firefox.launch({
      firefoxUserPrefs: { 'media.navigator.streams.fake': true, 'media.navigator.permission.disabled': true, 'media.autoplay.default': 0, ...QUIET.firefox.firefoxUserPrefs },
    });
  }
  return webkit.launch();
}

// silenceSound runs in every page before the app, in every engine. The
// launch switches above mute Chromium and Firefox, but WebKit has none,
// and a run still played rings and call audio on the machine. So the page
// itself goes quiet: tones are wired to a node that leads nowhere, and
// every audio element plays muted. The app's own nodes, tracks and timings
// are untouched, which is all the tests read.
export function silenceSound() {
  const Context = window.AudioContext || window.webkitAudioContext;
  if (Context) {
    const sinks = new WeakMap();
    Object.defineProperty(Context.prototype, 'destination', {
      get() {
        if (!sinks.has(this)) sinks.set(this, this.createGain());
        return sinks.get(this);
      },
    });
  }
  const play = HTMLMediaElement.prototype.play;
  HTMLMediaElement.prototype.play = function playMuted() {
    this.muted = true;
    return play.call(this);
  };
  // An element with autoplay starts by itself and never calls play(): the
  // call audio and the desk's voice-note player. Its load starts first.
  for (const type of ['loadstart', 'play']) {
    document.addEventListener(type, (e) => { if (e.target instanceof HTMLMediaElement) e.target.muted = true; }, true);
  }
}

// watchSockets runs in every page before the app. It keeps each WebSocket
// the app opens and counts the frames by type, so a test can wait for the
// server's hello, drop the socket from the page side, or hand the page a
// frame. helloAt is when the last hello came, so a test can tell how long
// the visit has lasted. It does not change what the app sees.
function watchSockets() {
  const Native = window.WebSocket;
  const e2e = { sockets: [], hellos: 0, helloAt: 0, frames: {}, channels: [], channelMessages: 0, peers: [] };
  window.__e2e = e2e;
  // Data channels (direct chats) are counted the same way: a test can
  // wait for one to open, see that a message went over it, or close it.
  const NativePeer = window.RTCPeerConnection;
  if (NativePeer) {
    const watch = (channel) => {
      e2e.channels.push(channel);
      channel.addEventListener('message', () => { e2e.channelMessages++; });
    };
    // The native class is patched in place, not subclassed: tests that
    // reach for RTCPeerConnection.prototype must find the real members.
    const proto = NativePeer.prototype;
    const { createDataChannel, setRemoteDescription } = proto;
    const watched = new WeakSet();
    proto.createDataChannel = function (...args) {
      const channel = createDataChannel.apply(this, args);
      watch(channel);
      return channel;
    };
    // Every connection takes a remote description before a channel from
    // the other side can arrive, so this is where to start listening.
    proto.setRemoteDescription = function (...args) {
      if (!watched.has(this)) {
        watched.add(this);
        e2e.peers.push(this); // a test reads which microphone a call sends
        this.addEventListener('datachannel', (e) => watch(e.channel));
      }
      return setRemoteDescription.apply(this, args);
    };
  }
  window.WebSocket = class extends Native {
    constructor(...args) {
      super(...args);
      e2e.sockets.push(this);
      this.addEventListener('message', (e) => {
        for (const type of window.__wire.types(e.data)) {
          e2e.frames[type] = (e2e.frames[type] || 0) + 1;
          if (type === 'hello') {
            e2e.hellos++;
            e2e.helloAt = Date.now();
          }
        }
      });
    }
  };
}

const PHONE = { width: 375, height: 812 };
const DESKTOP = { width: 1280, height: 900 };

// A failed request logs "Failed to load resource" as a console error. A
// test that expects a refusal (a 409, a 500 it caused) says so with
// expectHttpError; any other one fails the test.
const FAILED_RESOURCE = /^(Failed to load resource|WebSocket connection to)/;

// isRuntimeInfo is an informational line from the MediaPipe face detector's
// WebAssembly runtime (web/media/blur.js), which prints everything to
// console.error ("INFO: Created TensorFlow Lite XNNPACK delegate for CPU.").
// Only INFO lines from that one runtime pass; its errors still fail a test.
const isRuntimeInfo = (text, url) => url.includes('/vendor/mediapipe/') && text.startsWith('INFO:');

// isWebKitTextStyle is WebKit styling a plain-text page with its own
// inline stylesheet, which the site's CSP refuses. Only enterWithToken's
// stop on /robots.txt shows a plain-text page; the app never does.
const isWebKitTextStyle = (text, url) => url.endsWith('/robots.txt') && text.startsWith('Refused to apply a stylesheet');

// Console lines can carry a socket URL with the session token in it; it
// never reaches the test output.
const redact = (text) => text.replace(/token=[^&\s'"]+/g, 'token=[hidden]');

// createPerson opens a context for one test user. ip is their made-up
// address; label names them in errors.
// serviceWorkers is 'block' unless a test is about the service worker:
// requests a worker makes slip past page.route in Chromium, and many tests
// fake the network that way.
export async function createPerson(browser, { base, ip, label, phone = false, engine = 'chromium', serviceWorkers = 'block' }) {
  const ctx = await browser.newContext({
    serviceWorkers,
    baseURL: base,
    viewport: phone ? PHONE : DESKTOP,
    isMobile: false,
    hasTouch: phone,
    extraHTTPHeaders: { 'X-Forwarded-For': ip },
    // Clipboard grants are Chromium's; WebKit's fake microphone needs a grant.
    permissions: { chromium: ['clipboard-read', 'clipboard-write'], webkit: ['microphone'], firefox: [] }[engine],
  });
  await ctx.addInitScript({ content: pageWireScript });
  await ctx.addInitScript(watchSockets);
  await ctx.addInitScript(silenceSound);
  // Every test browser is the same headless Chrome, so all would share one
  // render print, and one ban would then ban every later person on the
  // render print (F129). Real people draw differently: tag each person's
  // drawing with their address, so each has a render print of their own.
  await ctx.addInitScript((tag) => {
    const draw = HTMLCanvasElement.prototype.toDataURL;
    HTMLCanvasElement.prototype.toDataURL = function toDataURL(...args) { return `${draw.apply(this, args)}#${tag}`; };
  }, ip);
  const errors = [];
  const allowed = [];
  const watch = (page) => {
    page.setDefaultTimeout(8000);
    page.on('pageerror', (e) => errors.push(`${label}: page error: ${e.message}`));
    page.on('console', (m) => {
      if (m.type() !== 'error') return;
      const url = m.location()?.url || '';
      const text = m.text();
      if (FAILED_RESOURCE.test(text) && allowed.some((part) => url.includes(part) || text.includes(part))) return;
      if (isRuntimeInfo(text, url) || isWebKitTextStyle(text, url)) return;
      errors.push(redact(`${label}: console error: ${text}${url ? ` (${url})` : ''}`));
    });
  };
  ctx.on('page', watch);
  const page = await ctx.newPage();
  return {
    label, ip, ctx, page, errors,
    expectHttpError(urlPart) { allowed.push(urlPart); },
    async newTab() { return ctx.newPage(); },
    async close() { await ctx.close().catch(() => {}); },
  };
}
