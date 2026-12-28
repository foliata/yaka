package main

import (
	"io/fs"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/reader"
	"github.com/foliata/yaka/internal/study"
)

func main() {
	data, err := fs.Sub(assets, "data")
	if err != nil {
		log.Fatal(err)
	}
	library, err := study.Load(data)
	if err != nil {
		log.Fatal(err)
	}
	reader.Breathe()
	mygo.App.WhenReady(func() {
		reader.Breathe()
		app, err := reader.New(library, assets)
		if err != nil {
			log.Fatal(err)
		}
		app.Film = film
		app.Window = mygo.NewWindow(mygo.WindowOptions{Title: "Yaka", Width: 980, Height: 760, Content: ui.View(app.View)})
		app.Settle()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
