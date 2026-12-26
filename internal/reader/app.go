// Package reader is Yaka's shared MyGo interface for desktop and WebAssembly.
package reader

import (
	"fmt"
	"io/fs"
	"strconv"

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
	base                     *study.Library
	saved                    []byte
	current                  position
	readOnly                 bool
	Window                   *mygo.Window
	Film                     func(string) (*ui.VideoPlayer, error)
	brand                    cinema
	session                  *study.Lesson
	quiz                     bool
	answers                  map[string]int
	practice                 practiceOptions
	editor                   editor
	search                   searchState
	previousRoute, message   string
	focus, cloze             bool
	lessonFilter             int
	lessonShuffle            bool
	platform                 int
	revealed, reverse, forms bool
}

func New(lib *study.Library, assets fs.FS) (*App, error) {
	a := &App{library: lib}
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
	a.history.defaults()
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
	ui.Column(c).Fill().Background(canvas).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Fill().MaxWidth(contentWidth).Padding(gutter).Gap(12).Children(func() {
			if a.message != "" {
				ui.Text(c, a.message).TextColor(theme.Accent)
			}
			a.router.View(c, func(r *ui.Route) {
				path := a.router.Path()
				if path != a.previousRoute {
					if a.previousRoute == "/about" {
						a.brand.close()
					}
					a.previousRoute = path
				}
				if l := a.lesson(path); l != nil {
					a.study(c, l)
					return
				}
				switch {
				case r.Match("/tools"):
					a.tools(c)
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
				case r.Match("/book/{id}/{module}"), r.Match("/book/{id}"):
					id, _ := strconv.Atoi(r.Param("id"))
					if id < 1 || id > 3 {
						a.router.Replace("/")
						return
					}
					a.book(c, id, r.Param("module"))
				default:
					a.home(c)
				}
			})
		})
	})
}

func (a *App) back() {
	if a.router.CanGoBack() {
		a.router.Back()
	} else {
		a.router.Replace("/")
	}
}

func (a *App) header(c *ui.Context, title string) {
	ui.Row(c).Height(actionHeight).Gap(12).Children(func() {
		if title == "Yaka" {
			ui.Image(c, a.logo).Size(40, 40)
		} else if quiet(c, "返回").Clicked() || c.Shortcut(0, ui.KeyEscape) {
			a.back()
		}
		ui.Text(c, title).FontSize(18).Bold().Grow(1).SingleLine()
		if title != "更多" && quiet(c, "更多").Clicked() {
			a.router.Push("/tools")
		}
	})
}

func quiet(c *ui.Context, label string) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(actionHeight).Padding(0, 8).Children(func() { ui.Text(c, label).FontSize(15) })
}

func row(c *ui.Context, title, detail string) bool {
	return ui.ButtonBase(c).Label(title).MinHeight(56).Padding(12, gutter).Background(theme.Surface).Radius(radius).Gap(12).Children(func() {
		ui.Text(c, title).FontSize(16).Grow(1).MinWidth(0)
		if detail != "" {
			ui.Text(c, detail).TextColor(theme.TextMuted)
		}
		ui.Text(c, "›").FontSize(18).TextColor(theme.TextMuted)
	}).Clicked()
}

func (a *App) home(c *ui.Context) {
	a.header(c, "Yaka")
	width, _ := c.Size()
	ui.Scroll(c).Grow(1).Padding(12, 0).Gap(16).Children(func() {
		l := a.lesson(a.Last.Path)
		if l != nil {
			ui.Text(c, "继续学习").FontSize(22).Bold()
			if row(c, lessonName(l), l.Title) {
				a.start(l, a.Last.Index)
				if l == a.session && a.Active != nil {
					a.reverse = a.Active.Reverse
				}
			}
		}
		ui.Text(c, "选择课本").FontSize(22).Bold()
		books := func() {
			for i, b := range a.library.Books {
				card := ui.ButtonBase(c.Key(b.Title)).Label(b.Title).Background(theme.Surface).Radius(16).Gap(12)
				if width >= 680 {
					card = card.Grow(1).Width(0).Column().Padding(0, 0, 16)
				} else {
					card = card.Padding(12).Justify(ui.Start)
				}
				if card.Children(func() {
					cover := ui.Image(c, a.covers[i]).Fit(ui.Cover)
					if width >= 680 {
						cover.FillWidth().Height(132).Radius(16, 16, 0, 0)
					} else {
						cover.Size(96, 72).Radius(radius)
					}
					ui.Column(c).Gap(8).Children(func() {
						ui.Text(c, b.Title).FontSize(18).Bold()
						n := 0
						for _, lesson := range b.Lessons["words"] {
							n += len(lesson.Cards)
						}
						ui.Textf(c, "%d 课  ·  %d 个单词", b.LessonCount, n).TextColor(theme.TextMuted)
					})
				}).Clicked() {
					a.router.Push(fmt.Sprintf("/book/%d", i+1))
				}
			}
		}
		if width >= 680 {
			ui.Row(c).Gap(16).Children(books)
		} else {
			books()
		}
		if row(c, "查词与课文", "") {
			a.router.Push("/search")
		}
		if row(c, "学习计划", "") {
			a.router.Push("/plan")
		}
		if row(c, "今日复习", "") {
			a.router.Push("/review")
		}
		if quiet(c, "关于 Yaka").Clicked() {
			a.router.Push("/about")
		}
	})
}

func (a *App) book(c *ui.Context, id int, module string) {
	b := a.library.Books[id-1]
	lessons := b.Lessons[module]
	if len(lessons) == 0 {
		a.header(c, b.Title)
		ui.Scroll(c).Grow(1).Gap(8).Children(func() {
			ui.Image(c, a.covers[id-1]).FillWidth().Height(160).Radius(16).Fit(ui.Cover)
			for _, key := range study.Modules {
				if list := b.Lessons[key]; len(list) > 0 && row(c, study.Names[key], fmt.Sprintf("%d 课", len(list))) {
					a.router.Push(fmt.Sprintf("/book/%d/%s", id, key))
				}
			}
		})
		return
	}
	a.header(c, b.Title+" · "+study.Names[module])
	ui.Scroll(c).Grow(1).Gap(8).Children(func() {
		for _, l := range lessons {
			seen := 0
			for _, item := range l.Cards {
				if a.Progress[item.ID].Grade > 0 {
					seen++
				}
			}
			detail := fmt.Sprintf("%d / %d", seen, len(l.Cards))
			if module == "texts" {
				detail = fmt.Sprintf("%d 篇", len(l.Cards))
			}
			if row(c, l.Title, detail) {
				a.start(l, 0)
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
	a.header(c, "更多")
	ui.Scroll(c).Grow(1).Gap(8).Children(func() {
		if l := a.lesson(a.current.Path); l != nil {
			if row(c, "本课全部", l.Title) {
				a.search.filter = ""
				a.router.Push("/unit")
			}
			if l.Module != "texts" && l != a.session {
				a.lessonOptions(c, l)
			}
			if l.Module == "phrases" || l.Module == "words" {
				ui.Row(c).Gap(16).Children(func() {
					if ui.Checkbox(c, &a.reverse, "汉译俄").Changed() {
						a.revealed = false
					}
					if ui.Checkbox(c, &a.cloze, "挖空").Changed() {
						a.revealed = false
					}
					ui.Checkbox(c, &a.focus, "专注")
				})
			}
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
			{"启动设置", "/settings"},
			{"下载应用", "/download"},
			{"更新记录", "/changelog"},
			{"关于 Yaka", "/about"}} {
			if row(c, link[0], "") {
				if link[1] == "/import" && a.editor.editID != "" {
					a.editor = editor{}
				}
				a.router.Push(link[1])
			}
		}
	})
}

func primary(c *ui.Context, label string) ui.Element {
	return ui.PrimaryButton(c, label).Height(actionHeight).Radius(radius)
}
