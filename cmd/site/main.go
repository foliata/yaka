// Command site assembles the MyGo browser build and the classic deep links.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"text/template"
)

func main() {
	addr := flag.String("serve", "", "serve the built site on this address")
	flag.Parse()
	if err := build(); err != nil {
		log.Fatal(err)
	}
	if *addr != "" {
		log.Printf("Yaka http://%s", *addr)
		log.Fatal(http.ListenAndServe(*addr, http.FileServer(http.Dir("dist"))))
	}
}

func build() error {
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
	for _, src := range []string{"web/public", "web/styles", "web/scripts", "data", "download", "sources"} {
		dest := stage
		if !strings.HasPrefix(src, "web/") {
			dest = filepath.Join(stage, src)
		}
		if err = os.CopyFS(dest, os.DirFS(src)); err != nil {
			return err
		}
	}
	shared, err := template.ParseFiles("web/shared.tmpl")
	if err != nil {
		return err
	}
	pages, err := shared.ParseGlob("web/pages/*.gohtml")
	if err != nil {
		return err
	}
	for _, page := range pages.Templates() {
		if !strings.HasSuffix(page.Name(), ".gohtml") {
			continue
		}
		name := strings.TrimSuffix(page.Name(), ".gohtml") + ".html"
		var html strings.Builder
		if err = page.Execute(&html, pkg); err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(stage, name), []byte(html.String()), 0644); err != nil {
			return err
		}
	}
	cmd := exec.Command("go", "build", "-trimpath", "-tags=mygo_noinspector", "-ldflags=-s -w", "-o", filepath.Join(stage, "yaka.wasm"), ".")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		return err
	}
	loader, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "lib/wasm/wasm_exec.js"))
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, "wasm_exec.js"), loader, 0644); err != nil {
		return err
	}
	for _, script := range []string{"build-single.js", "build-update-manifest.js"} {
		cmd := exec.Command("node", filepath.Join("scripts", script))
		cmd.Env = append(os.Environ(), "YAKA_SITE="+stage)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err = cmd.Run(); err != nil {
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
