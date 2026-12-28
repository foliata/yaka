package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// mygoEdits fit MyGo to the browser build. The desktop apps use it as released.
var mygoEdits = []struct{ file, old, new string }{
	// The browser decodes the pictures (web/launcher.tmpl), so its own decoders stay home.
	{"ui/bitmap.go", "\t_ \"image/gif\"  // DecodeBitmap\n\t_ \"image/jpeg\" // DecodeBitmap\n\t_ \"image/png\"  // DecodeBitmap\n", ""},
	{"ui/bitmap.go", "\t_ \"golang.org/x/image/bmp\"  // DecodeBitmap\n\t_ \"golang.org/x/image/webp\" // DecodeBitmap\n", ""},
	{"ui/gif.go", "package ui\n", "//go:build !js\n\npackage ui\n"},
	// Asking after errors each frame has the page wait for the graphics process.
	{"internal/gpu/gl/gl.go", "\tif e := glGetError(); e != glNoError {\n\t\treturn fmt.Errorf(\"gl: drawing failed", "\tif e := uint32(glNoError); e != glNoError {\n\t\treturn fmt.Errorf(\"gl: drawing failed"},
	// Text goes to the browser a word at a time (web/mygo/internal/text/pen_js.go).
	{"internal/text/canvas_js.go", "\tcss    fontCSS\n\tglyphs *glyphTexts\n", "\tcss    fontCSS\n\tglyphs *glyphTexts\n\tpen    int32\n\than    float32\n"},
	{"internal/text/canvas_js.go", "&canvasFont{fc, e.glyphs}", "&canvasFont{css: fc, glyphs: e.glyphs}"},
	{"internal/text/canvas_js.go", "func (e *canvasEngine) pens(*Font, []rune, []int, bool) []float32 { return nil }\n", ""},
	{"internal/text/canvas_js.go", "func (e *canvasEngine) glyph(", "func (e *canvasEngine) glyphInSteps("},
	// A phone fills the small atlas with every other card, and each time draws the frame
	// twice and its letters anew.
	{"internal/text/layout.go", "return scene.NewAtlas(1, 256, 256), scene.NewAtlas(4, 1, 1)", "return scene.NewAtlas(1, 1024, 1024), scene.NewAtlas(4, 1, 1)"},
	// Screen readers (web/mygo/internal/web/access_js.go).
	{"internal/web/surface.go", "func (s *surface) UpdateAccessibility(*platform.AccessTree)  {}\n", ""},
	{"internal/web/surface.go", "\ts.listen()\n\treturn s, nil\n", "\ts.listen()\n\ttime.AfterFunc(accessDelay, func() { w.b.sync(s.startAccess) })\n\treturn s, nil\n"},
	{"internal/web/surface.go", "\t\"syscall/js\"\n", "\t\"syscall/js\"\n\t\"time\"\n"},
	{"internal/web/surface.go", "\tcanvas, input js.Value\n", "\tcanvas, input js.Value\n\taccess *accessPage\n"},
}

// patchedMyGo copies MyGo into dir with the edits above and returns the go.mod that
// builds against the copy.
func patchedMyGo(dir string) (modfile string, err error) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/egoist/mygo").Output()
	if err != nil {
		return "", fmt.Errorf("go list mygo: %w", err)
	}
	src := os.DirFS(strings.TrimSpace(string(out)))
	copyDir := filepath.Join(dir, "mygo")
	if err = os.CopyFS(copyDir, src); err != nil {
		return "", err
	}
	for _, e := range mygoEdits {
		name := filepath.Join(copyDir, e.file)
		b, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		if strings.Count(string(b), e.old) != 1 {
			return "", fmt.Errorf("MyGo 的 %s 变了，请核对 cmd/site/mygo.go 里的改动", e.file)
		}
		if err = os.Chmod(name, 0644); err != nil {
			return "", err
		}
		if err = os.WriteFile(name, []byte(strings.Replace(string(b), e.old, e.new, 1)), 0644); err != nil {
			return "", err
		}
	}
	if err = os.CopyFS(copyDir, os.DirFS("web/mygo")); err != nil {
		return "", err
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		if name == "go.mod" {
			b = append(b, "\nreplace github.com/egoist/mygo => ./"+filepath.ToSlash(copyDir)+"\n"...)
		}
		if err = os.WriteFile(filepath.Join(dir, name), b, 0644); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "go.mod"), nil
}
