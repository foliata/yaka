package reader

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

// The first screen is HTML that the site build writes from the same course, sizes and
// grammar rules as the views in this package. It stands in for them while the program
// is still on its way, and what the learner does on it is replayed by resumeEarly.

// firstLesson is one lesson as the first screen reads it.
type firstLesson struct {
	Title string      `json:"t"`
	Next  string      `json:"n,omitempty"`
	Cards []firstCard `json:"c"`
}

type firstCard struct {
	ID    string `json:"id"`
	Front string `json:"f"`
	Back  string `json:"b"`
	Say   string `json:"s,omitempty"`
	Audio string `json:"a,omitempty"`
	Title string `json:"t,omitempty"`
	Whole bool   `json:"w,omitempty"` // the back replaces the front instead of following it
}

// FirstIcons are the drawings the first screen shares with the app.
var FirstIcons = map[string]string{"back": svgArrowLeft, "next": svgArrowRight, "down": svgChevronDown, "sound": svgVolume2}

// FirstLessons renders every study lesson, keyed by its path in the app.
func FirstLessons(lib *study.Library) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, l := range lib.Lessons {
		if l.Book == 0 || l.Module == "texts" {
			continue
		}
		page := firstLesson{Title: fullTitle(l)}
		for _, card := range l.Cards {
			page.Cards = append(page.Cards, firstCardOf(l, card))
		}
		b := &strings.Builder{}
		enc := json.NewEncoder(b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(page); err != nil {
			return nil, err
		}
		out[l.Path] = []byte(b.String())
	}
	return out, nil
}

// FirstBooks lists the modules of each book in the order the app shows them.
func FirstBooks(lib *study.Library) map[int][][3]string {
	out := map[int][][3]string{}
	for i, b := range lib.Books {
		for _, key := range study.Modules {
			if list := b.Lessons[key]; len(list) > 0 {
				first := list[0].Path
				if key == "texts" {
					first = ""
				}
				out[i+1] = append(out[i+1], [3]string{study.Names[key], stressedHTML(moduleSamples[key]), first})
			}
		}
	}
	return out
}

func stressedHTML(text string) string {
	var b strings.Builder
	start := 0
	for i, r := range text {
		end := i + utf8.RuneLen(r)
		if r == '\u0301' || r != 'ё' && r != 'Ё' && !strings.HasPrefix(text[end:], "\u0301") {
			continue
		}
		if strings.HasPrefix(text[end:], "\u0301") {
			end += len("\u0301")
		}
		b.WriteString(html.EscapeString(text[start:i]) + "<i>" + html.EscapeString(text[i:end]) + "</i>")
		start = end
	}
	b.WriteString(html.EscapeString(text[start:]))
	return b.String()
}

// firstSize gives a size for a narrow and for a wide window.
type firstSize [2]float32

func (s firstSize) css() string { return fmt.Sprintf("--s:%gpx;--l:%gpx", s[0], s[1]) }

func sized(text string, word, front bool) firstSize {
	return firstSize{textSize(text, word, false, front), textSize(text, word, true, front)}
}

// line is a centered line of text.
func line(size firstSize, height float32, body string) string {
	return fmt.Sprintf(`<p class="ru" style="%s;line-height:%g">%s</p>`, size.css(), height, body)
}

func captionHTML(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return `<p class="cap">` + html.EscapeString(text) + `</p>`
}

func firstCardOf(l *study.Lesson, card study.Card) firstCard {
	out := firstCard{ID: card.ID, Say: study.Plain(card.Front), Audio: card.Sound()}
	if card.Exercise != nil {
		firstExercise(l, card, &out)
		return out
	}
	word, tr := strings.HasPrefix(card.ID, "w:"), strings.HasPrefix(card.ID, "tr:")
	order := tr && card.Tag == "连词成句"
	var front, back strings.Builder
	switch {
	case tr:
		out.Say = study.Plain(card.Back)
		front.WriteString(line(sized(card.Front, false, true), 1.5, stressedHTML(card.Front)))
		if order {
			front.WriteString(captionHTML(card.Note))
		}
		answer := stressedHTML(card.Back)
		if left, right, ok := strings.Cut(card.Back, card.Key); ok && card.Key != "" {
			answer = html.EscapeString(left) + "<u>" + html.EscapeString(card.Key) + "</u>" + html.EscapeString(right)
		}
		back.WriteString(line(sized(card.Back, false, false), 1.5, answer))
	case card.Phrase != nil:
		front.WriteString(firstPhrase(card))
		back.WriteString(line(firstSize{22, 22}, 1.5, stressedHTML(card.Back)))
	default:
		front.WriteString(line(sized(card.Front, word, true), 1.4, stressedHTML(card.Front)))
		front.WriteString(captionHTML(card.Note))
		back.WriteString(line(firstSize{22, 22}, 1.5, stressedHTML(card.Back)))
	}
	if !word && !order {
		back.WriteString(captionHTML(card.Note))
	}
	if len(card.Variants) > 0 {
		label := "同义"
		if tr {
			label = "也可以说"
		}
		back.WriteString(`<div class="also"><small>` + label + `</small>`)
		for _, v := range card.Variants {
			back.WriteString(`<p>` + stressedHTML(v) + `</p>`)
		}
		back.WriteString(`</div>`)
	}
	out.Front, out.Back = front.String(), back.String()
	return out
}

func firstPhrase(card study.Card) string {
	list := tokens(card)
	size := sized(card.Front, false, true)
	short := len(list) <= phraseWords
	class := "words"
	if !short {
		class = "words long"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="%s" style="%s">`, class, size.css())
	for _, t := range list {
		b.WriteString(`<span><b>` + stressedHTML(t.text) + `</b>`)
		if short && t.kind != "" {
			b.WriteString(`<small>` + html.EscapeString(t.kind) + `</small>`)
		}
		if short && t.ending != "" {
			b.WriteString(`<small class="end">` + html.EscapeString(t.ending) + `</small>`)
		}
		b.WriteString(`</span>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func firstExercise(l *study.Lesson, card study.Card, out *firstCard) {
	q := card.Exercise
	out.Title = l.Title + " · " + q.SecTitle
	out.Whole = true
	out.Say = study.Plain(q.Full)
	if q.Full == "" {
		out.Say = study.Plain(card.Back)
	}
	size := sized(card.Front, false, true)
	left, right, blank := strings.Cut(card.Front, "___")
	rest := ""
	if q.Cue != "" && !strings.Contains(card.Front, q.Cue) {
		rest = fmt.Sprintf(`<p class="ru mute" style="%s;line-height:1.5">（%s）</p>`, firstSize{max(16, size[0]*0.7), max(16, size[1]*0.7)}.css(), html.EscapeString(q.Cue))
	}
	rest += captionHTML(q.HintNote)
	out.Front = line(size, 1.5, html.EscapeString(card.Front)) + rest
	var b strings.Builder
	if blank {
		b.WriteString(line(size, 1.5, html.EscapeString(left)+`<b class="fill">`+html.EscapeString(card.Back)+`</b>`+html.EscapeString(right)))
	} else {
		b.WriteString(line(size, 1.5, html.EscapeString(card.Front)))
	}
	b.WriteString(rest + `<div class="why">`)
	put := func(class, text string) {
		if text != "" {
			b.WriteString(`<p class="` + class + `">` + text + `</p>`)
		}
	}
	if !blank {
		put("ans", html.EscapeString(card.Back))
		put("full", html.EscapeString(q.Full))
	}
	put("zh", html.EscapeString(q.Zh))
	put("rule", html.EscapeString(q.Rule))
	put("rule mute", html.EscapeString(q.Note))
	if q.Trap != "" {
		put("rule", `<b>易错&ensp;</b>`+html.EscapeString(q.Trap))
	}
	if q.Src != q.Note {
		put("src mute", html.EscapeString(q.Src))
	}
	b.WriteString(`</div>`)
	out.Back = b.String()
}

// early is what the learner did on the first screen. Each account keeps its own.
type early struct {
	Path   string       `json:"path"`
	Index  int          `json:"index"`
	Shown  bool         `json:"shown"`
	Sheet  string       `json:"sheet"`
	Grades []earlyGrade `json:"grades"`
}

type earlyGrade struct {
	Path  string `json:"p"`
	Index int    `json:"i"`
	Grade int    `json:"g"`
}

// resumeEarly carries the first screen over: its grades go through rate like any
// other, and the app opens on the card it was showing.
func (a *App) resumeEarly() {
	closeFirst()
	var e early
	key := profileEarlyKey(a.profiles.ActiveID)
	if readJSON(key, &e) != nil || e.Path == "" && e.Sheet == "" {
		return
	}
	remove(key)
	for _, g := range e.Grades {
		if l := a.library.ByPath[g.Path]; l != nil && l.Module != "texts" && g.Index >= 0 && g.Index < len(l.Cards) && g.Grade >= 1 && g.Grade <= 4 {
			a.move(l, g.Index)
			a.rate(l, g.Index, g.Grade)
		}
	}
	if l := a.library.ByPath[e.Path]; l != nil && l.Module != "texts" {
		if a.current != (position{l.Path, e.Index}) {
			a.move(l, e.Index)
		}
		a.revealed = e.Shown
	}
	if e.Sheet != "" {
		a.openSheet(e.Sheet)
	}
}

// FirstColors hands the app's colors to web/first.css.
func FirstColors() string {
	var b strings.Builder
	b.WriteString(":root{")
	for _, c := range []struct {
		name  string
		color ui.Color
	}{{"canvas", canvas}, {"text", theme.Text}, {"stress", stressColor}, {"muted", theme.TextMuted}, {"fill", fill}, {"accent", theme.Accent}, {"surface", theme.Surface}, {"film", filmDark}} {
		fmt.Fprintf(&b, "--%s:#%02x%02x%02x;", c.name, c.color.R, c.color.G, c.color.B)
	}
	b.WriteString("}\n")
	return b.String()
}
