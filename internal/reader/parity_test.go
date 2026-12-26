//go:build !js

package reader

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

// These lock the ways of working that the move to MyGo once lost.
func desk(t *testing.T, w, h int) (*App, *ui.Tester, func(...string)) {
	t.Helper()
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { configDir = old })
	lib, err := study.Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(lib, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	view := ui.NewTester(a.View, w, h)
	return a, view, func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if err := view.Click(label); err != nil {
				t.Fatalf("%s: %v %q", label, err, view.Texts())
			}
		}
	}
}

func want(t *testing.T, view *ui.Tester, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if !view.HasText(s) {
			t.Fatalf("missing %q in %q", s, view.Texts())
		}
	}
}

func TestGapsKeepTheirPlace(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, 0)
	view.Frame()
	want(t, view, "主格 · 第一格")
	click("更多", "挖空", "волосы", "挖好了")
	if !slices.Equal(a.Gaps[l.Cards[0].ID], []int{1}) || !view.HasText("······") {
		t.Fatal(a.Gaps, view.Texts())
	}
	click("显示挖空 2")
	if view.HasText("······") {
		t.Fatal("a tap must show the word")
	}
	click("下一页", "上一页")
	want(t, view, "······")
	click("显示答案")
	if view.HasText("······") {
		t.Fatal("the answer must fill the gap")
	}
}

func TestScopeSearchAndJump(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, 0)
	view.Frame()
	click("显示答案", "忘了", "显示答案", "轻松")
	click("更多", "待复习", "关闭")
	want(t, view, "1 / 1", "дли́нные")
	click("更多", "未学习", "关闭")
	want(t, view, "1 / 55")
	click("显示答案", "记得")
	want(t, view, "1 / 54")
	click("更多", "本课全部")
	a.filter = "глаза"
	view.Frame()
	if n := len(a.order(l)); n == 0 || n > 10 {
		t.Fatal(n)
	}
	click("关闭")
	a.filter = "没有这个词"
	view.Frame()
	click("看本课全部", "8 / 57")
	view.Type("12")
	view.Key(0, ui.KeyEnter)
	want(t, view, "12 / 57")
	click("更多")
	click("随机")
	click("关闭")
	first := slices.Clone(a.order(l))
	click("下一页", "下一页")
	if !slices.Equal(first, a.order(l)) || slices.IsSorted(first) {
		t.Fatal("shuffle must hold still while turning pages")
	}
}

func TestUndoAndDirections(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, 0)
	view.Frame()
	click("显示答案", "记得", "撤销")
	if a.Progress[l.Cards[0].ID].Grade != 0 {
		t.Fatal(a.Progress)
	}
	want(t, view, "1 / 57", "长发")
	view.Key(0, ui.KeySpace)
	if view.HasText("长发") {
		t.Fatal("space must hide the answer again")
	}
	click("更多", "对照", "关闭")
	want(t, view, "长发", "记得")
	click("更多", "汉 → 俄", "关闭")
	want(t, view, "长发", "显示答案")
	if view.HasText("主格 · 第一格") {
		t.Fatal("the Russian side is the answer")
	}
	a.start(a.library.ByPath["/book/3/phrases/2"], 0)
	if a.mode(a.library.ByPath["/book/3/phrases/2"]) != flipped {
		t.Fatal("the direction must follow to the next lesson")
	}
}

func TestLessonEndOffersNext(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, len(l.Cards)-1)
	view.Frame()
	click("下一页", "继续 · 第 2 课 · 性格与生活")
	want(t, view, "1 / 27")
}

func TestSwipe(t *testing.T) {
	a, view, _ := desk(t, 390, 844)
	a.start(a.library.ByPath["/book/3/words/1"], 0)
	view.Frame()
	swipe := func(from, to, dy float32) {
		view.TouchDown(1, from, 300)
		view.TouchMove(1, (from+to)/2, 300+dy/2)
		view.TouchMove(1, to, 300+dy)
		view.TouchUp(1, to, 300+dy)
	}
	swipe(300, 120, 4)
	if a.current.Index != 1 {
		t.Fatal(a.current)
	}
	swipe(120, 300, 4)
	swipe(300, 120, 120)
	if a.current.Index != 0 {
		t.Fatal("a scroll is not a page turn", a.current)
	}
}

func TestQuizCountsAndSkips(t *testing.T) {
	a, view, click := desk(t, 1440, 900)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.run(l.Cards[:3], "随机抽查", true, false)
	view.Frame()
	click("跳过", "显示答案")
	view.Key(0, ui.Key1)
	want(t, view, "答对 0 · 答错 1 · 跳过 1")
	view.Key(0, ui.KeySpace)
	view.Key(0, ui.Key2)
	want(t, view, "答对 1 / 3", "重练错题")
	if len(a.Progress) != 1 || a.Progress[l.Cards[1].ID].Grade != 1 {
		t.Fatal("only a miss is recorded", a.Progress)
	}
}

func TestGrammarShowsTheCue(t *testing.T) {
	a, view, _ := desk(t, 390, 844)
	for _, l := range a.library.Books[2].Lessons["grammar"] {
		for i, card := range l.Cards {
			q := card.Exercise
			if q.Trap == "" || q.Cue == "" || strings.Contains(card.Front, q.Cue) {
				continue
			}
			a.start(l, i)
			view.Frame()
			want(t, view, "（"+q.Cue+"）")
			a.revealed = true
			view.Frame()
			want(t, view, "易错  "+q.Trap)
			return
		}
	}
	t.Fatal("no exercise with a cue")
}

func TestTranslationHidesFileNames(t *testing.T) {
	a, _, _ := desk(t, 390, 844)
	for _, l := range a.library.Books[2].Lessons["translation"] {
		for _, card := range l.Cards {
			if strings.Contains(card.Note, ".md") {
				t.Fatal(card.Note)
			}
		}
	}
}

func TestEditCardKeepsRecord(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, 0)
	view.Frame()
	click("显示答案", "记得", "上一页", "更多", "编辑本卡")
	if a.editor.selected != 0 || a.editor.draft.Cards[0].Ru != "дл[и]нные в[о]лосы" || !strings.HasPrefix(a.editor.grammar, "длинные=形容词") {
		t.Fatal(a.editor.draft.Cards[0], a.editor.grammar)
	}
	a.editor.draft.Cards[0].Zh = "长头发"
	click("保存修改")
	card := a.library.ByPath[l.Path].Cards[0]
	if card.Back != "长头发" || a.Progress[card.ID].Grade != 3 || len(card.Grammar) != 2 || len(card.Sources) == 0 {
		t.Fatal(card, a.Progress)
	}
	want(t, view, "1 / 57")
}

func TestAppendImport(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, 0)
	view.Frame()
	click("更多", "导入到本课")
	a.editor.text = "# 注释\nдл[и]нные в[о]лосы\t长发\nбил[е]т\t车票\n坏行"
	view.Frame()
	click("预览")
	want(t, view, "1 张已经有了，不重复放；1 个词没有语法；第 4 行格式不对，没有收")
	click("保存 · 1 张")
	if n := len(a.library.ByPath[l.Path].Cards); n != 58 {
		t.Fatal(n)
	}
}

func TestPreviousSettings(t *testing.T) {
	a, _, _ := desk(t, 390, 844)
	for key, value := range map[string]string{
		"yaka-settings-v1":         `{"displayMode":"both","scope":"new","shuffle":true}`,
		"yaka-gap-v1":              "{\"длинные волосы\\u0001长发\":[1]}",
		"yaka-translations-pos-v1": `{"dir":"ru2zh"}`,
	} {
		if err := save(key, []byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	a, err := New(a.base, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	if *a.Prefs != (prefs{Mode: both, Trans: flipped, Scope: scopeNew, Shuffle: true}) || len(a.Gaps[a.library.ByPath["/book/3/phrases/1"].Cards[0].ID]) != 1 {
		t.Fatal(*a.Prefs, a.Gaps)
	}
}

func TestTextSearchShowsSentence(t *testing.T) {
	a, view, _ := desk(t, 390, 844)
	a.search.scope = 3
	a.search.query = "волосы"
	a.router.Push("/search")
	view.Frame()
	want(t, view, "— А волосы какие?")
}
