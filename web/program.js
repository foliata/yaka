// The program and the dictionary travel as zstd, a quarter smaller than the gzip the host
// would make of them. They unpack while they arrive, so the browser compiles the program
// on the way. The page runs this in a worker, so that the first screen stays quick; the
// offline worker shares it. The build puts the decoder in front (web/zstd/fzstd.js).
self.yakaCache = rev => 'yaka-mygo-' + (self.registration?.scope || new URL('./', location.href).href) + '-' + rev;
// Some learners need minutes for the download. What has come is kept in parts, and a
// connection that breaks, or a page opened again, goes on from there.
self.yakaFile = async (name, rev, {size = 0, tell = () => {}, tries = 6} = {}) => {
  const plain = `${name}?v=${rev}`, packed = `${name}.zst?v=${rev}`, place = n => `${packed}&part=${n}`;
  const cache = self.caches && await caches.open(yakaCache(rev)).catch(() => null);
  const kept = await cache?.match(plain);
  if (kept) return kept;
  const parts = [], began = performance.now();
  for (let hit; cache && (hit = await cache.match(place(parts.length)));) parts.push(new Uint8Array(await hit.arrayBuffer()));
  let have = 0, count = parts.length, fresh = [], waiting = 0;
  const keep = async (least = 1 << 18) => {
    if (!cache || waiting < least || performance.now() - began < 4000) return;
    const part = new Response(new Blob(fresh));
    fresh = []; waiting = 0;
    await cache.put(place(count++), part).catch(() => {});
  };
  async function* bytes() {
    for (const part of parts) { tell(have += part.length); yield part; }
    for (let failed = 0;;) {
      const stop = new AbortController();
      let timer;
      const alive = () => { clearTimeout(timer); timer = setTimeout(() => stop.abort(), 20000); };
      try {
        alive();
        const response = await fetch(packed, {signal: stop.signal, headers: have ? {Range: `bytes=${have}-`} : {}});
        if (response.status === 416) return;
        if (!response.ok || !response.body) throw new Error(packed + ' ' + response.status);
        let skip = response.status === 206 ? 0 : have; // a host without ranges starts over
        for (const reader = response.body.getReader();;) {
          const {done, value} = await reader.read();
          if (done) break;
          alive();
          const news = value.subarray(Math.min(skip, value.length));
          skip -= value.length - news.length;
          if (!news.length) continue;
          failed = 0;
          tell(have += news.length);
          fresh.push(news); waiting += news.length;
          yield news;
          await keep();
        }
        if (have >= size) return;
        throw new Error(packed + ' was cut short');
      } catch (error) {
        await keep(1);
        if (++failed >= tries) { yakaFile.lost = true; throw error; }
        await new Promise(next => setTimeout(next, Math.min(30000, 500 * 2 ** failed)));
      } finally { clearTimeout(timer); }
    }
  }
  const source = bytes();
  let out, sent;
  const unpack = new fzstd.Decompress(chunk => { if (chunk.length) { sent = true; out.enqueue(chunk.slice()); } });
  const body = new ReadableStream({
    start(controller) { out = controller; },
    async pull(controller) {
      for (sent = false; !sent;) {
        const {done, value} = await source.next();
        if (done) return controller.close();
        unpack.push(value);
      }
    },
    cancel() { source.return(); },
  });
  const file = new Response(body, {headers: {'Content-Type': name.endsWith('.wasm') ? 'application/wasm' : 'application/octet-stream'}});
  if (cache) yakaFile.saving.push(cache.put(plain, file.clone()).then(() => Promise.all(Array.from({length: count}, (_, n) => cache.delete(place(n))))).catch(() => {}));
  return file;
};
yakaFile.saving = [];
// Damaged parts would spoil every later visit.
yakaFile.forget = async (name, rev) => {
  const cache = self.caches && await caches.open(yakaCache(rev)).catch(() => null);
  for (const {url} of await cache?.keys() || []) if (url.includes(`${name}.zst?v=${rev}&part=`)) await cache.delete(url);
};
self.yakaCompile = async (rev, how) => {
  try {
    if (WebAssembly.compileStreaming) return await WebAssembly.compileStreaming(yakaFile('yaka.wasm', rev, how));
  } catch (error) {
    if (yakaFile.lost) throw error;
    console.warn(error);
    await yakaFile.forget('yaka.wasm', rev);
  }
  return WebAssembly.compile(await (await yakaFile('yaka.wasm', rev, how)).arrayBuffer());
};
if (self.DedicatedWorkerGlobalScope) self.onmessage = async ({data: {rev, size}}) => {
  let told = 0;
  const tell = have => { if (performance.now() - told > 200) { told = performance.now(); postMessage({have}); } };
  try { postMessage({program: await yakaCompile(rev, {size, tell})}); }
  catch (error) { return postMessage({error: String(error)}); }
  try {
    const dict = await (await yakaFile('dict.yaka', rev, {tries: Infinity})).arrayBuffer();
    postMessage({dict}, [dict]);
  } catch (error) { console.warn(error); }
  await Promise.all(yakaFile.saving);
  postMessage({saved: true});
};
