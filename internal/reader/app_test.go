//go:build !js

package reader

import (
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"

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
	click("大学俄语 1", "单词", "第 1 课")
	if view.HasText("妈妈") {
		t.Fatal("answer visible before reveal")
	}
	click("显示答案")
	if !view.HasText("妈妈") {
		t.Fatal(view.Texts())
	}
	click("变形表", "记得")
	view = launch(980)
	click("大学俄语 1 · 单词")
	if !view.HasText("2 / 7") {
		t.Fatal(view.Texts())
	}
	click("返回", "大学俄语 3", "语法", "第 1 课", "显示答案")
	if !view.HasText("Виктория Манеева") {
		t.Fatal(view.Texts())
	}
	click("返回", "返回", "课文与对话", "第 1 课", "下一页")
	if !view.HasText("2 / 3") {
		t.Fatal(view.Texts())
	}
	click("更多", "学习计划")
	if !view.HasText("顺序") {
		t.Fatal(view.Texts())
	}
	click("返回", "查出处")
	view.ClickAt(100, 81)
	view.Type("длинная")
	if !view.HasText("长发") {
		t.Fatal(view.Texts())
	}
	click("дли́нные во́лосы", "阅读原文")
	if !view.HasText("Мой папа") {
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
	view.ClickAt(90, 120)
	view.Type("旅途")
	view.ClickAt(60, 215)
	view.Type("п[о]езд\t火车\t名词/阳性\nбил[е]т\t车票")
	click("预览")
	if !view.HasText("по́езд") {
		t.Fatal(view.Texts())
	}
	click("保存卡组")
	if len(a.Decks) != 1 {
		t.Fatal(view.Texts())
	}
	id := a.Decks[0].ID
	u, _ := url.Parse("index.html?deck=" + id + "&card=2&mode=zh&reveal=1")
	if a.bookmark(u) != study.DeckPath(id) || a.Last.Index != 1 || !a.reverse || !a.revealed {
		t.Fatal(a.Last)
	}
	a.practice.units = map[string]bool{id: true}
	a.router.Push("/quiz")
	view.Frame()
	click("开始 · 2 张", "显示答案", "忘了")
	launch()
	click("继续练习")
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
	if len(a.Progress) != 2 || a.session == nil || len(a.session.Cards) != 1 || a.session.Cards[0].Back == "" {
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
