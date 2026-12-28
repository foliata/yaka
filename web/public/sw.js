const scope = self.registration.scope;
const version = '{{.Rev}}';
importScripts('program.js?v=' + version);
const cacheName = yakaCache(version);
const prefix = yakaCache('');
const assets = ['', 'manifest.webmanifest', 'favicon.svg',
  'fonts/literata-cyrillic.woff2', 'icons/scenes/birches.webp', 'icons/scenes/neva.webp', 'icons/scenes/moscow.webp',
  'icons/logo.webp',
  'wasm_exec.js?v=' + version, 'program.js?v=' + version];

self.addEventListener('install', event => {
  event.waitUntil((async () => {
    const cache = await caches.open(cacheName);
    // Only the page itself changes under one name. For the rest the copy it just loaded will do.
    await cache.addAll(assets.map(file => new Request(new URL(file, scope), {cache: file === '' || file.endsWith('.webmanifest') ? 'reload' : 'default'})));
    // The page has usually left these there; reading them to the end waits for that.
    for (const file of ['yaka.wasm', 'rest.yaka']) await (await yakaFile(file, version)).arrayBuffer();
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
  const file = url.href.slice(scope.length).split('?')[0];
  const navigation = request.mode === 'navigate' && (file === '' || file === 'study' || file.endsWith('.html'));
  const lesson = file.startsWith('first/' + version + '/');
  if (!navigation && !lesson && !assets.includes(request.url.slice(scope.length))) return;
  event.respondWith((async () => {
    const cache = await caches.open(cacheName);
    const hit = await cache.match(navigation ? scope : request);
    if (hit || !lesson) return hit || fetch(request);
    const fresh = await fetch(request);
    if (fresh.ok) await cache.put(request, fresh.clone());
    return fresh;
  })());
});
