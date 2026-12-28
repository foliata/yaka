// Unpacks LZMA (.lzma files) while it arrives: a tenth smaller than zstd here, and as
// slow connections take minutes, that is worth the longer decoding. new Unlzma(give)
// gets the packed bytes by push, and hands the unpacked ones to give. The names follow
// the LZMA specification; cmd/site/pack.go makes the files.
self.Unlzma = class {
  // Where each group of probabilities starts in the one table of them.
  static at = {match: 0, rep: 192, rep0: 204, rep1: 216, rep2: 228, rep0Long: 240, slot: 432, special: 688, align: 803, length: 819, repLength: 1333, literal: 1847};
  constructor(give) {
    this.give = give;
    this.input = new Uint8Array(1 << 17);
    this.at = this.end = this.pos = 0;
  }
  push(chunk) {
    if (this.end + chunk.length > this.input.length) {
      const left = this.input.subarray(this.at, this.end);
      const next = new Uint8Array(Math.max(left.length + chunk.length + (1 << 16), this.input.length));
      next.set(left);
      this.input = next;
      this.at = 0;
      this.end = left.length;
    }
    this.input.set(chunk, this.end);
    this.end += chunk.length;
    if (!this.out && this.end >= 18) this.head();
    if (this.out) this.run(this.end - 32); // no symbol takes more than that
  }
  // Decodes what push held back, and tells a file cut short.
  finish() {
    if (this.out) this.run(this.end);
    if (!this.out || this.pos < this.out.length || this.at > this.end) throw new Error('lzma: the file is damaged');
  }
  head() {
    const {input} = this, how = input[0];
    this.lc = how % 9;
    this.lp = Math.floor(how / 9) % 5;
    this.pb = Math.floor(how / 45);
    let size = 0;
    for (let k = 0; k < 8; k++) size += input[5 + k] * 2 ** (8 * k);
    if (how >= 225 || size > 2 ** 28) throw new Error('lzma: not a file of ours');
    this.out = new Uint8Array(size); // it serves as the window too
    this.probs = new Uint16Array(self.Unlzma.at.literal + (768 << (this.lc + this.lp))).fill(1024);
    this.code = (input[14] << 24 | input[15] << 16 | input[16] << 8 | input[17]) >>> 0;
    this.range = 0xffffffff;
    this.at = 18;
    this.state = this.r0 = this.r1 = this.r2 = this.r3 = 0;
  }
  run(limit) {
    const {probs, input, out, lc} = this, size = out.length, from = this.pos, lpMask = (1 << this.lp) - 1, pbMask = (1 << this.pb) - 1;
    const AT = self.Unlzma.at;
    let {at, code, range, state, r0, r1, r2, r3, pos} = this;
    const bit = i => {
      const p = probs[i], bound = Math.imul(range >>> 11, p) >>> 0;
      let b;
      if (code < bound) { range = bound; probs[i] = p + (2048 - p >> 5); b = 0; }
      else { range = range - bound >>> 0; code = code - bound >>> 0; probs[i] = p - (p >> 5); b = 1; }
      if (range < 0x1000000) { range = range << 8 >>> 0; code = (code << 8 | input[at++]) >>> 0; }
      return b;
    };
    const tree = (base, bits) => {
      let m = 1;
      for (let k = bits; k--;) m = m << 1 | bit(base + m);
      return m - (1 << bits);
    };
    const reverse = (base, bits) => { // lowest bit first
      let m = 1, v = 0;
      for (let k = 0; k < bits; k++) { const b = bit(base + m); m = m << 1 | b; v |= b << k; }
      return v;
    };
    const length = (base, turn) => !bit(base) ? tree(base + 2 + (turn << 3), 3) : !bit(base + 1) ? 8 + tree(base + 130 + (turn << 3), 3) : 16 + tree(base + 258, 8);
    while (pos < size && at < limit) {
      const turn = pos & pbMask;
      if (!bit(AT.match + (state << 4) + turn)) {
        const base = AT.literal + 768 * (((pos & lpMask) << lc) + ((pos ? out[pos - 1] : 0) >> 8 - lc));
        let m = 1;
        if (state >= 7) for (let like = out[pos - r0 - 1]; m < 256; like <<= 1) {
          const l = like >> 7 & 1, b = bit(base + (1 + l << 8) + m);
          m = m << 1 | b;
          if (l !== b) break;
        }
        while (m < 256) m = m << 1 | bit(base + m);
        out[pos++] = m;
        state = state < 4 ? 0 : state < 10 ? state - 3 : state - 6;
        continue;
      }
      let n;
      if (bit(AT.rep + state)) {
        if (!bit(AT.rep0 + state)) {
          if (!bit(AT.rep0Long + (state << 4) + turn)) {
            out[pos] = out[pos - r0 - 1];
            pos++;
            state = state < 7 ? 9 : 11;
            continue;
          }
        } else {
          let d;
          if (!bit(AT.rep1 + state)) d = r1;
          else {
            if (!bit(AT.rep2 + state)) d = r2;
            else { d = r3; r3 = r2; }
            r2 = r1;
          }
          r1 = r0;
          r0 = d;
        }
        n = length(AT.repLength, turn);
        state = state < 7 ? 8 : 11;
      } else {
        r3 = r2; r2 = r1; r1 = r0;
        n = length(AT.length, turn);
        state = state < 7 ? 7 : 10;
        const slot = tree(AT.slot + (Math.min(n, 3) << 6), 6), bits = (slot >> 1) - 1;
        if (slot < 4) r0 = slot;
        else if (slot < 14) {
          r0 = (2 | slot & 1) << bits;
          r0 += reverse(AT.special + r0 - slot - 1, bits);
        } else {
          let high = 0;
          for (let k = bits - 4; k--;) {
            range >>>= 1;
            const b = code >= range ? 1 : 0;
            if (b) code = code - range >>> 0;
            high = high << 1 | b;
            if (range < 0x1000000) { range = range << 8 >>> 0; code = (code << 8 | input[at++]) >>> 0; }
          }
          r0 = ((2 | slot & 1) << bits) + (high << 4) + reverse(AT.align, 4) >>> 0;
        }
      }
      n = Math.min(n + 2, size - pos);
      const start = pos - r0 - 1;
      if (start < 0) throw new Error('lzma: the file is damaged');
      if (n < 24 || r0 + 1 < n) for (let k = 0; k < n; k++) out[pos++] = out[start + k];
      else { out.copyWithin(pos, start, start + n); pos += n; }
    }
    Object.assign(this, {at, code, range, state, r0, r1, r2, r3, pos});
    if (pos > from) this.give(out.slice(from, pos));
  }
};
