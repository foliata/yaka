package study

import (
	"slices"
	"sort"
	"strings"
)

// wordForms finds the dictionary words of a form. There are 26,000 forms, so they lie in
// one string in order, without a pointer each: the garbage collector stops the page while
// it follows pointers.
type wordForms struct {
	keys string
	ends []uint32 // where each form ends in keys
	set  []uint16 // the words of each form, in sets
	sets [][]string
	ids  map[string]uint16 // of sets, while adding
}

// add appends a form, which comes after those before it.
func (f *wordForms) add(keys *strings.Builder, form string, words []string) {
	if f.ids == nil {
		f.ids = map[string]uint16{}
	}
	id := strings.Join(words, "\x00")
	at, ok := f.ids[id]
	if !ok {
		at = uint16(len(f.sets))
		f.ids[id] = at
		f.sets = append(f.sets, slices.Clone(words))
	}
	keys.WriteString(form)
	f.ends = append(f.ends, uint32(keys.Len()))
	f.set = append(f.set, at)
}

func (f *wordForms) form(i int) string {
	start := uint32(0)
	if i > 0 {
		start = f.ends[i-1]
	}
	return f.keys[start:f.ends[i]]
}

func (f *wordForms) of(form string) []string {
	if f == nil {
		return nil
	}
	i, ok := sort.Find(len(f.ends), func(i int) int { return strings.Compare(form, f.form(i)) })
	if !ok {
		return nil
	}
	return f.sets[f.set[i]]
}

// lemmas returns the dictionary words of a normalized form.
func (lib *Library) lemmas(form string) []string {
	if lib.Lemmas != nil {
		return lib.Lemmas[form]
	}
	return lib.forms.of(form)
}

// lemmaMap returns every form with its dictionary words.
func (lib *Library) lemmaMap() map[string][]string {
	if lib.Lemmas != nil || lib.forms == nil {
		return lib.Lemmas
	}
	out := make(map[string][]string, len(lib.forms.ends))
	for i := range lib.forms.ends {
		out[lib.forms.form(i)] = lib.forms.sets[lib.forms.set[i]]
	}
	return out
}
