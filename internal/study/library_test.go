package study

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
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
	for _, sample := range []struct{ q, module, answer string }{{"шёл", "words", "идти"}, {"длинная", "phrases", "长发"}, {"至今", "texts", ""}} {
		found := false
		for _, l := range lib.Lessons {
			if l.Module != sample.module {
				continue
			}
			for _, card := range l.Cards {
				if lib.Matches(card, Normalize(sample.q)) && strings.Contains(Plain(card.Front+card.Back), sample.answer) {
					found = true
					break
				}
			}
		}
		if !found {
			t.Errorf("missing %s in %s", sample.q, sample.module)
		}
	}
	for _, book := range lib.Books {
		for module, list := range book.Lessons {
			if !slices.IsSortedFunc(list, func(x, y *Lesson) int { return x.Number() - y.Number() }) {
				t.Errorf("%s %s: lessons out of order", book.Title, module)
			}
		}
	}
	t.Log(counts)
	if counts["words"] != deploy.Counts.Words || counts["grammar"] != deploy.Counts.Grammar || counts["translation"] != deploy.Counts.Translations || counts["texts"] == 0 || counts["phrases"] == 0 {
		t.Fatal("incomplete course")
	}
}
