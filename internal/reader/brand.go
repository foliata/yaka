package reader

import (
	"io/fs"

	"github.com/egoist/mygo/ui"
)

type cinema struct {
	assets          fs.FS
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
	a.header(c, "关于 Yaka")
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
	ui.Scroll(c).Grow(1).Gap(20).Children(func() {
		h := min(height*0.58, contentWidth*0.6)
		if b.opening {
			h = max(120, height-164)
		}
		if b.movie != nil {
			frame := ui.Video(c, b.movie).FillWidth().Height(h).Fit(ui.Cover).Radius(20)
			if b.opening && frame.Clicked() {
				a.play(false)
			} else if !b.paused && !b.opening {
				if !frame.InView() && b.movie.Playing() {
					b.movie.Pause()
				} else if frame.InView() && !b.movie.Playing() {
					b.movie.Play()
				}
			}
		} else if b.still != nil {
			ui.Image(c, b.still).FillWidth().Height(h).Fit(ui.Cover).Radius(20)
		}
		if b.movie != nil {
			ui.Row(c).Gap(16).Children(func() {
				if !b.paused {
					if quiet(c, "暂停").Clicked() {
						b.paused = true
						b.movie.Pause()
					}
				} else if quiet(c, "播放").Clicked() {
					b.paused = false
					b.movie.Play()
				}
				if b.opening {
					if quiet(c, "跳过").Clicked() {
						a.play(false)
					}
				} else if quiet(c, "重播").Clicked() {
					a.play(true)
				}
			})
		}
		if b.opening {
			return
		}
		ui.Text(c, "Учим русский").Font(russian).FontSize(36)
		ui.Text(c, "跟着《大学俄语》前三册，背单词、词组和语法。").FontSize(18)
		for _, chapter := range [][3]string{{"单词", "поезд", "火车，列车"},
			{"词组", "высокоскоростной поезд", "高铁"},
			{"语法", "Мы спешили, боясь опоздать на поезд.", "我们很着急，因为担心赶不上火车。"},
			{"翻译", "Мы шли очень быстро, боясь опоздать на поезд.", "我们走得很快，怕赶不上火车。"},
			{"课文", "Тогда мы закажем вам билет на высокоскоростной поезд.", "那我们给您订一张高铁票。"}} {
			ui.Column(c).Gap(12).Padding(24, 0).Children(func() {
				ui.Text(c, chapter[0]).TextColor(theme.TextMuted)
				ui.Text(c, chapter[1]).Font(russian).FontSize(28).LineHeight(1.4)
				ui.Text(c, chapter[2]).FontSize(18)
			})
		}
	})
	if !b.opening && primary(c, "开始学习").Clicked() {
		a.router.Push("/")
	}
}
