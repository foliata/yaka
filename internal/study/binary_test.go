package study

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestBinaryRoundTripAndSearchParity(t *testing.T) {
	lib, err := Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	lib.EnsureIndex()
	blob, err := lib.EncodeBinary()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("library.yaka size = %d bytes (%.2f MB)", len(blob), float64(len(blob))/(1024*1024))

	decoded, err := DecodeBinary(blob)
	if err != nil {
		t.Fatal(err)
	}
	decoded.EnsureIndex()
	if decoded.Current != lib.Current || len(decoded.Versions) != len(lib.Versions) {
		t.Fatalf("versions mismatch: %q (%d) vs %q (%d)", decoded.Current, len(decoded.Versions), lib.Current, len(lib.Versions))
	}
	if len(decoded.Lessons) != len(lib.Lessons) {
		t.Fatalf("lessons mismatch: %d vs %d", len(decoded.Lessons), len(lib.Lessons))
	}
	for i := range lib.Lessons {
		a, b := lib.Lessons[i], decoded.Lessons[i]
		if a.Path != b.Path || a.Title != b.Title || a.Topic != b.Topic || a.Module != b.Module || a.DeckID != b.DeckID || a.Book != b.Book {
			t.Fatalf("lesson %d metadata mismatch: %+v vs %+v", i, a, b)
		}
		if len(a.Cards) != len(b.Cards) {
			t.Fatalf("lesson %s card count: %d vs %d", a.Path, len(b.Cards), len(a.Cards))
		}
		for j := range a.Cards {
			if !reflect.DeepEqual(a.Cards[j], b.Cards[j]) {
				t.Fatalf("card %s[%d] (%s) mismatch", a.Path, j, a.Cards[j].ID)
			}
		}
	}
	if len(decoded.Lemmas) != len(lib.Lemmas) || len(decoded.Usage) != len(lib.Usage) || len(decoded.Glosses) != len(lib.Glosses) {
		t.Fatalf("maps size mismatch")
	}
	if got := decoded.Usage["называемый"]; len(got) == 0 || got[0].Pos != "PRTF" {
		t.Fatalf("participle usage lost in binary: %+v", got)
	}
	for form, wantGov := range map[string]string{"посоветовать": "кому что"} {
		got := decoded.Usage[form]
		if len(got) == 0 || got[0].Gov != wantGov {
			t.Fatalf("usage government for %s lost in binary: %+v", form, got)
		}
	}
	if got := decoded.Usage["называемый"]; len(got) == 0 || !strings.HasPrefix(got[0].Gov, "кого-что") {
		t.Fatalf("participle government lost in binary: %+v", got)
	}
	if got := decoded.Usage["блюдо"]; len(got) > 0 && got[0].Gov != "" {
		t.Fatalf("noun should not expose government: %+v", got)
	}

	// Verify 100% exact search parity between inverted index and linear scan across Russian, Chinese, lemma-inflected, and single-char queries.
	queries := []string{"работать", "шёл", "любить", "москва", "время", "друг", "город", "университет", "длинная", "生活", "学习", "朋友", "至今", "长发", "а", "人"}
	for _, module := range []string{"", "words", "phrases", "texts", "grammar"} {
		for _, q := range queries {
			nq := Normalize(q)
			want := lib.searchLinear(module, false, nq)
			got := decoded.Search(module, false, nq)
			if len(want) != len(got) {
				t.Fatalf("Search(%q, %q): got %d hits, want %d", module, q, len(got), len(want))
			}
			for i := range want {
				if want[i].Lesson.Path != got[i].Lesson.Path || want[i].Index != got[i].Index {
					t.Fatalf("Search(%q, %q) hit %d mismatch: got %s[%d], want %s[%d]",
						module, q, i, got[i].Lesson.Path, got[i].Index, want[i].Lesson.Path, want[i].Index)
				}
			}
		}
	}
}

func TestDecodeBinaryRejectsCorruptInput(t *testing.T) {
	raw, err := os.ReadFile("../../data/library.yaka")
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, blob []byte) {
		t.Helper()
		defer func() {
			if rec := recover(); rec != nil {
				t.Fatalf("%s: DecodeBinary panicked: %v", name, rec)
			}
		}()
		lib, _ := DecodeBinary(blob)
		if lib != nil {
			lib.EnsureIndex()
			_ = lib.Search("", false, "мама")
		}
	}
	// Header prefix truncations and header byte flips.
	for i := 0; i <= 24 && i < len(raw); i++ {
		check("trunc-header", raw[:i])
	}
	for i := 0; i < 24; i++ {
		b := append([]byte(nil), raw...)
		b[i] ^= 0xff
		check("flip-header", b)
	}
	// Truncations deep in core and aux blocks.
	for _, frac := range []float64{0.1, 0.25, 0.5, 0.75, 0.9, 0.99} {
		n := int(float64(len(raw)) * frac)
		check("trunc-body", raw[:n])
	}
	// Corrupting bytes inside the payload must return an error or a usable
	// library, never panic.
	for _, off := range []int{28, 32, 40, 64, 128, 512, 4096, 65536, len(raw) / 2, len(raw) - 2} {
		if off >= len(raw) {
			continue
		}
		b := append([]byte(nil), raw...)
		b[off] ^= 0xff
		check("flip-payload", b)
	}
	// All-0xff payload after a valid header exercises count/allocation guards.
	b := append([]byte(nil), raw...)
	for i := 28; i < len(b); i++ {
		b[i] = 0xff
	}
	check("all-ff-payload", b)
	check("empty", nil)
	check("magic-only", []byte(binaryMagic))
	check("random", []byte("not a yaka snapshot at all, definitely not one"))
}

func BenchmarkLoadBinary(b *testing.B) {
	raw, err := os.ReadFile("../../data/library.yaka")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		lib, err := DecodeBinary(raw)
		if err != nil || len(lib.Lessons) == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearchIndexed(b *testing.B) {
	lib, err := Load(os.DirFS("../../data"))
	if err != nil {
		b.Fatal(err)
	}
	lib.EnsureIndex()
	queries := []string{"работать", "любить", "москва", "время", "друг", "город", "университет", "семья", "книга", "生活", "学习", "朋友"}
	b.ResetTimer()
	for b.Loop() {
		hits := 0
		for _, q := range queries {
			hits += len(lib.Search("", false, Normalize(q)))
		}
		if hits == 0 {
			b.Fatal("no hits")
		}
	}
}
