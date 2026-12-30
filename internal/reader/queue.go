package reader

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/foliata/yaka/internal/study"
)

// prefs are how cards are shown and picked. They follow the learner from lesson to lesson.
type prefs struct {
	Mode    int  `json:"mode"`  // forward, flipped or both
	Trans   int  `json:"trans"` // the same for translation, which starts from Chinese
	Scope   int  `json:"scope"` // the whole lesson, due or new cards
	Shuffle bool `json:"shuffle"`
	Tap     bool `json:"tap"` // hide the grammar of a word until it is tapped

	HideLeft  bool   `json:"hideLeft,omitempty"`
	HideRight bool   `json:"hideRight,omitempty"`
	Rail      string `json:"rail,omitempty"` // what the right rail shows, the cards unless told otherwise
}

const (
	forward = iota
	flipped
	both
)

const (
	scopeAll = iota
	scopeDue
	scopeNew
)

func (a *App) setPrefs(change func(*prefs)) {
	h := a.history
	p := *h.Prefs
	before := p.Scope
	change(&p)
	h.Prefs = &p
	if p.Scope != before {
		a.stayed = false
	}
	a.persist(h)
}

func (a *App) mode(l *study.Lesson) int {
	switch {
	case a.focus:
		return a.focusMode
	case l == a.session:
		if a.Active == nil {
			return a.sessionMode
		}
		if a.Active.Both {
			return both
		}
		if a.Active.Reverse {
			return flipped
		}
		return forward
	case l.Module == "translation":
		return a.Prefs.Trans
	}
	return a.Prefs.Mode
}

func (a *App) setMode(l *study.Lesson, mode int) {
	a.revealed = false
	if a.focus {
		a.focusMode = mode
	}
	if l == a.session && a.Active != nil {
		h := a.history
		run := *h.Active
		run.Reverse, run.Both = mode == flipped, mode == both
		h.Active = &run
		a.persist(h)
		a.sessionMode = mode
		return
	}
	a.setPrefs(func(p *prefs) {
		if l.Module == "translation" {
			p.Trans = mode
		} else {
			p.Mode = mode
		}
	})
}

// shown reports whether the answer is on the card.
func (a *App) shown(l *study.Lesson, card study.Card) bool {
	return a.revealed || a.mode(l) == both && card.Exercise == nil && !a.quizzing(l)
}

func (a *App) quizzing(l *study.Lesson) bool { return l == a.session && a.quiz }

// due reports whether a card is waiting for review. Both "忘了" and "模糊"
// count as due immediately; remembered cards become due when their interval ends.
func due(rec record, now int64) bool {
	return rec.Grade > 0 && (rec.Grade <= 2 || rec.Due <= now)
}

// order lists the cards in play. It is worked out again only when the scope, the
// filter or a grade changes, so turning a page never reshuffles the lesson.
// A card just graded stays in the list so it does not vanish from under the learner.
func (a *App) order(l *study.Lesson) []int {
	keep := -1
	if a.stayed && l != a.session && a.current.Path == l.Path && a.current.Index >= 0 && a.current.Index < len(l.Cards) {
		keep = a.current.Index
	}
	key := fmt.Sprint(l.Path, len(l.Cards), a.Prefs.Scope, a.Prefs.Shuffle, a.filter, a.revision, a.seed, keep)
	if key == a.orderKey {
		return a.orderCache
	}
	order := make([]int, 0, len(l.Cards))
	now := time.Now().UnixMilli()
	q := study.Normalize(a.filter)
	for i, card := range l.Cards {
		if l != a.session {
			rec := a.Progress[card.ID]
			if q != "" && !a.library.Matches(card, q) {
				continue
			}
			if i != keep && (a.Prefs.Scope == scopeDue && !due(rec, now) || a.Prefs.Scope == scopeNew && rec.Grade > 0) {
				continue
			}
		}
		order = append(order, i)
	}
	if a.Prefs.Shuffle && l != a.session {
		rank := rand.New(rand.NewPCG(a.seed, uint64(len(l.Cards)))).Perm(len(l.Cards))
		slices.SortFunc(order, func(x, y int) int { return rank[x] - rank[y] })
	}
	a.orderKey, a.orderCache = key, order
	return order
}

// show opens card i, widening the scope when the card is outside it.
func (a *App) show(l *study.Lesson, i int) {
	if !slices.Contains(a.order(l), i) {
		a.clearScope()
	}
	a.move(l, i)
}

func (a *App) clearScope() {
	a.filter = ""
	if a.Prefs.Scope != scopeAll {
		a.setPrefs(func(p *prefs) { p.Scope = scopeAll })
	}
}

func (a *App) nextLesson(l *study.Lesson) *study.Lesson {
	if l.Book == 0 {
		return nil
	}
	list := a.library.Books[l.Book-1].Lessons[l.Module]
	if i := slices.Index(list, l); i >= 0 && i+1 < len(list) {
		return list[i+1]
	}
	return nil
}

type undoGrade struct {
	path   string
	index  int
	id     string
	record record
	had    bool
	active *practiceRun
}

// rate records a grade and keeps the card on screen until the learner moves on.
func (a *App) rate(l *study.Lesson, i, g int) {
	card := l.Cards[i]
	old, had := a.Progress[card.ID]
	// The same grade again takes a phrase's mark away, unless the card is up for review.
	if l.Module == "phrases" && l != a.session && a.Prefs.Scope == scopeAll && old.Grade == g && !due(old, time.Now().UnixMilli()) {
		h := a.history
		h.Progress = cloneProgress(h.Progress)
		delete(h.Progress, card.ID)
		if a.persist(h) {
			a.revision++
			a.revealed = true
			a.stayed = true
		}
		return
	}
	undo := &undoGrade{path: l.Path, index: i, id: card.ID, record: old, had: had, active: a.Active}
	if err := a.grade(l, i, g); err != nil {
		a.message = "评分未保存 · " + err.Error()
		return
	}
	a.message = ""
	a.revision++
	a.stayed = true
	a.undo = undo
	if l == a.session && a.Active != nil {
		a.answers = maps.Clone(a.Active.Answers)
		if a.answers == nil {
			a.answers = map[string]int{}
		}
	}
}

func (a *App) undoRate(l *study.Lesson) {
	u := a.undo
	h := a.history
	h.Progress = cloneProgress(h.Progress)
	if u.had {
		h.Progress[u.id] = u.record
	} else {
		delete(h.Progress, u.id)
	}
	if l == a.session {
		h.Active = u.active
	}
	if !a.persist(h) {
		return
	}
	if l == a.session {
		a.answers = map[string]int{}
		if a.Active != nil {
			a.answers = maps.Clone(a.Active.Answers)
		}
	}
	a.revision++
	a.move(l, u.index)
	a.stayed = true
	a.revealed = true
}

const (
	quizSkipped = 0
	quizWrong   = 1
	quizRight   = 3
)

// answer notes a quiz result. Only a miss touches the learning record, as it
// belongs in the mistakes; a lucky guess should not postpone a review.
func (a *App) answer(l *study.Lesson, i, result int) {
	h := a.history
	id := l.Cards[i].ID
	if result == quizWrong {
		h.Progress = cloneProgress(h.Progress)
		rec := h.Progress[id]
		now := time.Now().UnixMilli()
		h.Progress[id] = record{Grade: 1, Due: now, Last: now, Seen: rec.Seen + 1}
	}
	answers := map[string]int{id: result}
	for k, v := range a.answers {
		if k != id {
			answers[k] = v
		}
	}
	started := int64(0)
	if h.Active != nil {
		run := *h.Active
		run.Answers = answers
		started = run.Started
		h.Active = &run
	}
	last := i+1 >= len(l.Cards)
	if last {
		h.Active = nil
		h.Last = position{}
	} else {
		h.locate(l, i+1)
	}
	if !a.persist(h) {
		return
	}
	a.answers = answers
	a.revision++
	if last {
		a.elapsed = 0
		if started > 0 {
			a.elapsed = time.Since(time.UnixMilli(started))
		}
		a.router.Replace("/score")
		return
	}
	a.move(l, i+1)
}

func (a *App) tally() (right, wrong, skipped int) {
	for _, v := range a.answers {
		switch v {
		case quizSkipped:
			skipped++
		case quizRight:
			right++
		default:
			wrong++
		}
	}
	return
}
