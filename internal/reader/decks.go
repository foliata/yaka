package reader

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

type editor struct {
	text, title, editID, removeID, status string
	draft                                 *study.Deck
	selected                              int
	preview                               *history
	restoring                             bool
}

func decodeImport(text, title, id string, h history) (history, bool, error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	d := study.Deck{Title: strings.TrimSpace(title)}
	switch {
	case strings.HasPrefix(text, "{"):
		var header struct {
			Format  string
			Version int
		}
		if err := json.Unmarshal([]byte(text), &header); err != nil {
			return h, false, err
		}
		if header.Format != "" {
			if header.Format != "yaka-backup" && header.Format != "ru-zh-cards-backup" {
				return h, false, errors.New("无法识别的备份格式")
			}
			var restored history
			switch header.Version {
			case 1:
				var old previous
				if err := json.Unmarshal([]byte(text), &old); err != nil {
					return h, false, err
				}
				if len(old.Decks) == 0 {
					return h, false, errors.New("备份缺少卡组")
				}
				restored.Progress = maps.Clone(h.Progress)
				for key := range restored.Progress {
					if strings.HasPrefix(key, "p:") {
						delete(restored.Progress, key)
					}
				}
				old.migrate(&restored)
				for _, d := range old.Decks {
					if d.ID == old.ActiveDeckID {
						restored.Last.Path = study.DeckPath(d.ID)
						break
					}
				}
			case 2:
				if err := json.Unmarshal([]byte(text), &restored); err != nil {
					return h, false, err
				}
				if restored.Progress == nil {
					return h, false, errors.New("备份缺少学习记录")
				}
			default:
				return h, false, errors.New("暂不支持该备份版本")
			}
			restored.defaults()
			return restored, true, nil
		}
		if err := json.Unmarshal([]byte(text), &d); err != nil {
			return h, false, err
		}
	case strings.HasPrefix(text, "[") && !strings.Contains(strings.SplitN(text, "\n", 2)[0], "\t"):
		if err := json.Unmarshal([]byte(text), &d.Cards); err != nil {
			return h, false, err
		}
	default:
		for i, line := range strings.Split(text, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			fields := strings.Split(strings.TrimSpace(line), "\t")
			if len(fields) < 2 {
				return h, false, fmt.Errorf("第 %d 行缺少俄语、制表符或中文", i+1)
			}
			if i == 0 && (fields[0] == "ru" || fields[0] == "俄语") {
				continue
			}
			p := study.Phrase{Ru: fields[0], Zh: fields[1]}
			if len(fields) > 2 {
				p.Grammar = strings.Split(strings.ReplaceAll(fields[2], "/", " · "), "|")
			}
			d.Cards = append(d.Cards, p)
		}
	}
	if len(d.Cards) == 0 {
		return h, false, errors.New("请先添加卡片")
	}
	if title != "" {
		d.Title = strings.TrimSpace(title)
	}
	if d.Title == "" {
		d.Title = "导入的词组"
	}
	d.ID = id
	if id == "" {
		d.ID = fmt.Sprintf("user-%d", time.Now().UnixNano())
	}
	h.Decks = slices.Clone(h.Decks)
	for i, deck := range h.Decks {
		if deck.ID == d.ID {
			h.Decks[i] = d
			return h, false, nil
		}
	}
	h.Decks = append(h.Decks, d)
	return h, false, nil
}

func (a *App) apply(h history) bool {
	lib, err := a.base.WithDecks(h.Decks, h.Deleted)
	if err != nil {
		a.message = err.Error()
		return false
	}
	if lib.ByPath[h.Last.Path] == nil && h.Last.Path != "/session" {
		h.Last = position{}
	}
	if !a.persist(h) {
		return false
	}
	a.library = lib
	a.resume()
	a.search.key = ""
	a.practice.init(a)
	return true
}

func (a *App) decks(c *ui.Context) {
	a.header(c, "我的卡组")
	e := &a.editor
	ui.Scroll(c).Grow(1).Gap(12).Children(func() {
		lessons := slices.Clone(a.library.Lessons)
		slices.SortStableFunc(lessons, func(x, y *study.Lesson) int { return x.Book - y.Book })
		for _, l := range lessons {
			if l.DeckID == "" {
				continue
			}
			key := c.Key(l.Path)
			title := l.Title
			if l.Book > 0 {
				title = fmt.Sprintf("第 %d 册 · %s", l.Book, title)
			}
			if row(key, title, fmt.Sprintf("%d 张", len(l.Cards))) {
				a.start(l, 0)
			}
			ui.Row(key).Gap(12).Children(func() {
				if e.removeID == l.DeckID {
					if quiet(c, "取消").Clicked() {
						e.removeID = ""
					}
					if quiet(c, "确认移除").Clicked() {
						h := a.history
						h.Deleted = maps.Clone(h.Deleted)
						h.Deleted[l.DeckID] = true
						if a.apply(h) {
							e.removeID = ""
						}
					}
					return
				}
				if quiet(c, "编辑").Clicked() {
					d := study.Deck{ID: l.DeckID, Title: l.Title}
					for _, saved := range a.Decks {
						if saved.ID == l.DeckID {
							d = saved
							break
						}
					}
					if len(d.Cards) == 0 {
						for _, card := range l.Cards {
							d.Cards = append(d.Cards, *card.Phrase)
						}
					}
					d.Cards = slices.Clone(d.Cards)
					a.editor = editor{editID: l.DeckID, title: l.Title, draft: &d}
					a.router.Push("/import")
				}
				if quiet(c, "移除").Clicked() {
					e.removeID = l.DeckID
				}
			})
		}
		for _, id := range slices.Sorted(maps.Keys(a.Deleted)) {
			if a.Deleted[id] && row(c, "恢复卡组", id) {
				h := a.history
				h.Deleted = maps.Clone(h.Deleted)
				delete(h.Deleted, id)
				a.apply(h)
			}
		}
	})
	if primary(c, "新建或导入").Clicked() {
		a.editor = editor{}
		a.router.Push("/import")
	}
}

func (a *App) confirmImport(h history, restoring bool) bool {
	if !restoring || !a.readOnly {
		return a.apply(h)
	}
	// Keep a recovery copy before a confirmed replacement of unreadable data.
	if len(a.saved) > 0 {
		if err := save(stateKey+"-unreadable", a.saved); err != nil {
			a.message = err.Error()
			return false
		}
	}
	a.readOnly = false
	if !a.apply(h) {
		a.readOnly = true
		return false
	}
	return true
}

func (a *App) importView(c *ui.Context) {
	e := &a.editor
	title := "导入与备份"
	if e.editID != "" {
		title = "编辑卡组"
	}
	a.header(c, title)
	if e.status != "" {
		ui.Text(c, e.status)
	}
	if e.preview != nil {
		h := *e.preview
		label := "保存卡组"
		if e.restoring {
			label = "确认恢复并替换本机记录"
			ui.Textf(c, "备份包含 %d 个卡组和 %d 条评分。", len(h.Decks), len(h.Progress))
		}
		ui.Scroll(c).Grow(1).Gap(12).Children(func() {
			for i, d := range h.Decks {
				if !e.restoring && (e.editID != "" && e.editID != d.ID || e.editID == "" && i != len(h.Decks)-1) {
					continue
				}
				ui.Textf(c, "%s · %d 张", d.Title, len(d.Cards)).Bold()
				if !e.restoring {
					for _, p := range d.Cards {
						card, _ := p.Card()
						ui.Text(c, card.Front+"    "+card.Back).Font(russian).FontSize(17)
					}
				}
			}
		})
		if quiet(c, "继续编辑").Clicked() {
			e.preview = nil
		}
		if primary(c, label).Clicked() && a.confirmImport(h, e.restoring) {
			a.editor = editor{}
			a.router.Replace("/decks")
		}
		return
	}
	ui.Row(c).Gap(16).Children(func() {
		if quiet(c, "选择文件").Clicked() {
			a.openFile()
		}
		if quiet(c, "导出完整备份").Clicked() {
			b, err := json.Marshal(a.history)
			if err != nil {
				e.status = err.Error()
			} else {
				a.exportFile(b)
			}
		}
	})
	ui.TextInput(c, &e.title).Placeholder("卡组名称").Height(actionHeight)
	if e.draft != nil {
		e.editCards(c)
	} else {
		ui.TextArea(c, &e.text).Placeholder("每行输入俄语、Tab、中文，或粘贴 JSON 卡组与备份。").Grow(1)
		if quiet(c, "逐张填写").Disabled(strings.TrimSpace(e.text) != "").Clicked() {
			e.draft = &study.Deck{Cards: []study.Phrase{{}}}
		}
	}
	if primary(c, "预览").Clicked() {
		input := e.text
		if e.draft != nil {
			b, err := json.Marshal(e.draft)
			if err != nil {
				e.status = err.Error()
				return
			}
			input = string(b)
		}
		h, restoring, err := decodeImport(input, e.title, e.editID, a.history)
		if err == nil {
			_, err = a.base.WithDecks(h.Decks, h.Deleted)
		}
		if err != nil {
			e.status = err.Error()
			return
		}
		e.status = ""
		e.preview = &h
		e.restoring = restoring
	}
}

func (e *editor) editCards(c *ui.Context) {
	d := e.draft
	card := &d.Cards[e.selected]
	ui.Scroll(c.Key(strconv.Itoa(e.selected))).Grow(1).Gap(12).Padding(12, 0).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			if quiet(c, "上一张").Disabled(e.selected == 0).Clicked() {
				e.selected--
			}
			ui.Textf(c, "%d / %d", e.selected+1, len(d.Cards)).Grow(1)
			if quiet(c, "下一张").Disabled(e.selected+1 >= len(d.Cards)).Clicked() {
				e.selected++
			}
		})
		if ui.TextInput(c, &card.Ru).Placeholder("俄语 · 用 [о] 标重音").Height(actionHeight).Changed() {
			card.Words = nil
			card.Sources = nil
		}
		ui.TextInput(c, &card.Zh).Placeholder("中文").Height(actionHeight)
		ui.TextInput(c, &card.Tag).Placeholder("分类").Height(actionHeight)
		ui.TextArea(c, &card.Note).Placeholder("笔记").Height(100)
		ui.Row(c).Gap(12).Children(func() {
			if quiet(c, "添加卡片").Clicked() {
				d.Cards = append(d.Cards, study.Phrase{})
				e.selected = len(d.Cards) - 1
			}
			if quiet(c, "移除这张").Disabled(len(d.Cards) == 1).Clicked() {
				d.Cards = slices.Delete(d.Cards, e.selected, e.selected+1)
				e.selected = min(e.selected, len(d.Cards)-1)
			}
		})
	})
}
