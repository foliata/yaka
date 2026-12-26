package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

func film(name string) (*ui.VideoPlayer, error) { return video.OpenURL("icons/film/" + name + ".mp4") }
