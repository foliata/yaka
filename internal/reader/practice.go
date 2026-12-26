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
			if seen[card.ID] || p.mode == 2 && !p.keys[card.ID] || p.mode == 1 && (rec.Grade == 0 || rec.Grade > 2 && rec.Due > now) {
				continue
			}
			cards = append(cards, card)
			seen[card.ID] = true
		}
	}
	return cards
}

func (a *App) planner(c *ui.Context, quiz bool) {
	title := "学习计划"
	if quiz {
		title = "随机抽查"
	}
	a.topBar(c, title, "练习设置", false)
	p := &a.practice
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
			if p.mode != 2 {
				selected := p.units[l.DeckID]
				if ui.ButtonBase(key).Label(name).MinHeight(actionHeight).Gap(12).Children(func() {
					box := ui.Box(c).Size(20, 20).Radius(8).Background(fill).Center()
					if selected {
						box.Background(theme.Accent).Children(func() { ui.Icon(c, iconCheck).Size(14, 14).TextColor(theme.Surface) })
					}
					ui.Text(c, name).Grow(1).MinWidth(0).FontSize(bodySize)
					ui.Textf(c, "%d 张", len(l.Cards)).TextColor(theme.TextMuted)
				}).Clicked() {
					p.units[l.DeckID] = !selected
				}
				continue
			}
			if row(key, name, fmt.Sprint(len(l.Cards))) {
				if p.expanded == l.Path {
					p.expanded = ""
				} else {
					p.expanded = l.Path
				}
			}
			if p.expanded == l.Path {
				for j, card := range l.Cards {
					selected := p.keys[card.ID]
					if ui.Checkbox(key.Key(strconv.Itoa(j)), &selected, card.Front+" · "+card.Back).MinHeight(actionHeight).Changed() {
						p.keys[card.ID] = selected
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
	if primary(c, fmt.Sprintf("开始 · %d 张", n)).Height(heroHeight).MaxWidth(actionWidth).FillWidth().AlignSelf(ui.Center).Disabled(n == 0).Clicked() {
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
}

func (a *App) run(cards []study.Card, title string, quiz, reverse bool) {
	h := a.history
	run := &practiceRun{Title: title, Quiz: quiz, Reverse: reverse, Answers: map[string]int{}}
	for _, card := range cards {
		run.IDs = append(run.IDs, card.ID)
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
	a.reverse = false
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
	if a.Last.Path == "/session" {
		a.reverse = run.Reverse
	}
	a.answers = maps.Clone(run.Answers)
	if a.answers == nil {
		a.answers = map[string]int{}
	}
}

func (a *App) score(c *ui.Context) {
	a.header(c, "抽查结果")
	if a.session == nil {
		if row(c, "随机抽查", "") {
			a.router.Replace("/quiz")
		}
		return
	}
	var wrong []study.Card
	for _, card := range a.session.Cards {
		if a.answers[card.ID] < 3 {
			wrong = append(wrong, card)
		}
	}
	ui.Textf(c, "答对 %d / %d", len(a.session.Cards)-len(wrong), len(a.session.Cards)).FontSize(24).Bold()
	ui.Scroll(c).Grow(1).Gap(16).Children(func() {
		for _, card := range wrong {
			ui.Text(c, card.Front+"    "+card.Back).Font(russian).FontSize(18)
		}
	})
	if len(wrong) > 0 && primary(c, "重练错题").Clicked() {
		a.run(wrong, "错题", true, a.reverse)
	}
	if quiet(c, "重新抽查").Clicked() {
		a.router.Replace("/quiz")
	}
}

func (a *App) lessonOptions(c *ui.Context, l *study.Lesson) {
	ui.Segmented(c, &a.lessonFilter, "全部", "未学", "到期", "错题").FillEqually().Height(actionHeight)
	now := time.Now().UnixMilli()
	var cards []study.Card
	for _, card := range l.Cards {
		rec := a.Progress[card.ID]
		include := []bool{true, rec.Grade == 0, rec.Grade > 0 && rec.Due <= now, rec.Grade == 1 || rec.Grade == 2}
		if include[a.lessonFilter] {
			cards = append(cards, card)
		}
	}
	ui.Row(c).Gap(16).Children(func() {
		ui.Checkbox(c, &a.lessonShuffle, "打乱顺序")
		ui.Spacer(c)
		if quiet(c, fmt.Sprintf("练习本课 · %d 张", len(cards))).Disabled(len(cards) == 0).Clicked() {
			if a.lessonShuffle {
				rand.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
			}
			a.run(cards, l.Title, false, a.reverse)
		}
	})
}

func (a *App) practiceSettings(c *ui.Context) {
	p := &a.practice
	quiz := a.router.Path() == "/quiz"
	ui.Segmented(c, &p.mode, "顺序", "错题与到期", "自选").FillEqually().Height(actionHeight)
	ui.Row(c).Gap(12).Children(func() {
		ui.Segmented(c, &p.direction, "俄译汉", "汉译俄").Grow(1).FillEqually()
		if !quiz {
			ui.Checkbox(c, &p.shuffle, "随机")
		}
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
		ui.Segmented(c, &p.limit, "20", "50", "100", "自定").FillEqually()
		if p.limit == 3 {
			ui.TextInput(c, &p.count).Placeholder("题数").Height(actionHeight)
		}
	}
}
