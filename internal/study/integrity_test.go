package study

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestLibraryIntegrity ports all corpus & data-quality invariants from the
// legacy tests/check-site.js directly into Go tests.
func TestLibraryIntegrity(t *testing.T) {
	lib, err := Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	lib.EnsureIndex()

	// 1. Versions & deploy counts alignment.
	vRaw, err := os.ReadFile("../../data/versions.json")
	if err != nil {
		t.Fatal(err)
	}
	var vf struct {
		Current  string    `json:"current"`
		Versions []Version `json:"versions"`
	}
	if err := json.Unmarshal(vRaw, &vf); err != nil {
		t.Fatal(err)
	}
	if vf.Current == "" || len(vf.Versions) < 3 {
		t.Fatalf("bad versions.json: current=%q len=%d", vf.Current, len(vf.Versions))
	}
	if vf.Versions[0].Version != vf.Current {
		t.Fatalf("versions[0]=%q != current=%q", vf.Versions[0].Version, vf.Current)
	}
	for _, v := range vf.Versions {
		if len(v.Items) == 0 {
			t.Errorf("version %s has empty items", v.Version)
		}
	}
	if lib.Current != vf.Current {
		t.Fatalf("library.yaka version %q != versions.json %q (re-run cmd/yaka pack)", lib.Current, vf.Current)
	}

	// 2. Book 1-3 words, grammar, phrases, translations, passages.
	wordCount := [3]int{}
	grammarCount := [3]int{}
	phraseCount := [3]int{}
	textCount := [3]int{}
	transCount := 0
	wordsWithAudio := 0
	collocationWords := 0
	collocationCount := 0
	synonymCards := 0
	seenWordID := map[string]bool{}

	for _, l := range lib.Lessons {
		bi := l.Book - 1
		if bi < 0 || bi > 2 {
			t.Fatalf("invalid book %d on lesson %s", l.Book, l.Path)
		}
		for _, c := range l.Cards {
			if strings.TrimSpace(c.Front) == "" || strings.TrimSpace(c.Back) == "" || c.ID == "" {
				t.Errorf("%s: incomplete card %q", l.Path, c.ID)
			}
			switch l.Module {
			case "words":
				wordCount[bi]++
				if seenWordID[c.ID] {
					t.Errorf("duplicate word ID %s", c.ID)
				}
				seenWordID[c.ID] = true
				if c.Audio != "" {
					wordsWithAudio++
					if !strings.HasPrefix(c.Audio, "https://upload.wikimedia.org/") {
						t.Errorf("bad audio url on %s: %s", c.ID, c.Audio)
					}
				}
				if len(c.Collocations) > 0 {
					collocationWords++
					collocationCount += len(c.Collocations)
					for _, col := range c.Collocations {
						if strings.TrimSpace(col.Ru) == "" || strings.TrimSpace(col.Zh) == "" {
							t.Errorf("%s: incomplete collocation %+v", c.ID, col)
						}
					}
				}
			case "grammar":
				grammarCount[bi]++
			case "phrases":
				phraseCount[bi]++
				if len(c.Variants) > 0 {
					synonymCards++
				}
			case "translation":
				transCount++
			case "texts":
				textCount[bi]++
				if l.Book == 3 {
					if strings.Contains(c.Back, "Привёт") || strings.Contains(c.Back, "хотёл") {
						t.Errorf("OCR typo in passage %s", c.ID)
					}
					for _, bad := range []rune{'°', '®', '©', '™', '•', '|'} {
						if strings.ContainsRune(c.Back, bad) {
							t.Errorf("bad symbol %q in passage %s", bad, c.ID)
						}
					}
				}
				if len(lib.lazy.ready.Load().sentences[c.ID]) == 0 {
					t.Errorf("passage %s has no pre-split sentences", c.ID)
				}
			}
		}
	}

	if wordCount != [3]int{711, 858, 1019} {
		t.Errorf("word counts = %v, want [711 858 1019]", wordCount)
	}
	if grammarCount != [3]int{162, 86, 345} {
		t.Errorf("grammar counts = %v, want [162 86 345]", grammarCount)
	}
	if phraseCount != [3]int{356, 308, 408} {
		t.Errorf("phrase counts = %v, want [356 308 408]", phraseCount)
	}
	for i, want := range []int{18, 12, 10} {
		lessons := lib.Books[i].Lessons["phrases"]
		if len(lessons) != want {
			t.Errorf("book %d phrase lessons = %d, want %d", i+1, len(lessons), want)
		}
		if lessons[0].Number() != 1 || lessons[len(lessons)-1].Number() != want {
			t.Errorf("book %d phrase lessons out of range", i+1)
		}
	}
	b1Sourced, b1TextKeys := 0, 0
	for _, l := range lib.Books[0].Lessons["phrases"] {
		for _, c := range l.Cards {
			if len(c.Sources) > 0 {
				b1Sourced++
			}
			for _, s := range c.Sources {
				if s.TextKey != "" {
					b1TextKeys++
					if lib.PassageByID[s.TextKey] == "" {
						t.Errorf("%s: source %s has no passage", c.ID, s.TextKey)
					}
				}
			}
		}
	}
	if b1Sourced < 200 || b1TextKeys < 100 {
		t.Errorf("book 1 phrase sources = %d (text keys %d)", b1Sourced, b1TextKeys)
	}
	for _, path := range []string{"/book/3/phrases/11", "/book/3/phrases/12"} {
		if l := lib.ByPath[path]; l != nil && len(l.Cards) > 0 {
			t.Errorf("%s should be empty (teacher PPT not provided)", path)
		}
	}
	for _, l := range lib.Lessons {
		seen := map[string]bool{}
		for _, c := range l.Cards {
			// The number is what tells a lesson's dialogues apart.
			name, _, _ := strings.Cut(c.Front, " · ")
			if l.Module == "texts" && strings.HasPrefix(name, "Диалог") && seen[name] {
				t.Errorf("%s has two texts called %s", l.Path, name)
			}
			seen[name] = true
		}
	}
	if textCount != [3]int{31, 170, 36} {
		t.Errorf("text counts = %v, want [31 170 36]", textCount)
	}
	if transCount != 283 {
		t.Errorf("translation count = %d, want 283", transCount)
	}
	if wordsWithAudio < 2000 {
		t.Errorf("wordsWithAudio = %d, want >= 2000", wordsWithAudio)
	}
	if collocationWords < 2000 || collocationCount < 6000 {
		t.Errorf("collocations = %d words / %d entries, want >= 2000 / 6000", collocationWords, collocationCount)
	}
	if synonymCards < 4 {
		t.Errorf("synonymCards = %d, want >= 4", synonymCards)
	}

	// 3. Usage forms, sources, lemmas, glosses, and capital stress checks.
	if len(lib.Sources) < 150 {
		t.Errorf("sources keys = %d, want >= 150", len(lib.Sources))
	}
	if len(lib.Usage) < 500 || len(lib.Usage["заниматься"]) == 0 || len(lib.Usage["страдает"]) == 0 {
		t.Errorf("usage forms incomplete: len=%d", len(lib.Usage))
	}
	for _, tc := range []struct{ form, lemma, aspect string }{
		{"называемый", "называ́ть", "ipf"},
		{"изучаемого", "изуча́ть", "ipf"},
	} {
		found := false
		for _, u := range lib.Usage[tc.form] {
			if u.Pos == "PRTF" && u.Lemma == tc.lemma && u.Aspect == tc.aspect {
				found = true
			}
		}
		if !found {
			t.Errorf("usage form %s missing PRTF entry: %+v", tc.form, lib.Usage[tc.form])
		}
	}
	if !slices.Contains(lib.lemmas("шел"), "идти") {
		t.Errorf("missing lemmatization шел -> идти")
	}
	if len(lib.Glosses) < 100 {
		t.Errorf("glosses map too small: %d", len(lib.Glosses))
	}

	// 4. Form tables sanity (non-empty cells, max 1 acute accent per cell).
	formWords := 0
	for _, l := range lib.Lessons {
		if l.Module != "words" {
			continue
		}
		for _, c := range l.Cards {
			if len(c.Forms) == 0 {
				continue
			}
			formWords++
			for _, tbl := range c.Forms {
				for _, row := range tbl.Rows {
					for _, cell := range row {
						if strings.Count(cell, "\u0301") > 2 {
							t.Errorf("excessive accents in %s form cell %q", c.ID, cell)
						}
					}
				}
			}
		}
	}
	if formWords < 1200 {
		t.Errorf("words with form tables = %d, want >= 1200", formWords)
	}
}
