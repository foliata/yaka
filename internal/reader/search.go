package reader

import (
	"fmt"
	"html"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

type hit struct {
	lesson *study.Lesson
	index  int
}

type searchState struct {
	query, filter, key string
	shown              string // the query the matches answer
	typed              string
	at                 time.Time // when typed last changed
	matches            []hit
	scope              int
	open               string // the source whose whole text is out
}

// typingRest is how long the learner pauses before the results follow the query, so
// that laying them out never holds a letter back.
const typingRest = 90 * time.Millisecond

// Settle readies what the first answer shows, once the opening page has come to rest.
func (a *App) Settle() {
	library := a.base
	time.AfterFunc(300*time.Millisecond, func() {
		a.Window.Update(a.primeText)
		library.WarmDict()
	})
	if !library.Whole() {
		fetchRest(func(raw []byte) {
			if err := library.Supply(raw); err != nil {
				log.Print(err)
				return
			}
			library.WarmDict()
			a.Window.Update(func() {
				// Edited decks took what they could from the course before.
				if lib, err := library.WithDecks(a.Decks, a.Deleted); err == nil && a.base == library {
					a.library = lib
				}
			})
		})
	}
}

// absent says that there is nothing, or that it has yet to arrive (study.Split).
func (a *App) absent(c *ui.Context, text string) {
	if !a.library.Whole() {
		text = "还在下载，稍等就会出现。"
	}
	ui.Text(c, text).TextColor(theme.TextMuted)
}

// warm builds the search index ahead of the first query.
func (a *App) warm() {
	if a.warmed != a.library && a.library.Whole() {
		a.warmed = a.library
		go a.library.Warm()
	}
}

func (a *App) results(c *ui.Context, path string) {
	titles := map[string]string{"/search": "查词与课文", "/sources": "查出处", "/review": "今日复习", "/mistakes": "错题本"}
	a.header(c, titles[path])
	s := &a.search
	review := path == "/review" || path == "/mistakes"
	q := ""
	if !review {
		field := plain(ui.SearchField(c, &s.query)).Placeholder("输入俄语或中文").Height(actionHeight)
		if a.platform < 2 { // a phone would open its keyboard over the results
			field.AutoFocus()
		}
		q = study.Normalize(s.query)
		if path == "/search" {
			segments(c, &s.scope, "全部", "单词", "词组", "课文", "语法")
		}
		a.warm()
		if q != s.typed {
			s.typed, s.at = q, c.Now()
		}
		if q == "" {
			return
		}
	}
	now := time.Now().UnixMilli()
	key := path + strconv.Itoa(s.scope) + ":" + q
	rest := typingRest - c.Now().Sub(s.at)
	if s.key != key && !review && (rest > 0 || !a.library.Ready()) {
		if !a.library.Whole() {
			ui.Text(c, "词典还在下载，到了就能查。").TextColor(theme.TextMuted)
		}
		c.After(max(rest, 16*time.Millisecond))
		if s.shown == "" || !strings.HasPrefix(s.key, path+strconv.Itoa(s.scope)+":") {
			return
		}
		key, q = s.key, s.shown
	}
	if s.key != key || review {
		s.shown = q
		s.key = key
		s.matches = nil
		if review {
			seen := map[string]bool{}
			for _, l := range a.library.Lessons {
				for i, card := range l.Cards {
					rec := a.Progress[card.ID]
					if seen[card.ID] || rec.Grade == 0 || path == "/review" && !due(rec, now) || path == "/mistakes" && rec.Grade > 2 {
						continue
					}
					seen[card.ID] = true
					s.matches = append(s.matches, hit{l, i})
				}
			}
		} else {
			module := ""
			if path == "/search" && s.scope != 0 {
				module = []string{"", "words", "phrases", "texts", "grammar"}[s.scope]
			}
			for _, h := range a.library.Search(module, path == "/sources", q) {
				s.matches = append(s.matches, hit{h.Lesson, h.Index})
			}
		}
	}
	if len(s.matches) == 0 {
		msg := "没有找到匹配的词句。"
		if review {
			msg = "没有待复习的卡片。"
		}
		ui.Text(c, msg)
		return
	}
	if !review {
		ui.Textf(c, "找到 %d 处", len(s.matches)).FontSize(captionSize).TextColor(theme.TextMuted)
	}
	ui.List(c.Key(key), nil, len(s.matches), func(i int) {
		h := s.matches[i]
		l := h.lesson
		card := l.Cards[h.index]
		if path == "/sources" {
			a.sourceResult(c, h, card, q)
			return
		}
		if ui.ButtonBase(c).Column().AlignItems(ui.Start).Label(card.Front).Padding(12, 4).Gap(4).Children(func() {
			place := lessonName(l) + " · " + l.Title
			if l.Module == "texts" {
				ui.Text(c, place+" · "+card.Front).Font(russian).FontSize(captionSize).TextColor(theme.TextMuted)
				if sentence, term := a.library.Snippet(card, q); sentence != "" {
					a.marked(c, term, sentence)
				}
				return
			}
			front := study.Plain(card.Front)
			if card.Exercise != nil && card.Exercise.Full != "" {
				front = study.Plain(card.Exercise.Full)
			}
			if review {
				stressed(c, card.Front).FontSize(18)
			} else {
				a.marked(c, q, front).FontSize(18)
			}
			back := card.Back
			if card.Exercise != nil {
				back = card.Exercise.Zh
			}
			ui.Text(c, back).SingleLine()
			ui.Text(c, place).FontSize(captionSize).TextColor(theme.TextMuted)
		}).Clicked() {
			a.start(l, h.index)
		}
	}).Grow(1)
	if review && primary(c, fmt.Sprintf("开始复习 · %d 张", len(s.matches))).Clicked() {
		var cards []study.Card
		for _, h := range s.matches {
			cards = append(cards, h.lesson.Cards[h.index])
		}
		a.run(cards, titles[path], false, a.Prefs.Mode == flipped)
	}
}

// ownPDF tells a page of the textbook that comes with the app from any other address.
func ownPDF(path string) bool {
	name, ok := strings.CutPrefix(path, "sources/")
	name, pdf := strings.CutSuffix(name, ".pdf")
	return ok && pdf && name != "" && !strings.ContainsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	})
}

func (a *App) citations(c *ui.Context, card study.Card, links bool) {
	for i, source := range card.Sources {
		key := c.Key(strconv.Itoa(i))
		if title := strings.TrimSpace(source.Book + " " + source.Unit + " " + source.Number + " " + source.Title); title != "" {
			if links && source.Number != "" {
				title = "来源 · " + source.Number
			}
			ui.Text(key, title).FontSize(captionSize).TextColor(theme.Accent)
		}
		if source.Quote == "" && source.Text != "" {
			a.highlight(key, card.Front, source.Text)
		}
		if source.Quote != "" {
			a.highlight(key, card.Front, source.Quote)
		}
		if !links {
			continue
		}
		if source.TextKey != "" && link(key, "阅读原文", "阅读原文 "+strconv.Itoa(i)) {
			for _, l := range a.library.Lessons {
				if l.Module != "texts" {
					continue
				}
				for j, p := range l.Cards {
					if p.ID == source.TextKey {
						a.source = &returnCard{a.current, a.revealed, a.reference}
						a.move(l, j)
						a.router.Push(l.Path)
						return
					}
				}
			}
		}
		if ownPDF(source.PDF) && link(key, "教材 PDF · 第 "+source.Page+" 页", "PDF "+strconv.Itoa(i)) {
			openPDF(source)
		}
	}
}

// sourceResult shows where a phrase comes from, with the whole passage a tap away.
func (a *App) sourceResult(c *ui.Context, h hit, card study.Card, q string) {
	ui.Column(c).AlignItems(ui.Start).Padding(12, 4).Gap(4).Children(func() {
		if ui.ButtonBase(c).Column().AlignItems(ui.Start).Label(card.Front).Gap(4).Children(func() {
			a.marked(c, q, study.Plain(card.Front)).FontSize(20)
			ui.Text(c, card.Back)
		}).Clicked() {
			a.start(h.lesson, h.index)
			a.revealed = true
		}
		for i, source := range card.Sources {
			key := c.Key(strconv.Itoa(i))
			quote := source.Quote
			if quote == "" {
				quote = source.Text
			}
			if quote != "" {
				a.highlight(key, card.Front, quote)
			}
			id := card.ID + strconv.Itoa(i)
			full := a.passage(source.TextKey)
			ui.Row(c.Key("place " + strconv.Itoa(i))).Wrap().GapX(16).AlignItems(ui.Center).Children(func() {
				place := strings.Trim(source.Unit+" · "+source.Number, " ·")
				if ownPDF(source.PDF) {
					if link(c, place+"，原书第 "+source.Page+" 页") {
						openPDF(source)
					}
				} else {
					ui.Text(c, place).FontSize(captionSize).TextColor(theme.TextMuted)
				}
				if full != "" {
					label := "看全文"
					if a.search.open == id {
						label = "收起"
					}
					if link(c, label) {
						if a.search.open == id {
							a.search.open = ""
						} else {
							a.search.open = id
						}
					}
				}
			})
			if a.search.open == id {
				a.highlight(c.Key("full "+strconv.Itoa(i)), card.Front, full)
			}
		}
	})
}

func link(c *ui.Context, label string, keyLabel ...string) bool {
	key := label
	if len(keyLabel) > 0 {
		key = keyLabel[0]
	}
	return ui.ButtonBase(c.Key(key)).Label(label).Height(actionHeight).AlignSelf(ui.Start).Children(func() {
		ui.Text(c, label).FontSize(mutedSize).TextColor(theme.TextMuted)
	}).Clicked()
}

func (a *App) passage(id string) string {
	if id == "" {
		return ""
	}
	if text, ok := a.library.PassageByID[id]; ok {
		return text
	}
	for _, b := range a.library.Books {
		for _, l := range b.Lessons["texts"] {
			for _, p := range l.Cards {
				if p.ID == id {
					return p.Back
				}
			}
		}
	}
	return ""
}

func openPDF(source study.Source) {
	page, _ := strconv.Atoi(fmt.Sprint(source.PDFPage))
	openExternal(fmt.Sprintf("https://foliata.github.io/yaka/%s#page=%d", source.PDF, max(1, page)))
}

func (a *App) unit(c *ui.Context) {
	l := a.lesson(a.current.Path)
	if l == nil {
		a.header(c, "整课浏览")
		ui.Text(c, "请先选择一课。")
		return
	}
	sheet := "选择课次"
	if l.Book == 0 {
		sheet = ""
	}
	a.topBar(c, fullTitle(l), sheet, false)
	q := study.Normalize(a.search.filter)
	var found []int
	for i, card := range l.Cards {
		if q == "" || a.library.Matches(card, q) {
			found = append(found, i)
		}
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		plain(ui.SearchField(c, &a.search.filter)).Placeholder("在本课里找").Height(actionHeight).Grow(1).MinWidth(0)
		if quiet(c, "打印").Clicked() {
			printPage(sheetHTML(l, found))
		}
	})
	ui.List(c.Key(l.Path+q), nil, len(found), func(n int) {
		i := found[n]
		card := l.Cards[i]
		if ui.ButtonBase(c).Label(study.Plain(card.Front)).AlignItems(ui.Start).Gap(12).Padding(12, 4).Children(func() {
			ui.Text(c, strconv.Itoa(i+1)).Width(24).Shrink(0).LineHeight(2).FontSize(captionSize).TextColor(theme.TextMuted)
			ui.Column(c).Grow(1).Width(0).AlignItems(ui.Start).Gap(4).Children(func() {
				list := tokens(card)
				if card.Phrase != nil && len(list) <= phraseWords && len(card.Grammar) > 0 {
					ui.Row(c).Wrap().GapX(16).GapY(4).Children(func() {
						for _, t := range list {
							ui.Column(c).Children(func() {
								stressed(c, t.text).FontSize(20).LineHeight(1.4)
								ui.RichText(c, ui.Span{Text: t.kind + " "}, ui.Span{Text: strings.Split(t.ending, " · ")[0], Color: theme.Accent}).FontSize(captionSize).TextColor(theme.TextMuted)
							})
						}
					})
				} else {
					stressed(c, card.Front).FontSize(20).LineHeight(1.4)
				}
				ui.Text(c, card.Back).Font(russian).FontSize(bodySize).LineHeight(1.5)
				if card.Phrase != nil && card.Note != "" {
					ui.Text(c, card.Note).Font(russian).FontSize(captionSize).LineHeight(1.5).TextColor(theme.TextMuted)
				}
			})
		}).Clicked() {
			a.start(l, i)
		}
	}).Grow(1)
	if primary(c, "背这一课").FillWidth().MaxWidth(actionWidth).AlignSelf(ui.Center).Clicked() {
		a.start(l, 0)
	}
}

// sheetHTML is a lesson as a page for the printer.
func sheetHTML(l *study.Lesson, cards []int) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><meta charset="utf-8"><title>Yaka</title><style>body{font:11pt/1.5 Literata,Georgia,serif;margin:0}h1{font-size:15pt}table{width:100%;border-collapse:collapse}td{padding:4pt 8pt 4pt 0;vertical-align:top}tr{break-inside:avoid}td:first-child{width:18pt;color:#777}td:nth-child(2){width:48%;font-size:13pt}small{color:#666}</style><h1>`)
	b.WriteString(html.EscapeString(lessonName(l) + " · " + fullTitle(l)))
	b.WriteString("</h1><table>")
	for _, i := range cards {
		card := l.Cards[i]
		fmt.Fprintf(&b, "<tr><td>%d<td>%s<td>%s", i+1, html.EscapeString(card.Front), html.EscapeString(card.Back))
		if card.Phrase != nil && card.Note != "" {
			b.WriteString("<br><small>" + html.EscapeString(card.Note) + "</small>")
		}
	}
	b.WriteString("</table>")
	return b.String()
}
