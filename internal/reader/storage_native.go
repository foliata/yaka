//go:build !js

package reader

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
)

var configDir = os.UserConfigDir

func load(key string) ([]byte, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "Yaka", key+".json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return b, err
}

func save(key string, data []byte) error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "Yaka")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".saving-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), filepath.Join(dir, key+".json"))
}

func openPage(page string) { mygo.Shell.OpenExternal("https://foliata.github.io/yaka/" + page) }

const canSpeak = runtime.GOOS == "darwin"

func speak(text, url string) { go exec.Command("say", "-v", "Milena", "--", text).Run() }

func saveGrade(_ string, _ record, all map[string]json.RawMessage) error {
	return writeJSON(progressKey, all)
}
