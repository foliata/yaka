package reader

import (
	"io/fs"

	"github.com/egoist/mygo/ui"
)

type cinema struct {
	assets          fs.FS
	scroll          ui.ScrollState
	movie           *ui.VideoPlayer
	still           *ui.Bitmap
	layout          string
	opening, paused bool
}

func (b *cinema) close() {
	if b.movie != nil {
		b.movie.Close()
	}
	*b = cinema{assets: b.assets}
}

func (a *App) play(opening bool) {
	b := &a.brand
	if b.movie != nil {
		b.movie.Close()
		b.movie = nil
	}
	b.scroll.Y = 0
	b.opening = opening
	b.paused = false
	scene := "loop-"
	if opening {
		scene = "intro-"
	}
	if a.Film != nil {
		player, err := a.Film(scene + b.layout)
		if err == nil {
			b.movie = player.SetMuted(true).SetLoop(!opening)
			return
		}
	}
	b.opening = false
}

func (a *App) about(c *ui.Context) {
	if a.key(c, ui.KeyEscape) {
		a.back()
		return
	}
	b := &a.brand
	width, height := c.Size()
	layout := "wide"
	if width < height*0.8 {
		layout = "tall"
	}
	if layout != b.layout {
		b.close()
		b.layout = layout
		if data, err := fs.ReadFile(b.assets, "web/public/icons/film/table-"+layout+".webp"); err == nil {
			b.still, _ = ui.DecodeBitmap(data)
		}
		if !c.Preferences().ReduceMotion && !saveData() {
			a.play(true)
		}
	}
	if b.movie != nil {
		if b.movie.Err() != nil {
			b.movie.Close()
			b.movie = nil
			b.opening = false
		} else if b.movie.Ended() && b.opening {
			a.play(false)
		}
	}
	if b.opening && (b.scroll.Y > 0 || a.key(c, ui.KeySpace)) {
		a.play(false)
	}
	ui.Box(c).Fill().Background(filmDark).Clip().Children(func() {
		if b.movie != nil {
			frame := ui.Video(c, b.movie).Absolute().Top(0).Left(0).Size(width, height).Fit(ui.Cover).PassThrough()
			if !b.paused && !b.opening {
				if !frame.InView() && b.movie.Playing() {
					b.movie.Pause()
				} else if frame.InView() && !b.movie.Playing() {
					b.movie.Play()
				}
			}
		} else if b.still != nil {
			ui.Image(c, b.still).Absolute().Top(0).Left(0).Size(width, height).Fit(ui.Cover).PassThrough()
		}
		if b.opening {
			ui.Scroll(c.Key("film")).Absolute().Top(0).Left(0).Size(width, height).ZIndex(1).TrackScroll(&b.scroll).Scrollbars(false).Children(func() {
				if ui.ButtonBase(c).Label("跳过").FillWidth().Height(height + 48).Clicked() {
					a.play(false)
				}
			})
			return
		}
		inset := max(float32(24), (width-1160)/2)
		ui.Box(c).Absolute().Top(0).Left(0).Size(width, height).Gradient(filmShadow, filmClear, 15).PassThrough()
		ui.Scroll(c.Key("story")).Absolute().Top(0).Left(0).Size(width, height).ZIndex(1).TrackScroll(&b.scroll).Children(func() {
			ui.Column(c).MinHeight(height).Justify(ui.End).Padding(96, inset, max(48, height*0.09)).Gap(20).Children(func() {
				ui.Text(c, "Учим русский").Font(russian).FontSize(min(80, width*0.10)).TextColor(theme.Surface)
				ui.Text(c, "跟着《大学俄语》前三册，背单词、词组和语法。").FontSize(18).LineHeight(1.5).TextColor(filmMuted)
				if primary(c, "开始学习").Width(172).Height(heroHeight).Clicked() {
					a.leaveBrand()
				}
			})
			for _, chapter := range [][4]string{
				{"单词", "поезд", "火车，列车", "2588 个单词，都有重音和释义，变格变位可以直接查。"},
				{"词组", "высокоскоростной поезд", "高铁", "按课背常用搭配，俄译汉、汉译俄都能练。"},
				{"语法", "Мы спешили, боясь опоздать на поезд.", "我们很着急，因为担心赶不上火车。", "593 道填空题，每题都讲清楚用的是哪条规则。"},
				{"翻译", "我们走得很快，怕赶不上火车。", "Мы шли очень быстро, боясь опоздать на поезд.", "283 道翻译和连词成句，先自己想，再对答案。"},
				{"课文", "Тогда мы закажем вам билет на высокоскоростной поезд.", "那我们给您订一张高铁票。", "背过的词，回到课文和对话里再读一遍。"},
			} {
				ui.Column(c).MinHeight(height*0.88).Justify(ui.Center).Gap(16).Padding(64, inset).Background(shade).Children(func() {
					ui.Text(c, chapter[0]).FontSize(bodySize).TextColor(filmMuted)
					ui.Text(c, chapter[1]).Font(russian).FontSize(min(48, width*0.072)).LineHeight(1.4).MaxWidth(contentWidth).TextColor(theme.Surface)
					ui.Text(c, chapter[2]).Font(russian).FontSize(20).LineHeight(1.5).TextColor(theme.Surface)
					ui.Text(c, chapter[3]).FontSize(bodySize).LineHeight(1.6).TextColor(filmMuted)
					if chapter[0] == "课文" && filmControl(c, "开始学习 →") {
						a.leaveBrand()
					}
				})
			}
		})
		ui.Row(c).Absolute().ZIndex(2).Top(12).Left(inset).Right(inset).AlignItems(ui.Center).Gap(12).Children(func() {
			if ui.ButtonBase(c).Label("返回").Height(actionHeight).Gap(8).Children(func() {
				ui.Image(c, a.logo).Size(32, 32)
				ui.Text(c, "Yaka").FontSize(18).Bold().TextColor(theme.Surface)
			}).Clicked() {
				a.back()
			}
			ui.Spacer(c)
			if b.movie != nil {
				label := "暂停"
				if b.paused {
					label = "播放"
				}
				if filmControl(c, label) || a.key(c, ui.KeySpace) {
					b.paused = !b.paused
					if b.paused {
						b.movie.Pause()
					} else {
						b.movie.Play()
					}
				}
				if filmControl(c, "重播") {
					a.play(true)
				}
			}
		})
	})
}

// leaveBrand opens the study home. A visitor who landed here can still go back to the film.
func (a *App) leaveBrand() {
	if a.router.CanGoBack() {
		a.router.Replace("/")
	} else {
		a.router.Push("/")
	}
	canonicalURL("/")
}

func filmControl(c *ui.Context, label string) bool {
	return ui.ButtonBase(c).Label(label).Height(actionHeight).Padding(0, 12).Radius(radius).Background(shade).Children(func() { ui.Text(c, label).TextColor(theme.Surface) }).Clicked()
}
