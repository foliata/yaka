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
	Ru, Zh         string
	NormRu, NormZh string `json:"-"`
}

type Usage struct{ Lemma, Pos, Zh, Aspect, Partner, Gov string }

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
		for _, lemma := range lib.Lemmas[w] {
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
	lib.EnsureIndex()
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

// Search returns all matching cards in lesson order using the prebuilt trigram
// and CJK-bigram inverted index when available, with 100% exact recall.
func (lib *Library) Search(module string, sourcesOnly bool, q string) []SearchHit {
	if q == "" {
		return nil
	}
	lib.EnsureIndex()
	if lib.index == nil || lib.customIdx {
		return lib.searchLinear(module, sourcesOnly, q)
	}
	idx := lib.index
	var termsBuf [8]string
	terms := append(termsBuf[:0], q)
	for _, lemma := range lib.Lemmas[q] {
		if lemma != "" && !slices.Contains(terms, lemma) {
			terms = append(terms, lemma)
		}
	}
	// Check whether every expanded term can be served by the trigram/CJK-bigram index.
	var gramsBuf [32]uint64
	for _, t := range terms {
		if _, ok := appendQueryGrams(t, gramsBuf[:0]); !ok {
			return lib.searchLinear(module, sourcesOnly, q)
		}
	}

	var matched []uint32
	var scratch []uint32
	var spansBuf [32]postingSpan
	for ti, term := range terms {
		grams, _ := appendQueryGrams(term, gramsBuf[:0])
		if len(grams) == 0 {
			continue
		}
		spans := spansBuf[:0]
		missing := false
		for _, g := range grams {
			sp, ok := idx.postings[g]
			if !ok || sp.Len == 0 {
				missing = true
				break
			}
			spans = append(spans, sp)
		}
		if missing {
			continue
		}
		slices.SortFunc(spans, func(a, b postingSpan) int {
			if a.Len < b.Len {
				return -1
			}
			if a.Len > b.Len {
				return 1
			}
			return 0
		})
		limit := min(len(spans), 4)
		first := idx.postingData[spans[0].Off : spans[0].Off+spans[0].Len]
		cands := first
		if limit > 1 {
			scratch = append(scratch[:0], first...)
			for si := 1; si < limit && len(scratch) > 0; si++ {
				other := idx.postingData[spans[si].Off : spans[si].Off+spans[si].Len]
				scratch = intersectSorted(scratch, other)
			}
			cands = scratch
		}
		for _, docID := range cands {
			ref := idx.refs[docID]
			l := lib.Lessons[ref.LessonIdx]
			if module != "" && l.Module != module {
				continue
			}
			card := l.Cards[ref.CardIdx]
			if sourcesOnly && (len(card.Sources) == 0 || l.Module == "texts") {
				continue
			}
			if !strings.Contains(card.SearchText, term) {
				continue
			}
			if l.Module == "texts" {
				nf, ok := idx.normFront[docID]
				if !ok {
					nf = Normalize(card.Front)
				}
				if !strings.Contains(nf, q) {
					if sentence, _ := lib.Snippet(card, q); sentence == "" {
						continue
					}
				}
			}
			matched = append(matched, docID)
		}
		if ti > 0 && len(matched) > 1 {
			slices.Sort(matched)
			matched = slices.Compact(matched)
		}
	}
	if len(matched) == 0 {
		return nil
	}
	out := make([]SearchHit, len(matched))
	for i, docID := range matched {
		ref := idx.refs[docID]
		out[i] = SearchHit{Lesson: lib.Lessons[ref.LessonIdx], Index: int(ref.CardIdx)}
	}
	return out
}

func (lib *Library) searchLinear(module string, sourcesOnly bool, q string) []SearchHit {
	var out []SearchHit
	for _, l := range lib.Lessons {
		if module != "" && l.Module != module {
			continue
		}
		for i, card := range l.Cards {
			if sourcesOnly && (len(card.Sources) == 0 || l.Module == "texts") {
				continue
			}
			if !lib.Matches(card, q) {
				continue
			}
			if l.Module == "texts" && !strings.Contains(Normalize(card.Front), q) {
				if sentence, _ := lib.Snippet(card, q); sentence == "" {
					continue
				}
			}
			out = append(out, SearchHit{Lesson: l, Index: i})
		}
	}
	return out
}

func utf8RuneCountAtLeast2(s string) bool {
	n := 0
	for range s {
		n++
		if n >= 2 {
			return true
		}
	}
	return false
}

func intersectSorted(a, b []uint32) []uint32 {
	out := a[:0]
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if a[i] == b[j] {
			out = append(out, a[i])
			i++
			j++
		} else if a[i] < b[j] {
			i++
		} else {
			j++
		}
	}
	return out
}

var sentenceEnd = regexp.MustCompile(`[.!?…]+[»"]*\s+|\n+`)

// Snippet returns the first sentence of a passage that answers the query, and the
// Russian term to mark in it. A Chinese query finds the sentence through the glosses.
func (lib *Library) Snippet(card Card, q string) (sentence, term string) {
	lib.EnsureIndex()
	var termsBuf [4]string
	terms := append(termsBuf[:0], q)
	for _, g := range lib.Glosses[card.ID] {
		nzh := g.NormZh
		if nzh == "" {
			nzh = Normalize(g.Zh)
		}
		if strings.Contains(nzh, q) {
			nru := g.NormRu
			if nru == "" {
				nru = Normalize(g.Ru)
			}
			terms = append(terms, nru)
		}
	}
	if sents := lib.Sentences[card.ID]; len(sents) > 0 {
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
							for _, l := range lib.Lemmas[w] {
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
	lib.EnsureIndex()
	if a == b || slices.Contains(lib.Lemmas[a], b) || slices.Contains(lib.Lemmas[b], a) {
		return true
	}
	return slices.ContainsFunc(lib.Lemmas[a], func(l string) bool { return slices.Contains(lib.Lemmas[b], l) })
}
