// SPDX-License-Identifier: AGPL-3.0-or-later
// Holdtemp service worker: keeps the app shell available when the hub is
// briefly unreachable. Data (/api) and reports are never cached, so what you
// see is always what the hub recorded.

const CACHE = 'holdtemp-shell-v1';
const SHELL = ['./', 'css/app.css', 'js/app.js', 'js/lib.js', 'js/i18n.js', 'js/chart.js', 'js/now.js', 'js/checks.js',
  'js/cooling.js', 'js/logs.js', 'js/settings.js', 'manifest.webmanifest', 'icons/icon.svg', 'icons/icon-192.png'];

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (e) => {
  e.waitUntil(caches.keys().then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
    .then(() => self.clients.claim()));
});

self.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url);
  if (e.request.method !== 'GET' || url.origin !== location.origin) return;
  if (url.pathname.includes('/api/') || url.pathname.endsWith('/report') || url.pathname.endsWith('/healthz')) return;
  // Network first, so a new release shows up at once; the cache is the fallback.
  e.respondWith(fetch(e.request).then((res) => {
    if (res.ok) {
      const copy = res.clone();
      caches.open(CACHE).then((c) => c.put(e.request.mode === 'navigate' ? './' : e.request, copy));
    }
    return res;
  }).catch(() => caches.match(e.request.mode === 'navigate' ? './' : e.request, { ignoreSearch: true })));
});

self.addEventListener('notificationclick', (e) => {
  e.notification.close();
  e.waitUntil(self.clients.matchAll({ type: 'window' }).then((cs) => {
    for (const c of cs) if ('focus' in c) return c.focus();
    return self.clients.openWindow('./');
  }));
});
