package reader

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/foliata/yaka/internal/study"
)

var (
	autoSourceTitle = regexp.MustCompile(`^Урок\s+(\d+)\s*·\s*(Диалог|Текст)\s+(\d+)$`)
	digitsOnly      = regexp.MustCompile(`\d+`)
)

// autoSourceTitleMatches reports whether title is the generated label of the
// same dialogue/text as unit/kind/number, so it should not be shown as a real title.
func autoSourceTitleMatches(title, unit, kind, number string) bool {
	m := autoSourceTitle.FindStringSubmatch(strings.TrimSpace(title))
	if m == nil {
		return false
	}
	wantKind := map[string]string{"Диалог": "对话", "Текст": "课文"}[m[2]]
	if wantKind == "" || strings.TrimSpace(kind) != wantKind {
		return false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return false
	}
	unitN, err := strconv.Atoi(digitsOnly.FindString(unit))
	if err != nil || unitN != n {
		return false
	}
	fields := strings.Fields(number)
	return len(fields) == 2 && fields[0] == wantKind && fields[1] == m[3]
}

func cleanSourceTitle(title string) string {
	title = strings.TrimSpace(title)
	for strings.HasPrefix(title, "《") && strings.HasSuffix(title, "》") {
		title = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(title, "《"), "》"))
	}
	return title
}

// sourceHeading formats one source consistently for citations and search results.
func sourceHeading(s study.Source) string {
	book := strings.Join(strings.Fields(s.Book), " ")
	unit := strings.Join(strings.Fields(s.Unit), " ")
	kind := strings.TrimSpace(s.Kind)
	number := strings.TrimSpace(s.Number)
	title := strings.TrimSpace(s.Title)

	var body []string
	if bookUnit := strings.TrimSpace(book + unit); bookUnit != "" {
		body = append(body, bookUnit)
	}
	typePart := ""
	switch {
	case number != "" && kind != "" && !strings.HasPrefix(number, kind):
		typePart = kind + " " + number
	case number != "":
		typePart = number
	default:
		typePart = kind
	}
	if title != "" && !autoSourceTitleMatches(title, unit, kind, number) {
		title = cleanSourceTitle(title)
		if title != "" {
			if typePart != "" {
				typePart += "《" + title + "》"
			} else {
				typePart = "《" + title + "》"
			}
		}
	}
	if typePart != "" {
		body = append(body, typePart)
	}
	if len(body) == 0 {
		if strings.TrimSpace(s.PDF) != "" {
			return "教材 PDF"
		}
		return ""
	}
	return "来源 · " + strings.Join(body, " · ")
}
