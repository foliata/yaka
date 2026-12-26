//go:build !js

package reader

import (
	"io/fs"
	"os"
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
}
