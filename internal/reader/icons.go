package reader

import "github.com/egoist/mygo/ui"

/*
	Kubai Icons 0.33.1

# MIT License

# Copyright (c) 2026 Kubai087 and the Kubai Icons contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
*/
var (
	iconVolume2     = ui.MustParseSVG([]byte(svgVolume2))
	iconArrowLeft   = ui.MustParseSVG([]byte(svgArrowLeft))
	iconArrowRight  = ui.MustParseSVG([]byte(svgArrowRight))
	iconChevronDown = ui.MustParseSVG([]byte(svgChevronDown))
	iconSearch      = ui.MustParseSVG([]byte(svgSearch))
	iconX           = ui.MustParseSVG([]byte(svgX))
	iconCheck       = ui.MustParseSVG([]byte(svgCheck))
)

const svgVolume2 = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" overflow="visible" class="kubai-icon kubai-line kubai-icon-volume-2" aria-hidden="true"><g data-l="all"><g data-l="speaker"><path d="M2 9.723C2 9.508 2 8.613 2.556 8.056C3.113 7.5 4.008 7.5 4.223 7.5L4.223 7.5C4.25 7.5 4.377 7.5 4.484 7.458C4.59 7.416 4.683 7.329 4.702 7.311L5.063 6.974C6.688 5.458 7.436 4.76 8.218 5.099C9 5.439 9 6.462 9 8.685L9 15.315C9 17.538 9 18.561 8.218 18.901C7.436 19.24 6.688 18.542 5.063 17.026L4.702 16.689C4.683 16.671 4.59 16.584 4.484 16.542C4.377 16.5 4.25 16.5 4.223 16.5L4.223 16.5C4.008 16.5 3.113 16.5 2.556 15.944C2 15.387 2 14.492 2 14.277Z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g><g data-l="w1" data-vc="0"><path d="M12.621 9.879A3 3 0 0 1 12.621 14.121" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g><g data-l="w2" data-vc="1"><path d="M15.627 6.873A7.25 7.25 0 0 1 15.627 17.127" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g></g></svg>`

const svgArrowLeft = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" overflow="visible" class="kubai-icon kubai-line kubai-icon-arrow-left" aria-hidden="true"><g data-l="all"><g data-l="arrow"><path d="M20.7 12L4.7 12M12.2 19.5L4.7 12L12.2 4.5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g></g></svg>`

const svgArrowRight = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" overflow="visible" class="kubai-icon kubai-line kubai-icon-arrow-right" aria-hidden="true"><g data-l="all"><g data-l="arrow"><path d="M3.3 12L19.3 12M11.8 4.5L19.3 12L11.8 19.5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g></g></svg>`

const svgChevronDown = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" overflow="visible" class="kubai-icon kubai-line kubai-icon-chevron-down" aria-hidden="true"><g data-l="all"><g data-l="chev"><path d="M4 8L12 16L20 8" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g></g></svg>`

const svgSearch = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" overflow="visible" class="kubai-icon kubai-line kubai-icon-search" aria-hidden="true"><g data-l="all"><g data-l="lens"><path d="M2.5 11A8.5 8.5 0 1 1 19.5 11A8.5 8.5 0 1 1 2.5 11Z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g><g data-l="handle"><path d="M17.01 17.01L21 21" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g></g></svg>`

const svgX = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" overflow="visible" class="kubai-icon kubai-line kubai-icon-x" aria-hidden="true"><g data-l="all"><g data-l="x"><path d="M4 4L20 20M20 4L4 20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g></g></svg>`

const svgCheck = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" overflow="visible" class="kubai-icon kubai-line kubai-icon-check" aria-hidden="true"><g data-l="all"><g data-l="check"><path d="M2.991 11.784L9.316 18.11L20.991 5.29" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g></g></svg>`
