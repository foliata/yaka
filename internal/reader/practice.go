package reader

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

type practiceOptions struct {
	mode, limit, direction int
	count, expanded        string
	units, keys            map[string]bool
	shuffle                bool
}

func (p *practiceOptions) init(a *App) {
	p.mode = map[string]int{"review": 1, "custom": 2}[a.Plan.Mode]
	p.count = "30"
	p.units = maps.Clone(a.Plan.Units)
	p.keys = map[string]bool{}
	for _, k := range a.Plan.Keys {
		p.keys["p:"+strings.TrimPrefix(k, "p:")] = true
	}
	if a.Plan.Mode == "" && len(p.units) == 0 {
		for _, l := range a.library.Lessons {
			if l.DeckID != "" && l.Book == 3 {
				p.units[l.DeckID] = true
			}
		}
	}
}

// Display and practice the selected lessons in the same book order as the shelf.
func (a *App) practiceLessons() []*study.Lesson {
	var lessons []*study.Lesson
	for i := len(a.library.Books) - 1; i >= 0; i-- {
		lessons = append(lessons, a.library.Books[i].Lessons["phrases"]...)
	}
	for _, l := range a.library.Lessons {
		if l.Book == 0 && l.DeckID != "" {
			lessons = append(lessons, l)
		}
	}
	return lessons
}

func (p *practiceOptions) selection(a *App) []study.Card {
	now := time.Now().UnixMilli()
	seen := map[string]bool{}
	var cards []study.Card
	for _, l := range a.practiceLessons() {
		if p.mode != 2 && !p.units[l.DeckID] {
			continue
		}
		for _, card := range l.Cards {
			rec := a.Progress[card.ID]
			if seen[card.ID] || p.mode == 2 && !p.keys[card.ID] || p.mode == 1 && !a.toReview(rec, now) {
				continue
			}
			cards = append(cards, card)
			seen[card.ID] = true
		}
	}
	return cards
}

// toReview takes in the shaky cards as well as those that have come up again.
func (a *App) toReview(rec record, now int64) bool {
	return rec.Grade > 0 && (rec.Grade <= 2 || rec.Due <= now)
}

func (a *App) planner(c *ui.Context, quiz bool) {
	title := "学习计划"
	if quiz {
		title = "随机抽查"
	}
	p := &a.practice
	heading := title
	if p.mode > 0 {
		heading += " · " + []string{"", "只复习", "自选"}[p.mode]
	}
	a.topBar(c, heading, "练习设置", false)
	now := time.Now().UnixMilli()
	ui.Scroll(c).Grow(1).Gap(8).Children(func() {
		book := -1
		lessons := a.practiceLessons()
		for _, l := range lessons {
			key := c.Key(l.Path)
			if book != l.Book {
				book = l.Book
				heading := "我的卡组"
				if book > 0 {
					heading = a.library.Books[book-1].Title
				}
				ui.Text(c, heading).FontWeight(600).FontSize(bodySize)
			}
			name := fullTitle(l)
			picked := 0
			for _, card := range l.Cards {
				if p.keys[card.ID] {
					picked++
				}
			}
			selected, count := p.units[l.DeckID], len(l.Cards)
			label := fmt.Sprintf("%d 张", count)
			switch p.mode {
			case 1:
				count = 0
				for _, card := range l.Cards {
					if a.toReview(a.Progress[card.ID], now) {
						count++
					}
				}
				label = fmt.Sprintf("%d 张", count)
			case 2:
				selected = picked == count
				if picked > 0 && !selected {
					label = fmt.Sprintf("%d / %d 张", picked, count)
				}
			}
			ui.Row(key).AlignItems(ui.Center).Children(func() {
				check := ui.ButtonBase(c).Label("选 "+name).Size(actionHeight, actionHeight).Shrink(0)
				if check.Children(func() { tick(c, selected, p.mode == 2 && picked > 0) }).Clicked() {
					if p.mode == 2 {
						for _, card := range l.Cards {
							p.keys[card.ID] = !selected
						}
					} else {
						p.units[l.DeckID] = !selected
					}
				}
				if ui.ButtonBase(c).Label(name).Grow(1).MinWidth(0).MinHeight(actionHeight).Gap(12).Children(func() {
					ui.Text(c, name).Grow(1).MinWidth(0).FontSize(bodySize)
					ui.Text(c, label).TextColor(theme.TextMuted)
				}).Clicked() {
					if p.mode != 2 {
						p.units[l.DeckID] = !selected
					} else if p.expanded == l.Path {
						p.expanded = ""
					} else {
						p.expanded = l.Path
					}
				}
			})
			if p.mode == 2 && p.expanded == l.Path {
				for j, card := range l.Cards {
					on := p.keys[card.ID]
					if ui.ButtonBase(key.Key(strconv.Itoa(j))).Label(study.Plain(card.Front)).MinHeight(rowHeight).Padding(4, 0, 4, 32).Gap(12).Children(func() {
						tick(c, on, false)
						ui.Column(c).Grow(1).Width(0).AlignItems(ui.Start).Children(func() {
							ui.Text(c, study.Plain(card.Front)).Font(russian).FontSize(bodySize)
							ui.Text(c, card.Back).FontSize(captionSize).TextColor(theme.TextMuted)
						})
					}).Clicked() {
						p.keys[card.ID] = !on
					}
				}
			}
		}
	})
	cards := p.selection(a)
	n := len(cards)
	if quiz {
		custom, _ := strconv.Atoi(p.count)
		n = max(0, min(n, []int{20, 50, 100, custom}[p.limit]))
	}
	label := fmt.Sprintf("开始 · %d 张", n)
	if n == 0 {
		label = []string{"先勾选要背的", "没有要复习的", "先勾选要背的"}[p.mode]
	}
	if primary(c, label).Height(heroHeight).MaxWidth(actionWidth).FillWidth().AlignSelf(ui.Center).Disabled(n == 0).Clicked() {
		a.begin(quiz)
	}
}

// begin deals the cards picked. A quiz draws afresh each time.
func (a *App) begin(quiz bool) {
	p := &a.practice
	cards := p.selection(a)
	n := len(cards)
	title := "学习计划"
	if quiz {
		title = "随机抽查"
		custom, _ := strconv.Atoi(p.count)
		n = max(0, min(n, []int{20, 50, 100, custom}[p.limit]))
	}
	if n == 0 {
		return
	}
	h := a.history
	h.Plan = plan{Mode: []string{"sequential", "review", "custom"}[p.mode], Units: maps.Clone(p.units)}
	for k, v := range p.keys {
		if v {
			h.Plan.Keys = append(h.Plan.Keys, strings.TrimPrefix(k, "p:"))
		}
	}
	slices.Sort(h.Plan.Keys)
	if !a.persist(h) {
		return
	}
	if quiz || p.shuffle {
		rand.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	}
	a.run(cards[:n], title, quiz, p.direction == 1)
}

func (a *App) run(cards []study.Card, title string, quiz, reverse bool) {
	h := a.history
	run := &practiceRun{Title: title, Quiz: quiz, Reverse: reverse, Answers: map[string]int{}}
	for _, card := range cards {
		run.IDs = append(run.IDs, card.ID)
	}
	if quiz {
		run.Started = time.Now().UnixMilli()
	}
	h.Active = run
	h.Last = position{Path: "/session"}
	if a.persist(h) {
		a.resume()
		a.router.Push("/session")
	}
}

// Resolve saved IDs against the installed edition, preserving shuffled order.
func (a *App) resume() {
	a.session = nil
	a.current = a.Last
	a.revealed = false
	a.reference = 0
	run := a.Active
	if run == nil {
		return
	}
	index := map[string]study.Card{}
	for _, l := range a.library.Lessons {
		if l.Module != "texts" {
			for _, card := range l.Cards {
				index[card.ID] = card
			}
		}
	}
	l := &study.Lesson{Path: "/session", Title: run.Title, Module: "phrases"}
	for _, id := range run.IDs {
		if card, ok := index[id]; ok {
			l.Cards = append(l.Cards, card)
		}
	}
	if len(l.Cards) == 0 {
		return
	}
	a.session = l
	a.quiz = run.Quiz
	a.sessionMode = forward
	if run.Both {
		a.sessionMode = both
	} else if run.Reverse {
		a.sessionMode = flipped
	}
	a.answers = maps.Clone(run.Answers)
	if a.answers == nil {
		a.answers = map[string]int{}
	}
}

func (a *App) score(c *ui.Context) {
	a.header(c, "抽查结果")
	if a.session == nil || !a.quiz {
		if row(c, "随机抽查", "") {
			a.router.Replace("/quiz")
		}
		return
	}
	var missed []study.Card
	for _, card := range a.session.Cards {
		if v, ok := a.answers[card.ID]; ok && v != quizSkipped && v < quizRight {
			missed = append(missed, card)
		}
	}
	right, wrong, skipped := a.tally()
	note := fmt.Sprintf("答错 %d", wrong)
	if skipped > 0 {
		note += fmt.Sprintf(" · 跳过 %d", skipped)
	}
	if a.elapsed > 0 {
		s := int(a.elapsed.Round(time.Second).Seconds())
		note += fmt.Sprintf(" · 用时 %d:%02d", s/60, s%60)
	}
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(32, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "答对 %d / %d", right, len(a.session.Cards)).FontSize(32).Bold()
			ui.Text(c, note).TextColor(theme.TextMuted)
		})
		if len(missed) > 0 {
			ui.Text(c, "答错的已放进错题本").FontSize(mutedSize).TextColor(theme.TextMuted)
		}
		for _, card := range missed {
			ui.Column(c.Key(card.ID)).Padding(12, 0).Gap(4).Children(func() {
				stressed(c, card.Front).FontSize(18).LineHeight(1.4).Selectable()
				ui.Text(c, card.Back).TextColor(theme.TextMuted).Selectable()
			})
		}
	})
	ui.Column(c).FillWidth().MaxWidth(actionWidth).AlignSelf(ui.Center).Gap(8).Padding(8, 0, 0).Children(func() {
		if len(missed) > 0 {
			if primary(c, "重练错题").Clicked() {
				a.run(missed, "错题", true, a.sessionMode == flipped)
			}
		} else if primary(c, "再来一组").Clicked() {
			a.begin(true)
		}
		ui.Row(c).Gap(8).Children(func() {
			if len(missed) > 0 && choice(c, "再来一组", "", false) {
				a.begin(true)
			}
			if choice(c, "换题量", "", false) {
				a.router.Replace("/quiz")
			}
			if choice(c, "错题本", "", false) {
				a.router.Replace("/mistakes")
			}
		})
	})
}

func (a *App) practiceSettings(c *ui.Context) {
	p := &a.practice
	quiz := a.router.Path() == "/quiz"
	segments(c, &p.mode, "按课", "只复习", "自选")
	ui.Box(c).Height(4)
	segments(c, &p.direction, "俄 → 汉", "汉 → 俄")
	if !quiz {
		toggle(c, "随机", &p.shuffle)
	}
	ui.Row(c).Gap(12).Children(func() {
		if quiet(c, "全选").Clicked() {
			for _, l := range a.library.Lessons {
				if l.DeckID != "" {
					if p.mode == 2 {
						for _, card := range l.Cards {
							p.keys[card.ID] = true
						}
					} else {
						p.units[l.DeckID] = true
					}
				}
			}
		}
		if quiet(c, "清空").Clicked() {
			if p.mode == 2 {
				clear(p.keys)
			} else {
				clear(p.units)
			}
		}
	})
	if quiz {
		segments(c, &p.limit, "20 题", "50 题", "100 题", "自定")
		if p.limit == 3 {
			plain(ui.TextInput(c, &p.count)).Placeholder("题数").Height(actionHeight)
		}
	}
}

func tick(c *ui.Context, on, some bool) {
	box := ui.Box(c).Size(20, 20).Radius(8).Background(fill).Center().Shrink(0)
	if on {
		box.Background(theme.Accent).Children(func() { ui.Icon(c, iconCheck).Size(14, 14).TextColor(theme.Surface) })
	} else if some {
		box.Background(theme.Accent).Children(func() { ui.Box(c).Size(8, 2).Background(theme.Surface) })
	}
}
