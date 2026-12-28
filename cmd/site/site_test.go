package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestBuiltSite ports the dist/ deployment & version invariants from tests/check-site.js.
func TestBuiltSite(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dist := filepath.Join(root, "dist")
	if _, err := os.Stat(filepath.Join(dist, "yaka.wasm")); err != nil {
		t.Skip("dist/ not built yet; run `go run ./cmd/site` first")
	}

	// 1. Valid WASM magic header (\0asm\x01\x00\x00\x00).
	wasm, err := os.ReadFile(filepath.Join(dist, "yaka.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(wasm, []byte{0x00, 'a', 's', 'm', 0x01, 0x00, 0x00, 0x00}) {
		t.Fatal("dist/yaka.wasm is not a valid WebAssembly binary")
	}

	// 2. All HTML bookmarks serve the identical MyGo launcher referencing yaka.wasm.
	launcher, err := os.ReadFile(filepath.Join(dist, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(launcher, []byte("yaka.wasm")) {
		t.Fatal("launcher missing yaka.wasm")
	}
	if bytes.Contains(launcher, []byte("tango-audio.js")) {
		t.Fatal("launcher still references removed tango-audio.js")
	}
	if !bytes.Contains(launcher, []byte("正在下载课本")) || !bytes.Contains(launcher, []byte("cache.put(wasmURL")) {
		t.Fatal("launcher must fetch the wasm once with progress and cache it")
	}
	sw, err := os.ReadFile(filepath.Join(dist, "sw.js"))
	if err != nil {
		t.Fatal(err)
	}
	if installAt := bytes.Index(sw, []byte("self.addEventListener('install'")); installAt < 0 || bytes.Contains(sw[:installAt], []byte("yaka.wasm")) {
		t.Fatal("service worker must not precache yaka.wasm during install")
	}
	if !bytes.Contains(sw, []byte("const wasm = relative === 'yaka.wasm?v=' + version")) {
		t.Fatal("service worker must cache yaka.wasm at runtime")
	}
	entries, err := os.ReadDir(dist)
	if err != nil {
		t.Fatal(err)
	}
	var jsFiles []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".html") {
			b, err := os.ReadFile(filepath.Join(dist, name))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(b, launcher) {
				t.Errorf("dist/%s differs from index.html", name)
			}
		}
		if strings.HasSuffix(name, ".js") {
			jsFiles = append(jsFiles, name)
		}
	}
	slices.Sort(jsFiles)
	wantJS := []string{"sw.js", "wasm_exec.js"}
	if !slices.Equal(jsFiles, wantJS) {
		t.Errorf("dist/*.js = %v, want %v", jsFiles, wantJS)
	}

	// 3. dist/data contains only fonts and generated versions.js.
	dataEntries, err := os.ReadDir(filepath.Join(dist, "data"))
	if err != nil {
		t.Fatal(err)
	}
	var dataNames []string
	for _, e := range dataEntries {
		dataNames = append(dataNames, e.Name())
	}
	slices.Sort(dataNames)
	if !slices.Equal(dataNames, []string{"fonts", "versions.js"}) {
		t.Errorf("dist/data = %v, want [fonts versions.js]", dataNames)
	}

	// 4. PWA manifest start_url.
	var manifest struct {
		StartURL string `json:"start_url"`
	}
	mRaw, err := os.ReadFile(filepath.Join(dist, "manifest.webmanifest"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(mRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.StartURL != "./study" {
		t.Errorf("manifest start_url = %q, want ./study", manifest.StartURL)
	}

	// 5. Version consistency across data/versions.json, mygo.json, package.json.
	readVer := func(rel, key string) string {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		v, _ := m[key].(string)
		return v
	}
	cur := readVer("data/versions.json", "current")
	if cur == "" || cur != readVer("mygo.json", "version") || cur != readVer("package.json", "version") {
		t.Errorf("version mismatch: versions.json=%q mygo.json=%q package.json=%q",
			cur, readVer("mygo.json", "version"), readVer("package.json", "version"))
	}

	// 6. Brand media present.
	for _, ext := range []string{"mp4", "webp"} {
		st, err := os.Stat(filepath.Join(root, "docs", "brand", "yaka."+ext))
		if err != nil || st.Size() == 0 {
			t.Errorf("missing docs/brand/yaka.%s", ext)
		}
	}
}
