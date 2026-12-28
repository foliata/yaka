//go:build !js

package reader

import (
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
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

func keepFirst(string) {}

// closeFirst and Breathe have nothing to do: a window opens with the app in it.
func closeFirst() {}
func Breathe()    {}

func (a *App) primeText() {}

// tidyUp has nothing to do: the desktop apps collect on other cores.
func tidyUp() {}

// fetchRest has nothing to fetch: the desktop apps carry the whole course.
func fetchRest(func([]byte)) {}

func (a *App) registerFont() error {
	font, err := fs.ReadFile(a.assets, "data/fonts/literata-cyrillic.ttf")
	if err != nil {
		return err
	}
	return ui.RegisterFont(font, russian)
}

// picture decodes one of the app's pictures, once.
func (a *App) picture(name string, dst **ui.Bitmap) {
	if *dst != nil {
		return
	}
	if b, err := fs.ReadFile(a.assets, "web/public/icons/"+name); err == nil {
		*dst, _ = ui.DecodeBitmap(b)
	}
}

func remove(key string) error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "Yaka")
	for _, k := range []string{key, "ru-zh-cards-" + strings.TrimPrefix(key, "yaka-"), "ru-zh-" + strings.TrimPrefix(key, "yaka-")} {
		if err := os.Remove(filepath.Join(dir, k+".json")); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func removePrefix(prefix string) error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	matches, err := filepath.Glob(filepath.Join(dir, "Yaka", prefix+"*.json"))
	if err != nil {
		return err
	}
	for _, path := range matches {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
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

var voice *exec.Cmd

// speak stops what is being said before it starts.
func speak(text, _ string, done func(), w *mygo.Window) {
	if voice != nil {
		voice.Process.Kill()
		voice = nil
	}
	cmd := exec.Command("say", "-v", "Milena", "--", text)
	if cmd.Start() != nil {
		done()
		return
	}
	voice = cmd
	go func() {
		cmd.Wait()
		if w != nil {
			w.Update(func() {
				if voice == cmd {
					voice = nil
					done()
				}
			})
		}
	}()
}

// printPage opens the page in the browser, which prints it as it loads.
func printPage(html string) {
	file, err := os.CreateTemp("", "yaka-*.html")
	if err != nil {
		return
	}
	file.WriteString(html + "<script>print()</script>")
	file.Close()
	openExternal("file://" + filepath.ToSlash(file.Name()))
}

func canInstall() bool { return false }
func install()         {}

func initialURL() *url.URL     { return &url.URL{} }
func canonicalURL(path string) {}
func installed() bool          { return true }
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
				a.editor.text = string(data)
			}
		})
	}()
}

func (a *App) exportFile(name string, data []byte) {
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.Window, Title: "保存文件", DefaultPath: name})
		if err == nil && path != "" {
			err = atomicWrite(path, data)
		}
		a.Window.Update(func() {
			if err != nil {
				a.editor.status = err.Error()
			} else if path != "" {
				a.editor.status = "文件已保存。"
			}
		})
	}()
}

func readDropped(path string) ([]byte, error) { return os.ReadFile(path) }

func fetch(address string, done func(string)) {
	go func() {
		client := http.Client{Timeout: 10 * time.Second}
		res, err := client.Get(address)
		if err != nil {
			done("")
			return
		}
		defer res.Body.Close()
		head, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		done(string(head))
	}()
}
