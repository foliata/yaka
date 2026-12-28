package study

import (
	"encoding/binary"
	"errors"
	"slices"
	"time"
)

// Split cuts a packed course in two for the browser. The first part opens every card.
// The second holds the examples, collocations and tables of words, the passages, the
// release notes and the dictionary, near a quarter of the whole. The browser fetches it
// behind the program and hands it to Supply.
func Split(raw []byte) (course, rest []byte, err error) {
	lib, err := DecodeBinary(raw)
	if err != nil {
		return nil, nil, err
	}
	lib.ensureDict()
	light := *lib
	light.Versions, light.Lessons = nil, make([]*Lesson, len(lib.Lessons))
	for i, l := range lib.Lessons {
		copy := *l
		copy.Cards = slices.Clone(l.Cards)
		for j := range copy.Cards {
			c := &copy.Cards[j]
			if c.Audio != "" {
				c.Audio = shortSound(*c)
			}
			switch l.Module {
			case "words":
				c.Examples, c.Collocations, c.Forms, c.Infinitive = nil, nil, nil, ""
			case "texts":
				c.Back = ""
			}
		}
		light.Lessons[i] = &copy
	}
	course, sp := light.encodeCourse()
	more := lib.encodeMore(sp)
	rest = binary.LittleEndian.AppendUint32(nil, uint32(len(more)))
	return course, append(append(rest, more...), lib.encodeDict(sp)...), nil
}

// encodeMore writes what Split took out of the course.
func (lib *Library) encodeMore(sp *strPool) []byte {
	from := len(sp.list)
	w := &binWriter{sp: sp, next: uint32(from)}
	var texts, cols, forms, rows int
	for _, l := range lib.Lessons {
		if l.Module != "words" {
			continue
		}
		for _, c := range l.Cards {
			texts += len(c.Examples)
			cols += len(c.Collocations)
			forms += len(c.Forms)
			for _, f := range c.Forms {
				texts += len(f.Head)
				rows += len(f.Rows)
				for _, r := range f.Rows {
					texts += len(r)
				}
			}
		}
	}
	for _, v := range lib.Versions {
		texts += len(v.Items)
	}
	for _, n := range []int{texts, cols, forms, rows} {
		w.uvarint(uint64(n))
	}
	for _, l := range lib.Lessons {
		for _, c := range l.Cards {
			switch l.Module {
			case "texts":
				w.str(c.Back)
			case "words":
				w.strs(c.Examples)
				w.uvarint(uint64(len(c.Collocations)))
				for _, col := range c.Collocations {
					w.str(col.Ru)
					w.str(col.Zh)
				}
				w.uvarint(uint64(len(c.Forms)))
				for _, f := range c.Forms {
					w.strs(f.Head)
					w.uvarint(uint64(len(f.Rows)))
					for _, r := range f.Rows {
						w.strs(r)
					}
				}
				w.str(c.Infinitive)
			}
		}
	}
	w.uvarint(uint64(len(lib.Versions)))
	for _, v := range lib.Versions {
		w.str(v.Version)
		w.str(v.Label)
		w.str(v.Title)
		w.str(v.Date)
		w.strs(v.Items)
	}
	return packRawBlock(sp, from, w.buf)
}

// Supply completes a course that came without its second part. Until then words have no
// entries, and only the same form counts as the same word. It fills cards in place, in
// slices, with rests between them for the page: run it on its own goroutine. With a
// damaged part the course goes on waiting.
func (lib *Library) Supply(rest []byte) (err error) {
	if lib.Whole() {
		return nil
	}
	bad := errors.New("corrupt second part of library.yaka")
	defer func() {
		if recover() != nil {
			err = bad
		}
	}()
	if len(rest) < 4 {
		return bad
	}
	size := int(binary.LittleEndian.Uint32(rest))
	if size > len(rest)-4 {
		return bad
	}
	r, err := openRawBlock(rest[4:4+size], lib.lazy.strs)
	if err != nil {
		return err
	}
	// The counts size arrays, so none may exceed the bytes that fill it.
	var counts [4]int
	for i := range counts {
		n := r.uvarint()
		if r.err != nil || n > uint64(size) {
			return bad
		}
		counts[i] = int(n)
	}
	r.strArena = make([]string, counts[0])
	cols, forms, rows := make([]Collocation, counts[1]), make([]FormTable, counts[2]), make([][]string, counts[3])
	start := time.Now()
	for _, l := range lib.Lessons {
		for i := range l.Cards {
			c := &l.Cards[i]
			switch l.Module {
			case "texts":
				c.Back = r.str()
				lib.PassageByID[c.ID] = c.Back
			case "words":
				c.Examples = r.strsSlice()
				n := int(r.uvarint())
				var list []Collocation
				if n > 0 {
					list, cols = cols[:n:n], cols[n:]
				}
				for j := range list {
					list[j] = Collocation{Ru: r.str(), Zh: r.str()}
				}
				n = int(r.uvarint())
				var tables []FormTable
				if n > 0 {
					tables, forms = forms[:n:n], forms[n:]
				}
				for j := range tables {
					tables[j].Head = r.strsSlice()
					n = int(r.uvarint())
					if n > 0 {
						tables[j].Rows, rows = rows[:n:n], rows[n:]
					}
					for k := range tables[j].Rows {
						tables[j].Rows[k] = r.strsSlice()
					}
				}
				c.Collocations, c.Forms, c.Infinitive = list, tables, r.str()
			}
			if r.err != nil {
				return r.err
			}
		}
		if time.Since(start) >= slice {
			time.Sleep(time.Millisecond)
			start = time.Now()
		}
	}
	n := r.uvarint()
	if r.err != nil || n > uint64(size) {
		return bad
	}
	versions := make([]Version, n)
	for i := range versions {
		versions[i] = Version{Version: r.str(), Label: r.str(), Title: r.str(), Date: r.str(), Items: r.strsSlice()}
	}
	if r.err != nil {
		return r.err
	}
	lib.Versions = versions
	lib.lazy.aux, lib.lazy.strs = rest[4+size:], r.strs
	lib.lazy.later.Store(false)
	return nil
}
