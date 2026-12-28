// Package xml stands in for the one of the standard library in the browser build, where
// MyGo reads nothing with it but the app's own icons: elements and attributes, without
// entities, comments or a doctype. Anything else is an error.
package xml

import (
	"errors"
	"io"
	"strings"
)

type (
	Token any
	Name  struct{ Space, Local string }
	Attr  struct {
		Name  Name
		Value string
	}
	StartElement struct {
		Name Name
		Attr []Attr
	}
	EndElement struct{ Name Name }
	CharData   []byte
)

type Decoder struct {
	Strict        bool
	CharsetReader func(charset string, input io.Reader) (io.Reader, error)

	r     io.Reader
	s     string
	begun bool
	ended *EndElement // of an element that closed itself
}

func NewDecoder(r io.Reader) *Decoder { return &Decoder{r: r} }

var errXML = errors.New("xml: more than an icon has")

func name(s string) Name {
	if space, local, ok := strings.Cut(s, ":"); ok {
		return Name{space, local}
	}
	return Name{Local: s}
}

const spaces = " \t\r\n"

func (d *Decoder) Token() (Token, error) {
	if !d.begun {
		b, err := io.ReadAll(d.r)
		if err != nil {
			return nil, err
		}
		d.s, d.begun = string(b), true
	}
	if end := d.ended; end != nil {
		d.ended = nil
		return *end, nil
	}
	if d.s == "" {
		return nil, io.EOF
	}
	if d.s[0] != '<' {
		text, rest, open := strings.Cut(d.s, "<")
		if strings.Contains(text, "&") {
			return nil, errXML
		}
		if d.s = ""; open {
			d.s = "<" + rest
		}
		return CharData(text), nil
	}
	if after, ok := strings.CutPrefix(d.s, "</"); ok {
		tag, rest, ok := strings.Cut(after, ">")
		if !ok {
			return nil, errXML
		}
		d.s = rest
		return EndElement{name(strings.TrimRight(tag, spaces))}, nil
	}
	s := d.s[1:]
	n := strings.IndexAny(s, spaces+"/>")
	if n <= 0 || s[0] == '!' || s[0] == '?' {
		return nil, errXML
	}
	el := StartElement{Name: name(s[:n])}
	for s = s[n:]; ; {
		s = strings.TrimLeft(s, spaces)
		if rest, ok := strings.CutPrefix(s, "/>"); ok {
			d.s, d.ended = rest, &EndElement{el.Name}
			return el, nil
		}
		if rest, ok := strings.CutPrefix(s, ">"); ok {
			d.s = rest
			return el, nil
		}
		key, rest, ok := strings.Cut(s, "=")
		if key = strings.TrimRight(key, spaces); !ok || key == "" || strings.ContainsAny(key, spaces+"<>/\"'") {
			return nil, errXML
		}
		rest = strings.TrimLeft(rest, spaces)
		if rest == "" || rest[0] != '"' && rest[0] != '\'' {
			return nil, errXML
		}
		value, rest, ok := strings.Cut(rest[1:], rest[:1])
		if !ok || strings.ContainsAny(value, "&<") {
			return nil, errXML
		}
		el.Attr = append(el.Attr, Attr{name(key), value})
		s = rest
	}
}
