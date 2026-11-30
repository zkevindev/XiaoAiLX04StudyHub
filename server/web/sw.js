// Lightweight PWA shell Service Worker (network-first for static assets, bypass /api/).
const CACHE_NAME = 'lx04-admin-console-v22';
const SHELL_URLS = ['./', './index.html', './style.css', './app.js', './todos-extra.js', './textbooks.js', './webdav.js', './llm.js', './server-update.js', './admin-mail.js', './admin-certificate.js', './console.js', './overview.js', './voice.js', './voice-usage.js', './voice-input.js', './voice-cat.webp', './manifest.webmanifest', './icon.svg'];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(SHELL_URLS).catch(() => {})).then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) => Promise.all(keys.filter((k) => k.startsWith('lx04-admin-') && k !== CACHE_NAME).map((k) => caches.delete(k)))).then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin || !url.pathname.startsWith('/admin/')) return;
  const navigation = req.mode === 'navigate';
  event.respondWith(
    (navigation ? fetch(req, {cache: 'reload'}) : fetch(req))
      .then((res) => {
        if (res && res.status === 200 && res.type === 'basic') {
          const copy = res.clone();
          caches.open(CACHE_NAME).then((cache) => cache.put(req, copy)).catch(() => {});
        }
        return res;
      })
      .catch(() => caches.match(req).then(cached => cached || (navigation ? caches.match('./') : caches.match(url.pathname))).then(cached => cached || Response.error()))
  );
});
