package study

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestCourseCoverage(t *testing.T) {
	files := os.DirFS("../../data")
	lib, err := Load(files)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../data/deploy.js")
	if err != nil {
		t.Fatal(err)
	}
	var deploy struct {
		Counts struct{ Words, Grammar, Translations int }
	}
	if err := json.NewDecoder(bytes.NewReader(raw[bytes.IndexByte(raw, '{'):])).Decode(&deploy); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, lesson := range lib.ByPath {
		counts[lesson.Module] += len(lesson.Cards)
		for _, card := range lesson.Cards {
			if card.Front == "" || card.Back == "" || card.ID == "" {
				t.Errorf("%s: incomplete %q", lesson.Path, card.ID)
			}
		}
	}
	t.Log(counts)
	if counts["words"] != deploy.Counts.Words || counts["grammar"] != deploy.Counts.Grammar || counts["translation"] != deploy.Counts.Translations || counts["texts"] == 0 || counts["phrases"] == 0 {
		t.Fatal("incomplete course")
	}
}
