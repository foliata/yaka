package reader

import (
	"fmt"
	goimage "image"
	"net/url"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall/js"
	"time"

	"github.com/egoist/mygo/ui"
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

func remove(key string) (err error) {
	defer browserError(&err)
	storage := js.Global().Get("localStorage")
	keys := []string{key}
	if strings.HasPrefix(key, "yaka-") {
		keys = append(keys, "ru-zh-cards-"+key[5:], "ru-zh-"+key[5:])
	}
	for _, k := range keys {
		storage.Call("removeItem", k)
	}
	return nil
}

func removePrefix(prefix string) (err error) {
	defer browserError(&err)
	storage := js.Global().Get("localStorage")
	for i := storage.Get("length").Int() - 1; i >= 0; i-- {
		key := storage.Call("key", i)
		if !key.IsNull() && strings.HasPrefix(key.String(), prefix) {
			storage.Call("removeItem", key)
		}
	}
	return nil
}

func openExternal(link string) { js.Global().Call("open", link, "_blank", "noopener") }

// printPage hands a page to the browser's print dialog.
func printPage(html string) { js.Global().Call("yakaPrint", html) }

// keepFirst has the browser hold on to the lesson for the first screen of the next visit.
func keepFirst(path string) {
	if keep := js.Global().Get("yakaKeep"); keep.Truthy() {
		keep.Invoke(path)
	}
}

// closeFirst has the first screen take no more taps: the app is about to read those it noted.
func closeFirst() {
	if done := js.Global().Get("yakaClose"); done.Truthy() {
		done.Invoke()
	}
}

// Breathe lets the page answer between two steps of the start, while the first screen
// still takes taps.
func Breathe() { time.Sleep(time.Millisecond) }

// The launcher has loaded the font before the program starts, for the first screen.
func (a *App) registerFont() error { return nil }

var tidy struct {
	timer *time.Timer
	begun bool
	size  uint64 // of the heap after the last collection here
}

// tidyUp collects garbage once the page has been still for a moment. The collector holds
// the page for tens of milliseconds on a phone, so it waits longer while cards turn and
// lists scroll, and longest while the program starts (web/launcher.tmpl).
func tidyUp() {
	const still = 1200 * time.Millisecond
	if tidy.timer != nil {
		tidy.timer.Reset(still)
		return
	}
	tidy.timer = time.AfterFunc(still, func() {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		if m.HeapAlloc > tidy.size+4<<20 {
			runtime.GC()
			runtime.ReadMemStats(&m)
			tidy.size = m.HeapAlloc
			if !tidy.begun {
				tidy.begun = true
				debug.SetGCPercent(250)
			}
		}
	})
}

// fetchRest waits for the rest of the course, which the launcher downloads behind the program.
func fetchRest(use func([]byte)) {
	var done js.Func
	done = js.FuncOf(func(_ js.Value, args []js.Value) any {
		done.Release()
		raw := make([]byte, args[0].Length())
		js.CopyBytesToGo(raw, args[0])
		js.Global().Set("yakaRest", js.Null()) // or the page keeps its copy, too
		go use(raw)
		return nil
	})
	js.Global().Get("yakaRest").Call("then", done)
}

// primeText has the browser look up the fonts an answer is set in, which takes it a few
// milliseconds each the first time. Each stays in memory, so only a lesson asks for them.
func (a *App) primeText() {
	if a.lesson(a.router.Path()) == nil {
		return
	}
	var fonts []any
	for _, f := range [...][2]int{{400, mutedSize}, {500, mutedSize}, {600, 13}, {700, mutedSize}} {
		fonts = append(fonts, fmt.Sprintf("%d %dpx ", f[0], f[1]))
	}
	js.Global().Get("yakaPrime").Invoke(fonts)
}

var picturesAsked = map[**ui.Bitmap]string{}

// picture has the browser decode one of the app's pictures, once. The launcher keeps
// the ones the first page needs at hand; any other shows up a moment later.
func (a *App) picture(name string, dst **ui.Bitmap) {
	if *dst != nil || picturesAsked[dst] == name {
		return
	}
	picturesAsked[dst] = name
	use := func(data js.Value) {
		if !data.Truthy() {
			return
		}
		img := goimage.NewRGBA(goimage.Rect(0, 0, data.Get("width").Int(), data.Get("height").Int()))
		js.CopyBytesToGo(img.Pix, data.Get("data"))
		// The browser gives colors as they are without their opacity. Turned here, in place,
		// they need no second copy.
		for p := img.Pix; len(p) >= 4; p = p[4:] {
			if a := uint32(p[3]); a != 255 {
				for i := range 3 {
					p[i] = uint8((uint32(p[i])*a + 127) / 255)
				}
			}
		}
		*dst = ui.NewBitmap(img)
	}
	pictures := js.Global().Get("yakaPictures")
	if ready := pictures.Get("ready").Get(name); ready.Truthy() {
		use(ready)
		pictures.Get("ready").Delete(name)
		return
	}
	var done js.Func
	done = js.FuncOf(func(_ js.Value, args []js.Value) any {
		done.Release()
		a.Window.Update(func() {
			if picturesAsked[dst] == name {
				use(args[0])
			}
		})
		return nil
	})
	pictures.Call("load", name).Call("then", done)
}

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
