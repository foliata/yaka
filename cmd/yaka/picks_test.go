package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPickPhrases(t *testing.T) {
	stage := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(stage, name)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	read := func(name string) string {
		raw, _ := os.ReadFile(filepath.Join(stage, name))
		return string(raw)
	}
	whole := `window.B1 = {"cards":[{"ru":"м[а]ма"}]};`
	write("b1lesson1.js", whole)
	write("lesson1.js", `window.L1 = {"title":"第 1 课","cards":[{"ru":"п[е]рвый"},{"ru":"втор[о]й"},{"ru":"тр[е]тий"}]};`)
	write("lesson11.js", `window.L11 = {"cards":[{"ru":"л[и]шний"}]};`)
	write("phrase-sources.js", `window.S = {"первый":[{"kind":"课件"},{"kind":"课文"}],"второй":[{"kind":"课文"}],"третий":[{"kind":"课件"}],"мама":[{"kind":"课文"}]};`)
	picks := write("picks.json", `{"lesson1.js":["тр[е]тий","п[е]рвый"],"lesson11.js":[],"lesson12.js":[]}`)

	kept, dropped, err := pickPhrases(stage, picks)
	if err != nil || kept != 2 || dropped != 2 {
		t.Fatalf("kept %d, dropped %d, %v", kept, dropped, err)
	}
	if got, want := read("lesson1.js"), `window.L1 = {"cards":[{"ru":"п[е]рвый"},{"ru":"тр[е]тий"}],"title":"第 1 课"};`+"\n"; got != want {
		t.Errorf("lesson 1 = %s, want %s", got, want)
	}
	if read("b1lesson1.js") != whole {
		t.Error("a deck without a list was changed")
	}
	if _, err := os.Stat(filepath.Join(stage, "lesson11.js")); !os.IsNotExist(err) {
		t.Error("a deck with an empty list is still there")
	}
	if got, want := read("phrase-sources.js"), `window.S = {"второй":[{"kind":"课文"}],"мама":[{"kind":"课文"}],"первый":[{"kind":"课文"}]};`+"\n"; got != want {
		t.Errorf("sources = %s, want %s", got, want)
	}

	write("picks.json", `{"lesson1.js":["нет так[о]го"]}`)
	if _, _, err := pickPhrases(stage, picks); err == nil || !strings.Contains(err.Error(), "нет так[о]го") {
		t.Errorf("a phrase Korpus does not have: %v", err)
	}
}
