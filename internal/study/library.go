// Package study loads Korpus exports and keeps stable card IDs across editions.
package study

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

type Card struct {
	ID, Front, Back, Note, Audio string
	Examples                     []string
	Collocations                 []Collocation
	Exercise                     *Exercise
	Forms                        []FormTable
	Infinitive, Key              string
	Detail                       [][2]string
	SearchText, Tag              string
	Grammar                      []string
	Sources                      []Source
	Variants                     []string
	Phrase                       *Phrase
}

type Collocation struct {
	Ru, Zh string
}

// FormTable is one block of a word's paradigm. Its first column names the row.
type FormTable struct {
	Head []string
	Rows [][]string
}

type Exercise struct {
	Full, Zh, Rule, HintNote, Src, SecShort, SecTitle string
	Cue, Note, Trap                                   string
	Sec                                               int
	Concept                                           string
	Points                                            []string
}

type Lesson struct {
	Topic                       string
	Path, Title, Module, DeckID string
	Book                        int
	Cards                       []Card
}

// Number is the lesson's place in its book.
func (l *Lesson) Number() int {
	n, _ := strconv.Atoi(l.Path[strings.LastIndexByte(l.Path, '/')+1:])
	return n
}

type Book struct {
	Title       string
	LessonCount int
	Lessons     map[string][]*Lesson
}

type Library struct {
	Books       [3]Book
	ByPath      map[string]*Lesson
	Lessons     []*Lesson
	Sources     map[string][]Source
	Usage       map[string][]Usage
	Lemmas      map[string][]string // as the exports have them; a packed course has forms
	Glosses     map[string][]Gloss  // Chinese terms of a passage, with the Russian they stand for
	PassageByID map[string]string
	Current     string
	Versions    []Version

	lazy  *lazy
	forms *wordForms
}

var Modules = []string{"words", "phrases", "translation", "grammar", "texts"}
var Names = map[string]string{"words": "单词", "phrases": "词组", "grammar": "语法", "translation": "翻译", "texts": "课文"}

func Plain(s string) string { return strings.ReplaceAll(s, "́", "") }

// Exports contain one or more window.NAME = JSON assignments. Decode only the
// JSON value, never the surrounding JavaScript or any subsequent assignment.
func read(files fs.FS, name, key string, dst any) error {
	b, err := fs.ReadFile(files, name+".js")
	if err != nil {
		return err
	}
	_, value, ok := bytes.Cut(b, []byte("window."+key+" = "))
	if !ok {
		return fmt.Errorf("%s: missing %s", name, key)
	}
	if err := json.NewDecoder(bytes.NewReader(value)).Decode(dst); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Load reads the packed course. The program has no other reader in it, which would
// only add to the download.
func Load(files fs.FS) (*Library, error) {
	raw, err := fs.ReadFile(files, "library.yaka")
	if err != nil {
		return nil, err
	}
	return DecodeBinary(raw)
}

// LoadLegacyJS reads the legacy window.NAME = JSON exports (used by cmd/yaka
// when packing Korpus exports into library.yaka).
func LoadLegacyJS(files fs.FS) (*Library, error) {
	lib := &Library{ByPath: make(map[string]*Lesson), lazy: &lazy{}}
	for i := 1; i <= 3; i++ {
		book := &lib.Books[i-1]
		book.Title = fmt.Sprintf("大学俄语 %d", i)
		book.Lessons = make(map[string][]*Lesson)
		add := func(module string, n int, card Card) {
			book.LessonCount = max(book.LessonCount, n)
			path := fmt.Sprintf("/book/%d/%s/%d", i, module, n)
			l := lib.ByPath[path]
			if l == nil {
				l = &Lesson{Path: path, Book: i, Module: module, Title: fmt.Sprintf("第 %d 课", n)}
				if module == "phrases" {
					l.DeckID = fmt.Sprintf("lesson%d", n)
					if i == 1 {
						l.DeckID = fmt.Sprintf("b1-%d", n)
					} else if i == 2 {
						l.DeckID = fmt.Sprintf("b2-%d", n)
					}
				}
				lib.ByPath[path] = l
				lib.Lessons = append(lib.Lessons, l)
				book.Lessons[module] = append(book.Lessons[module], l)
			}
			l.Cards = append(l.Cards, card)
		}
		if err := loadBook(files, i, add); err != nil {
			return nil, err
		}
		// The words come in the order they were collected, not by lesson.
		for _, list := range book.Lessons {
			slices.SortFunc(list, func(x, y *Lesson) int { return x.Number() - y.Number() })
		}
	}
	if err := lib.loadIndex(files); err != nil {
		return nil, err
	}
	lib.PassageByID = make(map[string]string, 256)
	for _, l := range lib.Lessons {
		if l.Module == "texts" {
			for _, card := range l.Cards {
				lib.PassageByID[card.ID] = card.Back
			}
		}
	}
	return lib, nil
}

type passage struct {
	ID, Unit, Kind, Number, Title, Text, PDF, Page string
	PDFPage                                        any
	Lesson                                         int
}

type table struct {
	H []string
	R [][]string
	P *table
	I string
}

func (t table) forms() []FormTable {
	var out []FormTable
	if len(t.R) > 0 {
		out = append(out, FormTable{t.H, t.R})
	}
	if t.P != nil {
		out = append(out, t.P.forms()...)
	}
	return out
}

type addCard func(module string, lesson int, card Card)

func loadBook(files fs.FS, book int, add addCard) error {
	suffix, prefix, grammarID := fmt.Sprintf("b%d-", book), fmt.Sprintf("B%d_", book), fmt.Sprintf("g%d:", book)
	formsFile := "words-" + suffix + "forms"
	if book == 3 {
		suffix, prefix, grammarID, formsFile = "", "", "g:", "word-forms"
	}
	if err := loadWords(files, suffix, prefix, formsFile, add); err != nil {
		return err
	}
	if err := loadGrammar(files, suffix, prefix, grammarID, add); err != nil {
		return err
	}
	if err := loadPhrases(files, book, add); err != nil {
		return err
	}
	if book == 3 {
		if err := loadTranslations(files, add); err != nil {
			return err
		}
	}
	return loadPassages(files, book, prefix, add)
}

func loadWords(files fs.FS, suffix, prefix, formsFile string, add addCard) error {
	var words struct {
		Items []struct {
			ID, Ru, Zh, Pos, Gender, Audio string
			L                              int
			Ex                             []string
			Collocations                   []Collocation
		}
		Bank []struct{ ID, Ru, Zh string }
	}
	if err := read(files, "words-"+suffix+"data", "RU_WORDS_"+prefix+"BOOK", &words); err != nil {
		return err
	}
	var forms map[string]table
	if err := read(files, formsFile, "RU_WORDS_"+prefix+"FORMS", &forms); err != nil {
		return err
	}
	examples := map[string]string{}
	for _, ex := range words.Bank {
		examples[ex.ID] = accent(ex.Ru) + "\n" + ex.Zh
	}
	for _, w := range words.Items {
		note := strings.TrimSpace(w.Pos + " " + w.Gender)
		var lines []string
		for _, id := range w.Ex {
			if examples[id] != "" {
				lines = append(lines, examples[id])
			}
		}
		for i := range w.Collocations {
			w.Collocations[i].Ru = accent(w.Collocations[i].Ru)
		}
		add("words", w.L, Card{ID: "w:" + w.ID, Front: accent(w.Ru), Back: w.Zh, Note: note, Examples: lines, Collocations: w.Collocations, Forms: forms[w.ID].forms(), Infinitive: forms[w.ID].I, Audio: w.Audio})
	}
	return nil
}

func loadGrammar(files fs.FS, suffix, prefix, grammarID string, add addCard) error {
	var grammar struct {
		Units []struct {
			N        int
			Sections []struct {
				Concept string
				Points  []string
			}
			Cards []struct {
				Exercise
				Q, A  string
				Index *int `json:"_gi"`
			}
		}
	}
	if err := read(files, "grammar-"+suffix+"data", "GRAMMAR_"+prefix+"BOOK", &grammar); err != nil {
		return err
	}
	for _, unit := range grammar.Units {
		for j, q := range unit.Cards {
			if q.Index != nil {
				j = *q.Index
			}
			id := fmt.Sprintf("%s%d:%d", grammarID, unit.N, j)
			if q.Sec >= 0 && q.Sec < len(unit.Sections) {
				sec := unit.Sections[q.Sec]
				q.Concept, q.Points = sec.Concept, sec.Points
			}
			add("grammar", unit.N, Card{ID: id, Front: q.Q, Back: q.A, Exercise: &q.Exercise, Note: strings.TrimSpace(q.Zh + "\n" + q.Rule)})
		}
	}
	return nil
}

func loadPhrases(files fs.FS, book int, add addCard) error {
	// Book 3 predates the other exports, with lesson 4 stored as deck.js.
	for n := 1; n <= []int{18, 12, 12}[book-1]; n++ {
		name, key := "lesson"+strconv.Itoa(n), "LESSON"+strconv.Itoa(n)
		switch {
		case book == 1:
			name, key = "b1"+name, "B1_"+key
		case book == 2:
			name, key = "b2"+name, "B2_"+key
		case n == 4:
			name, key = "deck", "DECK"
		}
		var deck struct {
			Cards []Phrase
		}
		if err := read(files, name, "RU_ZH_"+key, &deck); errors.Is(err, fs.ErrNotExist) {
			continue // no phrases picked for this lesson (data/phrase-picks.json)
		} else if err != nil {
			return err
		}
		for _, p := range deck.Cards {
			card, err := p.Card()
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			add("phrases", n, card)
		}
	}
	return nil
}

func loadTranslations(files fs.FS, add addCard) error {
	var tr struct {
		Items []struct {
			ID, Ru, Zh, ZhFull, Type, Part string
			Ex                             any
			Us1, Us2                       int
			Variants                       []struct{ From, To string }
			L                              int
		}
	}
	if err := read(files, "translations-b3-data", "RU_TRANSLATIONS_B3", &tr); err != nil {
		return err
	}
	for _, t := range tr.Items {
		card := Card{ID: "tr:" + t.ID, Front: t.Zh, Back: accent(t.Ru), Note: t.ZhFull}
		kind := "翻译"
		if t.Type == "order" {
			kind = "连词成句"
			card.Tag = kind
		}
		source := fmt.Sprintf("《大学俄语 3》第 %d 课", t.L)
		if ex := fmt.Sprint(t.Ex); t.Ex != nil && ex != "" {
			source += " · 练习 " + ex
		}
		card.Detail = [][2]string{{"题型", kind}, {"类别", t.Part}, {"来源", source}}
		if ru := []rune(t.Ru); t.Us1 >= 0 && t.Us1 < t.Us2 && t.Us2 <= len(ru) {
			card.Key = accent(string(ru[t.Us1:t.Us2]))
		}
		for _, v := range t.Variants {
			if v.From != "" && v.To != "" {
				card.Variants = append(card.Variants, accent(v.From+" → "+v.To))
			}
		}
		add("translation", t.L, card)
	}
	return nil
}

func loadPassages(files fs.FS, book int, prefix string, add addCard) error {
	var texts []passage
	if book == 3 {
		var body map[string]string
		var extra struct {
			Sections []passage
			Texts    map[string]string
		}
		if err := read(files, "sources", "RU_ZH_SOURCE_SECTIONS", &texts); err != nil {
			return err
		}
		if err := read(files, "sources", "RU_ZH_SOURCE_TEXTS", &body); err != nil {
			return err
		}
		if err := read(files, "extra-texts", "RU_ZH_EXTRA_TEXTS", &extra); err != nil {
			return err
		}
		texts = append(texts, extra.Sections...)
		for j, p := range texts {
			if _, err := fmt.Sscanf(p.Unit, "第 %d 课", &texts[j].Lesson); err != nil {
				return fmt.Errorf("%s: %w", p.ID, err)
			}
			texts[j].Text = body[p.ID]
			if texts[j].Text == "" {
				texts[j].Text = extra.Texts[p.ID]
			}
		}
	} else if err := read(files, fmt.Sprintf("texts-b%d-data", book), "RU_ZH_TEXTS_"+prefix+"SECTIONS", &texts); err != nil {
		return err
	}
	// Korpus titles a lesson's own dialogues Урок 1 · Диалог 2. What else it files as a
	// dialogue there are set phrases and exercises, which go by their title alone.
	numbered := map[int]bool{}
	for _, p := range texts {
		if strings.HasPrefix(p.Title, "Урок ") && strings.Contains(p.Title, " · Диалог") {
			numbered[p.Lesson] = true
		}
	}
	for _, p := range texts {
		if p.Text == "" {
			return fmt.Errorf("empty passage: %s", p.ID)
		}
		title := strings.TrimSpace(p.Title)
		if strings.HasPrefix(title, "Урок ") {
			_, title, _ = strings.Cut(title, " · ")
		}
		label := strings.NewReplacer("课文", "Текст", "对话", "Диалог").Replace(p.Number)
		if title != "" && numbered[p.Lesson] && strings.HasPrefix(label, "Диалог") {
			label = ""
		}
		if title == "" {
			title = label
		} else if !strings.HasPrefix(title, "Диалог") && !strings.HasPrefix(title, "Текст") && label != "" {
			title = strings.TrimSuffix(label, " 1") + " · " + title
		}
		card := Card{ID: p.ID, Front: title, Back: accent(p.Text)}
		if p.PDF != "" {
			card.Sources = []Source{{PDF: p.PDF, Page: p.Page, PDFPage: p.PDFPage}}
		}
		add("texts", p.Lesson, card)
	}
	return nil
}
