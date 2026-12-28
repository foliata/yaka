//go:build !js

package reader

import (
	"strings"
	"testing"

	"github.com/foliata/yaka/internal/study"
)

func TestUsageGovernmentInPhrasePanel(t *testing.T) {
	a, view, click := desk(t, 1440, 900)
	l := a.library.ByPath["/book/3/phrases/10"]
	at := -1
	for i, card := range l.Cards {
		n := study.Normalize(card.Front)
		if strings.Contains(n, "посоветовать") && strings.Contains(n, "блюдо") {
			at = i
			break
		}
	}
	if at < 0 {
		t.Fatal("phrase card with посоветовать / рекомендовать not found")
	}
	a.start(l, at)
	view.Frame()
	click("显示答案", "原文与词形")
	view.Frame()
	want(t, view, "接格：кому что")
	count := 0
	for _, text := range view.Texts() {
		if strings.HasPrefix(text, "接格：") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one government line (noun stays empty), got %d: %q", count, view.Texts())
	}
}
