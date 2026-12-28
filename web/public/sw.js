const scope = self.registration.scope;
const prefix = 'yaka-mygo-' + scope + '-';
const version = '{{.}}';
const cacheName = prefix + version;
const assets = ['', 'manifest.webmanifest', 'favicon.svg', 'favicon.ico',
  'icons/icon-192.png', 'icons/icon-512.png', 'icons/icon-maskable.png',
  'wasm_exec.js?v=' + version];

self.addEventListener('install', event => {
  event.waitUntil((async () => {
    const cache = await caches.open(cacheName);
    await cache.addAll(assets.map(file => new Request(new URL(file, scope), {cache: 'reload'})));
    await self.skipWaiting();
  })());
});
self.addEventListener('activate', event => {
  event.waitUntil((async () => {
    for (const key of await caches.keys()) {
      if (key !== cacheName && (key.startsWith(prefix) || /^yaka-v[\d.]+(-(mygo|library))?$/.test(key))) await caches.delete(key);
    }
    await self.clients.claim();
  })());
});
self.addEventListener('fetch', event => {
  const request = event.request;
  if (request.method !== 'GET' || !request.url.startsWith(scope)) return;
  const url = new URL(request.url);
  url.hash = '';
  const relative = request.url.slice(scope.length);
  const file = url.href.slice(scope.length).split('?')[0];
  const navigation = request.mode === 'navigate' && (file === '' || file === 'study' || file.endsWith('.html'));
  const wasm = relative === 'yaka.wasm?v=' + version;
  if (!navigation && !assets.includes(relative) && !wasm) return;
  event.respondWith((async () => {
    const cache = await caches.open(cacheName);
    const hit = await cache.match(navigation ? scope : request);
    if (hit) return hit;
    const response = await fetch(request);
    if (wasm && response.ok) await cache.put(request, response.clone());
    return response;
  })());
});
