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
	// A caret that blinks keeps the graphics process awake, with a hundred megabytes at hand.
	{"ui/editor_layout.go", "if phase < 30*time.Second {", "if phase < 10*blink {"},
	// Linking tells of a shader that does not compile, too, without a wait for each.
	{"internal/gpu/gl/gl.go", "if glGetShaderiv(s, glCompileStatus, &ok); ok == 0 {", "if ok = 1; ok == 0 {"},
	// Nothing here is written by the customs of a region, and no dialog is MyGo's own.
	{"internal/web/web.go", "\tintl := js.Global().Get(\"Intl\")\n", "\tintl := js.Undefined()\n"},
	{"locale.go", "\t\tplatform.SetTexts(platformTexts(next.locale))\n", ""},
	// What follows leaves out what a page of this app never does, for a smaller download.
	// The app draws its icons, so SVGs need no text, markers or style sheets.
	{"ui/svg.go", "\td, err := svg.Parse(data)\n", "\td, err := svg.ParseBasic(data)\n"},
	{"ui/svg.go", "h: float32(h), fonts: newSVGFonts}, nil", "h: float32(h)}, nil"},
	// MyGo's own few words need no plurals, nor the calendars and numbers of 430 locales.
	{"locale.go", "out.FirstWeekday = i18n.FirstWeekday(out.Locale)", "out.FirstWeekday = time.Monday"},
	{"locale.go", "out.HourCycle = i18n.HourCycle(out.Locale)", "out.HourCycle = 24"},
	{"i18n/catalog.go", "if m, err := parseMessage(s); err == nil {\n\t\t\tmsgs[key] = m\n\t\t}", "msgs[key] = &Message{source: s}"},
	{"i18n/catalog.go", "return m.format(locale, lang, args)", "return m.fill(args)"},
	{"internal/platform/cookies.go", "net.ParseIP(host) != nil", "strings.Trim(host, \"0123456789.\") == \"\""},
	{"internal/platform/cookies.go", "\t\"net\"\n", ""},
	{"internal/accelerator/accelerator.go", "if _, err := fmt.Sscanf(lower[1:], \"%d\", &n); err == nil && n >= 1", "for _, d := range lower[1:] {\n\t\t\tn = min(10*n, 1000) + int(d-'0')\n\t\t}\n\t\tif n >= 1"},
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
	// golang.org/x/text down to the one package a page needs, and that a small one.
	textDir := filepath.Join(dir, "text")
	if err = os.CopyFS(textDir, os.DirFS("web/modules/golang.org/x/text")); err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(textDir, "go.mod"), []byte("module golang.org/x/text\n\ngo 1.27\n"), 0644); err != nil {
		return "", err
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		if name == "go.mod" {
			b = append(b, "\nreplace github.com/egoist/mygo => ./"+filepath.ToSlash(copyDir)+"\nreplace golang.org/x/text => ./"+filepath.ToSlash(textDir)+"\n"...)
		}
		if err = os.WriteFile(filepath.Join(dir, name), b, 0644); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "go.mod"), nil
}
