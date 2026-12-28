package main

import (
	"bytes"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const unpackScript = `
globalThis.self = globalThis;
const fs = require('fs'), [,, code, packed, plain] = process.argv;
(0, eval)(fs.readFileSync(code, 'utf8'));
const file = fs.readFileSync(packed), want = fs.readFileSync(plain);
const unpack = (bytes, step) => {
  const parts = [], u = new Unlzma(part => parts.push(part));
  for (let i = 0; i < bytes.length; i += step) u.push(bytes.subarray(i, i + step));
  u.finish();
  return Buffer.concat(parts);
};
for (const step of [1 << 20, 4099, 61]) if (!unpack(file, step).equals(want)) throw new Error('unpacked wrong, step ' + step);
for (const bad of [file.subarray(0, file.length >> 1), file.subarray(0, 12)]) {
  let told = false;
  try { unpack(bad, 4099); } catch { told = true; }
  if (!told) throw new Error('a file cut short went through');
}
`

// The browser must get back what the build packed, however the bytes come in, and
// whichever of the two packers made them.
func TestUnpackInTheBrowser(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	course, err := os.ReadFile("../../data/library.yaka")
	if err != nil {
		t.Fatal(err)
	}
	// Text, noise, long runs and copies from far behind reach every kind of symbol.
	raw := append([]byte(nil), course[:1<<20]...)
	noise := rand.NewPCG(1, 2)
	for range 1 << 15 {
		raw = append(raw, byte(noise.Uint64()))
	}
	raw = append(append(raw, make([]byte, 1<<16)...), course[:1<<18]...)
	dir := t.TempDir()
	script, plain, packed := filepath.Join(dir, "unpack.js"), filepath.Join(dir, "plain"), filepath.Join(dir, "packed")
	for file, data := range map[string][]byte{script: []byte(unpackScript), plain: raw} {
		if err = os.WriteFile(file, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	code, _ := filepath.Abs("../../web/lzma.js")
	for name, pack := range map[string]func([]byte) ([]byte, error){
		"xz":       func(b []byte) ([]byte, error) { return xz(b, true) },
		"xz quick": func(b []byte) ([]byte, error) { return xz(b, false) },
		"library":  lzmaPack,
	} {
		out, err := pack(bytes.Clone(raw))
		if err != nil {
			if _, missing := exec.LookPath("xz"); missing != nil && name != "library" {
				continue
			}
			t.Fatal(name, err)
		}
		if err = os.WriteFile(packed, out, 0644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(node, script, code, packed, plain).CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
}
