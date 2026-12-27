//go:build !js

package reader

import "testing"

// The phrase panel keeps the source and the lemmas on one page and names the
// aspect of the verb itself, not only of its partner.
func TestPhrasePanelMergesSourceAndLemmas(t *testing.T) {
	a, view, click := desk(t, 1440, 900)
	l := a.library.ByPath["/book/3/phrases/10"]
	at := -1
	for i, card := range l.Cards {
		if card.Back == "下订单" {
			at = i
			break
		}
	}
	if at < 0 {
		t.Fatal("no card for сделать заказ")
	}
	a.start(l, at)
	view.Frame()
	click("显示答案", "原文与词形")
	view.Frame()

	count := func(s string) int {
		n := 0
		for _, text := range view.Texts() {
			if text == s {
				n++
			}
		}
		return n
	}
	// Each tab shows its label and the text inside it, so a tab counts twice.
	if count("原文与词形") != 2 || count("本课词组") != 2 {
		t.Fatalf("phrase panel must have two tabs: %q", view.Texts())
	}
	if count("原文出处") != 1 || count("词形原型") != 1 {
		t.Fatalf("old tabs must be gone; the two words are section headings: %q", view.Texts())
	}
	want(t, view, "原文出处", "词形原型", "动词 · 完成体", "未完成体", "де́лать")

	at = -1
	for i, card := range l.Cards {
		if card.Back == "给机体提供能量" {
			at = i
			break
		}
	}
	if at < 0 {
		t.Fatal("no card for обеспечивать")
	}
	a.start(l, at)
	view.Frame()
	click("显示答案", "原文与词形")
	view.Frame()
	want(t, view, "原文出处", "词形原型", "动词 · 未完成体", "完成体", "обеспе́чить")
}
