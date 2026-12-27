//go:build !js

package main

import (
	"embed"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

//go:embed data/library.yaka web/public/icons/film/table-*.webp
//go:embed web/public/icons/icon-192.png web/public/icons/scenes/*.webp data/fonts/literata-cyrillic.ttf
var assets embed.FS

//go:embed web/public/icons/film/*.mp4
var films embed.FS

func film(name string) (*ui.VideoPlayer, error) {
	b, err := films.ReadFile("web/public/icons/film/" + name + ".mp4")
	if err != nil {
		return nil, err
	}
	return video.OpenData(b)
}
