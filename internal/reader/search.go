package reader

import (
	"fmt"
	"regexp"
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
	matches            []hit
	scope              int
}

func (a *App) results(c *ui.Context, path string) {
	titles := map[string]string{"/search": "查词与课文", "/sources": "查出处", "/review": "今日复习", "/mistakes": "错题本"}
	a.header(c, titles[path])
	s := &a.search
	review := path == "/review" || path == "/mistakes"
	q := ""
	if !review {
		ui.SearchField(c, &s.query).Placeholder("输入俄语或中文").Height(actionHeight)
		q = study.Normalize(s.query)
		if path == "/search" {
			ui.Segmented(c, &s.scope, "全部", "单词", "词组", "课文").FillEqually()
		}
		if q == "" {
			return
		}
	}
	now := time.Now().UnixMilli()
	key := path + strconv.Itoa(s.scope) + ":" + q
	if s.key != key || review {
		s.key = key
		s.matches = nil
		seen := map[string]bool{}
		for _, l := range a.library.Lessons {
			if path == "/search" && s.scope != 0 && l.Module != []string{"", "words", "phrases", "texts"}[s.scope] {
				continue
			}
			for i, card := range l.Cards {
				if review {
					rec := a.Progress[card.ID]
					if seen[card.ID] || rec.Grade == 0 || path == "/review" && rec.Due > now || path == "/mistakes" && rec.Grade > 2 {
						continue
					}
				} else {
					if path == "/sources" && len(card.Sources) == 0 && l.Module != "texts" {
						continue
					}
					if !a.library.Matches(card, q) {
						continue
					}
				}
				if review {
					seen[card.ID] = true
				}
				s.matches = append(s.matches, hit{l, i})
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
	ui.List(c.Key(key), nil, len(s.matches), func(i int) {
		h := s.matches[i]
		l := h.lesson
		card := l.Cards[h.index]
		if ui.ButtonBase(c).Column().AlignItems(ui.Start).Label(card.Front).Padding(gutter).Gap(8).Children(func() {
			ui.Text(c, card.Front).Font(russian).FontSize(18)
			if l.Module != "texts" {
				ui.Text(c, card.Back).SingleLine()
			}
			ui.Text(c, lessonName(l)+" · "+l.Title).TextColor(theme.TextMuted)
			if path == "/sources" {
				a.citations(c, card, false)
			}
		}).Clicked() {
			a.start(l, h.index)
			a.revealed = path == "/sources"
		}
	}).Grow(1)
	if review && primary(c, fmt.Sprintf("开始复习 · %d 张", len(s.matches))).Clicked() {
		var cards []study.Card
		for _, h := range s.matches {
			cards = append(cards, h.lesson.Cards[h.index])
		}
		a.run(cards, titles[path], false, false)
	}
}

var pdfPath = regexp.MustCompile("^sources/[a-zA-Z0-9_-]+[.]pdf$")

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
		if source.TextKey != "" && quiet(key, "阅读原文").AlignSelf(ui.Start).Clicked() {
			for _, l := range a.library.Lessons {
				if l.Module != "texts" {
					continue
				}
				for j, p := range l.Cards {
					if p.ID == source.TextKey {
						a.source = &returnCard{a.current, a.revealed, a.reverse, a.reference}
						a.move(l, j)
						a.router.Push(l.Path)
						return
					}
				}
			}
		}
		if pdfPath.MatchString(source.PDF) && quiet(key, "教材 PDF · 第 "+source.Page+" 页").Clicked() {
			page, _ := strconv.Atoi(fmt.Sprint(source.PDFPage))
			openExternal(fmt.Sprintf("https://foliata.github.io/yaka/%s#page=%d", source.PDF, max(1, page)))
		}
	}
}

func (a *App) details(c *ui.Context, card study.Card) {
	for _, v := range card.Variants {
		ui.Text(c, v).Font(russian).FontSize(17).Selectable()
	}
	if strings.HasPrefix(card.ID, "p:") {
		for i, w := range study.RussianWord.FindAllString(card.Front, -1) {
			info := ""
			if i < len(card.Grammar) {
				info = card.Grammar[i]
			}
			for _, u := range a.library.Usage[study.Normalize(w)] {
				info += "   " + strings.TrimSpace(u.Lemma+"  "+u.Zh+"  "+u.Partner)
			}
			if info != "" {
				ui.Text(c, w+"   "+info).Font(russian).FontSize(16).LineHeight(1.5).Selectable()
			}
		}
	}
}

func (a *App) unit(c *ui.Context) {
	l := a.lesson(a.current.Path)
	a.header(c, "本课全部")
	if l == nil {
		ui.Text(c, "请先选择一课。")
		return
	}
	ui.SearchField(c, &a.search.filter).Placeholder("筛选本课").Height(actionHeight)
	q := study.Normalize(a.search.filter)
	ui.Scroll(c.Key(q)).Grow(1).Gap(16).Children(func() {
		for i, card := range l.Cards {
			if q != "" && !a.library.Matches(card, q) {
				continue
			}
			if ui.ButtonBase(c.Key(strconv.Itoa(i))).Column().AlignItems(ui.Start).Gap(8).Padding(12).Children(func() {
				ui.Text(c, card.Front).Font(russian).FontSize(20)
				ui.Text(c, card.Back).Font(russian).FontSize(17).LineHeight(1.5)
			}).Clicked() {
				a.start(l, i)
			}
		}
	})
	if primary(c, "背这一课").Clicked() {
		a.start(l, 0)
	}
}
