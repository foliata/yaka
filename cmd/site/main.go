// Command site assembles the MyGo browser build and its offline launcher.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"text/template"

	"github.com/foliata/yaka/internal/study"
)

func main() {
	addr := flag.String("serve", "", "serve the built site on this address")
	alpha := flag.String("alpha", "", "build the alpha preview, labelled with this text (branch@commit)")
	flag.Parse()
	if err := build(*alpha, *addr == ""); err != nil {
		log.Fatal(err)
	}
	if *addr != "" {
		log.Printf("Yaka http://%s", *addr)
		log.Fatal(http.ListenAndServe(*addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/study" { // GitHub Pages finds study.html by itself
				r.URL.Path = "/study.html"
			}
			http.FileServer(http.Dir("dist")).ServeHTTP(w, r)
		})))
	}
}

// overlayFile has the go command read other files in place of those of the repository, or
// none where the other is "".
func overlayFile(dir string, replace map[string]string) (string, error) {
	full := map[string]string{}
	for from, to := range replace {
		var err error
		if from, err = filepath.Abs(from); err != nil {
			return "", err
		}
		if to != "" {
			if to, err = filepath.Abs(to); err != nil {
				return "", err
			}
		}
		full[from] = to
	}
	b, err := json.Marshal(map[string]any{"Replace": full})
	if err != nil {
		return "", err
	}
	file := filepath.Join(dir, "overlay.json")
	return file, os.WriteFile(file, b, 0644)
}

// standIns puts the packages in web/std in the place of those of the standard library.
func standIns(replace map[string]string) error {
	return filepath.WalkDir("web/std", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(file, "_test.go") {
			return err
		}
		pkg, err := filepath.Rel("web/std", filepath.Dir(file))
		if err != nil {
			return err
		}
		dir := filepath.Join(runtime.GOROOT(), "src", pkg)
		old, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(old) == 0 {
			return fmt.Errorf("标准库里没有 %s：%v", pkg, err)
		}
		for _, name := range old {
			replace[name] = ""
		}
		replace[filepath.Join(dir, "browser.go")] = file
		return nil
	})
}

func build(alpha string, small bool) error {
	var pkg struct{ Version string }
	b, err := os.ReadFile("package.json")
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, &pkg); err != nil {
		return err
	}
	// Publish only a complete tree. CopyFS never overwrites an existing file.
	stage, err := os.MkdirTemp(".", ".site-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, src := range []string{"web/public", "sources"} {
		dest := stage
		if src == "sources" {
			dest = filepath.Join(stage, src)
		}
		if err = os.CopyFS(dest, os.DirFS(src)); err != nil {
			return err
		}
	}
	for _, src := range []string{"data/fonts/OFL.txt"} {
		dest := filepath.Join(stage, src)
		if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err = os.WriteFile(dest, b, 0644); err != nil {
			return err
		}
	}
	// Emit dist/data/versions.js (backward-compatible for old installed clients) from data/versions.json.
	versionsJSON, err := os.ReadFile("data/versions.json")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(stage, "data"), 0755); err != nil {
		return err
	}
	versionsJS := append([]byte("window.RU_ZH_VERSIONS = "), append(versionsJSON, ';', '\n')...)
	if err = os.WriteFile(filepath.Join(stage, "data", "versions.js"), versionsJS, 0644); err != nil {
		return err
	}
	// The path ends up inside the program, so it stays the same from build to build.
	work := ".site-work"
	if err = os.RemoveAll(work); err != nil {
		return err
	}
	defer os.RemoveAll(work)
	modfile, err := patchedMyGo(work)
	if err != nil {
		return err
	}
	// Examples, passages and the dictionary follow once the program runs.
	raw, err := os.ReadFile("data/library.yaka")
	if err != nil {
		return err
	}
	course, rest, err := study.Split(raw)
	if err != nil {
		return err
	}
	courseFile, restFile := filepath.Join(work, "library.yaka"), filepath.Join(work, "rest.yaka")
	for file, data := range map[string][]byte{courseFile: course, restFile: rest} {
		if err = os.WriteFile(file, data, 0644); err != nil {
			return err
		}
	}
	if err = pack(restFile, filepath.Join(stage, "rest.yaka.lzma"), small); err != nil {
		return err
	}
	replace := map[string]string{"data/library.yaka": courseFile}
	if err = standIns(replace); err != nil {
		return err
	}
	direct, err := findDirectly(work, replace)
	if err != nil {
		return err
	}
	if !direct {
		log.Print("运行时的 findfunc 变了，程序会多占 4 MB 内存，请核对 cmd/site/slim.go")
	}
	overlay, err := overlayFile(work, replace)
	if err != nil {
		return err
	}
	program := filepath.Join(work, "yaka.wasm")
	cmd := exec.Command("go", "build", "-modfile="+modfile, "-overlay="+overlay, "-trimpath", "-tags=mygo_noinspector", "-ldflags=-s -w", "-o", program, ".")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		return err
	}
	if err = slim(program, direct); err != nil {
		log.Print("程序没有瘦身，会大一成左右：", err)
	}
	if err = pack(program, filepath.Join(stage, "yaka.wasm.lzma"), small); err != nil {
		return err
	}
	var unpack []byte
	for _, file := range []string{"web/lzma.js", "web/program.js"} {
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		unpack = append(append(unpack, b...), ";\n"...)
	}
	if err = os.WriteFile(filepath.Join(stage, "program.js"), unpack, 0644); err != nil {
		return err
	}
	loader, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "lib/wasm/wasm_exec.js"))
	if err != nil {
		return err
	}
	pen, err := os.ReadFile("web/pen.js")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, "wasm_exec.js"), append(append(loader, '\n'), pen...), 0644); err != nil {
		return err
	}
	hash := sha256.New()
	for _, file := range []string{program, restFile, filepath.Join(stage, "program.js"), filepath.Join(stage, "wasm_exec.js"), "web/launcher.tmpl", "web/first.css", "web/first.js", "web/public/sw.js", "web/public/manifest.webmanifest"} {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		hash.Write(data)
	}
	hash.Write([]byte(alpha))
	revision := fmt.Sprintf("%x", hash.Sum(nil)[:10])
	first, err := firstScreen(stage, revision)
	if err != nil {
		return err
	}
	packed, err := os.Stat(filepath.Join(stage, "yaka.wasm.lzma"))
	if err != nil {
		return err
	}
	first.Size = packed.Size()
	for _, src := range []string{"web/launcher.tmpl", "web/public/sw.js"} {
		t, err := template.ParseFiles(src)
		if err != nil {
			return err
		}
		var out strings.Builder
		if err = t.Execute(&out, first); err != nil {
			return err
		}
		page := out.String()
		names := []string{"sw.js"}
		if src == "web/launcher.tmpl" {
			if alpha != "" {
				if page, err = alphaLauncher(page, alpha); err != nil {
					return err
				}
			}
			// Old bookmarks boot the same binary. Go translates their paths and query parameters.
			names = strings.Fields("index.html study.html home.html learn.html book.html hub.html modules.html unit.html words.html grammar.html translations.html texts.html plan.html sources.html brand.html download.html changelog.html single.html")
		}
		for _, name := range names {
			if err = os.WriteFile(filepath.Join(stage, name), []byte(page), 0644); err != nil {
				return err
			}
		}
	}
	if alpha != "" {
		path := filepath.Join(stage, "manifest.webmanifest")
		manifest, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if manifest, err = alphaManifest(manifest); err != nil {
			return err
		}
		if err = os.WriteFile(path, manifest, 0644); err != nil {
			return err
		}
	}
	previous := stage + "-old"
	if err = os.Rename("dist", previous); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err = os.Rename(stage, "dist"); err != nil {
		os.Rename(previous, "dist")
		return err
	}
	fmt.Println("Yaka", pkg.Version, "→ dist/")
	return os.RemoveAll(previous)
}
