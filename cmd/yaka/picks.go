package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// pickPhrases narrows the staged decks to the phrases Yaka shows. Korpus keeps every
// phrase it knows; which of them make a lesson here is Yaka's own choice, listed by deck
// in picksPath. A deck that is not listed stays whole, and one with an empty list goes.
// The cards keep the order of Korpus.
func pickPhrases(stage, picksPath string) (kept, dropped int, err error) {
	raw, err := os.ReadFile(picksPath)
	if err != nil {
		return 0, 0, err
	}
	var picks map[string][]string
	if err := json.Unmarshal(raw, &picks); err != nil {
		return 0, 0, fmt.Errorf("%s: %w", picksPath, err)
	}
	for _, name := range slices.Sorted(maps.Keys(picks)) {
		path := filepath.Join(stage, name)
		deck, prefix, err := readStaged[map[string]json.RawMessage](path)
		if os.IsNotExist(err) && len(picks[name]) == 0 {
			continue
		}
		if err != nil {
			return 0, 0, fmt.Errorf("%s: %w", name, err)
		}
		var cards []json.RawMessage
		if err := json.Unmarshal(deck["cards"], &cards); err != nil {
			return 0, 0, fmt.Errorf("%s: %w", name, err)
		}
		want := map[string]bool{}
		for _, ru := range picks[name] {
			want[ru] = true
		}
		var keep []json.RawMessage
		for _, card := range cards {
			var c struct {
				Ru string `json:"ru"`
			}
			if err := json.Unmarshal(card, &c); err != nil {
				return 0, 0, fmt.Errorf("%s: %w", name, err)
			}
			if want[c.Ru] {
				keep = append(keep, card)
				delete(want, c.Ru)
			} else {
				dropped++
			}
		}
		if len(want) > 0 {
			return 0, 0, fmt.Errorf("%s：korpus 里找不到 %s 选的词组 %q", name, picksPath, slices.Sorted(maps.Keys(want)))
		}
		kept += len(keep)
		if len(keep) == 0 {
			if err := os.Remove(path); err != nil {
				return 0, 0, err
			}
			continue
		}
		if deck["cards"], err = plainJSON(keep); err != nil {
			return 0, 0, err
		}
		if err := writeStaged(path, prefix, deck); err != nil {
			return 0, 0, err
		}
	}

	// Only the textbook counts as a source, not the slides. The rest stays, also where
	// its phrase went: other cards share it.
	path := filepath.Join(stage, "phrase-sources.js")
	sources, prefix, err := readStaged[map[string][]json.RawMessage](path)
	if err != nil {
		return 0, 0, err
	}
	for key, list := range sources {
		list = slices.DeleteFunc(list, func(source json.RawMessage) bool {
			var s struct {
				Kind string `json:"kind"`
			}
			return json.Unmarshal(source, &s) == nil && s.Kind == "课件"
		})
		if len(list) == 0 {
			delete(sources, key)
		} else {
			sources[key] = list
		}
	}
	return kept, dropped, writeStaged(path, prefix, sources)
}

// readStaged reads one exported window.NAME = JSON file, and what stands before the JSON.
func readStaged[T any](path string) (value T, prefix []byte, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return value, nil, err
	}
	value, err = parseLegacyJSON[T](raw)
	return value, raw[:max(0, bytes.IndexByte(raw, '{'))], err
}

func writeStaged(path string, prefix []byte, value any) error {
	body, err := plainJSON(value)
	if err != nil {
		return err
	}
	return os.WriteFile(path, slices.Concat(prefix, body, []byte(";\n")), 0o644)
}

// plainJSON leaves <, > and & as they are.
func plainJSON(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	err := enc.Encode(value)
	return bytes.TrimSpace(buf.Bytes()), err
}
