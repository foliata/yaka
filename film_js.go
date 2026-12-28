package main

import (
	"embed"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

func film(name string) (*ui.VideoPlayer, error) { return video.OpenURL("icons/film/" + name + ".mp4") }

// The browser loads fonts and pictures itself, and the first screen already has.
//
//go:embed data/library.yaka
var assets embed.FS
