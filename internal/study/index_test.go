package study

import (
	"os"
	"reflect"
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

// The browser gets part of the course afterwards; together they must be the whole again.
func TestSplit(t *testing.T) {
	raw, err := os.ReadFile("../../data/library.yaka")
	if err != nil {
		t.Fatal(err)
	}
	whole, _ := DecodeBinary(raw)
	course, rest, err := Split(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) < len(raw)/4 {
		t.Errorf("only %d of %d bytes come later", len(rest), len(raw))
	}
	lib, err := DecodeBinary(course)
	if err != nil {
		t.Fatal(err)
	}
	if lib.Whole() || lib.UsageOf("книгами") != nil || !lib.SameWord("книга", "книга") {
		t.Fatal("a course without its second part must still answer")
	}
	for i, l := range whole.Lessons {
		for j, card := range l.Cards {
			got := lib.Lessons[i].Cards[j]
			if got.ID != card.ID || got.Front != card.Front || l.Module != "texts" && got.Back != card.Back || !reflect.DeepEqual(got.Phrase, card.Phrase) {
				t.Fatal("a card cannot open without the second part: ", card.ID)
			}
		}
	}
	early, err := lib.WithDecks([]Deck{{ID: "mine", Cards: []Phrase{{Ru: "да", Zh: "是"}}}}, nil)
	if err != nil || early.Whole() {
		t.Fatal(err, "edited decks must wait for the second part too")
	}
	for _, bad := range [][]byte{nil, rest[:3], rest[:len(rest)/3], make([]byte, 64)} {
		if lib.Supply(bad) == nil || lib.Whole() {
			t.Fatal("a damaged second part went in")
		}
	}
	if err = lib.Supply(rest); err != nil || !lib.Whole() || len(lib.UsageOf("книгами")) == 0 {
		t.Fatal("no dictionary after Supply", err)
	}
	for _, l := range lib.Lessons {
		for i := range l.Cards {
			l.Cards[i].Audio = l.Cards[i].Sound() // only the name comes along
		}
	}
	if !reflect.DeepEqual(lib.Lessons, whole.Lessons) || !reflect.DeepEqual(lib.Versions, whole.Versions) || !reflect.DeepEqual(lib.PassageByID, whole.PassageByID) {
		t.Error("the two parts make another course than the whole")
	}
	for _, q := range []string{"книгами", "图书馆", "волос"} {
		if !slices.Equal(titles(lib.Search("", false, q)), titles(whole.Search("", false, q))) {
			t.Errorf("%s: the two parts find something else than the whole", q)
		}
	}
}

// Forms are found by halving, so they must lie in order, and none may get lost.
func TestWordForms(t *testing.T) {
	lib, _ := Load(os.DirFS("../../data"))
	lib.ensureDict()
	all := lib.lemmaMap()
	if len(all) != len(lib.forms.ends) || len(all) < 20000 || len(lib.forms.sets) > 1<<16 {
		t.Fatal(len(all), len(lib.forms.ends), len(lib.forms.sets))
	}
	for form, words := range all {
		if !slices.Equal(lib.lemmas(form), words) {
			t.Fatal(form, lib.lemmas(form), words)
		}
	}
	for _, none := range []string{"", "аааа", "яяяяя", "книг ами"} {
		if lib.lemmas(none) != nil {
			t.Fatal(none, lib.lemmas(none))
		}
	}
	if got := lib.lemmas("книгами"); !slices.Equal(got, []string{"книга"}) {
		t.Fatal(got)
	}
}
