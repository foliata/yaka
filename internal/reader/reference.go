package reader

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

func (a *App) directory(c *ui.Context, id int, list []*study.Lesson) {
	a.topBar(c, a.library.Books[id-1].Title, "切换课本", true)
	ui.Scroll(c.Key(strconv.Itoa(id))).TrackScroll(&a.readingScroll[id-1]).Grow(1).Padding(0, 0, 24).Children(func() {
		for _, l := range list {
			ui.Column(c).Padding(16, 0, 4).Children(func() { ui.Text(c, fullTitle(l)).FontSize(mutedSize).TextColor(theme.TextMuted) })
			for j, item := range l.Cards {
				if ui.ButtonBase(c.Key(item.ID)).Label(item.Front).MinHeight(rowHeight).Justify(ui.Start).Children(func() { ui.Text(c, item.Front).Font(russian).FontSize(20) }).Clicked() {
					a.start(l, j)
				}
			}
		}
	})
}

func (a *App) reading(c *ui.Context, l *study.Lesson) {
	i := a.current.Index
	item := l.Cards[i]
	a.header(c, fullTitle(l))
	ui.Scroll(c.Key(item.ID)).Grow(1).Gap(16).Padding(8, 0, 32).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, item.Front).Font(russian).FontSize(titleSize).Bold().Grow(1).MinWidth(0)
			if canSpeak && iconButton(c, "朗读", iconVolume2, false) {
				speak(item.Back, item.Audio)
			}
		})
		for _, line := range strings.Split(item.Back, "\n") {
			if strings.TrimSpace(line) != "" {
				ui.Text(c, line).Font(russian).FontSize(20).LineHeight(1.75).Selectable()
			}
		}
		a.citations(c, item, true)
		lessons := a.library.Books[l.Book-1].Lessons["texts"]
		at := slices.Index(lessons, l)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			for _, step := range []int{-1, 1} {
				target, j := l, i+step
				title := "上一页"
				icon := iconArrowLeft
				key := ui.KeyLeft
				if step > 0 {
					ui.Spacer(c)
					title = "下一页"
					icon = iconArrowRight
					key = ui.KeyRight
				}
				if j < 0 || j >= len(l.Cards) {
					if at+step < 0 || at+step >= len(lessons) {
						continue
					}
					target = lessons[at+step]
					j = 0
					if step < 0 {
						j = len(target.Cards) - 1
					}
				}
				if iconButton(c, title, icon, false) || a.key(c, key) {
					a.move(target, j)
					if l != target {
						a.router.Replace(target.Path)
					}
				}
			}
		})
	})
}

func (a *App) references(c *ui.Context, l *study.Lesson, card study.Card, wide bool) {
	labels := []string{"原文出处", "词形原型", "本课词组"}
	switch {
	case strings.HasPrefix(card.ID, "w:"):
		labels = []string{"例句", "变形表", "本课单词"}
	case card.Exercise != nil:
		labels = []string{"语法要点", "本课题目"}
	case strings.HasPrefix(card.ID, "tr:"):
		labels = []string{"参考译法", "本课题目"}
	}
	if l == a.session {
		labels = labels[:len(labels)-1]
	}
	if a.reference >= len(labels) {
		a.reference = 0
	}
	ui.Row(c).Height(actionHeight).AlignItems(ui.Center).Children(func() {
		for j, label := range labels {
			btn := ui.ButtonBase(c.Key(label)).Label(label).Height(actionHeight).Padding(0, 4).Shrink(1)
			if btn.Children(func() {
				t := ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(theme.TextMuted)
				if a.reference == j {
					t.TextColor(theme.Accent)
				}
			}).Clicked() {
				a.reference = j
			}
		}
	})
	if !a.revealed {
		return
	}
	name := labels[a.reference]
	content := func() {
		switch name {
		case "本课单词", "本课题目", "本课词组":
			for i, item := range l.Cards {
				if ui.ButtonBase(c.Key(strconv.Itoa(i))).Label(item.Front).Column().AlignItems(ui.Start).MinHeight(actionHeight).Gap(4).Children(func() {
					t := ui.Text(c, item.Front).Font(russian).FontSize(bodySize)
					if i == a.current.Index {
						t.TextColor(theme.Accent)
					}
					ui.Text(c, item.Back).Font(russian).TextColor(theme.TextMuted)
				}).Clicked() {
					a.move(l, i)
				}
			}
		case "语法要点":
			q := card.Exercise
			ui.Text(c, q.SecTitle).Bold()
			ui.Text(c, q.Concept).Font(russian).LineHeight(1.6)
			for _, p := range q.Points {
				ui.Text(c, p).Font(russian).LineHeight(1.6).Selectable()
			}
		case "变形表":
			if len(card.Forms) == 0 {
				ui.Text(c, "本词没有变形表").TextColor(theme.TextMuted)
			}
			for _, line := range card.Forms {
				ui.Text(c, strings.Join(line, "    ")).Font(russian).FontSize(bodySize).Selectable()
			}
		case "例句":
			if len(card.Examples) == 0 {
				ui.Text(c, "本词暂无例句").TextColor(theme.TextMuted)
			}
			for _, ex := range card.Examples {
				a.highlight(c, card.Front, ex)
			}
		case "原文出处":
			if len(card.Sources) == 0 {
				ui.Text(c, "暂无原文出处").TextColor(theme.TextMuted)
			}
			a.citations(c, card, true)
		case "参考译法":
			stressed(c, card.Back).FontSize(18).Selectable()
			a.details(c, card)
		default:
			a.details(c, card)
		}
	}
	if wide {
		ui.Scroll(c.Key(name + card.ID)).Grow(1).Gap(12).Children(content)
	} else {
		ui.Column(c).Gap(12).Children(content)
	}
}

func (a *App) highlight(c *ui.Context, term, text string) {
	words := study.RussianWord.FindAllString(study.Normalize(term), -1)
	var parts []ui.Span
	start := 0
	for _, loc := range study.RussianWord.FindAllStringIndex(text, -1) {
		word := study.Normalize(text[loc[0]:loc[1]])
		match := slices.Contains(words, word)
		for _, root := range a.library.Lemmas[word] {
			if slices.ContainsFunc(words, func(w string) bool { return w == root || slices.Contains(a.library.Lemmas[w], root) }) {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		parts = append(parts, ui.Span{Text: text[start:loc[0]]}, ui.Span{Text: text[loc[0]:loc[1]], Background: mark, Weight: 600})
		start = loc[1]
	}
	parts = append(parts, ui.Span{Text: text[start:]})
	ui.RichText(c, parts...).Font(russian).FontSize(bodySize).LineHeight(1.65).Selectable()
}
