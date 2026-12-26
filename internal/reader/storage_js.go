package reader

import (
	"fmt"
	"net/url"
	"strings"
	"syscall/js"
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
	if value.IsNull() && strings.HasPrefix(key, "yaka-") {
		for _, old := range []string{"ru-zh-cards-" + key[5:], "ru-zh-" + key[5:]} {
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

func openExternal(link string) { js.Global().Call("open", link, "_blank", "noopener") }

const canSpeak = true

func speak(text, audio string) { js.Global().Call("tangoSpeak", audio, text, "ru-RU") }
func initialURL() *url.URL {
	u, err := url.Parse(js.Global().Get("location").Get("href").String())
	if err != nil {
		return &url.URL{}
	}
	return u
}

func canonicalURL(path string) { js.Global().Get("history").Call("replaceState", nil, "", "./#"+path) }
func saveData() bool {
	connection := js.Global().Get("navigator").Get("connection")
	return connection.Truthy() && connection.Get("saveData").Truthy()
}

func device() int {
	ua := js.Global().Get("navigator").Get("userAgent").String()
	switch {
	case strings.Contains(ua, "Android"):
		return 2
	case strings.Contains(ua, "Windows"):
		return 1
	case strings.Contains(ua, "Macintosh"):
		return 0
	}
	return 3
}

func (a *App) openFile() {
	input := js.Global().Get("document").Call("createElement", "input")
	input.Set("type", "file")
	input.Set("accept", ".json,.txt,.tsv")
	var choose js.Func
	choose = js.FuncOf(func(this js.Value, args []js.Value) any {
		defer choose.Release()
		files := input.Get("files")
		if files.Length() == 0 {
			return nil
		}
		reader := js.Global().Get("FileReader").New()
		var done js.Func
		done = js.FuncOf(func(js.Value, []js.Value) any {
			defer done.Release()
			a.Window.Update(func() {
				if reader.Get("error").Truthy() {
					a.editor.status = "读取文件失败。"
				} else {
					a.editor = editor{text: reader.Get("result").String()}
				}
			})
			return nil
		})
		reader.Set("onloadend", done)
		reader.Call("readAsText", files.Index(0))
		return nil
	})
	input.Set("onchange", choose)
	input.Set("oncancel", choose)
	input.Call("click")
}

func (a *App) exportFile(data []byte) {
	blob := js.Global().Get("Blob").New([]any{string(data)}, map[string]any{"type": "application/json"})
	urls := js.Global().Get("URL")
	href := urls.Call("createObjectURL", blob)
	link := js.Global().Get("document").Call("createElement", "a")
	link.Set("href", href)
	link.Set("download", "yaka-backup.json")
	link.Call("click")
	urls.Call("revokeObjectURL", href)
}
