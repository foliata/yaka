package study

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

type Deck struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle,omitempty"`
	Tag      string   `json:"tag,omitempty"`
	Cards    []Phrase `json:"cards"`
}

type Phrase struct {
	Ru         string   `json:"ru"`
	Zh         string   `json:"zh"`
	Tag        string   `json:"tag,omitempty"`
	Note       string   `json:"note,omitempty"`
	Grammar    Labels   `json:"grammar,omitempty"`
	Words      []Word   `json:"words,omitempty"`
	Sources    []Source `json:"sources,omitempty"`
	RuVariants []Phrase `json:"ruVariants,omitempty"`
}

type Word struct {
	Text, Lead, Punct string
	Stress            *int
	Grammar           Labels
}

type Labels []string

func (l *Labels) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		if s != "" {
			*l = strings.Split(s, "|")
		}
		return nil
	}
	var values []json.RawMessage
	if err := json.Unmarshal(b, &values); err != nil {
		return err
	}
	for _, v := range values {
		var label string
		if json.Unmarshal(v, &label) != nil {
			var group []string
			if err := json.Unmarshal(v, &group); err != nil {
				return err
			}
			label = strings.Join(group, " · ")
		}
		*l = append(*l, label)
	}
	return nil
}

func (p Phrase) Card() (Card, error) {
	ru := accent(strings.TrimSpace(p.Ru))
	zh := strings.TrimSpace(p.Zh)
	grammar := p.Grammar
	if len(p.Words) > 0 {
		var words, labels []string
		for _, w := range p.Words {
			letters := []rune(Plain(w.Text))
			t := w.Text
			if w.Stress != nil && *w.Stress >= 0 && *w.Stress < len(letters) && !strings.ContainsRune("ёЁ", letters[*w.Stress]) {
				i := *w.Stress + 1
				t = string(letters[:i]) + "́" + string(letters[i:])
			}
			words = append(words, w.Lead+t+w.Punct)
			labels = append(labels, strings.Join(w.Grammar, " · "))
		}
		original := strings.Join(words, " ")
		if ru == "" || Plain(original) == ru {
			ru = original
		}
		if len(grammar) == 0 {
			grammar = labels
		}
	}
	if ru == "" || zh == "" {
		return Card{}, errors.New("每张卡都需要俄语和中文")
	}
	card := Card{Phrase: &p, ID: "p:" + Plain(ru) + "\x01" + zh, Front: ru, Back: zh, Note: p.Note, Tag: p.Tag, Grammar: grammar, Sources: p.Sources}
	for _, v := range p.RuVariants {
		if v.Ru != "" {
			card.Variants = append(card.Variants, strings.TrimSpace(accent(v.Ru)+"  "+v.Zh))
		}
	}
	return card, nil
}

func DeckPath(id string) string {
	for _, kind := range []struct {
		prefix, path string
		count        int
	}{{"lesson", "/book/3/phrases/", 12}, {"b2-", "/book/2/phrases/", 12}, {"b1-", "/book/1/phrases/", 18}} {
		number, ok := strings.CutPrefix(id, kind.prefix)
		n, err := strconv.Atoi(number)
		if ok && err == nil && n > 0 && n <= kind.count && strconv.Itoa(n) == number {
			return kind.path + number
		}
	}
	return "/deck/" + url.PathEscape(id)
}

// WithDecks overlays edits on an immutable course so restoring a backup can undo deletions.
func (base *Library) WithDecks(decks []Deck, deleted map[string]bool) (*Library, error) {
	if len(decks) > 0 || len(deleted) > 0 {
		base.EnsureIndex()
	}
	lib := Library{
		Books:       base.Books,
		ByPath:      make(map[string]*Lesson, len(base.ByPath)),
		Sources:     base.Sources,
		Usage:       base.Usage,
		Lemmas:      base.Lemmas,
		Glosses:     base.Glosses,
		Sentences:   base.Sentences,
		PassageByID: base.PassageByID,
		Current:     base.Current,
		Versions:    base.Versions,
		auxRaw:      base.auxRaw,
		index:       base.index,
		customIdx:   len(decks) > 0 || len(deleted) > 0,
	}
	lib.Lessons = nil
	for i, b := range base.Books {
		lib.Books[i].Lessons = map[string][]*Lesson{}
		for k, v := range b.Lessons {
			if k != "phrases" {
				lib.Books[i].Lessons[k] = v
			}
		}
	}
	overrides := map[string]Deck{}
	for _, d := range decks {
		if _, ok := overrides[d.ID]; ok || d.ID == "" || d.ID == "plan" || len(d.Cards) == 0 {
			return nil, errors.New("卡组为空或编号重复")
		}
		overrides[d.ID] = d
	}
	add := func(l *Lesson) error {
		if l.DeckID != "" && deleted[l.DeckID] {
			return nil
		}
		if d, ok := overrides[l.DeckID]; ok {
			copy := *l
			l = &copy
			l.Cards = nil
			if d.Title != "" {
				l.Title = d.Title
			}
			for _, p := range d.Cards {
				card, err := p.Card()
				if err != nil {
					return err
				}
				lib.indexCard(&card)
				l.Cards = append(l.Cards, card)
			}
			delete(overrides, l.DeckID)
		}
		lib.ByPath[l.Path] = l
		lib.Lessons = append(lib.Lessons, l)
		if l.Module == "phrases" && l.Book > 0 {
			b := &lib.Books[l.Book-1]
			b.Lessons["phrases"] = append(b.Lessons["phrases"], l)
		}
		return nil
	}
	for _, l := range base.Lessons {
		if err := add(l); err != nil {
			return nil, err
		}
	}
	for _, d := range decks {
		if _, ok := overrides[d.ID]; ok {
			if err := add(&Lesson{Path: DeckPath(d.ID), Title: d.ID, Module: "phrases", DeckID: d.ID}); err != nil {
				return nil, err
			}
		}
	}
	return &lib, nil
}
