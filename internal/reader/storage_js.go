package reader

import (
	"fmt"
	"net/url"
	"strings"
	"syscall/js"

	"github.com/egoist/mygo"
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

// speak plays the recording, and falls back to the browser's voice when the
// recording does not start in time. done runs once the sound is over.
func speak(text, audio string, done func(), w *mygo.Window) {
	js.Global().Call("yakaSpeak", audio, text)
	stopListening()
	var end js.Func
	end = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if args[0].Get("detail").Get("state").String() == "ended" {
			w.Update(func() { stopListening(); done() })
		}
		return nil
	})
	js.Global().Call("addEventListener", "tangoaudio", end)
	listening = end
}

var listening js.Func

func stopListening() {
	if listening.Truthy() {
		js.Global().Call("removeEventListener", "tangoaudio", listening)
		listening.Release()
		listening = js.Func{}
	}
}

// printPage hands a page to the browser's print dialog.
func printPage(html string) { js.Global().Call("yakaPrint", html) }

func canInstall() bool { return js.Global().Get("yakaInstall").Truthy() }
func install()         { js.Global().Get("yakaInstall").Call("prompt") }

func initialURL() *url.URL {
	u, err := url.Parse(js.Global().Get("location").Get("href").String())
	if err != nil {
		return &url.URL{}
	}
	return u
}

// canonicalURL files a page under /study: the bare address belongs to the brand page.
func canonicalURL(path string) {
	history := js.Global().Get("history")
	history.Call("replaceState", history.Get("state"), "", "study#"+path)
}

// installed reports whether Yaka runs as an app, which always opens on the desk.
func installed() bool {
	return js.Global().Get("Capacitor").Truthy() ||
		js.Global().Call("matchMedia", "(display-mode: standalone)").Get("matches").Bool()
}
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
					a.editor.text = reader.Get("result").String()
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

func (a *App) exportFile(name string, data []byte) {
	blob := js.Global().Get("Blob").New([]any{string(data)}, map[string]any{"type": "application/json"})
	urls := js.Global().Get("URL")
	href := urls.Call("createObjectURL", blob)
	link := js.Global().Get("document").Call("createElement", "a")
	link.Set("href", href)
	link.Set("download", name)
	link.Call("click")
	urls.Call("revokeObjectURL", href)
}

// A browser never gives away paths, so a drop there goes through the file button.
func readDropped(string) ([]byte, error) { return nil, fmt.Errorf("请用「选择文件」") }

// fetch reads a small page through the browser, as net/http would add megabytes to the download.
func fetch(address string, done func(string)) {
	var text, fail js.Func
	finish := func(body string) {
		text.Release()
		fail.Release()
		done(body)
	}
	text = js.FuncOf(func(_ js.Value, args []js.Value) any { finish(args[0].String()); return nil })
	fail = js.FuncOf(func(js.Value, []js.Value) any { finish(""); return nil })
	js.Global().Call("yakaFetch", address).Call("then", text, fail)
}
