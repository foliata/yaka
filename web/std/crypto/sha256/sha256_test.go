package sha256

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestSum(t *testing.T) {
	for n := range 300 {
		data := bytes.Repeat([]byte{byte(n), 7, 0xfe}, n)[:n]
		want := sha256.Sum256(data)
		if got := Sum256(data); got != want {
			t.Fatalf("%d bytes: %x, not %x", n, got, want)
		}
		h := New()
		h.Write(data[:n/3])
		h.Sum(nil)
		h.Write(data[n/3:])
		if got := h.Sum(nil); !bytes.Equal(got, want[:]) {
			t.Fatalf("%d bytes in two: %x, not %x", n, got, want)
		}
	}
}
