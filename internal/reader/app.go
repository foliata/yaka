// Package reader is Yaka's shared MyGo interface for desktop and WebAssembly.
package reader

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

type App struct {
	library                  *study.Library
	router                   *ui.Router
	logo                     *ui.Bitmap
	covers                   [3]*ui.Bitmap
	progress                 map[string]record
	last                     position
	query, message           string
	revealed, reverse, forms bool
}

func New(lib *study.Library, assets fs.FS) (*App, error) {
	a := &App{library: lib, router: ui.NewRouter("/")}
	a.router.Transition = ui.TransitionNone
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
	if err := readJSON(progressKey, &a.progress); err != nil {
		a.message = "无法读取本机进度，请检查存储设置。"
	}
	if a.progress == nil {
		a.progress = map[string]record{}
	}
	if readJSON(positionKey, &a.last) != nil || lib.ByPath[a.last.Path] == nil {
		a.last = classicPosition(lib)
	}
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
				if l := a.library.ByPath[a.router.Path()]; l != nil {
					a.study(c, l)
					return
				}
				switch {
				case r.Match("/tools"):
					a.tools(c)
				case r.Match("/search"):
					a.results(c, false)
				case r.Match("/review"):
					a.results(c, true)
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
		l := a.library.ByPath[a.last.Path]
		if l != nil {
			ui.Text(c, "继续学习").FontSize(22).Bold()
			if row(c, a.library.Books[l.Book-1].Title+" · "+study.Names[l.Module], l.Title) {
				a.start(l, a.last.Index)
			}
		}
		ui.Text(c, "选择课本").FontSize(22).Bold()
		books := func() {
			for i, b := range a.library.Books {
				card := ui.ButtonBase(c.Key(b.Title)).Label(b.Title).Background(theme.Surface).Radius(16).Gap(12)
				if width >= 680 {
					card = card.Grow(1).Width(0).Column().Padding(0, 0, 16)
				} else {
					card = card.Padding(12)
				}
				if card.Children(func() {
					cover := ui.Image(c, a.covers[i]).Fit(ui.Cover)
					if width >= 680 {
						cover.FillWidth().Height(132).Radius(16, 16, 0, 0)
					} else {
						cover.Size(96, 72).Radius(radius)
					}
					ui.Column(c).Gap(6).Children(func() {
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
		if row(c, "今日复习", "") {
			a.router.Push("/review")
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
				if a.progress[item.ID].Grade > 0 {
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

func (a *App) tools(c *ui.Context) {
	a.header(c, "更多")
	ui.Scroll(c).Grow(1).Gap(8).Children(func() {
		if row(c, "选择课本", "") {
			a.router.Push("/")
		}
		if row(c, "查词与课文", "") {
			a.router.Push("/search")
		}
		if row(c, "今日复习", "") {
			a.router.Push("/review")
		}
		links := []struct{ title, page string }{
			{"学习计划", "plan.html"},
			{"查出处", "sources.html"},
			{"经典版与导入备份", "home.html?pick=1"},
			{"下载应用", "download.html"},
			{"关于 Yaka", "brand.html"},
		}
		for _, link := range links {
			if row(c, link.title, "网页") {
				openPage(link.page)
			}
		}
	})
}

func (a *App) results(c *ui.Context, review bool) {
	if review {
		a.header(c, "今日复习")
	} else {
		a.header(c, "查词与课文")
		ui.SearchField(c, &a.query).Placeholder("输入俄语或中文").Height(actionHeight)
	}
	q := study.Normalize(a.query)
	if !review && q == "" {
		return
	}
	now := time.Now().UnixMilli()
	ui.Scroll(c.Key(q)).Grow(1).Gap(8).Children(func() {
		count := 0
		for _, l := range a.library.Lessons {
			for i, item := range l.Cards {
				if review {
					rec := a.progress[item.ID]
					if rec.Grade == 0 || rec.Due > now {
						continue
					}
				} else if !strings.Contains(item.SearchText, q) {
					continue
				}
				if count == 80 {
					if !review {
						ui.Text(c, "已显示前 80 条，可输入更完整的词句。")
					}
					return
				}
				detail := fmt.Sprintf("第 %d 册 · %s · %s", l.Book, l.Title, study.Names[l.Module])
				if row(c.Key(l.Path+"/"+strconv.Itoa(i)), item.Front, detail) {
					a.start(l, i)
				}
				count++
			}
		}
		if count == 0 {
			if review {
				ui.Text(c, "今天的复习已完成。")
			} else {
				ui.Text(c, "没有找到匹配的词句。")
			}
		}
	})
}
