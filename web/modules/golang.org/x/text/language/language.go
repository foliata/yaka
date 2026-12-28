// Package language stands in for the one of golang.org/x/text in the browser build, which
// carries tables for every language there is. The app speaks Chinese; MyGo only matches
// the browser's languages against its own English and asks which way they are written.
package language

import (
	"errors"
	"strings"
)

type Confidence int

const (
	No Confidence = iota
	Low
	High
	Exact
)

type (
	Base   struct{ code string }
	Script struct{ code string }
	Region struct{ code string }
	Tag    struct {
		base   Base
		script Script
		region Region
	}
)

var (
	Und     Tag
	English = Tag{base: Base{"en"}}
	errTag  = errors.New("language: not a tag")
)

func (b Base) String() string   { return or(b.code, "und") }
func (s Script) String() string { return or(s.code, "Zzzz") }
func (r Region) String() string { return or(r.code, "ZZ") }

func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

func letters(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !(r >= 'a' && r <= 'z') })
}

func Parse(s string) (Tag, error) {
	parts := strings.Split(strings.ToLower(s), "-")
	if n := len(parts[0]); n < 2 || n > 3 || !letters(parts[0]) {
		return Und, errTag
	}
	t := Tag{base: Base{parts[0]}}
	if t.base.code == "und" {
		t.base.code = ""
	}
	for _, p := range parts[1:] {
		switch {
		case len(p) == 4 && letters(p) && t.script.code == "" && t.region.code == "":
			t.script.code = strings.ToUpper(p[:1]) + p[1:]
		case (len(p) == 2 && letters(p) || len(p) == 3 && strings.Trim(p, "0123456789") == "") && t.region.code == "":
			t.region.code = strings.ToUpper(p)
		default: // variants and extensions change nothing here
			return t, nil
		}
	}
	return t, nil
}

func Make(s string) Tag {
	t, _ := Parse(s)
	return t
}

func ParseScript(s string) (Script, error) {
	if len(s) != 4 || !letters(strings.ToLower(s)) {
		return Script{}, errTag
	}
	return Script{strings.ToUpper(s[:1]) + strings.ToLower(s[1:])}, nil
}

func Compose(parts ...any) (t Tag, err error) {
	for _, p := range parts {
		switch p := p.(type) {
		case Tag:
			t = p
		case Base:
			t.base = p
		case Script:
			t.script = p
		case Region:
			t.region = p
		default:
			return Und, errTag
		}
	}
	return t, nil
}

func (t Tag) String() string {
	s := t.base.String()
	if t.script.code != "" {
		s += "-" + t.script.code
	}
	if t.region.code != "" {
		s += "-" + t.region.code
	}
	return s
}

func (t Tag) Base() (Base, Confidence) {
	if t.base.code == "" {
		return t.base, No
	}
	return t.base, Exact
}

// scripts are those of languages not written in Latin letters, of the ones a browser
// here is likely to be in.
var scripts = map[string]string{
	"zh": "Hans", "ja": "Jpan", "ko": "Kore", "ru": "Cyrl", "uk": "Cyrl", "be": "Cyrl", "bg": "Cyrl", "kk": "Cyrl", "mn": "Cyrl", "sr": "Cyrl",
	"ar": "Arab", "fa": "Arab", "ur": "Arab", "ug": "Arab", "he": "Hebr", "yi": "Hebr", "el": "Grek", "th": "Thai", "hi": "Deva", "bo": "Tibt",
}

func (t Tag) Script() (Script, Confidence) {
	switch {
	case t.script.code != "":
		return t.script, Exact
	case t.base.code == "":
		return t.script, No
	case t.base.code == "zh" && (t.region.code == "TW" || t.region.code == "HK" || t.region.code == "MO"):
		return Script{"Hant"}, High
	}
	return Script{or(scripts[t.base.code], "Latn")}, High
}

func (t Tag) Region() (Region, Confidence) {
	if t.region.code == "" {
		return t.region, No
	}
	return t.region, Exact
}

type Matcher interface {
	Match(want ...Tag) (tag Tag, index int, c Confidence)
}

type matcher []Tag

func NewMatcher(have []Tag) Matcher { return matcher(have) }

func (m matcher) Match(want ...Tag) (Tag, int, Confidence) {
	for _, w := range want {
		near := -1
		for i, t := range m {
			if t == w {
				return t, i, Exact
			}
			a, _ := t.Script()
			b, _ := w.Script()
			if near < 0 && t.base == w.base && a == b {
				near = i
			}
		}
		if near >= 0 {
			return m[near], near, High
		}
	}
	return m[0], 0, No
}

// Extension is there for MyGo's calendars, which the browser build leaves out.
type Extension struct{}

func (Extension) String() string { return "" }

func (t Tag) Extension(byte) (Extension, bool) { return Extension{}, false }
