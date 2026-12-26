//go:build !js

package reader

import (
	"net/url"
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
	return atomicWrite(filepath.Join(dir, key+".json"), data)
}

func atomicWrite(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".saving-*")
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
	return os.Rename(file.Name(), path)
}

func openExternal(link string) { go mygo.Shell.OpenExternal(link) }

const canSpeak = runtime.GOOS == "darwin"

func speak(text, url string)   { go exec.Command("say", "-v", "Milena", "--", text).Run() }
func initialURL() *url.URL     { return &url.URL{} }
func canonicalURL(path string) {}
func saveData() bool           { return false }
func device() int {
	if runtime.GOOS == "windows" {
		return 1
	}
	return 0
}

func (a *App) openFile() {
	go func() {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "导入词组或备份"})
		var data []byte
		if err == nil && len(files) > 0 {
			data, err = os.ReadFile(files[0])
		}
		a.Window.Update(func() {
			if err != nil {
				a.editor.status = err.Error()
			} else if data != nil {
				a.editor = editor{text: string(data)}
			}
		})
	}()
}

func (a *App) exportFile(data []byte) {
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.Window, Title: "导出完整备份", DefaultPath: "yaka-backup.json"})
		if err == nil && path != "" {
			err = atomicWrite(path, data)
		}
		a.Window.Update(func() {
			if err != nil {
				a.editor.status = err.Error()
			} else if path != "" {
				a.editor.status = "备份已保存。"
			}
		})
	}()
}
