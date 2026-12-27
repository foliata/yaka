package reader

import "github.com/egoist/mygo/ui"

const (
	gutter       = 16
	radius       = 12
	actionHeight = 44
	contentWidth = 720
	cardWidth    = 860
	railWidth    = 280
	railMin      = 208
	railEdge     = 16
	railGap      = 24
	railSlide    = 96
	gripArea     = 88
	desktopWidth = cardWidth + 2*(railWidth+railGap+railEdge) // room for both rails without moving the card
	desktopMin   = 960
	headerHeight = 60
	pageInset    = 20
	panelRadius  = 20
	actionWidth  = 560
	bodySize     = 16
	mutedSize    = 14
	captionSize  = 12
	titleSize    = 24
	rowHeight    = 56
	heroHeight   = 52
	russian      = "Literata RU"
)

var theme = func() *ui.Theme {
	t := ui.LightTheme().WithAccent(ui.Hex("#c52b21"))
	t.Surface = ui.Hex("#ffffff")
	t.Text = ui.Hex("#302926")
	t.TextMuted = ui.Hex("#696666")
	return t
}()

// Focus mode leaves the card alone on a dark page.
var focusTheme = func() *ui.Theme {
	t := ui.DarkTheme().WithAccent(ui.Hex("#d9483b"))
	t.Background = ui.Hex("#161412")
	t.Surface = ui.Hex("#161412")
	t.Text = ui.Hex("#f4f0ea")
	t.TextMuted = ui.Hex("#a49d95")
	t.AccentText = ui.Hex("#ffffff")
	return t
}()
var canvas = ui.Hex("#f6f4f1")

var (
	filmDark    = ui.Hex("#121010")
	filmMuted   = ui.Hex("#e6dfd4")
	filmShadow  = ui.RGBA(18, 16, 16, 0.86)
	filmClear   = ui.RGBA(18, 16, 16, 0.12)
	fill        = ui.Hex("#f5f3f2")
	stressColor = ui.Hex("#e93121")
	shade       = ui.RGBA(0, 0, 0, 0.26)
	trackOff    = ui.Hex("#c9c4be")
	railGrip    = ui.Hex("#dcd8d3")
	focusFill   = ui.RGBA(255, 255, 255, 0.09)
	focusStress = ui.Hex("#ff8276")
	mark        = ui.Hex("#fff1d6")
)
