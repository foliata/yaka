package reader

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

func (a *App) openSheet(name string) {
	a.sheet = name
	a.sheetOpen = true
}

func (a *App) activeBook() int {
	if a.bookID > 0 {
		return a.bookID
	}
	if a.DefaultBook > 0 {
		return a.DefaultBook
	}
	return 3
}

func (a *App) showSheet(c *ui.Context, l *study.Lesson) {
	if !a.sheetOpen {
		return
	}
	w, h := c.Size()
	ui.DialogBase(c, &a.sheetOpen, func(back, panel ui.Element) {
		back.Background(shade).Justify(ui.End)
		height := min(h-64, float32(720))
		switch a.sheet {
		case "切换课本":
			height = min(height, 264)
		case "练习设置":
			height = min(height, 320)
		}
		panel.Column().FillWidth().Height(height).Padding(12, pageInset, 16).Radius(panelRadius, panelRadius, 0, 0).Background(theme.Surface)
		if w >= desktopMin {
			panel.Absolute().Top(headerHeight).Right(max(pageInset, (w-desktopWidth)/2)).Width(380).Radius(panelRadius)
		}
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.sheet).FontSize(18).Bold().Grow(1)
			if iconButton(c, "关闭", iconX, false) {
				a.sheetOpen = false
			}
		})
		ui.Scroll(c.Key(a.sheet)).Grow(1).Gap(4).Children(func() {
			switch a.sheet {
			case "切换课本":
				for i := 2; i >= 0; i-- {
					if row(c, a.library.Books[i].Title, "") {
						base := fmt.Sprintf("/book/%d", i+1)
						if strings.HasSuffix(a.router.Path(), "/texts") {
							base += "/texts"
						}
						a.sheetOpen = false
						a.router.Replace(base)
					}
				}
			case "选择课次":
				if l != nil && l.Book > 0 {
					a.lessonRows(c, a.library.Books[l.Book-1].Lessons[l.Module], l)
				}
			case "练习设置":
				a.practiceSettings(c)
			default:
				if l != nil && l.Module != "texts" {
					a.cardOptions(c, l)
				}
				a.tools(c)
			}
		})
	})
}

func (a *App) cardOptions(c *ui.Context, l *study.Lesson) {
	if row(c, "本课全部", l.Title) {
		a.search.filter = ""
		a.router.Push("/unit")
	}
	if l != a.session {
		a.lessonOptions(c, l)
	}
	ui.Row(c).MinHeight(actionHeight).AlignItems(ui.Center).Gap(16).Children(func() {
		if l.Module == "phrases" || l.Module == "words" || l.Module == "translation" {
			label := "汉译俄"
			if l.Module == "translation" {
				label = "俄译汉"
			}
			if ui.Checkbox(c, &a.reverse, label).Changed() {
				a.revealed = false
			}
			if l.Module != "translation" && ui.Checkbox(c, &a.cloze, "挖空").Changed() {
				a.revealed = false
			}
		}
		if ui.Checkbox(c, &a.focus, "专注").Changed() {
			a.sheetOpen = false
		}
	})
	if l.Book > 0 {
		a.modules(c, l)
	}
}

func (a *App) modules(c *ui.Context, l *study.Lesson) {
	ui.Row(c).Background(fill).Radius(radius).Padding(4).AlignItems(ui.Center).Children(func() {
		for _, key := range []string{"home", "words", "phrases", "translation", "grammar"} {
			title := study.Names[key]
			if key == "home" {
				title = "首页"
			} else if len(a.library.Books[l.Book-1].Lessons[key]) == 0 {
				continue
			}
			b := ui.ButtonBase(c.Key(key)).Label(title).Height(36).Padding(0, 12).Radius(8)
			w, _ := c.Size()
			if w < desktopMin {
				b.Height(actionHeight).Grow(1).Padding(0, 4)
			}
			color := theme.TextMuted
			if key == l.Module {
				color = theme.Accent
				b.Background(theme.Surface)
			}
			if b.Children(func() { ui.Text(c, title).TextColor(color).FontWeight(500) }).Clicked() {
				a.sheetOpen = false
				if key == "home" {
					a.router.Push("/")
				} else if key != l.Module {
					a.enter(l.Book, key, true)
				}
			}
		}
	})
}

func (a *App) lessonRows(c *ui.Context, list []*study.Lesson, current *study.Lesson) {
	for _, l := range list {
		mastered := 0
		for _, card := range l.Cards {
			if a.Progress[card.ID].Grade >= 3 {
				mastered++
			}
		}
		label := fullTitle(l)
		color := theme.Text
		b := ui.ButtonBase(c.Key(l.Path)).Label(label).Column().AlignItems(ui.Start).Gap(4).MinHeight(rowHeight).Padding(8, 12).Radius(radius)
		if l == current {
			b.Background(theme.Surface)
			color = theme.Accent
		}
		if b.Children(func() {
			ui.Text(c, label).FontWeight(500).TextColor(color)
			ui.Textf(c, "%d / %d 张", mastered, len(l.Cards)).FontSize(captionSize).TextColor(theme.TextMuted)
		}).Clicked() {
			a.sheetOpen = false
			if current == nil {
				a.start(l, 0)
			} else if current != l {
				a.move(l, a.Positions[l.Path].Index)
				a.router.Replace(l.Path)
			}
		}
	}
}
