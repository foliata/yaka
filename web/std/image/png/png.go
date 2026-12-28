// Package png stands in for the one of the standard library in the browser build. The
// browser decodes the pictures there (web/launcher.tmpl); what else of MyGo reads or
// writes PNG, as the icons of native menus do, never runs in a page.
package png

import (
	"errors"
	"image"
	"io"
)

var errBrowser = errors.New("png: left to the browser")

type CompressionLevel int

const (
	DefaultCompression CompressionLevel = 0
	NoCompression      CompressionLevel = -1
	BestSpeed          CompressionLevel = -2
	BestCompression    CompressionLevel = -3
)

type Encoder struct{ CompressionLevel CompressionLevel }

func (*Encoder) Encode(io.Writer, image.Image) error { return errBrowser }

func Encode(io.Writer, image.Image) error { return errBrowser }

func Decode(io.Reader) (image.Image, error) { return nil, errBrowser }

func DecodeConfig(io.Reader) (image.Config, error) { return image.Config{}, errBrowser }
