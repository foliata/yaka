//go:build js

package text

import (
	"strings"
	"unsafe"
)

// MyGo 0.11.1 asks the browser about text one property at a time, a dozen calls for a
// letter it has not drawn yet. cmd/site adds this file to it for the browser build:
// web/pen.js answers for a whole word, or a whole glyph, in one.

//go:wasmimport yaka font
func penFont(css string) int32

//go:wasmimport yaka pens
//go:noescape
func penWord(font, noKern int32, word string, ends *int32, count int32, out *float32)

//go:wasmimport yaka glyph
//go:noescape
func penGlyph(font int32, text string, scale, dx float32, gray int32, box *int32, out *byte, room int32) int32

// pen returns the number web/pen.js knows f by.
func (e *canvasEngine) pen(f *Font) int32 {
	d := f.data.(*canvasFont)
	if d.pen == 0 {
		d.pen = penFont(e.sized(f, f.Size))
	}
	return d.pen
}

// pens returns where the clusters of a word start and where it ends, as
// clusterEngine.measureClusters works them out.
func (e *canvasEngine) pens(f *Font, text []rune, bounds []int, noKern bool) []float32 {
	out := make([]float32, len(bounds))
	flag := int32(0)
	if noKern {
		flag = 1
	}
	if len(text) == 1 && text[0] >= 0x4E00 && text[0] <= 0x9FFF {
		// Chinese characters are all as wide as each other.
		d := f.data.(*canvasFont)
		if d.han == 0 {
			end := int32(1)
			penWord(e.pen(f), flag, "永", &end, 1, &out[0])
			d.han = out[1]
		}
		out[1] = d.han
		return out
	}
	// JavaScript counts a string in UTF-16.
	ends := make([]int32, len(bounds)-1)
	units, k := int32(0), 0
	for i, r := range text {
		units++
		if r > 0xFFFF {
			units++
		}
		if k < len(ends) && i+1 == bounds[k+1] {
			ends[k] = units
			k++
		}
	}
	penWord(e.pen(f), flag, string(text), &ends[0], int32(len(ends)), &out[0])
	return out
}

// glyph draws a glyph's text in the gray of its shade and keeps its coverage: gray, or
// color for color fonts (emoji).
func (e *canvasEngine) glyph(f *Font, id uint32, scale, dx float32, shade Shade, _ bool) bitmap {
	// The texts of the glyphs of f's time: the engine's may be newer.
	texts := f.data.(*canvasFont).glyphs.texts
	if int(id) >= len(texts) || id == 0 || strings.TrimSpace(texts[id]) == "" {
		return bitmap{}
	}
	gray := shadeGray[0]
	if int(shade) < len(shadeGray) {
		gray = shadeGray[shade]
	}
	if e.image == nil {
		e.image = make([]byte, 1<<14)
	}
	var box [4]int32 // left, top, width, height
	size := 0
	for {
		size = int(penGlyph(e.pen(f), texts[id], scale, dx, int32(gray), &box[0], unsafe.SliceData(e.image), int32(len(e.image))))
		if size <= len(e.image) {
			break
		}
		e.image = make([]byte, size)
	}
	if size == 0 {
		return bitmap{}
	}
	bm := bitmap{left: int(box[0]), top: int(box[1]), w: int(box[2]), h: int(box[3])}
	bm.color = size != bm.w*bm.h
	bm.pix = append([]byte(nil), e.image[:size]...)
	return bm
}
