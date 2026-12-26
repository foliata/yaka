//go:build !js

package main

import (
	"embed"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

//go:embed web/public/icons/film/*.mp4
var films embed.FS

func film(name string) (*ui.VideoPlayer, error) {
	b, err := films.ReadFile("web/public/icons/film/" + name + ".mp4")
	if err != nil {
		return nil, err
	}
	return video.OpenData(b)
}
