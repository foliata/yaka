package study

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"net/url"
	"strings"
)

// The recordings are files of Wikimedia Commons, at addresses that follow from their names.
// The browser build carries the names alone, and "+" for that of the word itself (Split).
const commons = "https://upload.wikimedia.org/wikipedia/commons/transcoded/"

// Sound returns the address of the card's recording, or "".
func (c *Card) Sound() string {
	switch {
	case c.Audio == "" || strings.HasPrefix(c.Audio, "https:"):
		return c.Audio
	case c.Audio == "+":
		return soundAt("Ru-" + Plain(c.Front) + ".ogg")
	}
	return soundAt(c.Audio)
}

func soundAt(name string) string {
	sum := md5(name)
	path := strings.NewReplacer("(", "%28", ")", "%29", "+", "%20").Replace(url.QueryEscape(name))
	return fmt.Sprintf("%s%x/%02x/%s/%s.mp3", commons, sum[0]>>4, sum[0], path, path)
}

// shortSound is what Split keeps of a card's address. One that does not follow stays whole.
func shortSound(c Card) string {
	at := strings.LastIndexByte(c.Audio, '/')
	name, err := url.PathUnescape(strings.TrimSuffix(c.Audio[at+1:], ".mp3"))
	for _, short := range []string{"+", name} {
		if try := (Card{Front: c.Front, Audio: short}); err == nil && try.Sound() == c.Audio {
			return short
		}
	}
	return c.Audio
}

// md5 is what Commons sorts files into folders by. The package of the standard library
// would bring Go's whole FIPS module into the browser.
func md5(s string) (sum [16]byte) {
	turns := [4][4]int{{7, 12, 17, 22}, {5, 9, 14, 20}, {4, 11, 16, 23}, {6, 10, 15, 21}}
	p := append([]byte(s), 0x80)
	for len(p)%64 != 56 {
		p = append(p, 0)
	}
	p = binary.LittleEndian.AppendUint64(p, uint64(len(s))*8)
	h := [4]uint32{0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476}
	for ; len(p) > 0; p = p[64:] {
		a, b, c, d := h[0], h[1], h[2], h[3]
		for i := range 64 {
			var f uint32
			g := i
			switch i / 16 {
			case 0:
				f = b&c | ^b&d
			case 1:
				f, g = d&b|^d&c, 5*i+1
			case 2:
				f, g = b^c^d, 3*i+5
			case 3:
				f, g = c^(b|^d), 7*i
			}
			f += a + uint32(math.Abs(math.Sin(float64(i+1)))*(1<<32)) + binary.LittleEndian.Uint32(p[g%16*4:])
			a, d, c, b = d, c, b, b+bits.RotateLeft32(f, turns[i/16][i%4])
		}
		h[0], h[1], h[2], h[3] = h[0]+a, h[1]+b, h[2]+c, h[3]+d
	}
	for i, v := range h {
		binary.LittleEndian.PutUint32(sum[4*i:], v)
	}
	return sum
}
