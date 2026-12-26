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
	path := l.Path
	if a.router.Path() == "/review" {
		path += "?review=1"
	}
	a.router.Push(path)
}

func (a *App) move(l *study.Lesson, i int) {
	a.revealed, a.forms = false, false
	a.remember(l.Path, max(0, min(i, len(l.Cards)-1)))
}

func (a *App) study(c *ui.Context, l *study.Lesson) {
	if a.last.Path != l.Path || a.last.Index < 0 || a.last.Index >= len(l.Cards) {
		a.move(l, 0)
	}
	i := a.last.Index
	card := l.Cards[i]
	reading := l.Module == "texts"
	a.header(c, study.Names[l.Module]+" · "+l.Title)
	ui.Row(c).Gap(8).Children(func() {
		ui.Textf(c, "%d / %d", i+1, len(l.Cards)).TextColor(theme.TextMuted).Grow(1)
		if l.Module == "words" || l.Module == "phrases" {
			direction := "俄 → 汉"
			if a.reverse {
				direction = "汉 → 俄"
			}
			if quiet(c, direction).Clicked() {
				a.reverse = !a.reverse
				a.revealed = false
				a.forms = false
			}
		}
		if canSpeak && l.Module != "grammar" {
			if quiet(c, "朗读").Clicked() {
				text := card.Front
				if reading || l.Module == "translation" {
					text = card.Back
				}
				speak(text, card.Audio)
			}
		}
	})
	front, back := card.Front, card.Back
	if a.reverse {
		front, back = back, front
	}
	ui.Scroll(c.Key(card.ID)).Grow(1).Background(theme.Surface).Radius(20).Padding(24).Gap(16).Children(func() {
		if reading {
			ui.Text(c, front).FontSize(18).Bold()
			ui.Text(c, back).Font(russian).FontSize(21).LineHeight(1.65).Selectable()
			return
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
	})
	if !reading {
		if !a.revealed {
			if ui.PrimaryButton(c, "显示答案").Height(actionHeight).Radius(radius).Clicked() || c.Shortcut(0, ui.KeySpace) {
				a.revealed = true
			}
		} else {
			ui.Row(c).Gap(8).Children(func() {
				for j, label := range []string{"忘了", "模糊", "记得", "轻松"} {
					button := ui.Button(c.Key(label), label).Height(actionHeight).Grow(1).Width(0).Radius(radius)
					if a.progress[card.ID].Grade == j+1 {
						button.TextColor(theme.Accent)
					}
					if button.Clicked() || c.Shortcut(0, ui.Key1+ui.Key(j)) {
						if err := a.grade(card.ID, j+1); err != nil {
							a.message = "评分未保存，请检查本机存储空间后重试。"
							return
						}
						a.message = ""
						if i+1 < len(l.Cards) && a.router.Query("review") != "1" {
							a.move(l, i+1)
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
		if i+1 < len(l.Cards) {
			if quiet(c, "下一页").Clicked() || c.Shortcut(0, ui.KeyRight) {
				a.move(l, i+1)
			}
		} else if quiet(c, fmt.Sprintf("完成%s", l.Title)).Clicked() {
			a.back()
		}
	})
}
