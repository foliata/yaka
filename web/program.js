// The program travels as zstd, a quarter smaller than the gzip the host would make of it.
// It unpacks while it arrives, so the browser compiles it on the way. The page runs
// this in a worker, so that the first screen stays quick; the offline worker shares it.
// The build puts the decoder in front (web/zstd/fzstd.js).
self.yakaCache = rev => 'yaka-mygo-' + (self.registration?.scope || new URL('./', location.href).href) + '-' + rev;
self.yakaProgram = async rev => {
  const plain = 'yaka.wasm?v=' + rev;
  const cache = self.caches && await caches.open(yakaCache(rev)).catch(() => null);
  const kept = await cache?.match(plain);
  if (kept) return kept;
  const packed = await fetch('yaka.wasm.zst?v=' + rev);
  if (!packed.ok || !packed.body) throw new Error('yaka.wasm.zst ' + packed.status);
  const reader = packed.body.getReader();
  let out, sent;
  const unpack = new fzstd.Decompress(chunk => { if (chunk.length) { sent = true; out.enqueue(chunk.slice()); } });
  const body = new ReadableStream({
    start(controller) { out = controller; },
    async pull(controller) {
      for (sent = false; !sent;) {
        const {done, value} = await reader.read();
        if (done) return controller.close();
        unpack.push(value);
      }
    },
    cancel(reason) { reader.cancel(reason); },
  });
  const program = new Response(body, {headers: {'Content-Type': 'application/wasm'}});
  if (cache) yakaProgram.saved = cache.put(plain, program.clone()).catch(() => {});
  return program;
};
self.yakaCompile = async rev => {
  try {
    if (WebAssembly.compileStreaming) return await WebAssembly.compileStreaming(yakaProgram(rev));
  } catch (error) { console.warn(error); }
  return WebAssembly.compile(await (await yakaProgram(rev)).arrayBuffer());
};
if (self.DedicatedWorkerGlobalScope) self.onmessage = async event => {
  try { postMessage({program: await yakaCompile(event.data)}); }
  catch (error) { postMessage({error: String(error)}); }
  await yakaProgram.saved;
  postMessage({saved: true});
};
