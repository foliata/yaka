package study

import (
	stdmd5 "crypto/md5"
	"os"
	"strings"
	"testing"
)

// Every recording is still found when the browser has only its name.
func TestSounds(t *testing.T) {
	for n := range 200 {
		s := strings.Repeat("ж7", n)[:n]
		if got, want := md5(s), stdmd5.Sum([]byte(s)); got != want {
			t.Fatalf("%d bytes: %x, not %x", n, got, want)
		}
	}
	lib, err := Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	count, whole := 0, 0
	for _, l := range lib.Lessons {
		for _, c := range l.Cards {
			if c.Audio == "" {
				continue
			}
			count++
			short := c
			short.Audio = shortSound(c)
			if strings.HasPrefix(short.Audio, "https:") {
				whole++
			}
			if short.Sound() != c.Audio || c.Sound() != c.Audio {
				t.Fatalf("%s: %q leads to %s, not %s", c.Front, short.Audio, short.Sound(), c.Audio)
			}
		}
	}
	if count < 2000 || whole > 0 {
		t.Errorf("%d recordings, %d with the whole address", count, whole)
	}
	odd := Card{Front: "да", Audio: "https://example.com/a.mp3"}
	if shortSound(odd) != odd.Audio || (&Card{}).Sound() != "" {
		t.Error("an address of another kind must stay")
	}
}
