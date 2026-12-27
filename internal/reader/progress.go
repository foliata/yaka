package reader

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"time"

	"github.com/foliata/yaka/internal/study"
)

const progressKey = "yaka-unified-progress-v1"
const positionKey = "yaka-reader-v1"

type position struct {
	Path  string
	Index int
}

type record struct {
	Grade int   `json:"g"`
	Due   int64 `json:"due"`
	Last  int64 `json:"last"`
	Seen  int   `json:"seen"`
}

func readJSON(key string, dst any) error {
	data, err := load(key)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, dst)
}

const stateKey = "yaka-study-v2"

type plan struct {
	Mode  string          `json:"mode"`
	Units map[string]bool `json:"units"`
	Keys  []string        `json:"keys"`
}

type practiceRun struct {
	Index         int
	Title         string
	IDs           []string
	Quiz, Reverse bool
	Both          bool  `json:",omitempty"`
	Started       int64 `json:",omitempty"`
	Answers       map[string]int
}

type history struct {
	Positions   map[string]position `json:"positions,omitempty"`
	Active      *practiceRun        `json:"active,omitempty"`
	Format      string              `json:"format"`
	Version     int                 `json:"version"`
	Decks       []study.Deck        `json:"decks"`
	Deleted     map[string]bool     `json:"deleted"`
	Progress    map[string]record   `json:"progress"`
	Last        position            `json:"last"`
	Plan        plan                `json:"plan"`
	DefaultBook int                 `json:"defaultBook"`
	Prefs       *prefs              `json:"prefs,omitempty"`
	Gaps        map[string][]int    `json:"gaps,omitempty"`
	SeenVersion string              `json:"seenVersion,omitempty"`
	SeenRails   bool                `json:"seenRails,omitempty"`
}

func (h *history) defaults() {
	h.Format = "yaka-backup"
	h.Version = 2
	if h.Positions == nil {
		h.Positions = map[string]position{}
	}
	if h.Progress == nil {
		h.Progress = map[string]record{}
	}
	if h.Deleted == nil {
		h.Deleted = map[string]bool{}
	}
	if h.Plan.Units == nil {
		h.Plan.Units = map[string]bool{}
	}
	if h.Prefs == nil {
		h.Prefs = &prefs{}
	}
	if h.DefaultBook < 0 || h.DefaultBook > 3 {
		h.DefaultBook = 0
	}
}

type oldSchedule struct {
	Due              string
	Interval, Lapses int
}

type previous struct {
	Decks        []study.Deck
	Progress     map[string]string
	Schedule     map[string]oldSchedule
	Deleted      map[string]bool
	ActiveDeckID string
	Plan         plan
}

func (p previous) migrate(h *history) {
	h.Decks = slices.DeleteFunc(p.Decks, func(d study.Deck) bool { return d.ID == "plan" || len(d.Cards) == 0 && p.Deleted[d.ID] })
	h.Deleted = p.Deleted
	h.Plan = p.Plan
	h.defaults()
	for key, status := range p.Progress {
		id := "p:" + key
		if _, ok := h.Progress[id]; ok {
			continue
		}
		grade := 1
		if status == "mastered" {
			grade = 3
		} else if status != "review" {
			continue
		}
		schedule := p.Schedule[key]
		due, err := time.ParseInLocation(time.DateOnly, schedule.Due, time.Local)
		if err != nil {
			due = time.Now()
			if grade == 3 {
				due = due.Add(72 * time.Hour)
			}
		}
		h.Progress[id] = record{Grade: grade, Seen: 1 + schedule.Lapses, Due: due.UnixMilli()}
	}
}

func (a *App) loadHistory() error {
	raw, err := load(stateKey)
	if err != nil {
		return err
	}
	a.saved = raw
	var h history
	if len(raw) > 0 {
		if err = json.Unmarshal(raw, &h); err != nil {
			return err
		}
		if h.Version != 2 || h.Format != "yaka-backup" {
			return errors.New("unknown format")
		}
		if h.Prefs == nil {
			h.Prefs = previousPrefs()
		}
	} else {
		h.Prefs = previousPrefs()
		var old previous
		for key, target := range map[string]any{
			progressKey:          &h.Progress,
			positionKey:          &h.Last,
			"yaka-decks-v0.3":    &old.Decks,
			"yaka-deleted-v1":    &old.Deleted,
			"yaka-progress-v0.2": &old.Progress,
			"yaka-schedule-v0.3": &old.Schedule,
			"yaka-plan-v1":       &old.Plan,
		} {
			if err := readJSON(key, target); err != nil {
				switch key {
				case positionKey:
					h.Last = position{}
				case "yaka-plan-v1":
					old.Plan = plan{}
				case "yaka-schedule-v0.3":
					old.Schedule = nil
				default:
					return err
				}
			}
		}
		if len(old.Decks) == 0 {
			var d study.Deck
			if readJSON("yaka-beta-v0.1", &d) == nil && len(d.Cards) > 0 {
				d.ID = "lesson4"
				old.Decks = []study.Deck{d}
			}
		}
		old.migrate(&h)
		if mode, _ := load("yaka-open-mode-v1"); string(mode) == "book" {
			b, _ := load("yaka-book-default-v1")
			fmt.Sscanf(string(b), "b%d", &h.DefaultBook)
		}
	}
	if h.Gaps == nil {
		h.Gaps = previousGaps()
	}
	h.SeenVersion = a.seenVersion(h.SeenVersion, len(raw) > 0)
	h.defaults()
	lib, err := a.base.WithDecks(h.Decks, h.Deleted)
	if err != nil {
		return err
	}
	if len(raw) == 0 && lib.ByPath[h.Last.Path] == nil {
		h.Last = previousPosition(lib)
	}
	a.history = h
	a.library = lib
	return nil
}

// Commit one snapshot. A stale tab must reload before replacing newer progress.
func (a *App) commit(h history) error {
	if a.readOnly {
		return errors.New("本机记录读取失败，已暂停写入")
	}
	current, err := load(stateKey)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, a.saved) {
		return errors.New("学习记录已在其他窗口更新，请重新打开应用")
	}
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err = save(stateKey, b); err != nil {
		return err
	}
	a.history = h
	a.saved = b
	return nil
}

func (a *App) persist(h history) bool {
	if err := a.commit(h); err != nil {
		a.message = "保存失败 · " + err.Error()
		return false
	}
	a.message = ""
	return true
}

func (a *App) grade(l *study.Lesson, i, g, next int) error {
	id := l.Cards[i].ID
	h := a.history
	h.Progress = cloneProgress(h.Progress)
	rec := h.Progress[id]
	now := time.Now()
	interval := [...]time.Duration{0, 10 * time.Minute, 24 * time.Hour, 72 * time.Hour, 14 * 24 * time.Hour}
	rec.Grade = g
	rec.Seen++
	rec.Last = now.UnixMilli()
	rec.Due = now.Add(interval[g]).UnixMilli()
	h.Progress[id] = rec
	if l == a.session && h.Active != nil {
		run := *h.Active
		run.Answers = maps.Clone(a.answers)
		run.Answers[id] = g
		h.Active = &run
	}
	if next >= 0 {
		h.locate(l, next)
	} else if l == a.session {
		h.Active = nil
		h.Last = position{}
	}
	return a.commit(h)
}

func (a *App) remember(path string, index int) {
	pos := position{path, index}
	a.current = pos
	if a.Last == pos {
		return
	}
	if a.Last.Path != path {
		keepFirst(path)
	}
	h := a.history
	h.locate(a.lesson(path), index)
	a.persist(h)
}

func (h *history) locate(l *study.Lesson, index int) {
	h.Last = position{l.Path, index}
	if l.Path == "/session" {
		if h.Active != nil {
			run := *h.Active
			run.Index = index
			h.Active = &run
		}
		return
	}
	h.Positions = maps.Clone(h.Positions)
	h.Positions[l.Path] = h.Last
	if l.Book > 0 {
		h.Positions[fmt.Sprintf("/book/%d/%s", l.Book, l.Module)] = h.Last
	}
}

func previousPosition(lib *study.Library) position {
	var last struct{ Book, Kind, Href string }
	if readJSON("yaka-last-v1", &last) != nil {
		return position{}
	}
	var n, lesson int
	if _, err := fmt.Sscanf(last.Book, "b%d", &n); err != nil || n < 1 || n > 3 {
		return position{}
	}
	var pos struct{ Lesson, Index int }
	module := last.Kind
	switch module {
	case "index":
		module = "phrases"
		link, err := url.Parse(last.Href)
		if err != nil {
			return position{}
		}
		deck := link.Query().Get("deck")
		l := lib.ByPath[study.DeckPath(deck)]
		if l == nil {
			return position{}
		}
		var state struct{ LastCards map[string]string }
		if readJSON("yaka-ui-v0.2", &state) == nil {
			for i, card := range l.Cards {
				if card.ID == "p:"+state.LastCards[deck] {
					return position{l.Path, i}
				}
			}
		}
		return position{l.Path, 0}
	case "words", "grammar", "translations":
		key := "yaka-" + module + "-pos-v1"
		if n != 3 {
			key += "-" + last.Book
		}
		if readJSON(key, &pos) != nil {
			return position{}
		}
		lesson = pos.Lesson
		if module == "translations" {
			module = "translation"
		}
	default:
		return position{}
	}
	path := fmt.Sprintf("/book/%d/%s/%d", n, module, lesson)
	if l := lib.ByPath[path]; l != nil && pos.Index >= 0 && pos.Index < len(l.Cards) {
		return position{path, pos.Index}
	}
	return position{}
}

func cloneProgress(m map[string]record) map[string]record {
	if m == nil {
		return map[string]record{}
	}
	return maps.Clone(m)
}

// previousPrefs carries over how the learner had set up cards before MyGo.
func previousPrefs() *prefs {
	var p prefs
	modes := map[string]int{"ru": forward, "ru2zh": forward, "zh": flipped, "zh2ru": flipped, "both": both}
	var page struct {
		Mode  string
		Study bool
	}
	if readJSON("yaka-ui-v0.2", &page) == nil {
		p.Mode = modes[page.Mode]
		p.Tap = page.Study
	}
	var shared struct {
		DisplayMode, Scope string
		Shuffle            bool
	}
	if readJSON("yaka-settings-v1", &shared) == nil {
		if shared.DisplayMode != "" {
			p.Mode = modes[shared.DisplayMode]
		}
		p.Scope = map[string]int{"due": scopeDue, "new": scopeNew}[shared.Scope]
		p.Shuffle = shared.Shuffle
	}
	var trans struct{ Dir string }
	if readJSON("yaka-translations-pos-v1", &trans) == nil {
		p.Trans = map[string]int{"ru2zh": flipped, "both": both}[trans.Dir]
	}
	return &p
}

func previousGaps() map[string][]int {
	var old map[string][]int
	if readJSON("yaka-gap-v1", &old) != nil || len(old) == 0 {
		return nil
	}
	gaps := make(map[string][]int, len(old))
	for key, list := range old {
		gaps["p:"+key] = list
	}
	return gaps
}

// seenVersion is the last release the learner was told about. A first visit has nothing to catch up on.
func (a *App) seenVersion(seen string, known bool) string {
	if seen != "" {
		return seen
	}
	if muted, _ := load("yaka-version-muted-v1"); string(muted) == "1" {
		return a.base.Current
	}
	if old, _ := load("yaka-version-seen-v1"); len(old) > 0 {
		return string(old)
	}
	if known {
		return "2.21.0"
	}
	return a.base.Current
}
