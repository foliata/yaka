package reader

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

func TestScans(t *testing.T) {
	brackets := regexp.MustCompile("^(.*?)（([^）]*)）$")
	pdf := regexp.MustCompile("^sources/[a-zA-Z0-9_-]+[.]pdf$")
	r := rand.New(rand.NewPCG(1, 2))
	text := func(parts ...string) string {
		var b strings.Builder
		for range r.IntN(9) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		return b.String()
	}
	for range 50000 {
		s := text("（", "）", "вин. п.", "а", "中")
		core, tail, ok := bracketed(s)
		if m := brackets.FindStringSubmatch(s); ok != (m != nil) || ok && (core != m[1] || tail != m[2]) {
			t.Fatalf("bracketed(%q) = %q, %q, %v, not %q", s, core, tail, ok, m)
		}
		s = text("sources/", "a", "Z", "9", "_", "-", ".", "/", ".pdf", "й", "\n")
		if ownPDF(s) != pdf.MatchString(s) {
			t.Fatalf("ownPDF(%q) = %v", s, ownPDF(s))
		}
	}
	for body, want := range map[string]string{
		`window.RU_ZH_VERSIONS = {"current": "2026.12.28", "versions": []};`: "2026.12.28",
		"{\n  \"current\"\n : \"2.20.1\"}":                                   "2.20.1",
		`{"current": "<b>"}`:                                                 "",
		`{"current": 3}`:                                                     "",
		`<!doctype html>`:                                                    "",
		`{"current": "`:                                                      "",
	} {
		if got := currentVersion(body); got != want {
			t.Errorf("currentVersion(%q) = %q, not %q", body, got, want)
		}
	}
}
