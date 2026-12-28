package reader

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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
			if canSpeak {
				a.speaker(c, item.Back, item.Audio)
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

// referenceLabels names what goes with a card. The lesson's own cards come last.
func referenceLabels(card study.Card) []string {
	switch {
	case strings.HasPrefix(card.ID, "w:"):
		return []string{"例句", "搭配", "变形", "本课单词"}
	case card.Exercise != nil:
		return []string{"语法要点", "本课题目"}
	case strings.HasPrefix(card.ID, "tr:"):
		return []string{"题目来源", "本课题目"}
	}
	return []string{"原文与词形", "本课词组"}
}

// referenceTabs shows the labels in a row and returns the one picked.
func referenceTabs(c *ui.Context, labels []string, at int) int {
	ui.Row(c).Height(actionHeight).Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
		for j, label := range labels {
			btn := ui.ButtonBase(c.Key(label)).Label(label).KeepFocus().Height(actionHeight).Shrink(1)
			if btn.Children(func() {
				t := ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine().TextColor(theme.TextMuted)
				if at == j {
					t.TextColor(theme.Accent)
				}
			}).Clicked() {
				at = j
			}
		}
	})
	return at
}

// references shows them inside the card, where there are no rails.
func (a *App) references(c *ui.Context, l *study.Lesson, card study.Card, scroll bool) {
	labels := referenceLabels(card)
	if l == a.session {
		labels = labels[:len(labels)-1]
	}
	if a.reference >= len(labels) {
		a.reference = 0
	}
	a.reference = referenceTabs(c, labels, a.reference)
	if !a.shown(l, card) {
		return
	}
	name := labels[a.reference]
	w, _ := c.Size()
	content := func() { a.referenceBody(c, l, card, name, min(w, cardWidth)-2*gutter) }
	if scroll {
		ui.Scroll(c.Key(name + card.ID)).Grow(1).Gap(12).Children(content)
	} else {
		ui.Column(c).Gap(12).Children(content)
	}
}

func (a *App) referenceBody(c *ui.Context, l *study.Lesson, card study.Card, name string, room float32) {
	now := time.Now().UnixMilli()
	switch name {
	case "本课单词", "本课题目", "本课词组":
		for i, item := range l.Cards {
			if ui.ButtonBase(c.Key(strconv.Itoa(i))).Label(item.Front).Column().AlignItems(ui.Start).MinHeight(actionHeight).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					gradeDot(c, a.Progress[item.ID], now)
					t := ui.Text(c, item.Front).Font(russian).FontSize(bodySize).MinWidth(0)
					if i == a.current.Index {
						t.TextColor(theme.Accent)
					}
				})
				ui.Text(c, item.Back).Font(russian).TextColor(theme.TextMuted)
			}).Clicked() {
				a.show(l, i)
			}
		}
	case "语法要点":
		q := card.Exercise
		ui.Text(c, q.SecTitle).Bold()
		ui.Text(c, q.Concept).Font(russian).LineHeight(1.6)
		for _, p := range q.Points {
			ui.Text(c, p).Font(russian).LineHeight(1.6).Selectable()
		}
	case "变形":
		if len(card.Forms) == 0 {
			ui.Text(c, "本词没有变形表").TextColor(theme.TextMuted)
		}
		for i, t := range card.Forms {
			paradigm(c.Key(i), t, room)
		}
		if card.Infinitive != "" {
			formRow(c, "原形", card.Infinitive)
		}
	case "例句":
		if len(card.Examples) == 0 {
			ui.Text(c, "本词暂无例句").TextColor(theme.TextMuted)
		}
		for i, ex := range card.Examples {
			ru, zh, _ := strings.Cut(ex, "\n")
			ui.Column(c.Key(i)).Gap(4).Padding(0, 0, 8).Children(func() {
				ui.Row(c).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).Width(0).Children(func() { a.highlight(c, card.Front, ru) })
					if canSpeak {
						a.speaker(c, ru, "")
					}
				})
				if zh != "" {
					ui.Text(c, zh).FontSize(mutedSize).TextColor(theme.TextMuted).Selectable()
				}
			})
		}
	case "搭配":
		if len(card.Collocations) == 0 {
			ui.Text(c, "本词暂无搭配").TextColor(theme.TextMuted)
		}
		for i, col := range card.Collocations {
			ui.Column(c.Key(i)).Gap(4).Padding(0, 0, 8).Children(func() {
				ui.Row(c).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).Width(0).Children(func() { a.highlight(c, card.Front, col.Ru) })
					if canSpeak {
						a.speaker(c, col.Ru, "")
					}
				})
				if col.Zh != "" {
					ui.Text(c, col.Zh).FontSize(mutedSize).TextColor(theme.TextMuted).Selectable()
				}
			})
		}
	case "原文与词形":
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, "原文出处").FontSize(mutedSize).Bold().TextColor(theme.TextMuted)
			if len(card.Sources) == 0 {
				ui.Text(c, "暂无原文出处").TextColor(theme.TextMuted)
			}
			a.citations(c, card, true)
		})
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, "词形原型").FontSize(mutedSize).Bold().TextColor(theme.TextMuted)
			a.lemmas(c, card)
		})
	case "题目来源":
		for _, d := range card.Detail {
			if d[1] != "" {
				formRow(c, d[0], d[1])
			}
		}
	default:
		a.lemmas(c, card)
	}
}

func (a *App) highlight(c *ui.Context, term, text string) ui.Element {
	return a.marked(c, term, text).Selectable()
}

// marked colors the words of term in text. Inside a button it must not take the press.
func (a *App) marked(c *ui.Context, term, text string) ui.Element {
	words := study.RussianWord.FindAllString(study.Normalize(term), -1)
	// Marking every и or в would hide the words that matter.
	if slices.ContainsFunc(words, func(w string) bool { return len([]rune(w)) > 2 }) {
		words = slices.DeleteFunc(words, func(w string) bool { return len([]rune(w)) <= 2 })
	}
	var parts []ui.Span
	start := 0
	for _, loc := range study.RussianWord.FindAllStringIndex(text, -1) {
		word := study.Normalize(text[loc[0]:loc[1]])
		if !slices.ContainsFunc(words, func(w string) bool { return a.library.SameWord(w, word) }) {
			continue
		}
		parts = append(parts, ui.Span{Text: text[start:loc[0]]}, ui.Span{Text: text[loc[0]:loc[1]], Background: mark, Weight: 600})
		start = loc[1]
	}
	parts = append(parts, ui.Span{Text: text[start:]})
	return ui.RichText(c, parts...).Font(russian).FontSize(bodySize).LineHeight(1.65)
}

func formRow(c *ui.Context, label, value string) {
	ui.Row(c).Gap(12).Children(func() {
		ui.Text(c, label).Width(52).Shrink(0).LineHeight(1.6).FontSize(captionSize).TextColor(theme.TextMuted)
		ui.Text(c, value).Font(russian).FontSize(bodySize).LineHeight(1.4).Grow(1).Width(0).Selectable()
	})
}

// paradigm lays a table out by rows. Four genders side by side would not fit the
// reference column, nor would long words, so each value carries its own short label there.
func paradigm(c *ui.Context, t study.FormTable, room float32) {
	ui.Column(c).Gap(4).Padding(0, 0, 8).Children(func() {
		longest := 0
		for _, r := range t.Rows {
			for _, v := range r[min(1, len(r)):] {
				longest = max(longest, utf8.RuneCountInString(study.Plain(v)))
			}
		}
		n := float32(max(1, len(t.Head)-1))
		wide := n > 2 || n > 1 && float32(longest)*10 > (room-52)/n-12
		if !wide && len(t.Head) > 2 {
			ui.Row(c).Gap(12).Children(func() {
				ui.Text(c, t.Head[0]).Width(52).Shrink(0).FontSize(captionSize)
				for _, h := range t.Head[1:] {
					ui.Text(c, h).Grow(1).Width(0).FontSize(captionSize).TextColor(theme.TextMuted)
				}
			})
		}
		for _, r := range t.Rows {
			if len(r) == 0 {
				continue
			}
			ui.Row(c).Gap(12).MinHeight(28).Children(func() {
				ui.Text(c, r[0]).Width(52).Shrink(0).LineHeight(1.8).FontSize(captionSize).TextColor(theme.TextMuted)
				if !wide {
					for _, v := range r[1:] {
						stressed(c, v).FontSize(bodySize).LineHeight(1.4).Grow(1).Width(0).Selectable()
					}
					return
				}
				ui.Row(c).Wrap().GapX(12).GapY(4).Grow(1).Width(0).Children(func() {
					for j, v := range r[1:] {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							if j+1 < len(t.Head) {
								name, _ := strings.CutSuffix(t.Head[j+1], "性")
								ui.Text(c, strings.TrimSuffix(name, "数")).FontSize(captionSize).TextColor(theme.TextMuted)
							}
							stressed(c, v).FontSize(bodySize).LineHeight(1.4).Selectable()
						})
					}
				})
			})
		}
	})
}

var posNames = map[string]string{"NOUN": "名词", "ADJ": "形容词", "VERB": "动词", "PRON": "代词", "NUM": "数词", "PROPN": "专有名词", "DET": "限定词", "PRTF": "形动词"}

func posLabel(e study.Usage) string {
	name := posNames[e.Pos]
	if e.Pos == "VERB" || e.Pos == "PRTF" {
		switch e.Aspect {
		case "ipf":
			return name + " · 未完成体"
		case "pf":
			return name + " · 完成体"
		}
	}
	return name
}

// lemmas lists the dictionary form of each word that changes, and both aspects of a verb.
func (a *App) lemmas(c *ui.Context, card study.Card) {
	seen := map[string]bool{}
	for i, t := range tokens(card) {
		word := strings.Trim(study.Normalize(t.text), ".,!?;:«»\"()—–")
		entries := a.library.UsageOf(word)
		if len(entries) == 0 || seen[word] {
			continue
		}
		seen[word] = true
		e := entries[0]
		for _, other := range entries {
			if name := posNames[other.Pos]; name != "" && strings.HasPrefix(t.kind, name) {
				e = other
				break
			}
		}
		ui.Column(c.Key(i)).Gap(4).Padding(0, 0, 12).Children(func() {
			ui.Row(c).Wrap().GapX(8).AlignItems(ui.Center).Children(func() {
				if word != study.Normalize(e.Lemma) {
					ui.Text(c, word+" →").Font(russian).FontSize(bodySize).TextColor(theme.TextMuted)
				}
				stressed(c, e.Lemma).FontSize(18).Selectable()
				ui.Text(c, posLabel(e)).FontSize(captionSize).TextColor(theme.TextMuted)
			})
			if e.Zh != "" {
				ui.Text(c, e.Zh).LineHeight(1.5).Selectable()
			}
			if gov := strings.TrimSpace(e.Gov); gov != "" {
				ui.Text(c, "接格："+gov).FontSize(mutedSize).TextColor(theme.TextMuted).Selectable()
			}
			if (e.Pos == "VERB" || e.Pos == "PRTF") && e.Partner != "" {
				label := "完成体"
				if e.Aspect == "pf" {
					label = "未完成体"
				}
				formRow(c, label, e.Partner)
			}
		})
	}
	if len(seen) == 0 {
		ui.Text(c, "没有会变形的词").TextColor(theme.TextMuted)
	}
}
