// Measures and draws the app's text in one call a word or a glyph
// (web/mygo/internal/text/pen_js.go). The build puts this behind wasm_exec.js.
globalThis.yakaPen = go => {
  const canvas = document.createElement('canvas'), utf8 = new TextDecoder();
  canvas.lang = 'zh-CN';
  const pen = canvas.getContext('2d', {willReadFrequently: true});
  const fonts = [null]; // {css, wide: the width of each cluster on its own}
  let now = 0, tight = 0;
  const size = (w, h) => {
    canvas.width = w;
    canvas.height = h;
    // A canvas resized forgets its state.
    now = 0;
    pen.fontKerning = tight ? 'none' : 'normal';
    pen.lang = 'zh-CN'; // or the browser may take Chinese characters from another region's font
  };
  size(128, 128);
  // Looks fonts up ahead of the answer that needs them, one each time the browser idles.
  globalThis.yakaPrime = styles => {
    const idle = globalThis.requestIdleCallback || (next => setTimeout(next, 50));
    const system = fonts.find(font => font?.css.includes('px system-ui'))?.css.split('px ')[1];
    const list = ['400 22px "Literata RU"', ...system ? styles.map(style => style + system) : []];
    const next = () => {
      const css = list.shift();
      if (!css) return;
      now = 0;
      pen.font = css;
      pen.measureText('永');
      idle(next);
    };
    idle(next);
  };
  const memory = () => go._inst.exports.mem.buffer;
  const read = (at, length) => utf8.decode(new Uint8Array(memory(), at, length));
  const take = id => { if (id !== now) pen.font = fonts[now = id].css; return fonts[id]; };
  return {
    font: (at, length) => fonts.push({css: read(at, length), wide: new Map()}) - 1,
    pens(id, noKern, at, length, ends, count, out) {
      const {wide} = take(id), word = read(at, length);
      if (noKern !== tight) pen.fontKerning = (tight = noKern) ? 'none' : 'normal';
      ends = new Int32Array(memory(), ends, count);
      out = new Float32Array(memory(), out, count + 1);
      const alone = text => {
        let w = wide.get(text);
        if (w === undefined) wide.set(text, w = pen.measureText(text).width);
        return w;
      };
      out[0] = 0;
      if (count > 32) { // long words: each cluster alone
        for (let k = 0; k < count; k++) out[k + 1] = out[k] + alone(word.slice(k && ends[k - 1], ends[k]));
        return;
      }
      // A cluster ends where the text through it ends, and starts its own width before.
      for (let k = 1; k < count; k++) out[k] = Math.max(pen.measureText(word.slice(0, ends[k])).width - alone(word.slice(ends[k - 1], ends[k])), out[k - 1]);
      out[count] = count > 1 ? pen.measureText(word).width : alone(word);
    },
    glyph(id, at, length, scale, dx, gray, box, out, room) {
      const text = read(at, length), pad = 1;
      take(id);
      const m = pen.measureText(text);
      let left = Math.floor(dx - scale * m.actualBoundingBoxLeft) - pad, top = Math.floor(-scale * m.actualBoundingBoxAscent) - pad;
      const w = Math.ceil(dx + scale * m.actualBoundingBoxRight) + pad - left, h = Math.ceil(scale * m.actualBoundingBoxDescent) + pad - top;
      if (!(w > 2 * pad && h > 2 * pad && w <= 2048 && h <= 2048)) return 0;
      if (w > canvas.width || h > canvas.height) { size(Math.max(w, canvas.width), Math.max(h, canvas.height)); take(id); }
      pen.fillStyle = `rgb(${gray},${gray},${gray})`;
      pen.clearRect(0, 0, w, h);
      pen.setTransform(scale, 0, 0, scale, 0, 0);
      pen.fillText(text, (dx - left) / scale, -top / scale);
      pen.setTransform(1, 0, 0, 1, 0, 0);
      const px = pen.getImageData(0, 0, w, h).data;
      // The ink's box: measurements leave room around it.
      let x0 = w, y0 = h, x1 = 0, y1 = 0, color = false;
      const far = c => c > gray + 32 || c < gray - 32;
      for (let y = 0, i = 0; y < h; y++) for (let x = 0; x < w; x++, i += 4) {
        const a = px[i + 3];
        if (!a) continue;
        if (x < x0) x0 = x;
        if (x >= x1) x1 = x + 1;
        if (y < y0) y0 = y;
        y1 = y + 1;
        if (a > 32 && !color) color = far(px[i]) || far(px[i + 1]) || far(px[i + 2]);
      }
      if (x0 >= x1) return 0;
      const cw = x1 - x0, ch = y1 - y0, need = cw * ch * (color ? 4 : 1);
      if (need > room) return need;
      new Int32Array(memory(), box, 4).set([left + x0, top + y0, cw, ch]);
      const to = new Uint8Array(memory(), out, need);
      for (let y = y0, o = 0; y < y1; y++) for (let x = x0, i = 4 * (y * w + x0); x < x1; x++, i += 4) {
        const a = px[i + 3];
        if (!color) { to[o++] = a; continue; }
        for (let k = 0; k < 3; k++) to[o++] = Math.floor((px[i + k] * a + 127) / 255);
        to[o++] = a;
      }
      return need;
    },
  };
};
