package reader

import (
	"encoding/json"
	"fmt"
	"strings"
	"syscall/js"
	"time"
)

// A browser can deny storage or run out of quota. Surface the failure to the learner.
func browserError(err *error) {
	if problem := recover(); problem != nil {
		*err = fmt.Errorf("localStorage: %v", problem)
	}
}

func load(key string) (data []byte, err error) {
	defer browserError(&err)
	storage := js.Global().Get("localStorage")
	value := storage.Call("getItem", key)
	if value.IsNull() && key == progressKey {
		for _, old := range []string{"ru-zh-cards-unified-progress-v1", "ru-zh-unified-progress-v1"} {
			value = storage.Call("getItem", old)
			if !value.IsNull() {
				break
			}
		}
	}
	if !value.IsNull() {
		data = []byte(value.String())
	}
	return
}

func save(key string, data []byte) (err error) {
	defer browserError(&err)
	js.Global().Get("localStorage").Call("setItem", key, string(data))
	return nil
}

func openPage(page string) { js.Global().Get("location").Call("assign", page) }

func speak(text, url string) {
	button := js.Global().Get("document").Call("createElement", "button")
	button.Call("setAttribute", "data-audio", url)
	js.Global().Call("ruSpeak", text, button)
}

const canSpeak = true

// The classic planner still reads the two pre-unification maps. Keep the
// phrase entry in sync, or opening a classic deck would remove its grade.
func saveGrade(id string, rec record, all map[string]json.RawMessage) error {
	if !strings.HasPrefix(id, "p:") {
		return writeJSON(progressKey, all)
	}
	const oldProgress = "yaka-progress-v0.2"
	const oldSchedule = "yaka-schedule-v0.3"
	key := strings.TrimPrefix(id, "p:")
	progress := map[string]string{}
	schedule := map[string]json.RawMessage{}
	if err := readJSON(oldProgress, &progress); err != nil {
		return err
	}
	if err := readJSON(oldSchedule, &schedule); err != nil {
		return err
	}
	if progress == nil || schedule == nil {
		return fmt.Errorf("invalid phrase history")
	}
	beforeProgress, _ := json.Marshal(progress)
	beforeSchedule, _ := json.Marshal(schedule)
	var previous struct{ Lapses int }
	if item := schedule[key]; item != nil {
		if err := json.Unmarshal(item, &previous); err != nil {
			return err
		}
	}
	progress[key] = "mastered"
	if rec.Grade < 3 {
		progress[key] = "review"
		previous.Lapses++
	}
	schedule[key], _ = json.Marshal(map[string]any{
		"due":      time.UnixMilli(rec.Due).Format(time.DateOnly),
		"interval": max(1, (rec.Due-rec.Last)/86400000), "lapses": previous.Lapses,
	})
	if err := writeJSON(oldProgress, progress); err != nil {
		return err
	}
	if err := writeJSON(oldSchedule, schedule); err != nil {
		save(oldProgress, beforeProgress)
		return err
	}
	if err := writeJSON(progressKey, all); err != nil {
		save(oldSchedule, beforeSchedule)
		save(oldProgress, beforeProgress)
		return err
	}
	return nil
}
