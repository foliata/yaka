package reader

import "github.com/egoist/mygo/ui"

const (
	gutter       = 16
	radius       = 12
	actionHeight = 44
	contentWidth = 880
	russian      = "Literata RU"
)

var theme = func() *ui.Theme {
	t := ui.LightTheme().WithAccent(ui.Hex("#c52b21"))
	t.Surface = ui.Hex("#ffffff")
	t.Text = ui.Hex("#201d1c")
	t.TextMuted = ui.Hex("#696666")
	return t
}()
var canvas = ui.Hex("#f6f4f1")
