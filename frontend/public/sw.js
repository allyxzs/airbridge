/* AirBridge service worker v10.
   Caches the app shell only; never caches /api/ or authenticated responses.
   Requires HTTPS or localhost (browser restriction). Scope: ./ (relative),
   which keeps it compatible with GitHub Pages subdirectory hosting. */
const CACHE = 'airbridge-shell-v10';
const SHELL = ['./', './index.html', './manifest.webmanifest', './icon.svg'];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE)
      .then((c) => c.addAll(SHELL))
      .then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      // Only delete caches owned by this app (prefix check), never other apps' caches.
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith('airbridge-') && k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  // Same-origin GET static assets only.
  if (event.request.method !== 'GET' || url.origin !== self.location.origin) return;
  // Never intercept API traffic or anything that may carry credentials.
  if (url.pathname.includes('/api/') || url.pathname.includes('/peer/') || url.pathname.includes('/healthz') || url.pathname.includes('/readyz') || url.pathname.includes('/metrics')) return;

  if (event.request.mode === 'navigate') {
    // Network-first for navigation with offline fallback to the shell.
    event.respondWith(
      fetch(event.request)
        .then((res) => {
          if (res.ok) {
            const copy = res.clone();
            caches.open(CACHE).then((c) => c.put('./index.html', copy));
          }
          return res;
        })
        .catch(() => caches.match('./index.html'))
    );
    return;
  }

  // Cache-first for hashed static assets (js/css/images).
  event.respondWith(
    caches.match(event.request).then(
      (hit) =>
        hit ||
        fetch(event.request).then((res) => {
          if (res.ok && res.type === 'basic') {
            const copy = res.clone();
            caches.open(CACHE).then((c) => c.put(event.request, copy));
          }
          return res;
        })
    )
  );
});
