package reader

import (
	"encoding/json"
	"fmt"
	"net/url"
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

func writeJSON(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return save(key, b)
}

// Merge one grade into the latest snapshot so unrelated cards (including
// imported decks and older fields) survive edits from another page.
func (a *App) grade(id string, g int) error {
	var raw map[string]json.RawMessage
	if err := readJSON(progressKey, &raw); err != nil {
		return err
	}
	if raw == nil {
		raw = make(map[string]json.RawMessage)
	}
	var rec record
	if b := raw[id]; b != nil {
		if err := json.Unmarshal(b, &rec); err != nil {
			return err
		}
	}
	now := time.Now()
	interval := [...]time.Duration{0, 10 * time.Minute, 24 * time.Hour, 72 * time.Hour, 14 * 24 * time.Hour}
	rec.Grade = g
	rec.Seen++
	rec.Last = now.UnixMilli()
	rec.Due = now.Add(interval[g]).UnixMilli()
	raw[id], _ = json.Marshal(rec)
	if err := saveGrade(id, rec, raw); err != nil {
		return err
	}
	a.progress[id] = rec
	return nil
}

func classicPosition(lib *study.Library) position {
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
		if n == 2 {
			fmt.Sscanf(deck, "b2-%d", &lesson)
		} else {
			fmt.Sscanf(deck, "lesson%d", &lesson)
		}
		var state struct{ LastCards map[string]string }
		if readJSON("yaka-ui-v0.2", &state) == nil {
			if l := lib.ByPath[fmt.Sprintf("/book/%d/phrases/%d", n, lesson)]; l != nil {
				for i, card := range l.Cards {
					if card.ID == "p:"+state.LastCards[deck] {
						pos.Index = i
						break
					}
				}
			}
		}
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

func (a *App) remember(path string, index int) {
	a.last = position{path, index}
	if err := writeJSON(positionKey, a.last); err != nil {
		a.message = "无法保存学习位置，请检查本机存储空间。"
	}
}
