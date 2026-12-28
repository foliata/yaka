package study

import (
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The scans say what these patterns say, on the whole course and on scrambled text.
func TestScans(t *testing.T) {
	stressed := regexp.MustCompile("\\[([А-Яа-яЁё])\\]")
	marked := regexp.MustCompile("([А-Яа-яЁё])\u0301")
	word := regexp.MustCompile("[А-Яа-яЁё\u0301-]+")
	sentence := regexp.MustCompile(`[.!?…]+[»"]*\s+|\n+`)
	check := func(s string) {
		t.Helper()
		if got, want := accent(s), stressed.ReplaceAllString(s, "$1\u0301"); got != want {
			t.Fatalf("accent(%q) = %q, not %q", s, got, want)
		}
		if got, want := Brackets(s), marked.ReplaceAllString(s, "[$1]"); got != want {
			t.Fatalf("Brackets(%q) = %q, not %q", s, got, want)
		}
		if got, want := Words(s), word.FindAllString(s, -1); !slices.Equal(got, want) {
			t.Fatalf("Words(%q) = %q, not %q", s, got, want)
		}
		var spans [][2]int
		for _, at := range word.FindAllStringIndex(s, -1) {
			spans = append(spans, [2]int{at[0], at[1]})
		}
		if got := WordSpans(s); !slices.Equal(got, spans) {
			t.Fatalf("WordSpans(%q) = %v, not %v", s, got, spans)
		}
		end := len(s)
		if at := sentence.FindStringIndex(s); at != nil {
			end = at[1]
		}
		if got := sentenceEnd(s); got != end {
			t.Fatalf("sentenceEnd(%q) = %d, not %d", s, got, end)
		}
	}
	lib, err := Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lib.Lessons {
		for _, c := range l.Cards {
			check(c.Front)
			check(Brackets(c.Front))
			for s := c.Back; s != ""; s = s[sentenceEnd(s):] {
				check(s)
			}
		}
	}
	parts := []string{"[", "]", "а", "Я", "ё", "Ё", "\u0301", "-", ".", "!", "…", "»", "\"", " ", "\n", "\t", "x", "中", "\xff", "[о]", "а\u0301"}
	r := rand.New(rand.NewPCG(1, 2))
	for range 50000 {
		var b strings.Builder
		for range r.IntN(12) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		check(b.String())
	}
}
