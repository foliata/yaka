//go:build !js

package reader

import (
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

func TestStudyAndResume(t *testing.T) {
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { configDir = old })
	assets := os.DirFS("../..")
	files, err := fs.Sub(assets, "data")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := study.Load(files)
	if err != nil {
		t.Fatal(err)
	}
	launch := func(width int) *ui.Tester {
		app, err := New(lib, assets)
		if err != nil {
			t.Fatal(err)
		}
		app.SeenRails = true
		return ui.NewTester(app.View, width, 780)
	}
	view := launch(390)
	click := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if err := view.Click(label); err != nil {
				t.Fatalf("%s: %v %q", label, err, view.Texts())
			}
		}
	}
	if view.HasText("学习计划") {
		t.Fatal("home actions must stay in the menu")
	}
	click("大学俄语 1", "单词")
	if !view.HasText("显示答案") {
		t.Fatal(view.Texts())
	}
	click("更多")
	if !view.HasText("显示答案") || !view.HasText("随机") {
		t.Fatal(view.Texts())
	}
	view.Key(0, ui.KeyRight)
	if !view.HasText("随机") {
		t.Fatal("right dismissed panel", view.Texts())
	}
	view.Key(0, ui.KeyEscape)
	if view.HasText("随机") || !view.HasText("1 / 7") {
		t.Fatal(view.Texts())
	}
	if view.HasText("妈妈") {
		t.Fatal("answer visible before reveal")
	}
	click("显示答案")
	if !view.HasText("妈妈") {
		t.Fatal(view.Texts())
	}
	click("记得")
	if !view.HasText("1 / 7") {
		t.Fatal("grading must keep the card", view.Texts())
	}
	click("下一页")
	if !view.HasText("2 / 7") {
		t.Fatal(view.Texts())
	}
	view = launch(980)
	click("继续学习")
	if !view.HasText("2 / 7") {
		t.Fatal(view.Texts())
	}
	if !view.HasText("例句") || !view.HasText("本课单词") {
		t.Fatal(view.Texts())
	}
	left, _ := view.Find("课次")
	center, _ := view.Find("显示答案")
	right, _ := view.Find("例句")
	if left.X >= center.X || center.X+center.W > right.X {
		t.Fatal(left, center, right)
	}
	click("显示答案", "变形")
	click("首页", "大学俄语 3", "语法", "显示答案")
	if !view.HasText("Виктория Манеева") {
		t.Fatal(view.Texts())
	}
	click("首页", "大学俄语 3", "课文", "Диалог 1", "下一页")
	if !view.HasText("Диалог 2") {
		t.Fatal(view.Texts())
	}
	click("返回", "返回", "返回", "更多", "学习计划", "学习计划")
	if !view.HasText("按课") {
		t.Fatal(view.Texts())
	}
	click("关闭", "返回", "更多", "查出处")
	view.ClickAt(210, 96)
	view.Type("длинная")
	lib.EnsureIndex()
	view.Advance(2 * typingRest)
	if !view.HasText("长发") {
		t.Fatal(view.Texts())
	}
	click("дли́нные во́лосы", "下一页", "显示答案", "原文与词形", "阅读原文")
	if !view.HasText("教材 PDF") {
		t.Fatal(view.Texts())
	}
	click("返回")
	if !view.HasText("蓝色的眼睛") || !view.HasText(pos(2, lib.ByPath["/book/3/phrases/1"])) {
		t.Fatal(view.Texts())
	}
}

func TestImportPracticeAndRestore(t *testing.T) {
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { configDir = old })
	assets := os.DirFS("../..")
	lib, err := study.Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	var a *App
	var view *ui.Tester
	launch := func() {
		a, err = New(lib, assets)
		if err != nil {
			t.Fatal(err)
		}
		view = ui.NewTester(a.View, 390, 844)
	}
	click := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if err := view.Click(label); err != nil {
				t.Fatalf("%s: %v %q", label, err, view.Texts())
			}
		}
	}
	launch()
	click("更多", "导入与备份")
	view.ClickAt(90, 176)
	view.Type("旅途")
	view.ClickAt(60, 300)
	view.Type("п[о]езд\t火车\t名词/阳性\nбил[е]т\t车票")
	click("预览")
	if !view.HasText("по́езд") {
		t.Fatal(view.Texts())
	}
	click("保存 · 2 张")
	if len(a.Decks) != 1 {
		t.Fatal(view.Texts())
	}
	id := a.Decks[0].ID
	u, _ := url.Parse("index.html?deck=" + id + "&card=2&mode=zh&reveal=1")
	if a.bookmark(u) != study.DeckPath(id) || a.Last.Index != 1 || a.mode(a.library.ByPath[study.DeckPath(id)]) != flipped || !a.revealed {
		t.Fatal(a.Last)
	}
	a.practice.units = map[string]bool{id: true}
	a.router.Push("/quiz")
	view.Frame()
	click("开始 · 2 张", "显示答案", "不记得")
	launch()
	click("继续学习")
	if !view.HasText("2 / 2") {
		t.Fatal(view.Texts())
	}
	click("显示答案", "记得")
	if !view.HasText("答对 1 / 2") {
		t.Fatal(view.Texts())
	}
	click("重练错题")
	if !view.HasText("1 / 1") {
		t.Fatal(view.Texts())
	}
	raw, err := json.Marshal(a.history)
	if err != nil {
		t.Fatal(err)
	}
	restored, backup, err := decodeImport(string(raw), "", "", history{})
	if err != nil || !backup || !a.apply(restored) {
		t.Fatal(err, a.message)
	}
	launch()
	if len(a.Progress) != 1 || a.session == nil || len(a.session.Cards) != 1 || a.session.Cards[0].Back == "" {
		t.Fatal(a.history)
	}
	for _, bad := range []string{"bad row", "{\"format\":\"yaka-backup\",\"version\":9}", "[]"} {
		if _, _, err = decodeImport(bad, "", "", a.history); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestMigrateDecks(t *testing.T) {
	lib, err := study.Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"format":"ru-zh-cards-backup","version":1,"activeDeckId":"mine","decks":[{"id":"mine","title":"我的词","cards":[{"ru":"поезд","zh":"列车","words":[{"text":"поезд","stress":1,"grammar":["名词","单数"]}]}]}],"progress":{"поезд\u0001列车":"review"},"schedule":{"поезд\u0001列车":{"due":"2026-01-01","lapses":2}},"deleted":{"lesson1":true}}`
	h, backup, err := decodeImport(raw, "", "", history{})
	if err != nil || !backup {
		t.Fatal(err)
	}
	edited, err := lib.WithDecks(h.Decks, h.Deleted)
	if err != nil {
		t.Fatal(err)
	}
	if edited.ByPath["/book/3/phrases/1"] != nil || lib.ByPath["/book/3/phrases/1"] == nil {
		t.Fatal("deleted course reappeared or changed the embedded edition")
	}
	card := edited.ByPath[h.Last.Path].Cards[0]
	if card.Front != "по́езд" || h.Progress[card.ID].Grade != 1 || h.Progress[card.ID].Seen != 3 || !strings.Contains(card.Grammar[0], "单数") {
		t.Fatal(card, h.Progress)
	}
}

func TestOldScheduleFallback(t *testing.T) {
	var h history
	old := previous{Progress: map[string]string{"a": "mastered", "b": "review", "c": "bad"}}
	old.migrate(&h)
	now := time.Now()
	if len(h.Progress) != 2 || h.Progress["p:a"].Due < now.Add(71*time.Hour).UnixMilli() || h.Progress["p:b"].Due > now.UnixMilli() {
		t.Fatal(h.Progress)
	}
}

func TestCardLayoutAndNavigation(t *testing.T) {
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { configDir = old })
	lib, err := study.Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{320, 568}, {844, 390}, {390, 844}, {1440, 900}} {
		w, h := size[0], size[1]
		app, err := New(lib, os.DirFS("../.."))
		if err != nil {
			t.Fatal(err)
		}
		view := ui.NewTester(app.View, w, h)
		click := func(name string) {
			t.Helper()
			if err := view.Click(name); err != nil {
				t.Fatal(size, err)
			}
		}
		for _, module := range []string{"words", "phrases", "grammar", "translation"} {
			var longest hit
			length := 0
			for _, lesson := range lib.Books[2].Lessons[module] {
				for j, item := range lesson.Cards {
					if n := len(item.Front + item.Back + item.Note); n > length {
						longest = hit{lesson, j}
						length = n
					}
				}
			}
			app.start(longest.lesson, longest.index)
			view.Frame()
			click("显示答案")
			for _, name := range []string{"忘了", "模糊", "记得", "轻松"} {
				r, ok := view.Find(name)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(w) || r.Y+r.H > float32(h) {
					t.Fatal(size, module, name, r)
				}
			}
		}
		if w >= desktopMin {
			continue
		}
		app.start(lib.ByPath["/book/3/phrases/1"], 3)
		view.Frame()
		click("第 1 课 · 外貌与性格")
		click("第 2 课 · 性格与生活")
		if !view.HasText(pos(1, lib.ByPath["/book/3/phrases/2"])) {
			t.Fatal(view.Texts())
		}
		click("第 2 课 · 性格与生活")
		click("第 1 课 · 外貌与性格")
		if !view.HasText(pos(4, lib.ByPath["/book/3/phrases/1"])) {
			t.Fatal(view.Texts())
		}
	}
}

func TestRecoverUnreadableLocalRecord(t *testing.T) {
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { configDir = old })
	lib, err := study.Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	if err := save(stateKey, []byte("broken")); err != nil {
		t.Fatal(err)
	}
	app, err := New(lib, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	var restored history
	restored.defaults()
	restored.Progress["word"] = record{Grade: 3}
	if app.confirmImport(restored, false) {
		t.Fatal("an ordinary import replaced unreadable data")
	}
	if !app.confirmImport(restored, true) {
		t.Fatal(app.message)
	}
	backup, err := load(profileUnreadableKey(defaultProfileID))
	if err != nil || string(backup) != "broken" {
		t.Fatal(string(backup), err)
	}
	reloaded, err := New(lib, os.DirFS("../.."))
	if err != nil || reloaded.Progress["word"].Grade != 3 {
		t.Fatal("recovery did not survive restart", err)
	}
}
