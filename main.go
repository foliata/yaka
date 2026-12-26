package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/reader"
	"github.com/foliata/yaka/internal/study"
)

//go:embed data/words-*.js data/word-forms.js data/grammar-*.js data/translations-*.js data/texts-*.js data/extra-texts.js data/sources.js data/*lesson*.js data/deck.js
//go:embed web/public/icons/icon-192.png web/public/icons/scenes/*.webp data/fonts/literata-cyrillic.ttf
var assets embed.FS

func main() {
	data, err := fs.Sub(assets, "data")
	if err != nil {
		log.Fatal(err)
	}
	library, err := study.Load(data)
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		app, err := reader.New(library, assets)
		if err != nil {
			log.Fatal(err)
		}
		mygo.NewWindow(mygo.WindowOptions{Title: "Yaka", Width: 980, Height: 760, Content: ui.View(app.View)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
