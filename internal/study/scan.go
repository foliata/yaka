package study

import (
	"strings"
	"unicode/utf8"
)

// The course needs a handful of patterns. Written out they are quicker, and package regexp
// with its Unicode tables would be a thirtieth of what the browser downloads.

func isCyrillic(r rune) bool { return r >= 'А' && r <= 'я' || r == 'ё' || r == 'Ё' }

// accent turns the marks of a course text into stresses: "д[о]м" into "до́м".
func accent(s string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '[')
		if i < 0 {
			break
		}
		r, n := utf8.DecodeRuneInString(s[i+1:])
		if isCyrillic(r) && strings.HasPrefix(s[i+1+n:], "]") {
			b.WriteString(s[:i])
			b.WriteRune(r)
			b.WriteRune('\u0301')
			s = s[i+n+2:]
		} else {
			b.WriteString(s[:i+1])
			s = s[i+1:]
		}
	}
	if b.Len() == 0 {
		return s
	}
	b.WriteString(s)
	return b.String()
}

// Brackets is the other way round, as decks are written: "до́м" into "д[о]м".
func Brackets(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "\u0301")
		if i < 0 {
			break
		}
		if r, n := utf8.DecodeLastRuneInString(s[:i]); isCyrillic(r) {
			b.WriteString(s[:i-n] + "[" + s[i-n:i] + "]")
		} else {
			b.WriteString(s[:i] + "\u0301")
		}
		s = s[i+len("\u0301"):]
	}
	b.WriteString(s)
	return b.String()
}

// WordSpans finds the Russian words of a text: where each starts and ends.
func WordSpans(s string) (spans [][2]int) {
	start := -1
	for i, r := range s {
		if isRussianWordRune(r) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			spans = append(spans, [2]int{start, i})
			start = -1
		}
	}
	if start >= 0 {
		spans = append(spans, [2]int{start, len(s)})
	}
	return spans
}

// Words returns the Russian words of a text.
func Words(s string) []string { return russianWords(s, nil) }

// sentenceEnd returns where the first sentence of s ends, with the space behind it: at a
// mark, closing quotes and space, or at a new line.
func sentenceEnd(s string) int {
	space := func(i int) int {
		for i < len(s) && strings.IndexByte("\t\n\f\r ", s[i]) >= 0 {
			i++
		}
		return i
	}
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '\n':
			for i < len(s) && s[i] == '\n' {
				i++
			}
			return i
		case '.', '!', '?', '…':
			at := len(s) - len(strings.TrimLeft(s[i:], ".!?…"))
			at = len(s) - len(strings.TrimLeft(s[at:], "»\""))
			if end := space(at); end > at {
				return end
			}
			i = at
		default:
			i += n
		}
	}
	return len(s)
}
