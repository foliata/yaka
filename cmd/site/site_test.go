package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ulikunitz/xz/lzma"
)

// TestBuiltSite ports the dist/ deployment & version invariants from tests/check-site.js.
func TestBuiltSite(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dist := filepath.Join(root, "dist")
	packed, err := os.Open(filepath.Join(dist, "yaka.wasm.lzma"))
	if err != nil {
		t.Skip("dist/ not built yet; run `go run ./cmd/site` first")
	}
	defer packed.Close()

	// 1. Valid WASM magic header (\0asm\x01\x00\x00\x00).
	dec, err := lzma.NewReader(bufio.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	wasm, err := io.ReadAll(dec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(wasm, []byte{0x00, 'a', 's', 'm', 0x01, 0x00, 0x00, 0x00}) {
		t.Fatal("dist/yaka.wasm.lzma does not hold a WebAssembly binary")
	}

	// 2. All HTML bookmarks serve the identical MyGo launcher referencing yaka.wasm.
	launcher, err := os.ReadFile(filepath.Join(dist, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(launcher, []byte("program.js")) {
		t.Fatal("launcher does not load the program")
	}
	if bytes.Contains(launcher, []byte("tango-audio.js")) {
		t.Fatal("launcher still references removed tango-audio.js")
	}
	if !bytes.Contains(launcher, []byte("正在下载课本")) {
		t.Fatal("launcher must tell how the download goes")
	}
	// The page downloads the program and the dictionary once; the offline worker takes both
	// from where the page left them. tests/browser-smoke.js watches the requests.
	if st, err := packed.Stat(); err != nil || st.Size() > 3<<20 {
		t.Errorf("the program takes more than 3 MB to download (DEC-29): %d", st.Size())
	}
	for _, file := range []string{"rest.yaka.lzma", "program.js", "sw.js"} {
		if st, err := os.Stat(filepath.Join(dist, file)); err != nil || st.Size() == 0 {
			t.Errorf("missing %s", file)
		}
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
	wantJS := []string{"program.js", "sw.js", "wasm_exec.js"}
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
