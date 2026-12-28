package reader

import (
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

func (a *App) initialRoute() string {
	u := initialURL()
	if strings.HasPrefix(u.Fragment, "/") {
		return "/"
	}
	if strings.HasSuffix(u.Path, "/") && u.RawQuery == "" && !installed() {
		return "/about"
	}
	route := a.bookmark(u)
	if route != "/" || path.Base(u.Path) != "study" {
		canonicalURL(route)
	}
	return route
}

func (a *App) bookmark(u *url.URL) string {
	q := u.Query()
	page := strings.TrimSuffix(path.Base(u.Path), ".html")
	if q.Get("quiz") == "1" {
		if n, err := strconv.Atoi(q.Get("n")); err == nil && n > 0 {
			a.practice.limit = 3
			a.practice.count = strconv.Itoa(n)
		}
		if q.Get("dir") == "zh" {
			a.practice.direction = 1
		}
		if q.Get("scope") == "deck" && q.Get("deck") != "" {
			a.practice.mode = 0
			a.practice.units = map[string]bool{q.Get("deck"): true}
		}
		return "/quiz"
	}
	if q.Get("review") == "1" {
		return "/review"
	}
	if page == "plan" && q.Has("mode") {
		a.practice.mode = map[string]int{"review": 1, "custom": 2}[q.Get("mode")]
	}
	if route := map[string]string{"home": "/", "hub": "/", "plan": "/plan", "sources": "/sources", "brand": "/about", "download": "/download", "changelog": "/changelog"}[page]; route != "" {
		a.search.query = q.Get("q")
		return route
	}
	book, _ := strconv.Atoi(strings.TrimPrefix(q.Get("book"), "b"))
	if book < 1 || book > 3 {
		book = a.DefaultBook
		if book == 0 {
			book = 3
		}
	}
	base := fmt.Sprintf("/book/%d", book)
	if page == "book" || page == "modules" {
		return base
	}
	if page == "texts" && u.Fragment != "" || page == "words" && q.Has("word") {
		target := u.Fragment
		if page == "words" {
			target = "w:" + q.Get("word")
		}
		for _, l := range a.library.Lessons {
			if l.Module == page {
				for i, card := range l.Cards {
					if card.ID == target {
						a.move(l, i)
						return l.Path
					}
				}
			}
		}
	}
	if page == "unit" || page == "index" || page == "single" || q.Has("deck") {
		if q.Get("deck") == "plan" {
			return "/plan"
		}
		if l := a.library.ByPath[study.DeckPath(q.Get("deck"))]; l != nil {
			i, _ := strconv.Atoi(q.Get("card"))
			a.move(l, i-1)
			if q.Has("mode") {
				a.setMode(l, map[string]int{"zh": flipped, "both": both}[q.Get("mode")])
			}
			a.revealed = q.Get("reveal") == "1"
			if page == "unit" {
				return "/unit"
			}
			return l.Path
		}
		if page == "unit" {
			return "/unit"
		}
		if page == "single" || q.Has("deck") {
			return "/decks"
		}
	}
	if module := map[string]string{"words": "words", "grammar": "grammar", "translations": "translation", "texts": "texts"}[page]; module != "" {
		if module == "translation" {
			base = "/book/3"
		}
		base += "/" + module
		if l := a.library.ByPath[base+"/"+q.Get("lesson")]; l != nil {
			i, _ := strconv.Atoi(q.Get("idx"))
			a.move(l, i)
			a.revealed = q.Get("reveal") == "1"
			return l.Path
		}
		return base
	}
	if a.DefaultBook != 0 {
		return base
	}
	return "/"
}

func (a *App) settings(c *ui.Context) {
	a.header(c, "设置")
	ui.Text(c, "打开 Yaka 时显示")
	book := a.DefaultBook
	if segments(c, &book, "首页", "第一册", "第二册", "第三册") {
		h := a.history
		h.DefaultBook = book
		a.persist(h)
	}
	name := ""
	if at := profilesForID(a.profiles, a.profiles.ActiveID); at >= 0 {
		name = a.profiles.Profiles[at].Name
	}
	if row(c, "本机账号", name) {
		a.profileError = ""
		a.profileRenaming = ""
		a.profileDeleting = ""
		a.router.Push("/profiles")
	}
	if row(c, "导入与备份", "") {
		a.router.Push("/import")
	}
	a.clearProgress(c)
}

func (a *App) download(c *ui.Context) {
	a.header(c, "下载应用")
	const release = "https://github.com/foliata/yaka/releases/latest/download/"
	ui.Scroll(c).Grow(1).Gap(16).Padding(12, 0).Children(func() {
		switch a.platform {
		case 0, 1:
			if primary(c, []string{"下载 Mac 版 · Apple 芯片", "下载 Windows 版"}[a.platform]).Height(heroHeight).Clicked() {
				openExternal(release + []string{"Yaka-mac.dmg", "Yaka-Setup.exe"}[a.platform])
			}
			if a.platform == 0 {
				caption(c, "Apple 芯片。第一次打不开时，把 Yaka 拖进「应用程序」，右键选「打开」。提示「已损坏」就在终端执行：")
				ui.Text(c, `xattr -cr "/Applications/Yaka.app"`).Font("monospace").FontSize(captionSize).TextAlign(ui.Center).Selectable()
				if quiet(c, "Intel 芯片 · ZIP").Clicked() {
					openExternal(release + "Yaka-mac-intel.zip")
				}
			}
		case 2, 3:
			if canInstall() {
				if primary(c, "安装到这台设备").Height(heroHeight).Clicked() {
					install()
				}
			} else if primary(c, "打开 Yaka 网页版").Height(heroHeight).Clicked() {
				openExternal("https://foliata.github.io/yaka/study")
			}
			caption(c, "安卓在浏览器菜单里选「安装应用」。iPhone 用 Safari 打开，点分享按钮，选「添加到主屏幕」。联网打开过一次就能离线学。")
		}
	})
	ui.Row(c).Center().Gap(8).Children(func() {
		for i, name := range []string{"Mac", "Windows", "安卓", "网页"} {
			if i != a.platform && quiet(c, name).Clicked() {
				a.platform = i
			}
		}
	})
	caption(c, "换设备前，请在「导入与备份」里导出完整备份。")
	if quiet(c, "所有版本").Clicked() {
		openExternal("https://github.com/foliata/yaka/releases")
	}
}

func (a *App) changelog(c *ui.Context) {
	a.header(c, "更新记录")
	if len(a.library.Versions) == 0 {
		a.absent(c, "暂无更新记录")
	}
	ui.List(c, nil, len(a.library.Versions), func(i int) {
		v := a.library.Versions[i]
		ui.Column(c).Gap(12).Padding(gutter).Children(func() {
			if v.Title != "" {
				ui.Text(c, v.Title).FontSize(18).Bold()
			}
			for _, item := range v.Items {
				ui.Text(c, item).LineHeight(1.5)
			}
			ui.Text(c, v.Label+" · "+v.Date).TextColor(theme.TextMuted)
		})
	}).Grow(1)
}

// checkUpdate asks the site which release is out.
func (a *App) checkUpdate() {
	a.checking = true
	address := "https://foliata.github.io/yaka/data/versions.js?t=" + strconv.FormatInt(time.Now().Unix(), 10)
	fetch(address, func(body string) {
		a.Window.Update(func() {
			a.checking = false
			a.latest = "?"
			if v := currentVersion(body); v != "" {
				a.latest = v
			}
		})
	})
}

// currentVersion reads "current": "2026.12.28" out of data/versions.js, and nothing that
// is not a version.
func currentVersion(body string) string {
	_, rest, _ := strings.Cut(body, `"current"`)
	rest, ok := strings.CutPrefix(strings.TrimSpace(rest), ":")
	rest, quoted := strings.CutPrefix(strings.TrimSpace(rest), `"`)
	v, _, closed := strings.Cut(rest, `"`)
	if !ok || !quoted || !closed || strings.Trim(v, "0123456789.") != "" {
		return ""
	}
	return v
}
