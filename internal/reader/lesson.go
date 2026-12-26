package reader

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

type returnCard struct {
	position
	revealed, reverse bool
	tab               int
}

func (a *App) start(l *study.Lesson, i int) {
	a.source = nil
	a.reverse = false
	a.move(l, i)
	a.router.Push(l.Path)
}

func (a *App) move(l *study.Lesson, i int) {
	a.revealed = false
	a.reference = 0
	i = max(0, min(i, len(l.Cards)-1))
	if l.Book > 0 {
		a.bookID = l.Book
	}
	if l.Module == "texts" {
		a.current = position{l.Path, i}
		return
	}
	a.remember(l.Path, i)
}

func (a *App) study(c *ui.Context, l *study.Lesson) {
	if a.source != nil && a.source.Path == l.Path {
		s := a.source
		a.source = nil
		a.move(l, s.Index)
		a.revealed, a.reverse, a.reference = s.revealed, s.reverse, s.tab
	}
	if l == a.session && a.Active != nil && a.current.Path != l.Path {
		a.move(l, a.Active.Index)
		a.reverse = a.Active.Reverse
	}
	if a.current.Path != l.Path || a.current.Index < 0 || a.current.Index >= len(l.Cards) {
		a.move(l, a.Positions[l.Path].Index)
	}
	if l.Module == "texts" {
		a.reading(c, l)
		return
	}
	if l.Book > 0 {
		a.bookID = l.Book
	}
	w, h := c.Size()
	wide := w >= desktopMin && l.Book > 0 && !a.focus
	i := a.current.Index
	card := l.Cards[i]
	if wide {
		ui.Row(c).Height(headerHeight).AlignItems(ui.Center).Gap(12).Children(func() {
			if ui.ButtonBase(c).Label("返回").Gap(12).Height(actionHeight).Children(func() {
				ui.Image(c, a.logo).Size(36, 36)
				ui.Text(c, "Yaka").Bold().FontSize(18)
			}).Clicked() || a.key(c, ui.KeyEscape) {
				a.back()
			}
			ui.Spacer(c)
			a.modules(c, l)
			a.more(c)
		})
	} else if a.focus {
		if quiet(c, "退出专注").AlignSelf(ui.End).Clicked() || a.key(c, ui.KeyEscape) {
			a.focus = false
		}
	} else {
		title := fullTitle(l)
		sheet := "选择课次"
		if l.Book == 0 {
			sheet = ""
		}
		if card.Exercise != nil {
			title = l.Title + " · " + card.Exercise.SecTitle
		}
		ui.Column(c).Padding(0, 8).Children(func() { a.topBar(c, title, sheet, false) })
	}
	ui.Row(c).Grow(1).MinHeight(0).Gap(24).AlignItems(ui.Stretch).Justify(ui.Center).Children(func() {
		if wide {
			list := a.library.Books[l.Book-1].Lessons[l.Module]
			ui.Column(c).WidthPercent(20).Padding(16, 0, 16, 8).Gap(12).Children(func() {
				ui.Row(c).Height(actionHeight).Padding(0, 12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "课次").Bold().Grow(1)
					ui.Textf(c, "%d 课", len(list)).TextColor(theme.TextMuted).FontSize(captionSize)
				})
				ui.Scroll(c.Key(l.Module)).Grow(1).Children(func() { a.lessonRows(c, list, l) })
			})
		}
		center := ui.Column(c).Width(0).Grow(1).MinWidth(0)
		if w >= desktopMin {
			center.Padding(16, 0).MaxWidth(860)
		}
		center.Children(func() {
			panel := ui.Column(c).Fill().Background(theme.Surface).Clip()
			if w >= desktopMin {
				panel.Radius(panelRadius)
			}
			panel.Children(func() {
				ui.Box(c).Height(3).WidthPercent(100 * float32(i+1) / float32(len(l.Cards))).Background(stressColor).Radius(2)
				var refHeight float32
				if !wide && !a.focus && a.revealed && card.Phrase != nil && h >= 580 {
					refHeight = min(240, h*0.27)
				}
				ui.Scroll(c.Key(l.Path + strconv.Itoa(i))).Grow(1).MinHeight(0).Children(func() {
					height := h - headerHeight - 3 - 2*actionHeight - 44 - refHeight
					if w >= desktopMin {
						height -= 32
					}
					ui.Column(c).MinHeight(max(0, height)).Justify(ui.Center).Gap(12).Padding(20, gutter).Children(func() { a.question(c, card, wide) })
					if !wide && a.revealed && !a.focus && refHeight == 0 {
						ui.Column(c).Padding(32, 16, 16).Gap(12).Children(func() { a.references(c, l, card, false) })
					}
				})
				ui.Column(c).Gap(12).Padding(8, gutter, 24).FillWidth().MaxWidth(actionWidth + 2*gutter).AlignSelf(ui.Center).Children(func() {
					a.pager(c, l, i)
					a.actions(c, l, i, wide)
				})
				if refHeight > 0 {
					ui.Column(c).Height(refHeight).Padding(0, gutter, 12).Gap(8).Children(func() { a.references(c, l, card, true) })
				}
			})
		})
		if wide {
			ui.Column(c).WidthPercent(25).Gap(8).Padding(16, 4, 16, 0).Children(func() { a.references(c, l, card, true) })
		}
	})
}

func stressed(c *ui.Context, text string) ui.Element {
	var spans []ui.Span
	start := 0
	for i, r := range text {
		end := i + utf8.RuneLen(r)
		if r == '́' || (r != 'ё' && r != 'Ё' && !strings.HasPrefix(text[end:], "́")) {
			continue
		}
		if strings.HasPrefix(text[end:], "́") {
			end += len("́")
		}
		if start < i {
			spans = append(spans, ui.Span{Text: text[start:i]})
		}
		spans = append(spans, ui.Span{Text: text[i:end], Color: stressColor})
		start = end
	}
	if start < len(text) {
		spans = append(spans, ui.Span{Text: text[start:]})
	}
	return ui.RichText(c, spans...).Font(russian)
}

func (a *App) question(c *ui.Context, card study.Card, wide bool) {
	word := strings.HasPrefix(card.ID, "w:")
	vocab := word || card.Phrase != nil
	tr := strings.HasPrefix(card.ID, "tr:")
	front, back := card.Front, card.Back
	if a.reverse && (vocab || tr && card.Tag != "连词成句") {
		front, back = back, front
	}
	if a.cloze && !a.reverse && !a.revealed && vocab {
		if loc := study.RussianWord.FindStringIndex(front); loc != nil {
			front = front[:loc[0]] + "____" + front[loc[1]:] + "\n" + card.Back
		}
	}
	if canSpeak && (a.revealed || !tr && !a.reverse && !a.cloze || tr && a.reverse && card.Tag != "连词成句") {
		if iconAction(c, "朗读", iconVolume2).AlignSelf(ui.Center).Clicked() {
			text := card.Front
			if tr {
				text = card.Back
			}
			if card.Exercise != nil && a.revealed {
				text = card.Exercise.Full
			}
			speak(text, card.Audio)
		}
	}

	size := float32(28)
	if wide {
		size = 40
	}
	if word && !a.reverse {
		size = 44
		if wide {
			size = 72
		}
	}
	length := utf8.RuneCountInString(front)
	if length > 20 || tr || card.Exercise != nil {
		size = 20
		if wide {
			size = 28
		}
	} else if length > 10 && word {
		size = 32
		if wide {
			size = 48
		}
	}
	if q := card.Exercise; q != nil {
		left, right, ok := strings.Cut(front, "___")
		if a.revealed && ok {
			ui.RichText(c,
				ui.Span{Text: left},
				ui.Span{Text: back, Color: theme.Accent, Weight: 700, Underline: true},
				ui.Span{Text: right},
			).Font(russian).FontSize(size).TextAlign(ui.Center).LineHeight(1.5).Selectable()
		} else {
			ui.Text(c, front).Font(russian).FontSize(size).LineHeight(1.5).TextAlign(ui.Center).Selectable()
		}
		caption(c, q.HintNote)
		caption(c, q.SecShort)
		if a.revealed {
			ui.Text(c, back).Font(russian).FontSize(titleSize).Bold().TextColor(theme.Accent).Selectable()
			ui.Text(c, q.Full).Font(russian).FontSize(18).LineHeight(1.6).Selectable()
			for _, s := range []string{q.Zh, q.Src, q.Rule} {
				if s != "" {
					ui.Text(c, s).Font(russian).LineHeight(1.5).Selectable()
				}
			}
		}
		return
	}
	annotated := card.Phrase != nil && !a.reverse && front == card.Front && annotatedPhrase(c, card, size)
	if !annotated {
		stressed(c, front).FontSize(size).LineHeight(1.4).TextAlign(ui.Center).Selectable()
	}
	if !a.reverse && !annotated {
		if word {
			caption(c, card.Note)
		} else if vocab {
			caption(c, strings.Join(card.Grammar, "      "))
		}
	}
	if !a.revealed {
		return
	}
	ui.Box(c).Height(4)
	stressed(c, back).FontSize(22).LineHeight(1.5).TextAlign(ui.Center).Selectable()
	if a.reverse && vocab {
		caption(c, strings.Join(card.Grammar, "      "))
	}
	if !word || a.reverse {
		caption(c, card.Note)
	}
}

func annotatedPhrase(c *ui.Context, card study.Card, size float32) bool {
	words := strings.Fields(card.Front)
	if len(words) != len(card.Grammar) || len(words) > 5 || strings.TrimSpace(strings.Join(card.Grammar, "")) == "" {
		return false
	}
	ui.Row(c).Wrap().Justify(ui.Center).Gap(16).Children(func() {
		for i, word := range words {
			ui.Column(c).AlignItems(ui.Center).Gap(8).MaxWidthPercent(100).Children(func() {
				stressed(c, word).FontSize(size).LineHeight(1.4).Selectable()
				var spans []ui.Span
				for _, tag := range strings.Split(card.Grammar[i], " · ") {
					span := ui.Span{Text: tag + " "}
					if strings.HasSuffix(tag, "格") {
						span.Color = theme.Accent
						span.Weight = 600
					}
					spans = append(spans, span)
				}
				ui.RichText(c, spans...).TextColor(theme.TextMuted).FontSize(captionSize).TextAlign(ui.Center)
			})
		}
	})
	return true
}

func caption(c *ui.Context, s string) {
	if strings.TrimSpace(s) != "" {
		ui.Text(c, s).Font(russian).FontSize(mutedSize).TextColor(theme.TextMuted).LineHeight(1.5).TextAlign(ui.Center).Selectable()
	}
}

func (a *App) pager(c *ui.Context, l *study.Lesson, i int) {
	ui.Row(c).Height(actionHeight).Gap(8).Center().Children(func() {
		if iconButton(c, "上一页", iconArrowLeft, i == 0) || i > 0 && a.key(c, ui.KeyLeft) {
			a.move(l, i-1)
		}
		ui.Textf(c, "%d / %d", i+1, len(l.Cards)).TextColor(theme.TextMuted)
		if l == a.session && a.quiz {
			return
		}
		if i+1 < len(l.Cards) {
			if iconButton(c, "下一页", iconArrowRight, false) || a.key(c, ui.KeyRight) {
				a.move(l, i+1)
			}
		} else if quiet(c, "完成").Clicked() {
			if l == a.session {
				h := a.history
				h.Active = nil
				h.Last = position{}
				if !a.persist(h) {
					return
				}
			}
			a.back()
		}
	})
}

func (a *App) actions(c *ui.Context, l *study.Lesson, i int, wide bool) {
	if !a.revealed {
		if primary(c, "显示答案").Clicked() || a.key(c, ui.KeySpace) {
			a.revealed = true
		}
		return
	}
	ui.Row(c).Gap(8).Children(func() {
		for j, label := range []string{"忘了", "模糊", "记得", "轻松"} {
			if ui.ButtonBase(c.Key(label)).Label(label).Height(actionHeight).Grow(1).Width(0).Background(fill).Radius(radius).Gap(8).Children(func() {
				t := ui.Text(c, label).FontWeight(500)
				if a.Progress[l.Cards[i].ID].Grade == j+1 {
					t.TextColor(theme.Accent)
				}
				if wide {
					ui.Text(c, strconv.Itoa(j+1)).FontSize(11).TextColor(theme.TextMuted)
				}
			}).Clicked() || a.key(c, ui.Key1+ui.Key(j)) {
				if err := a.grade(l, i, j+1); err != nil {
					a.message = "评分未保存 · " + err.Error()
					return
				}
				a.message = ""
				if l == a.session && a.quiz {
					a.answers[l.Cards[i].ID] = j + 1
				}
				if i+1 < len(l.Cards) {
					a.move(l, i+1)
				} else if l == a.session && a.quiz {
					a.router.Replace("/score")
				} else {
					a.back()
				}
				return
			}
		}
	})
}
