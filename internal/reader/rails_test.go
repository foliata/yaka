//go:build !js

package reader

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

const settled = 900 * time.Millisecond

func sees(t *testing.T, view *ui.Tester, left, right bool) {
	t.Helper()
	if view.HasText("课次") != left || view.HasText("本课词组") != right {
		t.Fatalf("want rails %v %v in %q", left, right, view.Texts())
	}
}

func TestRailsTourPlaysOnce(t *testing.T) {
	a, view, _ := desk(t, 1500, 866)
	a.SeenRails = false
	l := a.library.ByPath["/book/3/phrases/6"]
	a.start(l, 0)
	view.Frame()
	sees(t, view, false, false)
	want(t, view, "左侧", "两侧", "右侧")
	for _, step := range []struct {
		wait        time.Duration
		left, right bool
	}{{2000, true, false}, {900, true, true}, {1500, false, false}, {1200, true, true}} {
		view.Advance(step.wait * time.Millisecond)
		sees(t, view, step.left, step.right)
	}
	view.Advance(tourEnd)
	sees(t, view, true, true)
	if view.HasText("两侧") || !a.SeenRails {
		t.Fatal("the tour must end", view.Texts())
	}
	a.back()
	view.Frame()
	a.start(l, 0)
	view.Frame()
	sees(t, view, true, true)
	if view.HasText("两侧") {
		t.Fatal("the tour must not play again")
	}
}

func TestRailsTourGivesWay(t *testing.T) {
	for name, act := range map[string]func(*ui.Tester){
		"answer": func(v *ui.Tester) { v.Key(0, ui.KeySpace) },
		"page":   func(v *ui.Tester) { v.Key(0, ui.KeyRight) },
	} {
		a, view, _ := desk(t, 1500, 866)
		a.SeenRails = false
		a.start(a.library.ByPath["/book/3/phrases/6"], 0)
		view.Frame()
		view.Advance(600 * time.Millisecond)
		act(view)
		view.Advance(settled)
		if a.rails.touring || view.HasText("两侧") {
			t.Fatal(name, view.Texts())
		}
		sees(t, view, true, true)
	}
	// A key pressed on the way acts on what shows, and stays.
	a, view, _ := desk(t, 1500, 866)
	a.SeenRails = false
	a.start(a.library.ByPath["/book/3/phrases/6"], 0)
	view.Frame()
	view.Advance(600 * time.Millisecond)
	view.Key(0, ui.KeyBracketRight)
	view.Advance(tourEnd)
	sees(t, view, false, true)
	if !a.Prefs.HideLeft || a.Prefs.HideRight {
		t.Fatal(*a.Prefs)
	}
}

func TestRailsKeys(t *testing.T) {
	a, view, click := desk(t, 1500, 866)
	a.start(a.library.ByPath["/book/3/phrases/6"], 0)
	view.Frame()
	sees(t, view, true, true)
	for _, step := range []struct {
		key         ui.Key
		left, right bool
	}{
		{ui.KeyBracketLeft, false, true}, {ui.KeyBracketRight, false, false}, {ui.KeyBackslash, true, true},
		{ui.KeyBracketRight, true, false}, {ui.KeyBackslash, false, false},
	} {
		view.Key(0, step.key)
		view.Advance(settled)
		sees(t, view, step.left, step.right)
	}
	want(t, view, "第 6 课 · 居住") // the bar names the lesson instead
	b, err := New(a.base, os.DirFS("../.."))
	if err != nil || !b.Prefs.HideLeft || !b.Prefs.HideRight {
		t.Fatal("the choice must last", err)
	}
	click("左侧导航")
	view.Advance(settled)
	sees(t, view, true, false)
	click("更多", "两侧导航")
	view.Key(0, ui.KeyEscape)
	view.Advance(settled)
	sees(t, view, false, false)
}

func tabsRunLeftToRight(t *testing.T, view *ui.Tester, labels ...string) {
	t.Helper()
	last := float32(-1)
	for _, label := range labels {
		r, ok := view.Find(label)
		if !ok {
			t.Fatalf("missing tab %q in %q", label, view.Texts())
		}
		if r.X <= last {
			t.Fatalf("tab %q is not to the right of the previous tab in %q", label, view.Texts())
		}
		last = r.X
	}
}

func showsExact(view *ui.Tester, text string) bool {
	return slices.Contains(view.Texts(), text)
}

// A phrase opens on what there is to know about it. Its lesson list remains
// one tap away, and both tabs live in the same order as on a narrow window.
func TestPhraseRailLeadsWithReference(t *testing.T) {
	a, view, click := desk(t, 1500, 866)
	l := a.library.ByPath["/book/3/phrases/1"]
	card := l.Cards[0]
	other := ""
	for _, c := range l.Cards[1:] {
		if c.Front != card.Front {
			other = c.Front
			break
		}
	}
	if other == "" {
		t.Fatal("need another phrase to tell the lesson list apart")
	}
	a.start(l, 0)
	view.Frame()
	tabsRunLeftToRight(t, view, "原文与词形", "本课词组")
	if view.HasText("原文出处") {
		t.Fatal("the reference must wait for the answer")
	}
	click("显示答案")
	view.Frame()
	want(t, view, "原文出处", "词形原型")
	if showsExact(view, other) {
		t.Fatal("the reference rail must not also show the lesson list", view.Texts())
	}

	click("本课词组")
	view.Frame()
	if a.Prefs.Rail != "本课词组" || view.HasText("原文出处") {
		t.Fatalf("chose %q, texts %q", a.Prefs.Rail, view.Texts())
	}
	if !showsExact(view, other) {
		t.Fatalf("missing lesson card %q in %q", other, view.Texts())
	}

	click("原文与词形")
	view.Frame()
	if a.Prefs.Rail != "原文与词形" || showsExact(view, other) {
		t.Fatalf("chose %q, texts %q", a.Prefs.Rail, view.Texts())
	}
	want(t, view, "原文出处", "词形原型")
}

func TestNarrowPhraseReferencesKeepTabOrder(t *testing.T) {
	a, view, click := desk(t, 800, 900)
	l := a.library.ByPath["/book/3/phrases/1"]
	card := l.Cards[0]
	other := ""
	for _, c := range l.Cards[1:] {
		if c.Front != card.Front {
			other = c.Front
			break
		}
	}
	if other == "" {
		t.Fatal("need another phrase to tell the lesson list apart")
	}
	a.start(l, 0)
	view.Frame()
	click("显示答案")
	view.Frame()
	tabsRunLeftToRight(t, view, "原文与词形", "本课词组")
	want(t, view, "原文出处", "词形原型")
	if showsExact(view, other) {
		t.Fatal("the reference must not also show the lesson list", view.Texts())
	}

	click("本课词组")
	view.Frame()
	if view.HasText("原文出处") {
		t.Fatal("the lesson list replaced the reference", view.Texts())
	}
	if !showsExact(view, other) {
		t.Fatalf("missing lesson card %q in %q", other, view.Texts())
	}

	click("原文与词形")
	view.Frame()
	tabsRunLeftToRight(t, view, "原文与词形", "本课词组")
	want(t, view, "原文出处", "词形原型")
}

// A rail called back halfway turns round where it is, and the card keeps its place.
func TestRailsTurnRoundHalfway(t *testing.T) {
	for _, width := range []int{1500, 1200, 980} {
		a, view, _ := desk(t, width, 866)
		a.start(a.library.ByPath["/book/3/phrases/6"], 0)
		view.Frame()
		rest, _ := view.Find("课次")
		// Away, the rail is as far out as it slides, with the room the card takes back.
		w := min(float32(width), desktopWidth) - 2*railEdge
		full := min(railWidth, max(railMin, float32(width)*0.2)) + railGap
		away := rest.X - railSlide - (full - max(railGap, min(full, (w-cardWidth)/2)))
		at := func() float32 {
			if r, ok := view.Find("课次"); ok {
				return r.X
			}
			return away
		}
		card, _ := view.Find("显示答案")
		last := at()
		for i := range 90 {
			if i%7 == 0 && i < 50 {
				view.Key(0, ui.KeyBracketLeft)
			}
			view.Advance(16 * time.Millisecond)
			x := at()
			if max(x-last, last-x) > 40 {
				t.Fatalf("at %d the rail jumped from %v to %v in frame %d", width, last, x, i)
			}
			last = x
			if now, _ := view.Find("显示答案"); width >= desktopWidth && now != card {
				t.Fatal("the card moved", card, now)
			}
		}
		sees(t, view, true, true)
	}
}

func TestSessionRails(t *testing.T) {
	a, view, click := desk(t, 1500, 866)
	one, two := a.library.ByPath["/book/3/phrases/1"], a.library.ByPath["/book/3/phrases/2"]
	a.Plan.Units = map[string]bool{one.DeckID: true, two.DeckID: true}
	a.run(slices.Concat(one.Cards[:3], two.Cards[:3]), "学习计划", false, false)
	view.Frame()
	sees(t, view, true, true)
	// A phrase rail opens on its reference; the lesson list is still one tap away.
	click("本课词组")
	want(t, view, fullTitle(one), fullTitle(two), one.Cards[1].Front)
	for _, card := range one.Cards[:3] {
		if view.HasText(card.Back) {
			t.Fatal("the list gives an answer away", card.Back)
		}
	}
	click(fullTitle(two))
	if a.current.Index != 3 || !view.HasText(two.Cards[1].Front) || view.HasText(one.Cards[1].Front) {
		t.Fatal(a.current, view.Texts())
	}
	click(two.Cards[2].Front)
	if a.current.Index != 5 {
		t.Fatal(a.current)
	}
	a.run(one.Cards[:3], "随机抽查", true, false)
	view.Frame()
	view.Advance(settled)
	sees(t, view, false, false)
	view.Key(0, ui.KeyBackslash)
	view.Advance(settled)
	sees(t, view, false, false)
}

func TestListFollowsTheQuestion(t *testing.T) {
	a, _, _ := desk(t, 1500, 866)
	phrase := a.library.ByPath["/book/3/phrases/1"]
	card := phrase.Cards[0]
	var tr study.Card
	translation := a.library.ByPath["/book/3/translation/1"]
	for _, c := range translation.Cards {
		if c.Tag != "连词成句" {
			tr = c
		}
	}
	for _, c := range []struct {
		mode       int
		text, more string
	}{{forward, card.Front, ""}, {flipped, card.Back, ""}, {both, card.Front, card.Back}} {
		a.setMode(phrase, c.mode)
		if text, more := a.prompt(phrase, card); text != c.text || more != c.more {
			t.Fatal(c, text, more)
		}
	}
	a.setMode(translation, forward)
	if text, _ := a.prompt(translation, tr); text != tr.Front {
		t.Fatal(text)
	}
	a.setMode(phrase, forward)
	a.Gaps = map[string][]int{card.ID: {1}}
	if text, _ := a.prompt(phrase, card); text != tokens(card)[0].text+" ···" {
		t.Fatal(text)
	}
}
