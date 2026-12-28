//go:build !js

package reader

import (
	"testing"

	"github.com/foliata/yaka/internal/study"
)

func TestSourceHeading(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    study.Source
		want string
	}{
		{
			name: "auto dialogue title is omitted",
			s:    study.Source{Book: "新东方大学俄语（3）", Unit: "第 9 课", Kind: "对话", Number: "对话 1", Title: "Урок 9 · Диалог 1"},
			want: "来源 · 新东方大学俄语（3）第 9 课 · 对话 1",
		},
		{
			name: "real text title is kept",
			s:    study.Source{Book: "新东方大学俄语（3）", Unit: "第 1 课", Kind: "课文", Number: "课文 1", Title: "Мой папа"},
			want: "来源 · 新东方大学俄语（3）第 1 课 · 课文 1《Мой папа》",
		},
		{
			name: "existing brackets are not doubled",
			s:    study.Source{Book: "新东方大学俄语（2）", Unit: "第 2 课", Kind: "课文", Number: "课文 1", Title: "《Времена года России》"},
			want: "来源 · 新东方大学俄语（2）第 2 课 · 课文 1《Времена года России》",
		},
		{
			name: "pdf only source",
			s:    study.Source{PDF: "sources/lesson1.pdf", Page: "6"},
			want: "教材 PDF",
		},
		{
			name: "kind and number are not repeated",
			s:    study.Source{Book: "新东方大学俄语（3）", Unit: "第 10 课", Kind: "替换练习", Number: "练习 2"},
			want: "来源 · 新东方大学俄语（3）第 10 课 · 替换练习 练习 2",
		},
		{
			name: "kind without number",
			s:    study.Source{Book: "新东方大学俄语（3）", Unit: "第 9 课", Kind: "课文"},
			want: "来源 · 新东方大学俄语（3）第 9 课 · 课文",
		},
	} {
		if got := sourceHeading(tc.s); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSourceHeadingInPhrasePanel(t *testing.T) {
	a, view, click := desk(t, 1440, 900)
	l := a.library.ByPath["/book/3/phrases/1"]
	at := -1
	for i, card := range l.Cards {
		if study.Normalize(card.Front) == "длинные волосы" {
			at = i
			break
		}
	}
	if at < 0 {
		t.Fatal("card длинные волосы not found")
	}
	a.start(l, at)
	view.Frame()
	click("显示答案", "原文与词形")
	view.Frame()
	want(t, view, "来源 · 新东方大学俄语（3）第 1 课 · 课文 1《Мой папа》")
}
