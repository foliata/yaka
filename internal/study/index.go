package study

import (
	"cmp"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// lazy holds what the first screen does not need. The dictionary (usage, lemmas,
// sources, glosses) and the search index are read in slices while the reader sits
// idle, or in one go when they are wanted before that.
type lazy struct {
	aux   []byte
	dict  sync.Once
	hurry atomic.Bool       // someone waits for the dictionary
	later atomic.Bool       // the dictionary comes on its own (Supply)
	extra map[string]string // search terms of a passage beyond its own text
	mu    sync.Mutex
	build *indexer
	ready atomic.Pointer[searchIndex]
	strs  []string // the string table of the course, which aux goes on with
}

type searchIndex struct {
	refs      []CardRef
	texts     []string // search text of each card in refs
	fronts    []string // normalized fronts
	grams     gramTable
	sentences map[string][]Sentence
}

// slice is how long background work holds the page at a time.
const slice = 4 * time.Millisecond

// EnsureIndex finishes the dictionary and the search index now.
func (lib *Library) EnsureIndex() {
	for !lib.step(time.Hour) {
	}
}

// Ready reports whether Search can answer without building anything first.
func (lib *Library) Ready() bool { return lib.lazy.ready.Load() != nil }

// WarmDict reads the dictionary in slices of a few milliseconds and rests between
// them, so that the page keeps answering. Run it on its own goroutine.
func (lib *Library) WarmDict() {
	if lib.lazy.later.Load() {
		return
	}
	lib.lazy.dict.Do(lib.readDict)
}

// Warm goes on to build the search index the same way.
func (lib *Library) Warm() {
	lib.WarmDict()
	for !lib.step(slice) {
		time.Sleep(time.Millisecond)
	}
}

func (lib *Library) step(budget time.Duration) bool {
	z := lib.lazy
	if z.ready.Load() != nil {
		return true
	}
	lib.ensureDict()
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.ready.Load() != nil {
		return true
	}
	if z.build == nil {
		z.build = newIndexer(lib)
	}
	start := time.Now()
	for z.build.next() {
		if time.Since(start) >= budget {
			return false
		}
	}
	z.ready.Store(&z.build.out)
	z.build = nil
	return true
}

// Split cuts a packed course in two: what Load needs, and the dictionary, a fifth of the
// whole, which a browser fetches afterwards and hands to Supply.
func Split(raw []byte) (course, dict []byte) {
	end := headerSize + int(binary.LittleEndian.Uint32(raw[headerSize-4:]))
	return raw[:end:end], raw[end:]
}

// Supply hands over the dictionary of a course loaded without it. Until then words have
// no entries, and only the same form counts as the same word.
func (lib *Library) Supply(dict []byte) {
	if lib.lazy.later.Load() {
		lib.lazy.aux = dict
		lib.lazy.later.Store(false)
	}
}

// Whole reports whether the dictionary is here.
func (lib *Library) Whole() bool { return !lib.lazy.later.Load() }

func (lib *Library) ensureDict() {
	if lib.lazy.later.Load() {
		return
	}
	lib.lazy.hurry.Store(true)
	lib.lazy.dict.Do(lib.readDict)
}

func (lib *Library) readDict() {
	if len(lib.lazy.aux) == 0 {
		return
	}
	if err := lib.decodeDict(lib.lazy.aux, lib.lazy.strs); err != nil {
		// A damaged dictionary leaves the course readable without lookups.
		lib.Sources, lib.Usage, lib.forms, lib.Glosses, lib.lazy.extra = nil, nil, nil, nil, nil
	}
	lib.lazy.aux, lib.lazy.strs = nil, nil
}

func (lib *Library) decodeDict(raw []byte, before []string) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("corrupt dictionary in library.yaka")
		}
	}()
	r, err := openRawBlock(raw, before)
	if err != nil {
		return err
	}
	count := func(minBytes int) int {
		n := int(r.uvarint())
		if r.err == nil && (n < 0 || n > len(raw)/minBytes) {
			r.err = errors.New("corrupt count in library.yaka")
		}
		if r.err != nil {
			return 0
		}
		return n
	}
	start, entries := time.Now(), 0
	rest := func() {
		if entries++; entries%32 == 0 && !lib.lazy.hurry.Load() && time.Since(start) >= slice {
			time.Sleep(time.Millisecond)
			start = time.Now()
		}
	}
	r.strArena = make([]string, count(1))
	r.srcArena = make([]Source, count(8))
	usage := make([]Usage, count(4))
	glosses := make([]Gloss, count(2))

	n := count(2)
	extra := make(map[string]string, n)
	for range n {
		li, ci := int(r.uvarint()), int(r.uvarint())
		suffix := r.str()
		if li < len(lib.Lessons) && ci < len(lib.Lessons[li].Cards) {
			extra[lib.Lessons[li].Cards[ci].ID] = suffix
		}
	}
	n = count(2)
	lib.Sources = make(map[string][]Source, n)
	for range n {
		rest()
		k := r.str()
		lib.Sources[k] = r.sourcesSlice()
	}
	n = count(2)
	lib.Usage = make(map[string][]Usage, n)
	for range n {
		rest()
		k := r.str()
		m := int(r.uvarint())
		list := usage[:m:m]
		usage = usage[m:]
		for j := range list {
			list[j] = Usage{Lemma: r.str(), Pos: r.str(), Zh: r.str(), Aspect: r.str(), Partner: r.str()}
		}
		lib.Usage[k] = list
	}
	n = count(2)
	forms := &wordForms{ends: make([]uint32, 0, n), set: make([]uint16, 0, n)}
	var keys strings.Builder
	var words []string
	for range n {
		rest()
		k := r.str()
		words = words[:0]
		for range r.uvarint() {
			if r.err != nil {
				break
			}
			words = append(words, r.str())
		}
		forms.add(&keys, k, words)
	}
	forms.keys, forms.ids = keys.String(), nil
	lib.forms = forms
	n = count(2)
	lib.Glosses = make(map[string][]Gloss, n)
	for range n {
		rest()
		k := r.str()
		m := int(r.uvarint())
		list := glosses[:m:m]
		glosses = glosses[m:]
		for j := range list {
			list[j] = Gloss{Ru: r.str(), Zh: r.str()}
		}
		lib.Glosses[k] = list
	}
	lib.lazy.extra = extra
	return r.err
}

// searchText is what a query is matched against: everything the card says, plus the
// dictionary form of each Russian word.
func (lib *Library) searchText(card *Card) string {
	if card.SearchText != "" {
		return card.SearchText
	}
	lib.ensureDict()
	extra := lib.lazy.extra[card.ID]
	if text, ok := strings.CutPrefix(extra, "\x00"); ok {
		return text
	}
	return lib.buildCardSearchText(card) + extra
}

// UsageOf returns the dictionary entries of a normalized word.
func (lib *Library) UsageOf(word string) []Usage {
	lib.ensureDict()
	return lib.Usage[word]
}

// indexer walks the course card by card.
type indexer struct {
	lib    *Library
	li, ci int
	out    searchIndex
}

func newIndexer(lib *Library) *indexer {
	n := 0
	for _, l := range lib.Lessons {
		n += len(l.Cards)
	}
	return &indexer{lib: lib, out: searchIndex{
		refs: make([]CardRef, 0, n), texts: make([]string, 0, n), fronts: make([]string, 0, n),
		grams: newGramTable(1 << 16), sentences: make(map[string][]Sentence, 256),
	}}
}

func (x *indexer) next() bool {
	for x.li < len(x.lib.Lessons) && x.ci >= len(x.lib.Lessons[x.li].Cards) {
		x.li++
		x.ci = 0
	}
	if x.li == len(x.lib.Lessons) {
		return false
	}
	l := x.lib.Lessons[x.li]
	card := &l.Cards[x.ci]
	id := uint32(len(x.out.refs))
	text := x.lib.searchText(card)
	x.out.refs = append(x.out.refs, CardRef{LessonIdx: uint16(x.li), CardIdx: uint16(x.ci)})
	x.out.texts = append(x.out.texts, text)
	x.out.fronts = append(x.out.fronts, Normalize(card.Front))
	if l.Module == "texts" {
		x.out.sentences[card.ID] = x.lib.splitPassageSentences(card.Back)
	}
	x.out.grams.add(id, text)
	x.ci++
	return true
}

// gramTable maps a gram to the ascending list of cards holding it. Lists are chained
// through one slice, which spares the collector a hundred thousand small ones.
type gramTable struct {
	slots []gramSlot // open addressing; len is a power of two
	used  int
	links []gramLink
}

type gramSlot struct {
	key        uint64 // 0 is free
	head, tail uint32 // positions in links
	last       uint32 // latest card + 1
	count      uint32
}

type gramLink struct{ id, next uint32 }

func newGramTable(size int) gramTable {
	return gramTable{slots: make([]gramSlot, size), links: make([]gramLink, 0, 4*size)}
}

func (t *gramTable) slot(key uint64) *gramSlot {
	mask := uint64(len(t.slots) - 1)
	for i := (key * 0x9e3779b97f4a7c15) >> 32 & mask; ; i = (i + 1) & mask {
		if s := &t.slots[i]; s.key == key || s.key == 0 {
			return s
		}
	}
}

func (t *gramTable) put(id uint32, key uint64) {
	s := t.slot(key)
	if s.last == id+1 {
		return
	}
	if s.key == 0 {
		if t.used*4 >= len(t.slots)*3 {
			old := t.slots
			t.slots = make([]gramSlot, 2*len(old))
			for _, o := range old {
				if o.key != 0 {
					*t.slot(o.key) = o
				}
			}
			s = t.slot(key)
		}
		t.used++
		s.key = key
		s.head = uint32(len(t.links))
	} else {
		t.links[s.tail].next = uint32(len(t.links))
	}
	s.tail = uint32(len(t.links))
	s.last = id + 1
	s.count++
	t.links = append(t.links, gramLink{id: id})
}

func gramBreak(r rune) bool {
	switch r {
	case ' ', '\n', '\t', ',', '.', ';', ':', '!', '?', '(', ')', '—', '·':
		return true
	}
	return false
}

// add files the three-letter grams within each word, and the pairs that touch a Chinese character.
func (t *gramTable) add(id uint32, s string) {
	var r0, r1 rune
	n := 0
	for i := 0; i < len(s); {
		r := rune(s[i])
		if r < utf8.RuneSelf {
			i++
		} else if r&0xe0 == 0xc0 && i+1 < len(s) { // Cyrillic, without the general decoder
			r = r&0x1f<<6 | rune(s[i+1]&0x3f)
			i += 2
		} else {
			var size int
			r, size = utf8.DecodeRuneInString(s[i:])
			i += size
		}
		if gramBreak(r) {
			n = 0
			continue
		}
		if n >= 1 && (isCJK(r1) || isCJK(r)) {
			t.put(id, cjkBigramKey(r1, r))
		}
		if n >= 2 {
			t.put(id, trigramKey(r0, r1, r))
		}
		r0, r1 = r1, r
		n++
	}
}

// candidates returns the cards that may hold term, following its rarest gram, and
// whether the table can answer at all.
func (t *gramTable) candidates(term string, visit func(id uint32)) bool {
	var buf [32]uint64
	grams, ok := appendQueryGrams(term, buf[:0])
	if !ok {
		return false
	}
	var best *gramSlot
	for _, g := range grams {
		s := t.slot(g)
		if s.key == 0 {
			return true
		}
		if best == nil || s.count < best.count {
			best = s
		}
	}
	for i, n := best.head, best.count; n > 0; n-- {
		visit(t.links[i].id)
		i = t.links[i].next
	}
	return true
}

// Search returns the matching cards, the closest first. Cards equally close keep
// their order in the course.
func (lib *Library) Search(module string, sourcesOnly bool, q string) []SearchHit {
	if q == "" {
		return nil
	}
	lib.EnsureIndex()
	return lib.search(module, sourcesOnly, q, true)
}

type ranked struct {
	id   uint32
	rank int
}

func (lib *Library) search(module string, sourcesOnly bool, q string, grams bool) []SearchHit {
	idx := lib.lazy.ready.Load()
	terms := []string{q}
	for _, lemma := range lib.lemmas(q) {
		if lemma != "" && !slices.Contains(terms, lemma) {
			terms = append(terms, lemma)
		}
	}
	seen := make([]bool, len(idx.refs))
	var found []ranked
	for _, term := range terms {
		visit := func(id uint32) {
			ref := idx.refs[id]
			l := lib.Lessons[ref.LessonIdx]
			if seen[id] || module != "" && l.Module != module || !strings.Contains(idx.texts[id], term) {
				return
			}
			seen[id] = true
			card := &l.Cards[ref.CardIdx]
			if sourcesOnly && (len(card.Sources) == 0 || l.Module == "texts") {
				return
			}
			if l.Module == "texts" && !strings.Contains(idx.fronts[id], q) {
				if sentence, _ := lib.Snippet(*card, q); sentence == "" {
					return
				}
			}
			found = append(found, ranked{id, closeness(l.Module, idx.fronts[id], card, terms)})
		}
		if !grams || !idx.grams.candidates(term, visit) {
			for id := range idx.refs {
				visit(uint32(id))
			}
		}
	}
	slices.SortFunc(found, func(a, b ranked) int { return cmp.Or(a.rank-b.rank, int(a.id)-int(b.id)) })
	var out []SearchHit
	for _, f := range found {
		ref := idx.refs[f.id]
		out = append(out, SearchHit{Lesson: lib.Lessons[ref.LessonIdx], Index: int(ref.CardIdx)})
	}
	return out
}

// closeness ranks a match, 0 first: the entry itself, the entry of an inflected form,
// a translation, the start of an entry, a word inside one, and last a mere mention.
func closeness(module, front string, card *Card, terms []string) int {
	q := terms[0]
	order := map[string]int{"words": 0, "phrases": 1, "grammar": 2, "translation": 3, "texts": 4}[module]
	near := 9
	switch {
	case front == q:
		near = 0
	case hasSense(front, q):
		near = 1
	case slices.Contains(terms, front):
		near = 2
	case !hasCyrillic(q):
		back := Normalize(card.Back)
		if card.Exercise != nil {
			back = Normalize(card.Exercise.Zh)
		}
		if i := senseAt(back, q); i >= 0 {
			near = 2 + min(i, 2)
		} else if strings.HasPrefix(back, q) {
			near = 5
		} else if strings.Contains(back, q) || strings.Contains(front, q) {
			near = 6
		}
	case strings.HasPrefix(front, q):
		near = 3
	default:
		var buf [16]string
		for _, w := range russianWords(front, buf[:0]) {
			if slices.Contains(terms, w) {
				near = min(near, 4)
			} else if strings.HasPrefix(w, q) {
				near = min(near, 5)
			}
		}
		if near == 9 && strings.Contains(front, q) {
			near = 6
		}
	}
	return near*8 + order
}

func hasSense(s, q string) bool { return senseAt(s, q) >= 0 }

// senseAt returns which of the meanings listed in s is exactly q, or -1. Remarks in
// brackets do not count.
func senseAt(s, q string) int {
	if !strings.Contains(s, q) {
		return -1
	}
	n, start, depth := 0, 0, 0
	var sense strings.Builder
	flush := func(end int) bool {
		if depth == 0 {
			sense.WriteString(s[start:end])
		}
		return strings.TrimSpace(sense.String()) == q
	}
	for i, r := range s {
		switch r {
		case '(', '（', '[', '〔':
			flush(i)
			depth++
			start = i + utf8.RuneLen(r)
		case ')', '）', ']', '〕':
			depth = max(0, depth-1)
			start = i + utf8.RuneLen(r)
		case ',', '，', ';', '；', '、', '/', '。':
			if depth > 0 {
				continue
			}
			if flush(i) {
				return n
			}
			sense.Reset()
			n++
			start = i + utf8.RuneLen(r)
		}
	}
	if flush(len(s)) {
		return n
	}
	return -1
}

// Normalize folds case, stress marks and ё, so that a query finds a word however it is written.
func Normalize(s string) string {
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) {
		b := s[i]
		if b < utf8.RuneSelf {
			if 'A' <= b && b <= 'Z' {
				break
			}
			i++
		} else if b == 0xd0 && i+1 < len(s) && s[i+1] >= 0xb0 || b == 0xd1 && i+1 < len(s) && s[i+1] < 0x90 { // а–я
			i += 2
		} else if b >= 0xe3 && b <= 0xe9 && i+2 < len(s) { // Chinese
			i += 3
		} else {
			break
		}
	}
	if i == len(s) {
		return s
	}
	out := make([]byte, i, len(s))
	copy(out, s)
	for _, r := range s[i:] {
		switch {
		case r == '\u0301':
			continue
		case r == 'ё' || r == 'Ё':
			r = 'е'
		case r >= 'А' && r <= 'Я':
			r += 'а' - 'А'
		case r >= 'а' && r <= 'я' || isCJK(r) && r < 0xa000:
		case r < utf8.RuneSelf:
			if 'A' <= r && r <= 'Z' {
				r += 'a' - 'A'
			}
			out = append(out, byte(r))
			continue
		default:
			r = unicode.ToLower(r)
		}
		out = utf8.AppendRune(out, r)
	}
	return string(out)
}
