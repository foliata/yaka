package reader

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

// token is a word of a phrase with its grammar, for example 名词 阳性单数 and 宾格 · 第四格.
type token struct{ text, kind, ending string }

var caseNames = []string{"主格", "属格", "与格", "宾格", "工具格", "前置格"}
var caseOrdinals = []string{"第一格", "第二格", "第三格", "第四格", "第五格", "第六格"}

// bracketed parts "вин. п.（кого）" into what is in front of the brackets and in them.
func bracketed(s string) (core, tail string, ok bool) {
	body, closed := strings.CutSuffix(s, "）")
	from := strings.LastIndex(body, "）") + 1 // the last pair, when there are several
	i := strings.Index(body[from:], "（")
	if !closed || i < 0 {
		return s, "", false
	}
	return body[:from+i], body[from+i+len("（"):], true
}

func hasLetters(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

func tokens(card study.Card) []token {
	var out []token
	fields := strings.Fields(card.Front)
	aligned := len(fields) == len(card.Grammar)
	at := 0
	for i, field := range fields {
		t := token{text: field}
		label := ""
		if aligned {
			label = card.Grammar[i]
		} else if hasLetters(field) && at < len(card.Grammar) {
			label = card.Grammar[at]
			at++
		}
		t.kind, t.ending = grammarLines(label)
		out = append(out, t)
	}
	return out
}

// grammarRead keeps what grammarLines said: lists ask for the same few hundred labels
// each time they scroll by a frame.
var grammarRead sync.Map // of [2]string

func grammarLines(label string) (kind, ending string) {
	if lines, ok := grammarRead.Load(label); ok {
		return lines.([2]string)[0], lines.([2]string)[1]
	}
	kind, ending = readGrammar(label)
	grammarRead.Store(label, [2]string{kind, ending})
	return kind, ending
}

func readGrammar(label string) (kind, ending string) {
	var kinds []string
	for _, part := range strings.FieldsFunc(label, func(r rune) bool { return r == '·' || r == '/' }) {
		part = strings.TrimSpace(part)
		core, tail := part, ""
		if a, b, ok := bracketed(part); ok {
			core, tail = a, b
		}
		found := -1
		for i := range caseNames {
			if strings.Contains(core, caseNames[i]) || strings.Contains(core, caseOrdinals[i]) {
				found = i
				break
			}
		}
		if found < 0 {
			if part != "" {
				kinds = append(kinds, part)
			}
			continue
		}
		core = strings.NewReplacer(caseNames[found], "", caseOrdinals[found], "").Replace(core)
		for _, extra := range []string{strings.TrimSpace(core), tail} {
			if extra != "" {
				kinds = append(kinds, extra)
			}
		}
		if ending != "" {
			ending += " / "
		}
		ending += caseNames[found] + " · " + caseOrdinals[found]
	}
	return strings.Join(kinds, " "), ending
}

func grammarText(c *ui.Context, t token) {
	if t.kind != "" {
		ui.Text(c, t.kind).FontSize(captionSize).LineHeight(1.4).TextColor(c.Theme().TextMuted).TextAlign(ui.Center)
	}
	if t.ending != "" {
		ui.Text(c, t.ending).FontSize(captionSize).LineHeight(1.4).TextColor(c.Theme().Accent).FontWeight(600).TextAlign(ui.Center)
	}
}

const phraseWords = 4 // a longer phrase reads as a sentence

// phrase shows a phrase word by word. A short one carries its grammar under each
// word; a sentence, or any phrase shown plain, stays a sentence, and shows the grammar of the word tapped.
func (a *App) phrase(c *ui.Context, card study.Card, size float32, shown, plain bool) {
	list := tokens(card)
	marks := a.Gaps[card.ID]
	short := len(list) <= phraseWords && !plain
	gapX, gapY := size*0.45, float32(12)
	if !short {
		size = min(size, 28)
		gapX = size * 0.3
		gapY = 0
	}
	picked := -1
	ui.Row(c).Wrap().Justify(ui.Center).AlignItems(ui.Start).GapX(gapX).GapY(gapY).Children(func() {
		for i, t := range list {
			marked := slices.Contains(marks, i)
			blank := marked && !a.gapMode && !a.revealed && !a.opened[i]
			grammar := t.kind != "" || t.ending != ""
			// Study by tapping hides the labels; a sentence offers them once it is understood.
			tappable := hasLetters(t.text) && (a.gapMode || blank || grammar && (a.Prefs.Tap || !short && shown))
			key := c.Key(strconv.Itoa(i))
			word := ui.Column(key).KeepFocus()
			if tappable {
				word.Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).Label(study.Plain(t.text))
				if blank {
					word.Label("显示挖空 " + strconv.Itoa(i+1))
				}
			}
			word.AlignItems(ui.Center).Gap(4).MaxWidthPercent(100)
			if a.gapMode && tappable {
				word.Padding(4, 8).Radius(radius).Background(soft(c))
				if marked {
					word.Background(mark)
				}
			}
			word.Children(func() {
				if blank {
					n := 0
					for _, r := range t.text {
						if unicode.IsLetter(r) {
							n++
						}
					}
					ui.Text(c, strings.Repeat("·", max(3, n))).Font(russian).FontSize(size).LineHeight(1.4).Bold()
				} else {
					text := stressed(c, t.text).FontSize(size).LineHeight(1.4)
					if tappable && !a.gapMode {
						text.DottedUnderline().DecorationColor(c.Theme().TextMuted).UnderlineOffset(6)
					} else if !tappable {
						text.Selectable()
					}
				}
				if short && !a.gapMode && (!a.Prefs.Tap || a.opened[i]) {
					grammarText(c, t)
				}
			})
			if tappable && word.Clicked() {
				if a.gapMode {
					a.toggleGap(card.ID, i)
				} else {
					if !short && !blank {
						a.word = i
					} else {
						a.opened[i] = !a.opened[i]
					}
				}
			}
			if !short && !blank && a.word == i {
				picked = i
			}
		}
	})
	if picked >= 0 && !a.gapMode {
		ui.Column(c).AlignItems(ui.Center).Gap(4).Padding(4, 0).Children(func() {
			ui.Text(c, study.Plain(strings.TrimRight(list[picked].text, ".,!?;:"))).Font(russian).FontSize(bodySize)
			grammarText(c, list[picked])
		})
	}
}

func (a *App) toggleGap(id string, i int) {
	h := a.history
	gaps := map[string][]int{}
	for k, v := range h.Gaps {
		gaps[k] = v
	}
	list := slices.Clone(gaps[id])
	if at := slices.Index(list, i); at >= 0 {
		list = slices.Delete(list, at, at+1)
	} else {
		list = append(list, i)
		slices.Sort(list)
	}
	if len(list) == 0 {
		delete(gaps, id)
	} else {
		gaps[id] = list
	}
	h.Gaps = gaps
	a.persist(h)
}
