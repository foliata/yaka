// Package reader is Yaka's shared MyGo interface for desktop and WebAssembly.
package reader

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

type App struct {
	library *study.Library
	router  *ui.Router
	logo    *ui.Bitmap
	covers  [3]*ui.Bitmap
	history
	base                   *study.Library
	saved                  []byte
	current                position
	sheet                  string
	sheetOpen              bool
	reference              int
	bookID                 int
	readingScroll          [3]ui.ScrollState
	source                 *returnCard
	readOnly               bool
	Window                 *mygo.Window
	Film                   func(string) (*ui.VideoPlayer, error)
	brand                  cinema
	session                *study.Lesson
	quiz                   bool
	answers                map[string]int
	practice               practiceOptions
	editor                 editor
	search                 searchState
	previousRoute, message string
	focus, gapMode         bool
	focusMode, sessionMode int
	opened                 map[int]bool // words tapped on this card
	word                   int          // the word of a sentence whose grammar is out
	filter                 string       // narrows the lesson at hand
	jumping                bool
	jump                   string
	seed                   uint64
	revision               int
	orderKey               string
	orderCache             []int
	undo                   *undoGrade
	stayed                 bool
	elapsed                time.Duration
	speaking               string
	latest                 string
	checking               bool
	platform               int
	revealed               bool
	rails                  rails
	profiles               profileIndex
	profileError           string
	profileNew             string
	profileRenaming        string
	profileRenameText      string
	profileDeleting        string
}

func New(lib *study.Library, assets fs.FS) (*App, error) {
	a := &App{library: lib, opened: map[int]bool{}, word: -1, seed: rand.Uint64()}
	font, err := fs.ReadFile(assets, "data/fonts/literata-cyrillic.ttf")
	if err != nil {
		return nil, err
	}
	if err = ui.RegisterFont(font, russian); err != nil {
		return nil, err
	}
	image := func(name string) (*ui.Bitmap, error) {
		b, err := fs.ReadFile(assets, "web/public/icons/"+name)
		if err != nil {
			return nil, err
		}
		return ui.DecodeBitmap(b)
	}
	if a.logo, err = image("icon-192.png"); err != nil {
		return nil, err
	}
	for i, name := range []string{"birches", "neva", "moscow"} {
		if a.covers[i], err = image("scenes/" + name + ".webp"); err != nil {
			return nil, err
		}
	}
	a.base = lib
	a.profiles = defaultProfiles()
	a.history.defaults()
	if err := a.ensureProfiles(); err != nil {
		a.readOnly = true
		a.message = "无法读取本机账号，已暂停写入。"
	}
	if err := a.loadHistory(); err != nil {
		a.readOnly = true
		a.message = "无法读取本机记录，已暂停写入。"
	}
	a.resume()
	a.practice.init(a)
	a.platform = device()
	a.router = ui.NewRouter(a.initialRoute())
	a.router.Transition = ui.TransitionNone
	a.brand.assets = assets
	return a, nil
}

func (a *App) View(c *ui.Context) {
	c.SetTheme(theme)
	if a.Window != nil && c.Shortcut(0, ui.KeyF11) {
		a.Window.ToggleFullScreen()
	}
	width, _ := c.Size()
	path := a.router.Path()
	if path != a.previousRoute {
		if a.previousRoute == "/about" {
			a.brand.close()
		}
		a.previousRoute = path
		a.sheetOpen = false
		a.focus = false
		a.gapMode = false
		a.jumping = false
		a.rails.touring = false
	}
	l := a.lesson(path)
	studying := l != nil && l.Module != "texts"
	bg := theme.Surface
	maxWidth := float32(contentWidth)
	inset, gap := float32(pageInset), float32(8)
	if studying || path == "/about" {
		maxWidth = width
		inset, gap = 0, 0
	}
	if studying && a.focus {
		c.SetTheme(focusTheme)
		bg = focusTheme.Surface
	} else if studying && width >= desktopMin {
		bg = canvas
		maxWidth = desktopWidth
	}
	ui.Column(c).Fill().Background(bg).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Fill().MaxWidth(maxWidth).Children(func() {
			a.router.View(c, func(r *ui.Route) {
				ui.Column(c).Fill().Padding(0, inset, inset).Gap(gap).Children(func() {
					if a.message != "" {
						ui.Text(c, a.message).TextColor(theme.Accent)
					}
					if l != nil {
						a.study(c, l)
						return
					}
					a.page(c, r, path)
				})
			})
		})
	})

	a.showSheet(c, l)
}

func (a *App) page(c *ui.Context, r *ui.Route, path string) {
	switch {
	case r.Match("/tools"):
		a.header(c, "更多")
		ui.Scroll(c).Grow(1).Children(func() { a.tools(c) })
	case r.Match("/search"), r.Match("/sources"), r.Match("/review"), r.Match("/mistakes"):
		a.results(c, path)
	case r.Match("/quiz"), r.Match("/plan"):
		a.planner(c, path == "/quiz")
	case r.Match("/score"):
		a.score(c)
	case r.Match("/decks"):
		a.decks(c)
	case r.Match("/import"):
		a.importView(c)
	case r.Match("/unit"):
		a.unit(c)
	case r.Match("/about"):
		a.about(c)
	case r.Match("/download"):
		a.download(c)
	case r.Match("/changelog"):
		a.changelog(c)
	case r.Match("/settings"):
		a.settings(c)
	case r.Match("/profiles"):
		a.profilesPage(c)
	case r.Match("/book/{id}/{module}"), r.Match("/book/{id}"):
		id, _ := strconv.Atoi(r.Param("id"))
		if id < 1 || id > 3 {
			a.router.Replace("/")
			return
		}
		a.bookID = id
		a.book(c, id, r.Param("module"))
	default:
		a.home(c)
	}
}

func (a *App) back() {
	if a.gapMode { // step out of marking first, not out of the lesson
		a.gapMode = false
		return
	}
	if a.router.CanGoBack() {
		a.router.Back()
	} else if a.router.Path() == "/about" {
		a.leaveBrand()
	} else {
		a.router.Replace("/")
	}
}

func (a *App) header(c *ui.Context, title string) { a.topBar(c, title, "", false) }

func (a *App) topBar(c *ui.Context, title, sheet string, search bool) {
	bar := ui.Row(c).Height(headerHeight).Shrink(0)
	if l := a.lesson(a.router.Path()); l == nil || l.Module == "texts" {
		bar.Margin(0, 8-pageInset)
	}
	bar.AlignItems(ui.Center).Children(func() {
		if title == "Yaka" {
			ui.Box(c).Size(actionHeight, actionHeight).Center().Children(func() { ui.Image(c, a.logo).Size(32, 32) })
		} else if iconButton(c, "返回", iconArrowLeft, false) || a.key(c, ui.KeyEscape) {
			a.back()
		}
		var heading ui.Element
		if sheet != "" {
			heading = ui.ButtonBase(c).Label(title).Grow(1).MinWidth(0).Height(actionHeight).Gap(4)
		} else {
			heading = ui.Row(c).Grow(1).MinWidth(0).Center().Gap(4)
		}
		if heading.Children(func() {
			ui.Text(c, title).FontSize(bodySize).FontWeight(600).SingleLine().MinWidth(0).Shrink(1)
			if sheet != "" {
				ui.Icon(c, iconChevronDown).Size(16, 16).TextColor(theme.TextMuted)
			}
		}).Clicked() && sheet != "" {
			a.openSheet(sheet)
		}
		if search {
			if iconButton(c, "搜索", iconSearch, false) {
				a.search.scope = 3
				a.router.Push("/search")
			}
		} else if title != "更多" {
			a.more(c)
		} else {
			ui.Box(c).Width(actionHeight)
		}
	})
}

func (a *App) key(c *ui.Context, key ui.Key) bool {
	return !a.sheetOpen && !c.FocusTakesText() && c.Shortcut(0, key)
}

func iconAction(c *ui.Context, label string, svg *ui.SVG) ui.Element {
	// It keeps no focus when pressed, or the space that shows the answer would press it again.
	return ui.ButtonBase(c).Label(label).Size(actionHeight, actionHeight).KeepFocus().Children(func() { ui.Icon(c, svg).Size(18, 18) })
}

func iconButton(c *ui.Context, label string, svg *ui.SVG, disabled bool) bool {
	b := iconAction(c, label, svg).Disabled(disabled)
	if disabled {
		b.Opacity(0.35)
	}
	return b.Clicked()
}

func (a *App) more(c *ui.Context) {
	if ui.ButtonBase(c).Label("更多").KeepFocus().Size(actionHeight, actionHeight).Gap(3).Children(func() {
		for range 3 {
			ui.Box(c).Size(4, 4).Radius(2).Background(theme.Text)
		}
	}).Clicked() {
		a.openSheet("更多")
	}
}

func quiet(c *ui.Context, label string) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(actionHeight).Padding(0, 8).Children(func() { ui.Text(c, label).FontSize(15) })
}

func row(c *ui.Context, title, detail string) bool {
	return ui.ButtonBase(c).Label(title).MinHeight(48).Padding(8, 4).Gap(12).Children(func() {
		ui.Text(c, title).FontSize(16).Grow(1).MinWidth(0)
		if detail != "" {
			ui.Text(c, detail).TextColor(theme.TextMuted)
		}

	}).Clicked()
}

func fullTitle(l *study.Lesson) string {
	if l.Topic != "" {
		return l.Title + " · " + l.Topic
	}
	return l.Title
}

func (a *App) home(c *ui.Context) {
	a.header(c, "Yaka")
	width, _ := c.Size()
	w := min(width, contentWidth) - 2*pageInset
	ui.Scroll(c).Grow(1).Gap(16).Padding(0, 0, 24).Children(func() {
		a.news(c)
		l := a.lesson(a.Last.Path)
		if l != nil {
			if l.Book > 0 {
				a.bookID = l.Book
				h := min(w*0.75, 380)
				ui.Image(c, a.covers[l.Book-1]).FillWidth().Height(h).Fit(ui.Cover).Radius(panelRadius)
			}
			ui.Column(c).AlignItems(ui.Center).Gap(8).Padding(8, 0, 20).Children(func() {
				ui.Text(c, fullTitle(l)).FontSize(titleSize).Bold().TextAlign(ui.Center)
				ui.Text(c, lessonName(l)).FontSize(mutedSize).TextColor(theme.TextMuted)
				ui.Box(c).Height(4)
				if primary(c, "继续学习").FillWidth().MaxWidth(420).Height(heroHeight).Clicked() {
					a.start(l, a.Last.Index)
				}
			})
			ui.Text(c, "换一册").TextColor(theme.TextMuted)
		} else {
			ui.Text(c, "选一册").FontSize(26).Bold()
		}
		ui.Row(c).Gap(12).Children(func() {
			for i := 2; i >= 0; i-- {
				title := a.library.Books[i].Title
				if ui.ButtonBase(c.Key(title)).Label(title).Column().AlignItems(ui.Start).Grow(1).Width(0).Gap(12).Children(func() {
					ui.Image(c, a.covers[i]).FillWidth().Height((w - 24) / 4).Fit(ui.Cover).Radius(16)
					ui.Text(c, title).FontSize(mutedSize).FontWeight(500)
				}).Clicked() {
					a.router.Push(fmt.Sprintf("/book/%d", i+1))
				}
			}
		})
	})
}

func (a *App) enter(id int, module string, replace bool) {
	base := fmt.Sprintf("/book/%d/%s", id, module)
	if module != "texts" {
		list := a.library.Books[id-1].Lessons[module]
		if len(list) == 0 {
			return
		}
		pos := a.Positions[base]
		if pos.Path == "" {
			pos = a.Last
		}
		target := list[0]
		i := 0
		for _, l := range list {
			if l.Path == pos.Path {
				target = l
				i = pos.Index
				break
			}
		}
		a.move(target, i)
		base = target.Path
	}
	if replace {
		a.router.Replace(base)
	} else {
		a.router.Push(base)
	}
}

func (a *App) book(c *ui.Context, id int, module string) {
	b := a.library.Books[id-1]
	lessons := b.Lessons[module]
	if module == "texts" {
		a.directory(c, id, lessons)
		return
	}
	a.topBar(c, b.Title, "切换课本", false)
	ui.Scroll(c).Grow(1).Children(func() {
		if len(lessons) > 0 {
			a.lessonRows(c, lessons, nil)
			return
		}
		samples := map[string]string{"words": "сло́во", "phrases": "как дела́", "translation": "да / нет", "grammar": "кни́га, кни́ги", "texts": "чита́ть"}
		for _, key := range study.Modules {
			if len(b.Lessons[key]) == 0 {
				continue
			}
			label := study.Names[key]
			if ui.ButtonBase(c.Key(key)).Label(label).Height(88).Children(func() {
				ui.Text(c, label).FontSize(22).FontWeight(600).Grow(1)
				stressed(c, samples[key]).FontSize(22).TextColor(theme.TextMuted)
			}).Clicked() {
				a.enter(id, key, false)
			}
		}
	})
}

func lessonName(l *study.Lesson) string {
	if l.Path == "/session" {
		return "继续练习"
	}
	if l.Book == 0 {
		return "我的卡组"
	}
	return fmt.Sprintf("大学俄语 %d · %s", l.Book, study.Names[l.Module])
}

func (a *App) lesson(path string) *study.Lesson {
	if path == "/session" {
		return a.session
	}
	return a.library.ByPath[path]
}

func (a *App) tools(c *ui.Context) {
	if a.Active != nil && a.session != nil && a.Last.Path != "/session" && row(c, "继续练习", a.Active.Title) {
		a.start(a.session, a.Active.Index)
	}
	if row(c, "对话与课文", fmt.Sprintf("大学俄语 %d", a.activeBook())) {
		a.enter(a.activeBook(), "texts", false)
	}
	for _, link := range [][2]string{{"选择课本", "/"},
		{"查词与课文", "/search"},
		{"今日复习", "/review"},
		{"学习计划", "/plan"},
		{"查出处", "/sources"},
		{"随机抽查", "/quiz"},
		{"错题本", "/mistakes"},
		{"我的卡组", "/decks"},
		{"导入与备份", "/import"},
		{"设置", "/settings"},
		{"下载应用", "/download"},
		{"更新记录", "/changelog"},
		{"关于 Yaka", "/about"}} {
		if link[1] == "/" && a.router.Path() == "/" {
			continue
		}
		if row(c, link[0], "") {
			if link[1] == "/search" {
				a.search.scope = 0
			}
			if link[1] == "/import" {
				a.editor = editor{}
			}
			a.sheetOpen = false
			a.router.Push(link[1])
		}
	}
	a.facts(c)
}

// facts sums up progress and tells which release is running.
func (a *App) facts(c *ui.Context) {
	now := time.Now().UnixMilli()
	total, mastered, waiting := 0, 0, 0
	seen := map[string]bool{}
	for _, l := range a.library.Lessons {
		if l.Module == "texts" {
			continue
		}
		for _, card := range l.Cards {
			if seen[card.ID] {
				continue
			}
			seen[card.ID] = true
			total++
			if rec := a.Progress[card.ID]; due(rec, now) {
				waiting++
			} else if rec.Grade >= 3 {
				mastered++
			}
		}
	}
	ui.Column(c).Padding(16, 4, 0).Gap(4).Children(func() {
		ui.Textf(c, "已掌握 %d，待复习 %d，共 %d 张", mastered, waiting, total).FontSize(mutedSize).TextColor(theme.TextMuted)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Beta v"+a.library.Current).FontSize(mutedSize).TextColor(theme.TextMuted)
			switch {
			case a.checking:
				ui.Text(c, "正在检查…").FontSize(mutedSize).TextColor(theme.TextMuted)
			case a.latest == a.library.Current:
				ui.Text(c, "已是最新").FontSize(mutedSize).TextColor(theme.TextMuted)
			case a.latest == "?":
				if quiet(c, "没连上，重试").Clicked() {
					a.checkUpdate()
				}
			case a.latest != "":
				if quiet(c, "有新版 v"+a.latest).Clicked() {
					a.sheetOpen = false
					a.router.Push("/download")
				}
			default:
				if quiet(c, "检查更新").Clicked() {
					a.checkUpdate()
				}
			}
		})
	})
}

func primary(c *ui.Context, label string) ui.Element {
	button := ui.ButtonBase(c).Label(label).Height(actionHeight).Radius(radius).Background(c.Theme().Accent)
	if button.Pressed() {
		button.Opacity(0.76)
	} else if button.Hovered() {
		button.Opacity(0.9)
	}
	return button.Children(func() { ui.Text(c, label).FontSize(bodySize).FontWeight(600).TextColor(c.Theme().AccentText) })
}

// news mentions an update once. Opening or closing it is enough to put it away.
func (a *App) news(c *ui.Context) {
	if a.SeenVersion == a.library.Current {
		return
	}
	done := func() {
		h := a.history
		h.SeenVersion = a.library.Current
		a.persist(h)
	}
	ui.Row(c).Background(fill).Radius(radius).Padding(0, 0, 0, 16).AlignItems(ui.Center).Children(func() {
		label := "已更新至 v" + a.library.Current + "，看看改了什么"
		if ui.ButtonBase(c).Label(label).Grow(1).Height(actionHeight).Justify(ui.Start).Children(func() {
			ui.Text(c, label).FontSize(mutedSize)
		}).Clicked() {
			done()
			a.router.Push("/changelog")
		}
		if iconButton(c, "收起更新提示", iconX, false) {
			done()
		}
	})
}

// plain gives a field a fill in place of an outline, as every other surface has.
func plain(field ui.Element) ui.Element {
	return field.Border(0, fill).Background(fill).Radius(radius)
}

// soft is the quiet fill of secondary buttons.
func soft(c *ui.Context) ui.Color {
	if c.Theme().Dark {
		return focusFill
	}
	return fill
}
