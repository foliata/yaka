package study

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

type Version struct {
	Version, Label, Title, Date string
	Items                       []string
}

type Source struct {
	Book, Unit, Kind, Number, Title, Page, PDF, TextKey, Text, Quote, Tier string
	PDFPage                                                                any
}

type Usage struct{ Lemma, Pos, Zh, Aspect, Partner string }

var RussianWord = regexp.MustCompile("[А-Яа-яЁё́-]+")

func (lib *Library) loadIndex(files fs.FS) error {
	var history struct {
		Current  string
		Versions []Version
	}
	if err := read(files, "versions", "RU_ZH_VERSIONS", &history); err != nil {
		return err
	}
	lib.Current, lib.Versions = history.Current, history.Versions
	lib.Sources = map[string][]Source{}
	for _, item := range [][2]string{{"sources", "RU_ZH_SOURCES"}, {"phrase-sources", "RU_PHRASE_SOURCES_EXTRA"}} {
		var sources map[string][]Source
		if err := read(files, item[0], item[1], &sources); err != nil {
			return err
		}
		for k, v := range sources {
			key := Normalize(k)
			lib.Sources[key] = append(lib.Sources[key], v...)
		}
	}
	var usage struct{ Forms map[string][]Usage }
	if err := read(files, "usage-forms", "RU_ZH_USAGE_FORMS", &usage); err != nil {
		return err
	}
	lib.Usage = usage.Forms
	lib.Lemmas = map[string][]string{}
	var base map[string]string
	if err := read(files, "lemmas", "RU_ZH_LEMMAS", &base); err != nil {
		return err
	}
	for form, word := range base {
		lib.Lemmas[Normalize(form)] = []string{Normalize(word)}
	}
	sections := map[string]string{}
	for book, item := range [][2]string{{"text-search", ""}, {"text-search-b1", "_B1"}, {"text-search-b2", "_B2"}} {
		var index struct {
			UnitTitles map[string]string
			Forms      map[string][]string
			Sections   []struct {
				ID     string
				Lemmas []string
				Zh     []struct{ Ru, Zh string }
			}
		}
		if err := read(files, item[0], "RU_ZH_TEXT_SEARCH"+item[1], &index); err != nil {
			return err
		}
		for _, l := range lib.Lessons {
			if l.Book == []int{3, 1, 2}[book] {
				l.Topic = index.UnitTitles[l.Title]
			}
		}
		for form, lemmas := range index.Forms {
			for _, id := range lemmas {
				word, _, _ := strings.Cut(id, ".")
				k := Normalize(form)
				lib.Lemmas[k] = append(lib.Lemmas[k], Normalize(word))
			}
		}
		for _, section := range index.Sections {
			terms := section.Lemmas
			for _, meaning := range section.Zh {
				terms = append(terms, meaning.Ru, meaning.Zh)
			}
			sections[section.ID] = Normalize(strings.Join(terms, " "))
		}
	}
	for form, entries := range lib.Usage {
		for _, e := range entries {
			k := Normalize(form)
			lib.Lemmas[k] = append(lib.Lemmas[k], Normalize(e.Lemma))
		}
	}
	for k, v := range lib.Lemmas {
		slices.Sort(v)
		lib.Lemmas[k] = slices.Compact(v)
	}
	for _, l := range lib.Lessons {
		for i := range l.Cards {
			card := &l.Cards[i]
			lib.indexCard(card)
			if l.Module == "texts" {
				card.SearchText += " " + sections[card.ID]
			}
		}
	}
	return nil
}

func (lib *Library) indexCard(card *Card) {
	if len(card.Sources) == 0 && card.Phrase != nil {
		card.Sources = lib.Sources[Normalize(card.Front)]
	}
	text := Normalize(strings.Join([]string{card.Front, card.Back, card.Tag, card.Note, strings.Join(card.Examples, " "), strings.Join(card.Variants, " ")}, " "))
	var terms strings.Builder
	terms.WriteString(text)
	for _, w := range RussianWord.FindAllString(text, -1) {
		for _, lemma := range lib.Lemmas[w] {
			terms.WriteString(" " + lemma)
		}
	}
	card.SearchText = terms.String()
}

func (lib *Library) Matches(card Card, q string) bool {
	if strings.Contains(card.SearchText, q) {
		return true
	}
	for _, lemma := range lib.Lemmas[q] {
		if lemma != "" && strings.Contains(card.SearchText, lemma) {
			return true
		}
	}
	return false
}
