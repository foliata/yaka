package reader

import (
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

func (a *App) initialRoute() string {
	u := initialURL()
	if strings.HasPrefix(u.Fragment, "/") {
		return "/"
	}
	route := a.bookmark(u)
	if route != "/" || strings.HasSuffix(u.Path, ".html") {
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
			a.reverse = q.Get("mode") == "zh"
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
	a.header(c, "启动设置")
	ui.Text(c, "打开 Yaka 时显示")
	book := a.DefaultBook
	if ui.Segmented(c, &book, "首页", "第一册", "第二册", "第三册").FillEqually().Height(actionHeight).Changed() {
		h := a.history
		h.DefaultBook = book
		a.persist(h)
	}
	if row(c, "导入与备份", "") {
		a.router.Push("/import")
	}
}

func (a *App) download(c *ui.Context) {
	a.header(c, "下载应用")
	ui.Segmented(c, &a.platform, "Mac", "Windows", "安卓", "网页").FillEqually().Height(actionHeight)
	const release = "https://github.com/foliata/yaka/releases/latest/download/"
	if a.platform == 2 {
		ui.Text(c, "在安卓浏览器菜单中选择「安装应用」，首次联网打开并完成缓存后即可离线学习。")
		if primary(c, "打开 Yaka 网页版").Clicked() {
			openExternal("https://foliata.github.io/yaka/")
		}
		if quiet(c, "查看安卓版发布附件").Clicked() {
			openExternal("https://github.com/foliata/yaka/releases/latest")
		}
		return
	}
	if a.platform == 3 {
		ui.Text(c, "在浏览器菜单中选择「安装应用」或「添加到主屏幕」。首次联网打开并完成缓存后即可离线学习。")
		return
	}
	if primary(c, []string{"下载 Mac 版 · Apple 芯片", "下载 Windows 版"}[a.platform]).Clicked() {
		openExternal(release + []string{"Yaka-mac.dmg", "Yaka-Setup.exe"}[a.platform])
	}
	if a.platform == 0 && quiet(c, "Intel 芯片 · ZIP").Clicked() {
		openExternal(release + "Yaka-mac-intel.zip")
	}
	if quiet(c, "所有版本").Clicked() {
		openExternal("https://github.com/foliata/yaka/releases")
	}
}

func (a *App) changelog(c *ui.Context) {
	a.header(c, "更新记录")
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
