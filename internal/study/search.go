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

type Gloss struct {
	Ru, Zh string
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
	lib.Glosses = map[string][]Gloss{}
	for book, item := range [][2]string{{"text-search", ""}, {"text-search-b1", "_B1"}, {"text-search-b2", "_B2"}} {
		var index struct {
			UnitTitles map[string]string
			Forms      map[string][]string
			Sections   []struct {
				ID     string
				Lemmas []string
				Zh     []Gloss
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
			lib.Glosses[section.ID] = section.Zh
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

func (lib *Library) buildCardSearchText(card *Card) string {
	text := Normalize(strings.Join([]string{card.Front, card.Back, card.Tag, card.Note, strings.Join(card.Examples, " "), strings.Join(card.Variants, " ")}, " "))
	var terms strings.Builder
	terms.WriteString(text)
	var words [32]string
	for _, w := range russianWords(text, words[:0]) {
		for _, lemma := range lib.lemmas(w) {
			terms.WriteByte(' ')
			terms.WriteString(lemma)
		}
	}
	return terms.String()
}

func (lib *Library) indexCard(card *Card) {
	if len(card.Sources) == 0 && card.Phrase != nil {
		card.Sources = lib.Sources[Normalize(card.Front)]
	}
	card.SearchText = lib.buildCardSearchText(card)
}

func (lib *Library) Matches(card Card, q string) bool {
	text := lib.searchText(&card)
	if strings.Contains(text, q) {
		return true
	}
	for _, lemma := range lib.lemmas(q) {
		if lemma != "" && strings.Contains(text, lemma) {
			return true
		}
	}
	return false
}

var sentenceEnd = regexp.MustCompile(`[.!?…]+[»"]*\s+|\n+`)

// Snippet returns the first sentence of a passage that answers the query, and the
// Russian term to mark in it. A Chinese query finds the sentence through the glosses.
func (lib *Library) Snippet(card Card, q string) (sentence, term string) {
	lib.ensureDict()
	var termsBuf [4]string
	terms := append(termsBuf[:0], q)
	for _, g := range lib.Glosses[card.ID] {
		if strings.Contains(Normalize(g.Zh), q) {
			terms = append(terms, Normalize(g.Ru))
		}
	}
	var sents []Sentence
	if idx := lib.lazy.ready.Load(); idx != nil {
		sents = idx.sentences[card.ID]
	}
	if len(sents) > 0 {
		for _, term := range terms {
			cyr := hasCyrillic(term)
			var wantBuf [8]string
			var want []string
			if cyr {
				want = russianWords(term, wantBuf[:0])
			}
			for _, s := range sents {
				if strings.Contains(s.Norm, term) {
					return s.Raw, term
				}
				if len(want) > 0 {
					// Fast pre-check via pre-expanded sentence Search before exact word check.
					allFound := true
					for _, w := range want {
						if !strings.Contains(s.Search, w) {
							matchedLemma := false
							for _, l := range lib.lemmas(w) {
								if l != "" && strings.Contains(s.Search, l) {
									matchedLemma = true
									break
								}
							}
							if !matchedLemma {
								allFound = false
								break
							}
						}
					}
					if allFound && lib.hasWordsNorm(s.Norm, term) {
						return s.Raw, term
					}
				}
			}
		}
		return "", q
	}
	text := card.Back
	for _, term := range terms {
		cyr := hasCyrillic(term)
		start := 0
		for start < len(text) {
			end := len(text)
			if loc := sentenceEnd.FindStringIndex(text[start:]); loc != nil {
				end = start + loc[1]
			}
			s := strings.TrimSpace(text[start:end])
			ns := Normalize(s)
			if strings.Contains(ns, term) || (cyr && lib.hasWordsNorm(ns, term)) {
				return s, term
			}
			start = end
		}
	}
	return "", q
}

// hasWordsNorm reports whether every word of term occurs in normalized s in some form.
func (lib *Library) hasWordsNorm(normS, term string) bool {
	var wantBuf [8]string
	want := russianWords(term, wantBuf[:0])
	if len(want) == 0 {
		return false
	}
	var haveBuf [32]string
	have := russianWords(normS, haveBuf[:0])
	for _, w := range want {
		if !slices.ContainsFunc(have, func(h string) bool { return lib.SameWord(w, h) }) {
			return false
		}
	}
	return true
}

// SameWord compares two normalized forms by their dictionary words.
func (lib *Library) SameWord(a, b string) bool {
	lib.ensureDict()
	if a == b || slices.Contains(lib.lemmas(a), b) || slices.Contains(lib.lemmas(b), a) {
		return true
	}
	return slices.ContainsFunc(lib.lemmas(a), func(l string) bool { return slices.Contains(lib.lemmas(b), l) })
}
