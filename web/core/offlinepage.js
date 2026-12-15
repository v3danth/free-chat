// keepOfflinePage registers the service worker (sw.js), so opening Drift
// with no signal shows Drift's own offline page instead of the browser's
// error page. It runs after the page has loaded, to stay out of the way of
// the first paint, and only where the browser has service workers.
export function keepOfflinePage() {
  if (!('serviceWorker' in navigator)) return;
  const register = () => {
    // A refusal (private windows in some browsers) only means the browser's
    // own page shows when offline; Drift works the same.
    navigator.serviceWorker.register('/sw.js').catch(() => {});
  };
  if (document.readyState === 'complete') register();
  else addEventListener('load', register, { once: true });
}
