package xml

import (
	"encoding/xml"
	"io"
	"os"
	"reflect"
	"regexp"
	"testing"

	"strings"
)

// Icons read the same as with the standard library.
func TestIcons(t *testing.T) {
	src, err := os.ReadFile("../../../../internal/reader/icons.go")
	if err != nil {
		t.Fatal(err)
	}
	icons := regexp.MustCompile("`<svg[^`]*`").FindAllString(string(src), -1)
	if len(icons) < 7 {
		t.Fatal(len(icons))
	}
	for _, icon := range append(icons, "`<svg a='1' b = \"x y\" ><g/> t <a:b c:d=\"e\"></a:b >\n</svg>`") {
		icon = strings.Trim(icon, "`")
		d, std := NewDecoder(strings.NewReader(icon)), xml.NewDecoder(strings.NewReader(icon))
		for {
			got, err := d.Token()
			want, stdErr := std.RawToken()
			if err != stdErr {
				t.Fatal(icon, err, stdErr)
			}
			if err == io.EOF {
				break
			}
			switch w := want.(type) {
			case xml.StartElement:
				g := got.(StartElement)
				if Name(w.Name) != g.Name || len(w.Attr) != len(g.Attr) {
					t.Fatal(got, want)
				}
				for i, a := range w.Attr {
					if (Attr{Name(a.Name), a.Value}) != g.Attr[i] {
						t.Fatal(got, want)
					}
				}
			case xml.EndElement:
				if got != (EndElement{Name(w.Name)}) {
					t.Fatal(got, want)
				}
			case xml.CharData:
				if !reflect.DeepEqual(got, CharData(w)) {
					t.Fatalf("%q %q", got, want)
				}
			}
		}
	}
	for _, bad := range []string{"<!-- x -->", "<?xml?>", "<a b>", "<a b=c>", "<a b=\"&amp;\"/>", "<a", "a &lt;", "</a", "<a b=\"c"} {
		d := NewDecoder(strings.NewReader(bad))
		for i := 0; ; i++ {
			if _, err := d.Token(); err == errXML {
				break
			} else if err != nil || i > 5 {
				t.Fatalf("%q: %v", bad, err)
			}
		}
	}
}
