package study

import (
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// Looking a word up must show that word first, not the first card whose example mentions it.
func TestSearchPutsTheEntryFirst(t *testing.T) {
	lib, err := Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		"университет": "университет", "книга": "книга", "время": "время", "мама": "мама",
		"бабочек": "бабочка", "Университет": "университет", "图书馆": "библиотека",
	} {
		hits := lib.Search("", false, Normalize(q))
		if len(hits) == 0 {
			t.Errorf("%s: nothing found", q)
			continue
		}
		if got := Normalize(hits[0].Lesson.Cards[hits[0].Index].Front); got != want {
			t.Errorf("%s: first hit %q, want %q", q, got, want)
		}
	}
	// Every single-word entry leads its own search, with only its homographs beside it.
	for _, l := range lib.Lessons {
		if l.Module != "words" {
			continue
		}
		for _, card := range l.Cards {
			q := Normalize(card.Front)
			if len([]rune(q)) < 3 {
				continue
			}
			hits := lib.Search("words", false, q)
			if len(hits) == 0 || Normalize(hits[0].Lesson.Cards[hits[0].Index].Front) != q {
				t.Fatalf("%q does not lead its own search", card.Front)
			}
		}
	}
}

func TestWarmMatchesEnsureIndex(t *testing.T) {
	a, _ := Load(os.DirFS("../../data"))
	b, _ := Load(os.DirFS("../../data"))
	done := make(chan struct{})
	go func() { a.Warm(); close(done) }()
	early := a.Search("", false, "книга") // typed before the index is ready
	<-done
	b.EnsureIndex()
	if !slices.Equal(titles(early), titles(b.Search("", false, "книга"))) {
		t.Fatal("a search during warm-up differs")
	}
}

func titles(hits []SearchHit) (out []string) {
	for _, h := range hits {
		out = append(out, h.Lesson.Path+h.Lesson.Cards[h.Index].ID)
	}
	return out
}

func TestNormalize(t *testing.T) {
	old := func(s string) string {
		return strings.ReplaceAll(strings.ToLower(Plain(strings.TrimSpace(s))), "ё", "е")
	}
	lib, _ := Load(os.DirFS("../../data"))
	for _, l := range lib.Lessons {
		for _, c := range l.Cards {
			for _, s := range []string{c.Front, c.Back, c.Note, strings.ToUpper(c.Front)} {
				if got, want := Normalize(s), old(s); got != want {
					t.Fatalf("Normalize(%q) = %q, want %q", s, got, want)
				}
			}
		}
	}
	for r := rune(1); r < 0x3000; r++ {
		if s := "x" + string(r) + "x"; !unicode.IsSpace(r) && Normalize(s) != old(s) {
			t.Fatalf("Normalize(%q) = %q, want %q", s, Normalize(s), old(s))
		}
	}
}
