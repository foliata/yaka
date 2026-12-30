//go:build !js

package reader

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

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
	a.SeenRails = true // the tour has a test of its own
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

// pos formats the page counter without hardcoding the corpus card count, so
// syncing new phrases from korpus never breaks navigation locks.
func pos(i int, l *study.Lesson) string {
	return fmt.Sprintf("%d / %d", i, len(l.Cards))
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
	click("显示答案", "忘了")
	if a.current.Index != 0 || a.Progress[l.Cards[0].ID].Grade != 1 {
		t.Fatal("rating must keep the card", a.current, a.Progress)
	}
	want(t, view, pos(1, l), "дли́нные")
	click("下一页", "显示答案", "轻松")
	if a.current.Index != 1 || a.Progress[l.Cards[1].ID].Grade != 4 {
		t.Fatal("rating must keep the next card", a.current, a.Progress)
	}
	want(t, view, pos(2, l))
	click("更多", "待复习", "关闭")
	want(t, view, "1 / 1", "дли́нные")
	click("更多", "未学习", "关闭")
	want(t, view, fmt.Sprintf("1 / %d", len(l.Cards)-2))
	click("显示答案", "记得")
	if a.current.Index != 2 || a.Progress[l.Cards[2].ID].Grade != 3 {
		t.Fatal("rating must keep a new card too", a.current, a.Progress)
	}
	want(t, view, fmt.Sprintf("1 / %d", len(l.Cards)-2))
	click("下一页")
	want(t, view, fmt.Sprintf("1 / %d", len(l.Cards)-3))
	click("更多", "本课全部")
	a.filter = "глаза"
	view.Frame()
	if n := len(a.order(l)); n == 0 || n > 10 {
		t.Fatal(n)
	}
	click("关闭")
	a.filter = "没有这个词"
	view.Frame()
	click("看本课全部", pos(8, l))
	view.Type("12")
	view.Key(0, ui.KeyEnter)
	want(t, view, pos(12, l))
	click("更多")
	a.seed = 1 // some seeds put this card last, where no page turns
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
	want(t, view, pos(1, l), "长发")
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

func TestRatingStaysOnCard(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, 0)
	view.Frame()
	id := l.Cards[0].ID
	click("显示答案", "忘了")
	if a.current != (position{l.Path, 0}) || a.Progress[id].Grade != 1 || a.Progress[id].Seen != 1 || a.Progress[id].Due == 0 {
		t.Fatal("a button grade must stay and write progress", a.current, a.Progress[id])
	}
	want(t, view, pos(1, l), "长发", "撤销")
	// The keyboard grades follow the same path and stay on the card too.
	view.Key(0, ui.Key2)
	if a.current.Index != 0 || a.Progress[id].Grade != 2 || a.Progress[id].Seen != 2 {
		t.Fatal("keyboard grade must stay on the card", a.current, a.Progress[id])
	}
	click("撤销")
	if a.current.Index != 0 || a.Progress[id].Grade != 1 || a.Progress[id].Seen != 1 {
		t.Fatal("undo must restore the previous grade in place", a.current, a.Progress[id])
	}
	// M / R are shortcuts for the same two grades.
	view.Key(0, ui.KeyM)
	if a.current.Index != 0 || a.Progress[id].Grade != 3 {
		t.Fatal("shortcut grade must stay on the card", a.current, a.Progress[id])
	}
	// Clicking the same phrase grade again cancels the mark without moving.
	click("记得")
	if _, ok := a.Progress[id]; ok || a.current.Index != 0 {
		t.Fatal("cancelling a phrase mark must stay on the card", a.current, a.Progress)
	}
	want(t, view, pos(1, l))
	click("下一页")
	if a.current.Index != 1 || view.HasText("撤销") {
		t.Fatal("manual next must move on and drop undo", a.current, view.Texts())
	}
}

func TestRatingStaysAcrossModules(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	for _, module := range []string{"words", "phrases", "grammar", "translation"} {
		l := a.library.Books[2].Lessons[module][0]
		a.start(l, 0)
		view.Frame()
		click("显示答案", "模糊")
		if a.current != (position{l.Path, 0}) || a.Progress[l.Cards[0].ID].Grade != 2 {
			t.Fatal(module, "rating must stay on the card", a.current, a.Progress[l.Cards[0].ID])
		}
	}
}

func TestForgotAndFuzzyCountAsDue(t *testing.T) {
	now := time.Now().UnixMilli()
	for _, tc := range []struct {
		name string
		rec  record
		want bool
	}{
		{"unseen", record{}, false},
		{"forgot", record{Grade: 1, Due: now + time.Hour.Milliseconds()}, true},
		{"fuzzy", record{Grade: 2, Due: now + 10*time.Minute.Milliseconds()}, true},
		{"remembered future", record{Grade: 3, Due: now + time.Hour.Milliseconds()}, false},
		{"remembered due", record{Grade: 3, Due: now - 1}, true},
		{"easy future", record{Grade: 4, Due: now + time.Hour.Milliseconds()}, false},
	} {
		if got := due(tc.rec, now); got != tc.want {
			t.Errorf("%s: due = %v, want %v", tc.name, got, tc.want)
		}
	}

	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, 0)
	view.Frame()
	click("显示答案", "忘了")
	click("下一页", "显示答案", "模糊")
	// A due phrase keeps its mark when the same grade is tapped again.
	click("模糊")
	if a.Progress[l.Cards[1].ID].Grade != 2 {
		t.Fatalf("fuzzy must stay due, progress = %+v", a.Progress[l.Cards[1].ID])
	}
	click("更多", "待复习", "关闭")
	if got := len(a.order(l)); got != 2 {
		t.Fatalf("due cards = %d, want 2", got)
	}
	want(t, view, "2 / 2")
}

func TestPracticeRatingStaysInSession(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.run(l.Cards[:2], "学习计划", false, false)
	view.Frame()
	id := l.Cards[0].ID
	click("显示答案", "忘了")
	if a.current.Path != "/session" || a.current.Index != 0 || a.Active == nil || a.Progress[id].Grade != 1 || a.Active.Answers[id] != 1 {
		t.Fatal("a practice grade must stay and stay in the run", a.current, a.Active, a.Progress[id])
	}
	want(t, view, "1 / 2", "撤销")
	click("模糊")
	if a.current.Index != 0 || a.Progress[id].Grade != 2 || a.Active.Answers[id] != 2 {
		t.Fatal("regrading must update the run in place", a.current, a.Active)
	}
	click("撤销")
	if a.current.Index != 0 || a.Progress[id].Grade != 1 || a.Active == nil || a.Active.Answers[id] != 1 {
		t.Fatal("undo must restore the run in place", a.current, a.Active)
	}
	click("下一页", "显示答案", "轻松")
	if a.current.Index != 1 || a.Active == nil || a.Progress[l.Cards[1].ID].Grade != 4 {
		t.Fatal("the last practice card must stay too", a.current, a.Active)
	}
	want(t, view, "2 / 2", "完成")
	click("完成")
	if a.Active != nil {
		t.Fatal("finishing the practice by hand must end the run")
	}
}

func TestLessonEndOffersNext(t *testing.T) {
	a, view, click := desk(t, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, len(l.Cards)-1)
	view.Frame()
	click("下一页", "继续 · 第 2 课 · 性格与生活")
	want(t, view, pos(1, a.library.ByPath["/book/3/phrases/2"]))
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
	want(t, view, pos(1, l))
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
	if n := len(a.library.ByPath[l.Path].Cards); n != len(l.Cards)+1 {
		t.Fatal(n)
	}
}

func TestPreviousSettings(t *testing.T) {
	a, _, _ := desk(t, 390, 844)
	_ = remove(profilesKey)
	_ = remove(profileStateKey(defaultProfileID))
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
	a.library.EnsureIndex()
	view.Advance(2 * typingRest)
	want(t, view, "— А волосы какие?")
	// Another letter leaves these results up until the learner pauses.
	a.search.query = "работа"
	view.Frame()
	want(t, view, "— А волосы какие?")
	view.Advance(2 * typingRest)
	if view.HasText("— А волосы какие?") {
		t.Fatal("the results did not follow the query")
	}
}

func TestWordCollocations(t *testing.T) {
	a, view, click := desk(t, 980, 780)
	var l *study.Lesson
	var idx int
	var col study.Collocation
	for _, lesson := range a.library.Books[0].Lessons["words"] {
		for i, card := range lesson.Cards {
			if len(card.Collocations) > 0 {
				l, idx, col = lesson, i, card.Collocations[0]
				break
			}
		}
		if l != nil {
			break
		}
	}
	if l == nil || col.Zh == "" {
		t.Fatal("no word card carries collocations")
	}
	a.start(l, idx)
	view.Frame()
	click("显示答案", "搭配")
	want(t, view, col.Ru, col.Zh)
}

func TestBook1PhrasesAndSource(t *testing.T) {
	a, view, click := desk(t, 980, 780)
	l := a.library.ByPath["/book/1/phrases/1"]
	if l == nil || len(l.Cards) == 0 {
		t.Fatal("book 1 has no phrases")
	}
	a.enter(1, "phrases", false)
	view.Frame()
	want(t, view, "第 1 课")
	start := -1
	for i, card := range l.Cards {
		for _, s := range card.Sources {
			if s.TextKey != "" {
				start = i
				break
			}
		}
		if start >= 0 {
			break
		}
	}
	if start < 0 {
		t.Fatal("book 1 phrase cards have no passage sources")
	}
	a.start(l, start)
	view.Frame()
	click("显示答案", "原文与词形", "阅读原文")
	if a.router.Path() == l.Path || !view.HasText("Это мама.") {
		t.Fatal("source link did not open the passage", view.Texts())
	}
}

func TestPhraseParticipleUsage(t *testing.T) {
	a, view, click := desk(t, 980, 900)
	var lesson *study.Lesson
	idx := -1
	for _, l := range a.library.Lessons {
		if l.Module != "phrases" {
			continue
		}
		for i, card := range l.Cards {
			if strings.Contains(study.Normalize(card.Front), "называемый") {
				lesson, idx = l, i
				break
			}
		}
		if lesson != nil {
			break
		}
	}
	if lesson == nil {
		t.Fatal("phrase card with называемый not found")
	}
	a.start(lesson, idx)
	view.Frame()
	click("显示答案", "原文与词形")
	want(t, view, "называ́ть", "形动词 · 未完成体", "完成体", "назва́ть")
	if view.HasText("没有会变形的词") {
		t.Fatal(view.Texts())
	}
}
