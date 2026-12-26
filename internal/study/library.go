// Package study reads the same Korpus exports and progress IDs as the web tools.
package study

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
)

type Card struct {
	ID, Front, Back, Note, Audio string
	Forms                        [][]string
	SearchText                   string
}

type Lesson struct {
	Path, Title, Module string
	Book                int
	Cards               []Card
}

type Book struct {
	Title       string
	LessonCount int
	Lessons     map[string][]*Lesson
}

type Library struct {
	Books   [3]Book
	ByPath  map[string]*Lesson
	Lessons []*Lesson
}

var Modules = []string{"words", "phrases", "grammar", "translation", "texts"}
var Names = map[string]string{"words": "单词", "phrases": "词组", "grammar": "语法", "translation": "翻译", "texts": "课文与对话"}
var stress = regexp.MustCompile("\\[([А-Яа-яЁё])\\]")

func accent(s string) string { return stress.ReplaceAllString(s, "$1́") }
func Plain(s string) string  { return strings.ReplaceAll(s, "́", "") }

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

func Normalize(s string) string {
	return strings.ReplaceAll(strings.ToLower(Plain(strings.TrimSpace(s))), "ё", "е")
}

func Load(files fs.FS) (*Library, error) {
	lib := &Library{ByPath: make(map[string]*Lesson)}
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
				lib.ByPath[path] = l
				lib.Lessons = append(lib.Lessons, l)
				book.Lessons[module] = append(book.Lessons[module], l)
			}
			card.SearchText = Normalize(card.Front + " " + card.Back)
			l.Cards = append(l.Cards, card)
		}
		if err := loadBook(files, i, add); err != nil {
			return nil, err
		}
	}
	return lib, nil
}

type passage struct {
	ID, Unit, Number, Title, Text string
	Lesson                        int
}
type table struct {
	H []string
	R [][]string
	P *table
}

func (t table) rows() [][]string {
	if len(t.R) == 0 {
		return nil
	}
	rows := append([][]string{t.H}, t.R...)
	if t.P != nil {
		rows = append(rows, t.P.rows()...)
	}
	return rows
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
		if len(w.Ex) > 0 {
			note = strings.TrimSpace(note + "\n\n" + examples[w.Ex[0]])
		}
		add("words", w.L, Card{ID: "w:" + w.ID, Front: accent(w.Ru), Back: w.Zh, Note: note, Forms: forms[w.ID].rows(), Audio: w.Audio})
	}
	return nil
}

func loadGrammar(files fs.FS, suffix, prefix, grammarID string, add addCard) error {
	var grammar struct {
		Units []struct {
			N     int
			Cards []struct {
				Q, A, Full, Zh, Rule string
				Index                *int `json:"_gi"`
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
			add("grammar", unit.N, Card{ID: id, Front: q.Q, Back: q.A, Note: strings.TrimSpace(q.Full + "\n" + q.Zh + "\n\n" + q.Rule)})
		}
	}
	return nil
}

func loadPhrases(files fs.FS, book int, add addCard) error {
	// Book 3 predates the other exports, with lesson 4 stored as deck.js.
	for n := 1; n <= []int{0, 12, 10}[book-1]; n++ {
		name, key := "lesson"+strconv.Itoa(n), "LESSON"+strconv.Itoa(n)
		if book == 2 {
			name, key = "b2"+name, "B2_"+key
		} else if n == 4 {
			name, key = "deck", "DECK"
		}
		var deck struct {
			Cards []struct{ Ru, Zh, Note string }
		}
		if err := read(files, name, "RU_ZH_"+key, &deck); err != nil {
			return err
		}
		for _, p := range deck.Cards {
			ru := accent(strings.TrimSpace(p.Ru))
			add("phrases", n, Card{ID: "p:" + Plain(ru) + "\x01" + strings.TrimSpace(p.Zh), Front: ru, Back: p.Zh, Note: p.Note})
		}
	}
	return nil
}

func loadTranslations(files fs.FS, add addCard) error {
	var tr struct {
		Items []struct {
			ID, Ru, Zh, ZhFull, SrcNote string
			L                           int
		}
	}
	if err := read(files, "translations-b3-data", "RU_TRANSLATIONS_B3", &tr); err != nil {
		return err
	}
	for _, t := range tr.Items {
		add("translation", t.L, Card{ID: "tr:" + t.ID, Front: t.Zh, Back: accent(t.Ru), Note: strings.TrimSpace(t.ZhFull + "\n" + t.SrcNote)})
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
	for _, p := range texts {
		if p.Text == "" {
			return fmt.Errorf("empty passage: %s", p.ID)
		}
		add("texts", p.Lesson, Card{ID: p.ID, Front: strings.TrimSpace(p.Number + "  " + p.Title), Back: accent(p.Text)})
	}
	return nil
}
