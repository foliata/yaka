package reader

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

func (a *App) openSheet(name string) {
	if name == "更多" {
		a.warm() // search is one tap away
	}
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
		height := min(h-64, float32(800))
		switch a.sheet {
		case "切换课本":
			height = min(height, 264)
		case "练习设置", "本课完成":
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
		ui.Scroll(c.Key(a.sheet)).Grow(1).Gap(4).Padding(8, 0, 0).Children(func() {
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
				if l == nil && a.router.Path() == "/unit" {
					l = a.lesson(a.current.Path)
				}
				if l != nil && l.Book > 0 {
					a.lessonRows(c, a.library.Books[l.Book-1].Lessons[l.Module], l)
				}
			case "练习设置":
				a.practiceSettings(c)
			case "快捷键":
				a.keys(c)
			case "本课完成":
				if l != nil {
					a.finished(c, l)
				}
			default:
				if l != nil && l.Module != "texts" {
					a.cardOptions(c, l)
					return
				}
				a.tools(c)
			}
		})
	})
}

func (a *App) cardOptions(c *ui.Context, l *study.Lesson) {
	card := l.Cards[a.current.Index]
	quiz := a.quizzing(l)
	mode := a.mode(l)
	if card.Exercise != nil && l != a.session {
		on := mode == flipped
		if toggle(c, "先看中文", &on) {
			a.setMode(l, map[bool]int{true: flipped, false: forward}[on])
		}
	} else if !quiz {
		// The labels name a direction, which for translation starts from Chinese.
		modes := []int{both, forward, flipped}
		if l.Module == "translation" {
			modes = []int{both, flipped, forward}
		}
		at := slices.Index(modes, mode)
		if segments(c, &at, "对照", "俄 → 汉", "汉 → 俄") {
			a.setMode(l, modes[at])
		}
	}
	if l != a.session {
		ui.Row(c).Gap(8).Padding(4, 0).AlignItems(ui.Center).Children(func() {
			plain(ui.SearchField(c, &a.filter)).Placeholder("在本课里找").Height(actionHeight).Grow(1).MinWidth(0)
			if quiet(c, "查全书").Clicked() {
				a.search.scope = 0
				a.search.query = a.filter
				a.filter = ""
				a.sheetOpen = false
				a.router.Push("/search")
			}
		})
		if a.filter != "" {
			ui.Textf(c, "找到 %d 张", len(a.order(l))).FontSize(captionSize).TextColor(theme.TextMuted)
		}
		scope := a.Prefs.Scope
		if segments(c, &scope, "本课全部", "待复习", "未学习") {
			a.setPrefs(func(p *prefs) { p.Scope = scope })
		}
		shuffle := a.Prefs.Shuffle
		if toggle(c, "随机", &shuffle) {
			a.seed++
			a.setPrefs(func(p *prefs) { p.Shuffle = shuffle })
		}
	}
	if card.Phrase != nil && !quiz {
		tap := a.Prefs.Tap
		if toggle(c, "点词才看语法", &tap) {
			a.setPrefs(func(p *prefs) { p.Tap = tap })
		}
		label := ""
		if n := len(a.Gaps[card.ID]); n > 0 {
			label = fmt.Sprintf("本卡 %d 处", n)
		}
		if row(c, "挖空", label) {
			a.gapMode = true
			a.sheetOpen = false
		}
	}
	if a.railed(c, l) {
		left, right := a.railsOpen(c)
		on := left || right
		if toggle(c, "两侧导航", &on) {
			a.setRails(on, on)
		}
	}
	if row(c, "整课浏览", l.Title) {
		a.search.filter = ""
		a.router.Push("/unit")
	}
	if card.Phrase != nil && row(c, "编辑本卡", "") {
		a.editCard(l, a.current.Index)
	}
	if l.DeckID != "" && row(c, "导入到本课", "") {
		a.sheetOpen = false
		a.editor = editor{target: l.DeckID, how: importAppend}
		a.router.Push("/import")
	}
	if !quiz && row(c, "专注", "") {
		a.setFocus(true)
	}
	if a.platform < 2 && row(c, "快捷键", "") {
		a.openSheet("快捷键")
	}
	if row(c, "更多功能", "") {
		a.sheetOpen = false
		a.router.Push("/tools")
	}
	if w, _ := c.Size(); l.Book > 0 && w < desktopMin { // wide windows have it in the bar
		ui.Box(c).Height(4)
		a.modules(c, l)
	}
}

// segments picks one of a few options. It reports a new choice.
func segments(c *ui.Context, at *int, labels ...string) bool {
	changed := false
	ui.Row(c).Background(fill).Radius(radius).Padding(4).Shrink(0).Children(func() {
		for i, label := range labels {
			b := ui.ButtonBase(c.Key(label)).Label(label).Height(36).Radius(8).Grow(1).Width(0).Selected(i == *at)
			color := theme.TextMuted
			if i == *at {
				b.Background(theme.Surface)
				color = theme.Accent
			}
			if b.Children(func() { ui.Text(c, label).TextColor(color).FontWeight(500).SingleLine() }).Clicked() && i != *at {
				*at = i
				changed = true
			}
		}
	})
	return changed
}

// toggle is a row that switches something on or off, wherever it is tapped.
func toggle(c *ui.Context, label string, on *bool) bool {
	if !ui.ButtonBase(c.Key(label)).Label(label).Role(ui.RoleSwitch).Checked(*on).MinHeight(48).Padding(0, 4).Children(func() {
		ui.Text(c, label).FontSize(16).Grow(1)
		track := ui.Row(c).Size(40, 24).Radius(12).Padding(4).Background(trackOff).Shrink(0)
		if *on {
			track.Background(theme.Accent).Justify(ui.End)
		}
		track.Children(func() { ui.Box(c).Size(16, 16).Radius(8).Background(theme.Surface) })
	}).Clicked() {
		return false
	}
	*on = !*on
	return true
}

func (a *App) finished(c *ui.Context, l *study.Lesson) {
	next := a.nextLesson(l)
	if next != nil {
		if primary(c, "继续 · "+fullTitle(next)).FillWidth().Clicked() {
			a.sheetOpen = false
			a.move(next, 0)
			a.router.Replace(next.Path)
		}
	}
	if row(c, "再来一遍", "") {
		a.sheetOpen = false
		if order := a.order(l); len(order) > 0 {
			a.move(l, order[0])
		}
	}
	if row(c, "回到练法", lessonName(l)) {
		a.sheetOpen = false
		if l.Book > 0 {
			a.router.Replace(fmt.Sprintf("/book/%d", l.Book))
		} else {
			a.router.Replace("/decks")
		}
	}
}

func (a *App) keys(c *ui.Context) {
	for _, k := range [][2]string{
		{"空格", "显示或收起答案"}, {"← →", "上一张、下一张"}, {"1 – 4", "忘了、模糊、记得、轻松"},
		{"M / R", "记得 / 忘了"}, {"⌘Z / Ctrl Z", "撤销刚才的评分"}, {"G", "挖空"},
		{"S", "点词才看语法"}, {"F", "专注"}, {"[  ]", "左侧、右侧导航"}, {`\`, "两侧一起收起或展开"},
		{"F11", "全屏"}, {"?", "打开这一页"}, {"Esc", "返回或关闭"},
	} {
		ui.Row(c.Key(k[0])).MinHeight(actionHeight).Padding(0, 4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, k[1]).FontSize(bodySize).Grow(1)
			ui.Text(c, k[0]).TextColor(theme.TextMuted)
		})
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
		if a.lessonRow(c, l, l.Cards, l == current).Clicked() {
			a.sheetOpen = false
			if current == nil {
				a.start(l, 0)
			} else if current != l {
				a.move(l, a.Positions[l.Path].Index)
				if a.router.Path() != "/unit" {
					a.router.Replace(l.Path)
				}
			}
		}
	}
}

// lessonRow is a lesson with how far the learner is through cards, its own or those dealt from it.
func (a *App) lessonRow(c *ui.Context, l *study.Lesson, cards []study.Card, current bool) ui.Element {
	now := time.Now().UnixMilli()
	mastered, waiting := 0, 0
	for _, card := range cards {
		rec := a.Progress[card.ID]
		if rec.Grade >= 3 {
			mastered++
		}
		if due(rec, now) {
			waiting++
		}
	}
	label := fullTitle(l)
	color := theme.Text
	b := ui.ButtonBase(c.Key(l.Path)).Label(label).KeepFocus().Column().AlignItems(ui.Start).Gap(4).MinHeight(rowHeight).Shrink(0).Padding(8, 12).Radius(radius)
	if current {
		b.Background(theme.Surface)
		color = theme.Accent
	}
	return b.Children(func() {
		ui.Text(c, label).FontWeight(500).TextColor(color)
		ui.Row(c).Gap(8).Children(func() {
			ui.Textf(c, "%d / %d 张", mastered, len(cards)).FontSize(captionSize).TextColor(theme.TextMuted)
			if waiting > 0 {
				ui.Textf(c, "%d 待复习", waiting).FontSize(captionSize).TextColor(theme.Accent)
			}
		})
	})
}
