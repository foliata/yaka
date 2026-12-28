package study

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
	"unsafe"
)

const (
	binaryMagic   = "YAKA"
	binaryVersion = 5
)

// Sentence holds one pre-split passage sentence, its normalized text,
// and its lemma-expanded text for fast inflection matching.
type Sentence struct {
	Raw    string
	Norm   string
	Search string
}

// CardRef addresses one card inside Library.Lessons.
type CardRef struct {
	LessonIdx uint16
	CardIdx   uint16
}

type postingSpan struct {
	Off uint32
	Len uint32
}

type searchIndex struct {
	refs        []CardRef
	normFront   map[uint32]string // only for texts cards
	postingData []uint32
	postings    map[uint64]postingSpan
}

// SearchHit is one matched card in a library search.
type SearchHit struct {
	Lesson *Lesson
	Index  int
}

func trigramKey(a, b, c rune) uint64 {
	return (uint64(1) << 63) | (uint64(uint32(a)&0x1fffff) << 42) | (uint64(uint32(b)&0x1fffff) << 21) | uint64(uint32(c)&0x1fffff)
}

func cjkBigramKey(a, b rune) uint64 {
	return (uint64(uint32(a)&0x1fffff) << 21) | uint64(uint32(b)&0x1fffff)
}

func isCJK(r rune) bool { return r >= 0x2E80 }

func hasCyrillic(s string) bool {
	for _, r := range s {
		if (r >= 'а' && r <= 'я') || r == 'ё' || (r >= 'А' && r <= 'Я') || r == 'Ё' {
			return true
		}
	}
	return false
}

// appendIndexGrams emits within-word 3-rune trigrams plus 2-rune CJK bigrams.
func appendIndexGrams(s string, dst []uint64) []uint64 {
	dst = dst[:0]
	var r0, r1 rune
	n := 0
	for _, r2 := range s {
		if r2 == ' ' || r2 == '\n' || r2 == '\t' || r2 == ',' || r2 == '.' || r2 == ';' || r2 == ':' || r2 == '!' || r2 == '?' || r2 == '(' || r2 == ')' || r2 == '—' || r2 == '·' {
			n = 0
			continue
		}
		if n >= 1 && (isCJK(r1) || isCJK(r2)) {
			dst = append(dst, cjkBigramKey(r1, r2))
		}
		if n >= 2 {
			dst = append(dst, trigramKey(r0, r1, r2))
		}
		r0, r1 = r1, r2
		n++
	}
	return dst
}

// appendQueryGrams emits index keys that MUST appear in any matching card for q.
func appendQueryGrams(q string, dst []uint64) ([]uint64, bool) {
	dst = dst[:0]
	var r0, r1 rune
	n := 0
	for _, r2 := range q {
		if r2 == ' ' || r2 == '\n' || r2 == '\t' || r2 == ',' || r2 == '.' || r2 == ';' || r2 == ':' || r2 == '!' || r2 == '?' || r2 == '(' || r2 == ')' || r2 == '—' || r2 == '·' {
			if n == 2 && (isCJK(r0) || isCJK(r1)) {
				dst = append(dst, cjkBigramKey(r0, r1))
			}
			n = 0
			continue
		}
		if n >= 2 {
			dst = append(dst, trigramKey(r0, r1, r2))
		}
		r0, r1 = r1, r2
		n++
	}
	if n == 2 && (isCJK(r0) || isCJK(r1)) {
		dst = append(dst, cjkBigramKey(r0, r1))
	}
	return dst, len(dst) > 0
}

// buildDerived populates pre-split passage sentences, O(1) passage lookup,
// pre-normalized glosses, and the in-memory trigram + CJK-bigram search index.
func (lib *Library) buildDerived() {
	if lib.PassageByID == nil {
		lib.PassageByID = make(map[string]string, 256)
	}
	lib.Sentences = make(map[string][]Sentence, 256)
	for k, list := range lib.Glosses {
		for i := range list {
			if list[i].NormRu == "" {
				list[i].NormRu = Normalize(list[i].Ru)
			}
			if list[i].NormZh == "" {
				list[i].NormZh = Normalize(list[i].Zh)
			}
		}
		lib.Glosses[k] = list
	}

	totalCards := 0
	for _, l := range lib.Lessons {
		totalCards += len(l.Cards)
	}
	refs := make([]CardRef, 0, totalCards)
	normFront := make(map[uint32]string, 256)
	buckets := make(map[uint64][]uint32, 24576)
	var grams []uint64
	seen := make(map[uint64]uint32, 512)

	for li, l := range lib.Lessons {
		for ci := range l.Cards {
			card := &l.Cards[ci]
			id := uint32(len(refs))
			refs = append(refs, CardRef{LessonIdx: uint16(li), CardIdx: uint16(ci)})
			if l.Module == "texts" {
				lib.PassageByID[card.ID] = card.Back
				lib.Sentences[card.ID] = lib.splitPassageSentences(card.Back)
				normFront[id] = Normalize(card.Front)
			}
			grams = appendIndexGrams(card.SearchText, grams)
			stamp := id + 1
			for _, g := range grams {
				if seen[g] == stamp {
					continue
				}
				seen[g] = stamp
				buckets[g] = append(buckets[g], id)
			}
		}
	}

	totalPostings := 0
	for _, list := range buckets {
		totalPostings += len(list)
	}
	postingData := make([]uint32, 0, totalPostings)
	postings := make(map[uint64]postingSpan, len(buckets))
	for k, list := range buckets {
		off := uint32(len(postingData))
		postingData = append(postingData, list...)
		postings[k] = postingSpan{Off: off, Len: uint32(len(list))}
	}
	lib.index = &searchIndex{
		refs:        refs,
		normFront:   normFront,
		postingData: postingData,
		postings:    postings,
	}
}

func (lib *Library) splitPassageSentences(text string) []Sentence {
	var out []Sentence
	var wordsBuf [48]string
	start := 0
	for start < len(text) {
		end := len(text)
		if loc := sentenceEnd.FindStringIndex(text[start:]); loc != nil {
			end = start + loc[1]
		}
		s := strings.TrimSpace(text[start:end])
		if s != "" {
			norm := Normalize(s)
			var sb strings.Builder
			sb.WriteString(norm)
			for _, w := range russianWords(norm, wordsBuf[:0]) {
				for _, lemma := range lib.Lemmas[w] {
					sb.WriteByte(' ')
					sb.WriteString(lemma)
				}
			}
			out = append(out, Sentence{Raw: s, Norm: norm, Search: sb.String()})
		}
		start = end
	}
	return out
}

// --- Binary Encoder ---

type strPool struct {
	index map[string]uint32
	list  []string
	size  int
}

func newStrPool() *strPool {
	p := &strPool{index: make(map[string]uint32, 32768)}
	p.intern("")
	return p
}

func (p *strPool) intern(s string) uint32 {
	if id, ok := p.index[s]; ok {
		return id
	}
	id := uint32(len(p.list))
	p.index[s] = id
	p.list = append(p.list, s)
	p.size += len(s)
	return id
}

type binWriter struct {
	buf []byte
	sp  *strPool
}

func (w *binWriter) uvarint(v uint64) {
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(tmp[:], v)
	w.buf = append(w.buf, tmp[:n]...)
}

func (w *binWriter) varint(v int64) {
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutVarint(tmp[:], v)
	w.buf = append(w.buf, tmp[:n]...)
}

func (w *binWriter) byte(b byte) { w.buf = append(w.buf, b) }

func (w *binWriter) str(s string) { w.uvarint(uint64(w.sp.intern(s))) }

func (w *binWriter) strs(list []string) {
	w.uvarint(uint64(len(list)))
	for _, s := range list {
		w.str(s)
	}
}

func (w *binWriter) source(s Source) {
	w.str(s.Book)
	w.str(s.Unit)
	w.str(s.Kind)
	w.str(s.Number)
	w.str(s.Title)
	w.str(s.Page)
	w.str(s.PDF)
	w.str(s.TextKey)
	w.str(s.Text)
	w.str(s.Quote)
	w.str(s.Tier)
	switch v := s.PDFPage.(type) {
	case nil:
		w.byte(0)
	case int:
		w.byte(1)
		w.varint(int64(v))
	case int64:
		w.byte(1)
		w.varint(v)
	case float64:
		w.byte(1)
		w.varint(int64(v))
	default:
		w.byte(2)
		w.str(fmt.Sprint(v))
	}
}

func (w *binWriter) sources(list []Source) {
	w.uvarint(uint64(len(list)))
	for _, s := range list {
		w.source(s)
	}
}

func (w *binWriter) phrase(p Phrase) {
	w.str(p.Ru)
	w.str(p.Zh)
	w.str(p.Tag)
	w.str(p.Note)
	w.strs(p.Grammar)
	w.uvarint(uint64(len(p.Words)))
	for _, wd := range p.Words {
		w.str(wd.Text)
		w.str(wd.Lead)
		w.str(wd.Punct)
		if wd.Stress == nil {
			w.byte(0)
		} else {
			w.byte(1)
			w.varint(int64(*wd.Stress))
		}
		w.strs(wd.Grammar)
	}
	w.sources(p.Sources)
	w.uvarint(uint64(len(p.RuVariants)))
	for _, v := range p.RuVariants {
		w.phrase(v)
	}
}

func packRawBlock(sp *strPool, body []byte) []byte {
	hdr := &binWriter{buf: make([]byte, 0, 16+sp.size+len(sp.list)*2+len(body))}
	hdr.uvarint(uint64(len(sp.list)))
	hdr.uvarint(uint64(sp.size))
	for _, s := range sp.list {
		hdr.buf = append(hdr.buf, s...)
	}
	for _, s := range sp.list {
		hdr.uvarint(uint64(len(s)))
	}
	hdr.buf = append(hdr.buf, body...)
	return hdr.buf
}

// EncodeBinary serializes a Library into a two-block zero-inflate binary
// snapshot (HTTP gzip/brotli compresses yaka.wasm once over the wire while
// runtime decode skips decompression completely for sub-2ms cold start):
//   - Block 0 (core): books, lessons, cards (without SearchText), versions.
//   - Block 1 (aux): SearchText, Sources/Usage/Lemmas/Glosses maps.
//     Inverted trigram index and pre-split sentences are built lazily once on
//     first search, saving >1.5 MB from the WASM download.
func (lib *Library) EncodeBinary() ([]byte, error) {
	lib.EnsureIndex()

	// --- Block 0: Core ---
	coreSP := newStrPool()
	core := &binWriter{buf: make([]byte, 0, 512<<10), sp: coreSP}

	var (
		nCards, nStrElems, nSrcElems, nForms, nFormRows, nDetail, nEx, nPhr, nWords, nStress, nCols int
	)
	var countPhrase func(p Phrase)
	countPhrase = func(p Phrase) {
		nPhr++
		nStrElems += len(p.Grammar)
		nWords += len(p.Words)
		for _, wd := range p.Words {
			if wd.Stress != nil {
				nStress++
			}
			nStrElems += len(wd.Grammar)
		}
		nSrcElems += len(p.Sources)
		for _, v := range p.RuVariants {
			countPhrase(v)
		}
	}
	for _, l := range lib.Lessons {
		nCards += len(l.Cards)
		for _, c := range l.Cards {
			nStrElems += len(c.Examples) + len(c.Grammar) + len(c.Variants)
			if c.Exercise != nil {
				nEx++
				nStrElems += len(c.Exercise.Points)
			}
			nForms += len(c.Forms)
			for _, f := range c.Forms {
				nStrElems += len(f.Head)
				nFormRows += len(f.Rows)
				for _, r := range f.Rows {
					nStrElems += len(r)
				}
			}
			nDetail += len(c.Detail)
			nCols += len(c.Collocations)
			nSrcElems += len(c.Sources)
			if c.Phrase != nil {
				countPhrase(*c.Phrase)
			}
		}
	}
	for _, v := range lib.Versions {
		nStrElems += len(v.Items)
	}
	core.uvarint(uint64(nCards))
	core.uvarint(uint64(nStrElems))
	core.uvarint(uint64(nSrcElems))
	core.uvarint(uint64(nForms))
	core.uvarint(uint64(nFormRows))
	core.uvarint(uint64(nDetail))
	core.uvarint(uint64(nEx))
	core.uvarint(uint64(nPhr))
	core.uvarint(uint64(nWords))
	core.uvarint(uint64(nStress))
	core.uvarint(uint64(nCols))

	for i := 0; i < len(lib.Books); i++ {
		core.str(lib.Books[i].Title)
		core.uvarint(uint64(lib.Books[i].LessonCount))
	}
	core.uvarint(uint64(len(lib.Lessons)))
	for _, l := range lib.Lessons {
		core.str(l.Topic)
		core.str(l.Path)
		core.str(l.Title)
		core.str(l.Module)
		core.str(l.DeckID)
		core.uvarint(uint64(l.Book))
		core.uvarint(uint64(len(l.Cards)))
		for _, c := range l.Cards {
			core.str(c.ID)
			core.str(c.Front)
			core.str(c.Back)
			core.str(c.Note)
			core.str(c.Audio)
			core.strs(c.Examples)
			core.uvarint(uint64(len(c.Collocations)))
			for _, col := range c.Collocations {
				core.str(col.Ru)
				core.str(col.Zh)
			}
			if c.Exercise == nil {
				core.byte(0)
			} else {
				core.byte(1)
				e := c.Exercise
				core.str(e.Full)
				core.str(e.Zh)
				core.str(e.Rule)
				core.str(e.HintNote)
				core.str(e.Src)
				core.str(e.SecShort)
				core.str(e.SecTitle)
				core.str(e.Cue)
				core.str(e.Note)
				core.str(e.Trap)
				core.varint(int64(e.Sec))
				core.str(e.Concept)
				core.strs(e.Points)
			}
			core.uvarint(uint64(len(c.Forms)))
			for _, f := range c.Forms {
				core.strs(f.Head)
				core.uvarint(uint64(len(f.Rows)))
				for _, r := range f.Rows {
					core.strs(r)
				}
			}
			core.str(c.Infinitive)
			core.str(c.Key)
			core.uvarint(uint64(len(c.Detail)))
			for _, d := range c.Detail {
				core.str(d[0])
				core.str(d[1])
			}
			core.str(c.Tag)
			core.strs(c.Grammar)
			core.sources(c.Sources)
			core.strs(c.Variants)
			if c.Phrase == nil {
				core.byte(0)
			} else {
				core.byte(1)
				core.phrase(*c.Phrase)
			}
		}
	}
	core.str(lib.Current)
	core.uvarint(uint64(len(lib.Versions)))
	for _, v := range lib.Versions {
		core.str(v.Version)
		core.str(v.Label)
		core.str(v.Title)
		core.str(v.Date)
		core.strs(v.Items)
	}
	coreBytes := packRawBlock(coreSP, core.buf)

	// --- Block 1: Aux (SearchText + Maps only; index built lazily on first search) ---
	auxSP := newStrPool()
	aux := &binWriter{buf: make([]byte, 0, 512<<10), sp: auxSP}

	var auxStrElems, auxSrcElems, auxUsageElems, auxGlossElems int
	for _, list := range lib.Sources {
		auxSrcElems += len(list)
	}
	for _, list := range lib.Usage {
		auxUsageElems += len(list)
	}
	for _, list := range lib.Lemmas {
		auxStrElems += len(list)
	}
	for _, list := range lib.Glosses {
		auxGlossElems += len(list)
	}
	aux.uvarint(uint64(auxStrElems))
	aux.uvarint(uint64(auxSrcElems))
	aux.uvarint(uint64(auxUsageElems))
	aux.uvarint(uint64(auxGlossElems))

	// Store only extra search suffix (e.g. text-search section lemmas/glosses)
	// for cards whose SearchText extends beyond base cardSearchText(card).
	// All ~4,400 standard cards reconstruct SearchText lazily in EnsureIndex().
	type textExtra struct {
		lessonIdx uint32
		cardIdx   uint32
		suffix    string
	}
	var extras []textExtra
	for li, l := range lib.Lessons {
		for ci := range l.Cards {
			c := &l.Cards[ci]
			if l.Module == "texts" {
				base := lib.buildCardSearchText(c)
				if strings.HasPrefix(c.SearchText, base) {
					if suf := c.SearchText[len(base):]; suf != "" {
						extras = append(extras, textExtra{uint32(li), uint32(ci), suf})
					}
				} else if c.SearchText != "" {
					// Fallback marker: leading \x00 means replace full SearchText
					extras = append(extras, textExtra{uint32(li), uint32(ci), "\x00" + c.SearchText})
				}
			}
		}
	}
	aux.uvarint(uint64(len(extras)))
	for _, ex := range extras {
		aux.uvarint(uint64(ex.lessonIdx))
		aux.uvarint(uint64(ex.cardIdx))
		aux.str(ex.suffix)
	}
	srcKeys := sortedMapKeys(lib.Sources)
	aux.uvarint(uint64(len(srcKeys)))
	for _, k := range srcKeys {
		aux.str(k)
		aux.sources(lib.Sources[k])
	}
	usageKeys := sortedMapKeys(lib.Usage)
	aux.uvarint(uint64(len(usageKeys)))
	for _, k := range usageKeys {
		aux.str(k)
		list := lib.Usage[k]
		aux.uvarint(uint64(len(list)))
		for _, u := range list {
			aux.str(u.Lemma)
			aux.str(u.Pos)
			aux.str(u.Zh)
			aux.str(u.Aspect)
			aux.str(u.Partner)
			aux.str(u.Gov)
		}
	}
	lemmaKeys := sortedMapKeys(lib.Lemmas)
	aux.uvarint(uint64(len(lemmaKeys)))
	for _, k := range lemmaKeys {
		aux.str(k)
		aux.strs(lib.Lemmas[k])
	}
	glossKeys := sortedMapKeys(lib.Glosses)
	aux.uvarint(uint64(len(glossKeys)))
	for _, k := range glossKeys {
		aux.str(k)
		list := lib.Glosses[k]
		aux.uvarint(uint64(len(list)))
		for _, g := range list {
			aux.str(g.Ru)
			aux.str(g.Zh)
		}
	}
	auxBytes := packRawBlock(auxSP, aux.buf)

	out := make([]byte, 0, len(binaryMagic)+1+4+len(coreBytes)+len(auxBytes))
	out = append(out, binaryMagic...)
	out = append(out, binaryVersion)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(coreBytes)))
	out = append(out, coreBytes...)
	out = append(out, auxBytes...)
	return out, nil
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// --- Zero-copy, Zero-inflate Arena Binary Decoder ---

type binReader struct {
	b        []byte
	pos      int
	strs     []string
	strArena []string
	srcArena []Source
	phrArena []Phrase
	wrdArena []Word
	intArena []int
	err      error
}

func openRawBlock(raw []byte) (*binReader, error) {
	r := &binReader{b: raw}
	nStrs := int(r.uvarint())
	totalStrBytes := int(r.uvarint())
	if r.err != nil || nStrs < 0 || nStrs > len(raw) || totalStrBytes < 0 || totalStrBytes > len(r.b)-r.pos {
		return nil, errors.New("corrupt string table in library.yaka")
	}
	poolBytes := r.b[r.pos : r.pos+totalStrBytes]
	r.pos += totalStrBytes
	var pool string
	if totalStrBytes > 0 {
		pool = unsafe.String(unsafe.SliceData(poolBytes), totalStrBytes)
	}
	strs := make([]string, nStrs)
	off := 0
	for i := 0; i < nStrs; i++ {
		l := int(r.uvarint())
		if r.err != nil || off+l > totalStrBytes {
			return nil, errors.New("corrupt string lengths in library.yaka")
		}
		strs[i] = pool[off : off+l]
		off += l
	}
	r.strs = strs
	return r, nil
}

func (r *binReader) uvarint() uint64 {
	if r.err != nil {
		return 0
	}
	if r.pos < 0 || r.pos >= len(r.b) {
		r.err = io.ErrUnexpectedEOF
		return 0
	}
	v, n := binary.Uvarint(r.b[r.pos:])
	if n <= 0 {
		r.err = errors.New("corrupt uvarint in library.yaka")
		return 0
	}
	r.pos += n
	return v
}

func (r *binReader) varint() int64 {
	if r.err != nil {
		return 0
	}
	if r.pos < 0 || r.pos >= len(r.b) {
		r.err = io.ErrUnexpectedEOF
		return 0
	}
	v, n := binary.Varint(r.b[r.pos:])
	if n <= 0 {
		r.err = errors.New("corrupt varint in library.yaka")
		return 0
	}
	r.pos += n
	return v
}

func (r *binReader) byte() byte {
	if r.err != nil {
		return 0
	}
	if r.pos >= len(r.b) {
		r.err = io.ErrUnexpectedEOF
		return 0
	}
	v := r.b[r.pos]
	r.pos++
	return v
}

func (r *binReader) str() string {
	id := r.uvarint()
	if r.err != nil || id >= uint64(len(r.strs)) {
		if r.err == nil {
			r.err = fmt.Errorf("string id %d out of range", id)
		}
		return ""
	}
	return r.strs[id]
}

func (r *binReader) strsSlice() []string {
	n := int(r.uvarint())
	if n == 0 || r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.b) {
		r.err = errors.New("corrupt string slice length in library.yaka")
		return nil
	}
	var out []string
	if len(r.strArena) >= n {
		out = r.strArena[:n:n]
		r.strArena = r.strArena[n:]
	} else {
		out = make([]string, n)
	}
	for i := range out {
		out[i] = r.str()
	}
	return out
}

func (r *binReader) source() Source {
	s := Source{
		Book:    r.str(),
		Unit:    r.str(),
		Kind:    r.str(),
		Number:  r.str(),
		Title:   r.str(),
		Page:    r.str(),
		PDF:     r.str(),
		TextKey: r.str(),
		Text:    r.str(),
		Quote:   r.str(),
		Tier:    r.str(),
	}
	switch r.byte() {
	case 1:
		s.PDFPage = float64(r.varint())
	case 2:
		s.PDFPage = r.str()
	}
	return s
}

func (r *binReader) sourcesSlice() []Source {
	n := int(r.uvarint())
	if n == 0 || r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.b) {
		r.err = errors.New("corrupt source slice length in library.yaka")
		return nil
	}
	var out []Source
	if len(r.srcArena) >= n {
		out = r.srcArena[:n:n]
		r.srcArena = r.srcArena[n:]
	} else {
		out = make([]Source, n)
	}
	for i := range out {
		out[i] = r.source()
	}
	return out
}

func (r *binReader) phrase() *Phrase {
	var p *Phrase
	if len(r.phrArena) > 0 {
		p = &r.phrArena[0]
		r.phrArena = r.phrArena[1:]
	} else {
		p = &Phrase{}
	}
	*p = r.phraseValue()
	return p
}

func (r *binReader) phraseValue() Phrase {
	p := Phrase{
		Ru:      r.str(),
		Zh:      r.str(),
		Tag:     r.str(),
		Note:    r.str(),
		Grammar: r.strsSlice(),
	}
	if nw := int(r.uvarint()); nw > 0 && r.err == nil && nw <= len(r.b) {
		if len(r.wrdArena) >= nw {
			p.Words = r.wrdArena[:nw:nw]
			r.wrdArena = r.wrdArena[nw:]
		} else {
			p.Words = make([]Word, nw)
		}
		for i := range p.Words {
			w := Word{
				Text:  r.str(),
				Lead:  r.str(),
				Punct: r.str(),
			}
			if r.byte() == 1 {
				v := int(r.varint())
				if len(r.intArena) > 0 {
					r.intArena[0] = v
					w.Stress = &r.intArena[0]
					r.intArena = r.intArena[1:]
				} else {
					w.Stress = &v
				}
			}
			w.Grammar = r.strsSlice()
			p.Words[i] = w
		}
	}
	p.Sources = r.sourcesSlice()
	if nv := int(r.uvarint()); nv > 0 && r.err == nil && nv <= len(r.b) {
		if len(r.phrArena) >= nv {
			p.RuVariants = r.phrArena[:nv:nv]
			r.phrArena = r.phrArena[nv:]
		} else {
			p.RuVariants = make([]Phrase, nv)
		}
		for i := range p.RuVariants {
			p.RuVariants[i] = r.phraseValue()
		}
	}
	return p
}

// DecodeBinary decodes Block 0 (core) immediately with zero decompression and
// zero reflection for sub-2ms cold start.
func DecodeBinary(data []byte) (lib *Library, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			lib, err = nil, fmt.Errorf("corrupt library.yaka: %v", rec)
		}
	}()
	hdrLen := len(binaryMagic) + 1 + 4
	if len(data) < hdrLen || string(data[:len(binaryMagic)]) != binaryMagic {
		return nil, errors.New("invalid library.yaka header")
	}
	if data[len(binaryMagic)] != binaryVersion {
		return nil, fmt.Errorf("unsupported library.yaka version %d", data[len(binaryMagic)])
	}
	coreLen := int(binary.LittleEndian.Uint32(data[len(binaryMagic)+1 : hdrLen]))
	if hdrLen+coreLen > len(data) {
		return nil, errors.New("truncated library.yaka core block")
	}
	coreBytes := data[hdrLen : hdrLen+coreLen]
	auxBytes := data[hdrLen+coreLen:]

	r, err := openRawBlock(coreBytes)
	if err != nil {
		return nil, err
	}

	nCards := int(r.uvarint())
	nStrElems := int(r.uvarint())
	nSrcElems := int(r.uvarint())
	nForms := int(r.uvarint())
	nFormRows := int(r.uvarint())
	nDetail := int(r.uvarint())
	nEx := int(r.uvarint())
	nPhr := int(r.uvarint())
	nWords := int(r.uvarint())
	nStress := int(r.uvarint())
	nCols := int(r.uvarint())

	// Reject implausible counts before allocating so a corrupt file cannot
	// trigger huge allocations; each encoded item occupies at least minBytes.
	bl := len(coreBytes)
	sane := func(n, minBytes int) bool {
		return r.err == nil && n >= 0 && n <= bl/minBytes
	}
	if !sane(nCards, 16) || !sane(nStrElems, 1) || !sane(nSrcElems, 8) ||
		!sane(nForms, 2) || !sane(nFormRows, 1) || !sane(nDetail, 2) ||
		!sane(nEx, 8) || !sane(nPhr, 4) || !sane(nWords, 4) ||
		!sane(nStress, 2) || !sane(nCols, 2) {
		return nil, errors.New("corrupt counts in library.yaka")
	}

	cardArena := make([]Card, nCards)
	colArena := make([]Collocation, nCols)
	r.strArena = make([]string, nStrElems)
	r.srcArena = make([]Source, nSrcElems)
	formArena := make([]FormTable, nForms)
	rowArena := make([][]string, nFormRows)
	detailArena := make([][2]string, nDetail)
	exArena := make([]Exercise, nEx)
	r.phrArena = make([]Phrase, nPhr)
	r.wrdArena = make([]Word, nWords)
	r.intArena = make([]int, nStress)

	lib = &Library{
		ByPath:      make(map[string]*Lesson, 160),
		PassageByID: make(map[string]string, 256),
		auxRaw:      auxBytes,
	}

	for i := 0; i < len(lib.Books); i++ {
		lib.Books[i].Title = r.str()
		lib.Books[i].LessonCount = int(r.uvarint())
		lib.Books[i].Lessons = make(map[string][]*Lesson, 5)
	}

	nLessons := int(r.uvarint())
	if r.err != nil || nLessons < 0 || nLessons > bl/8 {
		return nil, errors.New("corrupt lesson count in library.yaka")
	}
	lessonArena := make([]Lesson, nLessons)
	lib.Lessons = make([]*Lesson, nLessons)
	for i := 0; i < nLessons; i++ {
		l := &lessonArena[i]
		l.Topic = r.str()
		l.Path = r.str()
		l.Title = r.str()
		l.Module = r.str()
		l.DeckID = r.str()
		l.Book = int(r.uvarint())
		nc := int(r.uvarint())
		l.Cards = cardArena[:nc:nc]
		cardArena = cardArena[nc:]
		for j := 0; j < nc; j++ {
			c := &l.Cards[j]
			c.ID = r.str()
			c.Front = r.str()
			c.Back = r.str()
			c.Note = r.str()
			c.Audio = r.str()
			c.Examples = r.strsSlice()
			if nc := int(r.uvarint()); nc > 0 && r.err == nil {
				c.Collocations = colArena[:nc:nc]
				colArena = colArena[nc:]
				for ci := range c.Collocations {
					c.Collocations[ci] = Collocation{Ru: r.str(), Zh: r.str()}
				}
			}
			if r.byte() == 1 {
				if len(exArena) == 0 {
					return nil, errors.New("corrupt exercise arena in library.yaka")
				}
				e := &exArena[0]
				exArena = exArena[1:]
				e.Full = r.str()
				e.Zh = r.str()
				e.Rule = r.str()
				e.HintNote = r.str()
				e.Src = r.str()
				e.SecShort = r.str()
				e.SecTitle = r.str()
				e.Cue = r.str()
				e.Note = r.str()
				e.Trap = r.str()
				e.Sec = int(r.varint())
				e.Concept = r.str()
				e.Points = r.strsSlice()
				c.Exercise = e
			}
			if nf := int(r.uvarint()); nf > 0 {
				c.Forms = formArena[:nf:nf]
				formArena = formArena[nf:]
				for fi := range c.Forms {
					c.Forms[fi].Head = r.strsSlice()
					nr := int(r.uvarint())
					if nr > 0 {
						c.Forms[fi].Rows = rowArena[:nr:nr]
						rowArena = rowArena[nr:]
						for ri := range c.Forms[fi].Rows {
							c.Forms[fi].Rows[ri] = r.strsSlice()
						}
					}
				}
			}
			c.Infinitive = r.str()
			c.Key = r.str()
			if nd := int(r.uvarint()); nd > 0 {
				c.Detail = detailArena[:nd:nd]
				detailArena = detailArena[nd:]
				for di := range c.Detail {
					c.Detail[di] = [2]string{r.str(), r.str()}
				}
			}
			c.Tag = r.str()
			c.Grammar = r.strsSlice()
			c.Sources = r.sourcesSlice()
			c.Variants = r.strsSlice()
			if r.byte() == 1 {
				c.Phrase = r.phrase()
			}
			if l.Module == "texts" {
				lib.PassageByID[c.ID] = c.Back
			}
		}
		lib.Lessons[i] = l
		lib.ByPath[l.Path] = l
		if l.Book >= 1 && l.Book <= len(lib.Books) {
			b := &lib.Books[l.Book-1]
			b.Lessons[l.Module] = append(b.Lessons[l.Module], l)
		}
	}
	for i := range lib.Books {
		for _, list := range lib.Books[i].Lessons {
			slices.SortFunc(list, func(x, y *Lesson) int { return x.Number() - y.Number() })
		}
	}
	lib.Current = r.str()
	nVer := int(r.uvarint())
	if r.err != nil || nVer < 0 || nVer > bl/4 {
		return nil, errors.New("corrupt version count in library.yaka")
	}
	lib.Versions = make([]Version, nVer)
	for i := range lib.Versions {
		lib.Versions[i] = Version{
			Version: r.str(),
			Label:   r.str(),
			Title:   r.str(),
			Date:    r.str(),
			Items:   r.strsSlice(),
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	return lib, nil
}

// EnsureIndex lazily decodes Block 1 and builds the in-memory trigram search
// index once on first search, lookup, or custom-deck edit.
func (lib *Library) EnsureIndex() {
	if len(lib.auxRaw) == 0 {
		return
	}
	lib.auxOnce.Do(func() {
		defer func() {
			if recover() != nil {
				lib.auxRaw = nil
			}
		}()
		r, err := openRawBlock(lib.auxRaw)
		if err != nil {
			return
		}
		al := len(lib.auxRaw)
		nStrElems := int(r.uvarint())
		nSrcElems := int(r.uvarint())
		nUsageElems := int(r.uvarint())
		nGlossElems := int(r.uvarint())
		if r.err != nil || nStrElems < 0 || nStrElems > al || nSrcElems < 0 || nSrcElems > al/8 ||
			nUsageElems < 0 || nUsageElems > al/4 || nGlossElems < 0 || nGlossElems > al/2 {
			return
		}

		r.strArena = make([]string, nStrElems)
		r.srcArena = make([]Source, nSrcElems)
		usageArena := make([]Usage, nUsageElems)
		glossArena := make([]Gloss, nGlossElems)

		nExtras := int(r.uvarint())
		type textExtra struct {
			li, ci int
			suf    string
		}
		if nExtras < 0 || nExtras > al/2 {
			return
		}
		extras := make([]textExtra, nExtras)
		for i := 0; i < nExtras; i++ {
			extras[i] = textExtra{
				li:  int(r.uvarint()),
				ci:  int(r.uvarint()),
				suf: r.str(),
			}
		}

		nSrc := int(r.uvarint())
		lib.Sources = make(map[string][]Source, nSrc)
		for i := 0; i < nSrc; i++ {
			k := r.str()
			lib.Sources[k] = r.sourcesSlice()
		}

		nUsage := int(r.uvarint())
		lib.Usage = make(map[string][]Usage, nUsage)
		for i := 0; i < nUsage; i++ {
			k := r.str()
			m := int(r.uvarint())
			list := usageArena[:m:m]
			usageArena = usageArena[m:]
			for j := range list {
				list[j] = Usage{
					Lemma:   r.str(),
					Pos:     r.str(),
					Zh:      r.str(),
					Aspect:  r.str(),
					Partner: r.str(),
					Gov:     r.str(),
				}
			}
			lib.Usage[k] = list
		}

		nLem := int(r.uvarint())
		lib.Lemmas = make(map[string][]string, nLem)
		for i := 0; i < nLem; i++ {
			k := r.str()
			lib.Lemmas[k] = r.strsSlice()
		}

		nGl := int(r.uvarint())
		lib.Glosses = make(map[string][]Gloss, nGl)
		for i := 0; i < nGl; i++ {
			k := r.str()
			m := int(r.uvarint())
			list := glossArena[:m:m]
			glossArena = glossArena[m:]
			for j := range list {
				list[j] = Gloss{Ru: r.str(), Zh: r.str()}
			}
			lib.Glosses[k] = list
		}
		if r.err == nil {
			for _, l := range lib.Lessons {
				for j := range l.Cards {
					c := &l.Cards[j]
					c.SearchText = lib.buildCardSearchText(c)
				}
			}
			for _, ex := range extras {
				if ex.li >= 0 && ex.li < len(lib.Lessons) && ex.ci >= 0 && ex.ci < len(lib.Lessons[ex.li].Cards) {
					c := &lib.Lessons[ex.li].Cards[ex.ci]
					if strings.HasPrefix(ex.suf, "\x00") {
						c.SearchText = ex.suf[1:]
					} else {
						c.SearchText += ex.suf
					}
				}
			}
			lib.buildDerived()
		}
		lib.auxRaw = nil
	})
}

// UsageOf returns dictionary usage entries for a normalized word, loading aux lazily.
func (lib *Library) UsageOf(word string) []Usage {
	lib.EnsureIndex()
	return lib.Usage[word]
}

// isRussianWordRune matches the same character class as RussianWord without regex.
func isRussianWordRune(r rune) bool {
	return (r >= 'А' && r <= 'я') || r == 'Ё' || r == 'ё' || r == '\u0301' || r == '-'
}

// russianWords extracts Russian tokens from s without regexp overhead.
func russianWords(s string, dst []string) []string {
	dst = dst[:0]
	start := -1
	for i := 0; i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if isRussianWordRune(r) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			dst = append(dst, s[start:i])
			start = -1
		}
		i += sz
	}
	if start >= 0 {
		dst = append(dst, s[start:])
	}
	return dst
}
