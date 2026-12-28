package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/foliata/yaka/internal/reader"
	"github.com/foliata/yaka/internal/study"
)

// page is what the launcher and the offline worker are filled in with.
type page struct {
	Rev, CSS, Script      string
	Books, Version, Icons string // JavaScript literals
	Size                  int64  // of the program, on the wire
}

// firstScreen writes the lessons the launcher shows while the program loads. They
// live under the revision, so a cached one never outlives the build it belongs to.
func firstScreen(stage, revision string) (page, error) {
	p := page{Rev: revision}
	lib, err := study.Load(os.DirFS("data"))
	if err != nil {
		return p, err
	}
	lessons, err := reader.FirstLessons(lib)
	if err != nil {
		return p, err
	}
	dir := filepath.Join(stage, "first", revision)
	if err = os.MkdirAll(dir, 0755); err != nil {
		return p, err
	}
	for path, data := range lessons {
		name := strings.ReplaceAll(strings.TrimPrefix(path, "/book/"), "/", "-") + ".json"
		if err = os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			return p, err
		}
	}
	for dst, value := range map[*string]any{&p.Books: reader.FirstBooks(lib), &p.Version: lib.Current, &p.Icons: reader.FirstIcons} {
		b, err := json.Marshal(value) // escapes < and >, so it is safe inside a script
		if err != nil {
			return p, err
		}
		*dst = string(b)
	}
	css, err := os.ReadFile("web/first.css")
	if err != nil {
		return p, err
	}
	p.CSS = reader.FirstColors() + string(css)
	t, err := template.ParseFiles("web/first.js")
	if err != nil {
		return p, err
	}
	var script strings.Builder
	if err = t.Execute(&script, p); err != nil {
		return p, err
	}
	p.Script = script.String()
	return p, nil
}
