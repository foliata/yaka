package reader

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

func (a *App) start(l *study.Lesson, i int) {
	a.reverse = false
	a.move(l, i)
	a.router.Push(l.Path)
}

func (a *App) move(l *study.Lesson, i int) {
	a.revealed, a.forms = false, false
	a.remember(l.Path, max(0, min(i, len(l.Cards)-1)))
}

func (a *App) study(c *ui.Context, l *study.Lesson) {
	if a.current.Path != l.Path || a.current.Index < 0 || a.current.Index >= len(l.Cards) {
		a.move(l, 0)
	}
	i := a.current.Index
	card := l.Cards[i]
	reading := l.Module == "texts"
	vocabulary := strings.HasPrefix(card.ID, "p:") || strings.HasPrefix(card.ID, "w:")
	translation := strings.HasPrefix(card.ID, "tr:")
	switchable := vocabulary || translation && card.Tag != "连词成句"
	if !a.focus {
		title := l.Title
		if l != a.session {
			title = study.Names[l.Module] + " · " + title
		}
		a.header(c, title)
	} else if quiet(c, "退出专注").Clicked() {
		a.focus = false
	}
	ui.Row(c).Gap(8).Children(func() {
		ui.Textf(c, "%d / %d", i+1, len(l.Cards)).TextColor(theme.TextMuted).Grow(1)
		if switchable {
			direction := "俄 → 汉"
			if a.reverse != translation {
				direction = "汉 → 俄"
			}
			if quiet(c, direction).Clicked() {
				a.reverse = !a.reverse
				a.revealed = false
				a.forms = false
			}
		}
		if canSpeak && (reading || vocabulary || translation) {
			if quiet(c, "朗读").Clicked() {
				text := card.Front
				if reading || translation {
					text = card.Back
				}
				speak(text, card.Audio)
			}
		}
	})
	front, back := card.Front, card.Back
	if a.reverse && switchable {
		front, back = back, front
	}
	if a.cloze && !a.reverse && !a.revealed && vocabulary {
		if loc := study.RussianWord.FindStringIndex(front); loc != nil {
			front = front[:loc[0]] + "____" + front[loc[1]:] + "\n" + card.Back
		}
	}
	ui.Scroll(c.Key(card.ID)).Grow(1).Background(theme.Surface).Radius(20).Padding(24).Gap(16).Children(func() {
		if reading {
			ui.Text(c, front).FontSize(18).Bold()
			ui.Text(c, back).Font(russian).FontSize(21).LineHeight(1.65).Selectable()
			a.citations(c, card, true)
			return
		}
		if card.Tag == "连词成句" {
			ui.Text(c, card.Tag).TextColor(theme.TextMuted)
		}
		size := float32(36)
		if len([]rune(front)) > 20 {
			size = 24
		}
		ui.Text(c, front).Font(russian).FontSize(size).LineHeight(1.35).Selectable()
		if !a.revealed {
			return
		}
		ui.Text(c, back).Font(russian).FontSize(24).LineHeight(1.35).Selectable()
		if card.Note != "" {
			ui.Text(c, card.Note).Font(russian).FontSize(16).LineHeight(1.6).TextColor(theme.TextMuted).Selectable()
		}
		if len(card.Forms) > 0 {
			if quiet(c, "变形表").Clicked() {
				a.forms = !a.forms
			}
			if a.forms {
				for _, line := range card.Forms {
					ui.Text(c, strings.Join(line, "    ")).Font(russian).FontSize(16).Selectable()
				}
			}
		}
		a.details(c, card)
	})
	if !reading {
		if !a.revealed {
			if primary(c, "显示答案").Clicked() || c.Shortcut(0, ui.KeySpace) {
				a.revealed = true
			}
		} else {
			ui.Row(c).Gap(8).Children(func() {
				for j, label := range []string{"忘了", "模糊", "记得", "轻松"} {
					button := ui.Button(c.Key(label), label).Height(actionHeight).Grow(1).Width(0).Radius(radius)
					if a.Progress[card.ID].Grade == j+1 {
						button.TextColor(theme.Accent)
					}
					if button.Clicked() || c.Shortcut(0, ui.Key1+ui.Key(j)) {
						if err := a.grade(l, i, j+1); err != nil {
							a.message = "评分未保存 · " + err.Error()
							return
						}
						a.message = ""
						if l == a.session && a.quiz {
							a.answers[card.ID] = j + 1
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
	}
	ui.Row(c).Gap(12).Children(func() {
		if quiet(c, "上一页").Disabled(i == 0).Clicked() || c.Shortcut(0, ui.KeyLeft) && i > 0 {
			a.move(l, i-1)
		}
		ui.Spacer(c)
		if l == a.session && a.quiz {
			return
		}
		if i+1 < len(l.Cards) {
			if quiet(c, "下一页").Clicked() || c.Shortcut(0, ui.KeyRight) {
				a.move(l, i+1)
			}
		} else if quiet(c, fmt.Sprintf("完成%s", l.Title)).Clicked() {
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
