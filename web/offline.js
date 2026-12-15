// The offline page (offline.html) opens Drift again by itself once the
// server answers: on the browser's "online" event, every few seconds, and
// on Try again. A reload loads the address that was asked for, since the
// service worker showed this page in its place.

const RECHECK_MS = 5000;
const ASK_MS = 4000;
const tryBtn = document.getElementById('try');
const status = document.getElementById('status');

// isServerReachable asks the server for a tiny file that no cache may answer.
async function isServerReachable() {
  try {
    const res = await fetch('/robots.txt', { method: 'HEAD', cache: 'no-store', signal: AbortSignal.timeout(ASK_MS) });
    return res.ok;
  } catch {
    return false;
  }
}

async function reopenIfBack() {
  if (await isServerReachable()) location.reload();
}

async function tryAgain() {
  tryBtn.disabled = true;
  tryBtn.textContent = 'Trying...';
  status.textContent = '';
  await reopenIfBack();
  tryBtn.disabled = false;
  tryBtn.textContent = 'Try again';
  status.textContent = 'Still no internet.';
}

tryBtn.addEventListener('click', tryAgain);
addEventListener('online', reopenIfBack);
setInterval(reopenIfBack, RECHECK_MS);
