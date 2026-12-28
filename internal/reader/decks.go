package reader

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

const (
	importNew = iota
	importAppend
	importReplace
)

type editor struct {
	text, title, editID, removeID, status string
	target, notes                         string
	how                                   int
	ids                                   []string // the card each draft came from, to carry its record over
	grammar                               string   // the selected card's grammar, a word to a line
	grammarOf                             int
	clearing                              bool
	draft                                 *study.Deck
	selected                              int
	preview                               *history
	restoring                             bool
}

func decodeImport(text, title, id string, h history) (history, bool, error) {
	h, restoring, _, err := decodeDeck(text, title, id, h)
	return h, restoring, err
}

// decodeDeck also reports the lines of a table it had to leave out.
func decodeDeck(text, title, id string, h history) (_ history, restoring bool, skipped []int, _ error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	d := study.Deck{Title: strings.TrimSpace(title)}
	switch {
	case strings.HasPrefix(text, "{"):
		var header struct {
			Format  string
			Version int
		}
		if err := json.Unmarshal([]byte(text), &header); err != nil {
			return h, false, skipped, err
		}
		if header.Format != "" {
			if header.Format != "yaka-backup" && header.Format != "ru-zh-cards-backup" {
				return h, false, skipped, errors.New("无法识别的备份格式")
			}
			var restored history
			switch header.Version {
			case 1:
				var old previous
				if err := json.Unmarshal([]byte(text), &old); err != nil {
					return h, false, skipped, err
				}
				if len(old.Decks) == 0 {
					return h, false, skipped, errors.New("备份缺少卡组")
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
					return h, false, skipped, err
				}
				if restored.Progress == nil {
					return h, false, skipped, errors.New("备份缺少学习记录")
				}
			default:
				return h, false, skipped, errors.New("暂不支持该备份版本")
			}
			restored.defaults()
			return restored, true, nil, nil
		}
		if err := json.Unmarshal([]byte(text), &d); err != nil {
			return h, false, skipped, err
		}
	case strings.HasPrefix(text, "[") && !strings.Contains(strings.SplitN(text, "\n", 2)[0], "\t"):
		if err := json.Unmarshal([]byte(text), &d.Cards); err != nil {
			return h, false, skipped, err
		}
	default:
		first := ""
		for i, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Split(line, "\t")
			if len(fields) < 2 || strings.TrimSpace(fields[0]) == "" || strings.TrimSpace(fields[1]) == "" {
				skipped = append(skipped, i+1)
				if first == "" {
					first = fmt.Sprintf("第 %d 行缺少俄语、制表符或中文", i+1)
				}
				continue
			}
			if len(d.Cards) == 0 && (fields[0] == "ru" || fields[0] == "俄语") {
				continue
			}
			p := study.Phrase{Ru: fields[0], Zh: fields[1]}
			if len(fields) > 2 {
				p.Grammar = strings.Split(strings.ReplaceAll(fields[2], "/", " · "), "|")
			}
			d.Cards = append(d.Cards, p)
		}
		if len(d.Cards) == 0 && first != "" {
			return h, false, skipped, errors.New(first)
		}
	}
	if len(d.Cards) == 0 {
		return h, false, skipped, errors.New("请先添加卡片")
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
			return h, false, skipped, nil
		}
	}
	h.Decks = append(h.Decks, d)
	return h, false, skipped, nil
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
	a.revision++
	a.orderKey = ""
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
				if e.removeID == "reset "+l.DeckID {
					if quiet(c, "取消").Clicked() {
						e.removeID = ""
					}
					if quiet(c, "换回课本原来的词组").Clicked() {
						h := a.history
						h.Decks = slices.DeleteFunc(slices.Clone(h.Decks), func(d study.Deck) bool { return d.ID == l.DeckID })
						if a.apply(h) {
							e.removeID = ""
						}
					}
					return
				}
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
					a.editDeck(l, 0, l.Title)
				}
				if quiet(c, "导出").Clicked() {
					a.exportDeck(l)
				}
				if l.Book > 0 && slices.ContainsFunc(a.Decks, func(d study.Deck) bool { return d.ID == l.DeckID }) {
					if quiet(c, "恢复原版").Clicked() {
						e.removeID = "reset " + l.DeckID
					}
				}
				if quiet(c, "移除").Clicked() {
					e.removeID = l.DeckID
				}
			})
		}
		for _, id := range slices.Sorted(maps.Keys(a.Deleted)) {
			if a.Deleted[id] && row(c.Key("restore "+id), "放回 "+a.deckName(id), "已移除") {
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
		if err := save(profileUnreadableKey(a.profiles.ActiveID), a.saved); err != nil {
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

// deckName finds the title of a deck even while it is removed.
func (a *App) deckName(id string) string {
	for _, d := range a.Decks {
		if d.ID == id && d.Title != "" {
			return d.Title
		}
	}
	for _, l := range a.base.Lessons {
		if l.DeckID == id {
			return fmt.Sprintf("第 %d 册 · %s", l.Book, fullTitle(l))
		}
	}
	return id
}

// deck returns the cards of a lesson as they are now, ready to edit or export.
func (a *App) deck(l *study.Lesson, title string) study.Deck {
	d := study.Deck{ID: l.DeckID, Title: title}
	for _, card := range l.Cards {
		p := *card.Phrase
		p.Ru = bracketStress(card.Front)
		p.Grammar = slices.Clone(card.Grammar)
		p.Words = nil
		d.Cards = append(d.Cards, p)
	}
	return d
}

func bracketStress(s string) string { return stressMark.ReplaceAllString(s, "[$1]") }

var stressMark = regexp.MustCompile("([А-Яа-яЁё])\u0301")

func (a *App) editDeck(l *study.Lesson, i int, title string) {
	d := a.deck(l, title)
	a.editor = editor{editID: l.DeckID, title: title, draft: &d, selected: i, grammarOf: -1}
	for _, card := range l.Cards {
		a.editor.ids = append(a.editor.ids, card.ID)
	}
	a.router.Push("/import")
}

// editCard opens the card in its own deck, also from a practice session.
func (a *App) editCard(l *study.Lesson, i int) {
	id := l.Cards[i].ID
	for _, home := range a.library.Lessons {
		if home.DeckID == "" || l != a.session && home != l {
			continue
		}
		for j, card := range home.Cards {
			if card.ID == id {
				a.sheetOpen = false
				a.editDeck(home, j, home.Title)
				return
			}
		}
	}
}

func (a *App) exportDeck(l *study.Lesson) {
	b, err := json.MarshalIndent(a.deck(l, l.Title), "", "  ")
	if err != nil {
		a.message = err.Error()
		return
	}
	a.exportFile("yaka-"+strings.NewReplacer("/", "-", " ", "").Replace(l.Title)+".json", b)
}

const template = "\ufeff# 每行一张卡片：俄语<TAB>中文<TAB>逐词语法（可选）\r\n" +
	"# 重音用方括号标出，例如 чит[а]ет。\r\n" +
	"# 语法用 | 分隔不同单词，用 / 分隔同一个词的多个标签。\r\n" +
	"высокоскоростн[о]й п[о]езд\t高铁\t形容词/阳性单数/主格|名词/阳性单数/主格\r\n" +
	"сал[о]н красот[ы]\t美容院\t名词/阳性单数/主格|名词/阴性单数/属格\r\n"

// review counts what a learner may want to complete before saving.
func review(d study.Deck) (noGrammar, noStress int) {
	for _, p := range d.Cards {
		card, err := p.Card()
		if err != nil {
			continue
		}
		for _, t := range tokens(card) {
			if !hasLetters(t.text) {
				continue
			}
			if t.kind == "" && t.ending == "" {
				noGrammar++
			}
			vowels := 0
			for _, r := range strings.ToLower(study.Plain(t.text)) {
				if strings.ContainsRune("аеёиоуыэюя", r) {
					vowels++
				}
			}
			if vowels > 1 && !strings.ContainsAny(t.text, "\u0301ёЁ") {
				noStress++
			}
		}
	}
	return
}

// prepare works out what an import would change, without saving it.
func (a *App) prepare() error {
	e := &a.editor
	target := e.target
	if e.how == importNew {
		target = ""
	}
	h, restoring, skipped, err := decodeDeck(e.text, e.title, "", a.history)
	if err != nil {
		return err
	}
	var notes []string
	if !restoring {
		added := h.Decks[len(h.Decks)-1]
		if target != "" {
			l := a.library.ByPath[study.DeckPath(target)]
			if l == nil {
				return errors.New("找不到要放进的卡组")
			}
			merged := a.deck(l, l.Title)
			if e.how == importReplace {
				merged.Cards = nil
			}
			seen := map[string]bool{}
			for _, card := range l.Cards {
				seen[card.ID] = e.how == importAppend
			}
			fresh := added
			fresh.Cards = nil
			for _, p := range added.Cards {
				if card, err := p.Card(); err != nil {
					return err
				} else if !seen[card.ID] {
					seen[card.ID] = true
					fresh.Cards = append(fresh.Cards, p)
				}
			}
			if n := len(added.Cards) - len(fresh.Cards); n > 0 {
				notes = append(notes, fmt.Sprintf("%d 张已经有了，不重复放", n))
			}
			if len(fresh.Cards) == 0 {
				return errors.New("这些卡片都已经在卡组里")
			}
			merged.Cards = append(merged.Cards, fresh.Cards...)
			h.Decks = slices.DeleteFunc(slices.Clone(a.history.Decks), func(d study.Deck) bool { return d.ID == target })
			h.Decks = append(h.Decks, merged)
			added = fresh
		}
		e.draft = &added
		noGrammar, noStress := review(added)
		if noGrammar > 0 {
			notes = append(notes, fmt.Sprintf("%d 个词没有语法", noGrammar))
		}
		if noStress > 0 {
			notes = append(notes, fmt.Sprintf("%d 个词没有标重音", noStress))
		}
		if len(skipped) > 0 {
			notes = append(notes, fmt.Sprintf("第 %s 行格式不对，没有收", strings.Trim(strings.ReplaceAll(fmt.Sprint(skipped), " ", "、"), "[]")))
		}
	}
	if _, err = a.base.WithDecks(h.Decks, h.Deleted); err != nil {
		return err
	}
	e.notes = strings.Join(notes, "；")
	e.preview = &h
	e.restoring = restoring
	return nil
}

func (a *App) importView(c *ui.Context) {
	e := &a.editor
	if e.editID != "" {
		a.editView(c)
		return
	}
	if e.preview != nil {
		a.previewView(c)
		return
	}
	a.header(c, "导入与备份")
	if e.status != "" {
		ui.Text(c, e.status).TextColor(theme.Accent)
	}
	ui.Row(c).Wrap().GapX(8).Children(func() {
		if quiet(c, "选择文件").Clicked() {
			a.openFile()
		}
		if quiet(c, "导出完整备份").Clicked() {
			b, err := json.Marshal(a.history)
			if err != nil {
				e.status = err.Error()
			} else {
				a.exportFile("yaka-backup.json", b)
			}
		}
		if quiet(c, "表格模板").Clicked() {
			a.exportFile("yaka-template.tsv", []byte(template))
		}
	})
	if segments(c, &e.how, "新建卡组", "追加", "替换") && e.how != importNew && e.target == "" {
		for _, l := range a.practiceLessons() {
			e.target = l.DeckID
			break
		}
	}
	if e.how == importNew {
		plain(ui.TextInput(c, &e.title)).Placeholder("卡组名称").Height(actionHeight)
	} else {
		names := []string{}
		ids := map[string]string{}
		chosen := ""
		for _, l := range a.practiceLessons() {
			name := a.deckName(l.DeckID)
			if l.Book > 0 {
				name = fmt.Sprintf("第 %d 册 · %s", l.Book, fullTitle(l))
			}
			names = append(names, name)
			ids[name] = l.DeckID
			if l.DeckID == e.target {
				chosen = name
			}
		}
		if plain(ui.Select(c, &chosen, names)).Label("放进哪个卡组").Height(actionHeight).FillWidth().Changed() {
			e.target = ids[chosen]
		}
	}
	area := plain(ui.TextArea(c, &e.text)).Placeholder("每行一张：俄语、Tab、中文。也可以粘贴 JSON 卡组或备份，或把文件拖到这里。").Grow(1)
	if files := area.DroppedFiles(); len(files) > 0 {
		if b, err := readDropped(files[0]); err != nil {
			e.status = err.Error()
		} else {
			e.text = string(b)
		}
	}
	if e.how == importNew && quiet(c, "逐张填写").Disabled(strings.TrimSpace(e.text) != "").Clicked() {
		id := fmt.Sprintf("user-%d", time.Now().UnixNano())
		a.editor = editor{editID: id, title: e.title, draft: &study.Deck{ID: id, Cards: []study.Phrase{{}}}, ids: []string{""}, grammarOf: -1}
		return
	}
	if primary(c, "预览").Clicked() {
		e.status = ""
		if err := a.prepare(); err != nil {
			e.status = err.Error()
		}
	}
}

func (a *App) clearProgress(c *ui.Context) {
	e := &a.editor
	n := len(a.Progress)
	if n == 0 {
		return
	}
	if !e.clearing {
		e.clearing = row(c, "清除学习进度", fmt.Sprintf("%d 条评分", n))
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "清除后不能恢复").Padding(0, 4).Grow(1)
		if quiet(c, "取消").Clicked() {
			e.clearing = false
		}
		if quiet(c, "清除").Clicked() {
			h := a.history
			h.Progress = map[string]record{}
			if a.persist(h) {
				a.revision++
				e.clearing = false
			}
		}
	})
}

func (a *App) previewView(c *ui.Context) {
	e := &a.editor
	a.header(c, "预览")
	h := *e.preview
	label := "保存"
	if e.restoring {
		label = "确认恢复并替换本机记录"
		ui.Textf(c, "备份包含 %d 个卡组和 %d 条评分。", len(h.Decks), len(h.Progress))
	} else {
		label = fmt.Sprintf("保存 · %d 张", len(e.draft.Cards))
		if e.how == importReplace {
			label = fmt.Sprintf("换成这 %d 张", len(e.draft.Cards))
		}
	}
	if e.notes != "" {
		ui.Text(c, e.notes).TextColor(theme.TextMuted).LineHeight(1.5)
	}
	ui.Scroll(c).Grow(1).Gap(12).Children(func() {
		if e.restoring {
			for i, d := range h.Decks {
				ui.Textf(c.Key(i), "%s · %d 张", d.Title, len(d.Cards))
			}
			return
		}
		for i, p := range e.draft.Cards {
			card, _ := p.Card()
			ui.Column(c.Key(i)).Gap(4).Padding(4, 0).Children(func() {
				stressed(c, card.Front).FontSize(18)
				ui.Text(c, card.Back).TextColor(theme.TextMuted)
			})
		}
	})
	if quiet(c, "继续修改").Clicked() {
		e.preview = nil
		e.draft = nil
	}
	if primary(c, label).Clicked() && a.confirmImport(h, e.restoring) {
		a.editor = editor{}
		a.router.Replace("/decks")
	}
}

func (a *App) editView(c *ui.Context) {
	e := &a.editor
	a.header(c, "编辑卡组")
	if e.status != "" {
		ui.Text(c, e.status).TextColor(theme.Accent)
	}
	plain(ui.TextInput(c, &e.title)).Placeholder("卡组名称").Height(actionHeight)
	e.editCards(c)
	if primary(c, "保存修改").Clicked() {
		if err := a.saveEdit(); err != nil {
			e.status = err.Error()
			return
		}
		a.editor = editor{}
		a.back()
	}
}

// saveEdit writes the draft back. A card keeps its record and its gaps when its words change.
func (a *App) saveEdit() error {
	e := &a.editor
	d := *e.draft
	d.Title = strings.TrimSpace(e.title)
	if d.Title == "" {
		d.Title = "我的词组"
	}
	h := a.history
	h.Progress = cloneProgress(h.Progress)
	h.Gaps = maps.Clone(h.Gaps)
	renamed := map[string]string{}
	for i, p := range d.Cards {
		card, err := p.Card()
		if err != nil {
			e.selected = i
			return fmt.Errorf("第 %d 张：%w", i+1, err)
		}
		words := 0
		for _, t := range strings.Fields(card.Front) {
			if hasLetters(t) {
				words++
			}
		}
		if n := len(p.Grammar); n > 0 && n != words && n != len(strings.Fields(card.Front)) {
			e.selected = i
			return fmt.Errorf("第 %d 张有 %d 个词，语法写了 %d 行", i+1, words, n)
		}
		old := e.ids[i]
		if old == "" || old == card.ID {
			continue
		}
		renamed[old] = card.ID
		if rec, ok := h.Progress[old]; ok {
			h.Progress[card.ID] = rec
			delete(h.Progress, old)
		}
		if gaps, ok := h.Gaps[old]; ok {
			delete(h.Gaps, old)
			if len(strings.Fields(card.Front)) == len(strings.Fields(strings.SplitN(old, "\x01", 2)[0])) {
				h.Gaps[card.ID] = gaps
			}
		}
	}
	if h.Active != nil && len(renamed) > 0 {
		run := *h.Active
		run.IDs = slices.Clone(run.IDs)
		for i, id := range run.IDs {
			if to := renamed[id]; to != "" {
				run.IDs[i] = to
			}
		}
		h.Active = &run
	}
	h.Decks = slices.Clone(h.Decks)
	at := slices.IndexFunc(h.Decks, func(old study.Deck) bool { return old.ID == d.ID })
	if at < 0 {
		h.Decks = append(h.Decks, d)
	} else {
		h.Decks[at] = d
	}
	if !a.apply(h) {
		return errors.New(a.message)
	}
	return nil
}

func (e *editor) editCards(c *ui.Context) {
	d := e.draft
	card := &d.Cards[e.selected]
	if e.grammarOf != e.selected {
		e.grammarOf = e.selected
		e.grammar = grammarSheet(*card)
	}
	field := func(label string, input func()) {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, label).FontSize(captionSize).TextColor(theme.TextMuted)
			input()
		})
	}
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		if iconButton(c, "上一张", iconArrowLeft, e.selected == 0) {
			e.selected--
		}
		ui.Textf(c, "%d / %d", e.selected+1, len(d.Cards)).TextColor(theme.TextMuted)
		if iconButton(c, "下一张", iconArrowRight, e.selected+1 >= len(d.Cards)) {
			e.selected++
		}
		ui.Spacer(c)
		if quiet(c, "添加卡片").Clicked() {
			d.Cards = append(d.Cards, study.Phrase{})
			e.ids = append(e.ids, "")
			e.selected = len(d.Cards) - 1
		}
		if quiet(c, "移除这张").Disabled(len(d.Cards) == 1).Clicked() {
			d.Cards = slices.Delete(d.Cards, e.selected, e.selected+1)
			e.ids = slices.Delete(e.ids, e.selected, e.selected+1)
			e.selected = min(e.selected, len(d.Cards)-1)
			e.grammarOf = -1
		}
	})
	ui.Scroll(c.Key(strconv.Itoa(e.grammarOf))).Grow(1).Gap(16).Padding(0, 0, 12).Children(func() {
		field("俄语，用 [ ] 标重音，例如 чит[а]ет", func() {
			if plain(ui.TextInput(c, &card.Ru)).Label("俄语").Height(actionHeight).Changed() {
				card.Sources = nil
			}
		})
		field("中文", func() { plain(ui.TextInput(c, &card.Zh)).Label("中文").Height(actionHeight) })
		field("逐词语法，每行一个词，例如 поезд=名词/阳性单数/主格", func() {
			if plain(ui.TextArea(c, &e.grammar)).Label("逐词语法").Height(112).Changed() {
				card.Grammar = nil
				for _, line := range strings.Split(e.grammar, "\n") {
					if line = strings.TrimSpace(line); line == "" {
						continue
					}
					if _, tags, ok := strings.Cut(line, "="); ok {
						line = tags
					}
					card.Grammar = append(card.Grammar, strings.Join(strings.FieldsFunc(line, func(r rune) bool { return r == '/' || r == '·' }), " · "))
				}
			}
		})
		field("提示", func() { plain(ui.TextArea(c, &card.Note)).Label("提示").Height(80) })
		field("分类", func() { plain(ui.TextInput(c, &card.Tag)).Label("分类").Height(actionHeight) })
	})
}

func grammarSheet(p study.Phrase) string {
	if len(p.Grammar) == 0 {
		return ""
	}
	fields := strings.Fields(strings.NewReplacer("[", "", "]", "").Replace(p.Ru))
	if len(fields) != len(p.Grammar) {
		fields = slices.DeleteFunc(fields, func(s string) bool { return !hasLetters(s) })
	}
	var lines []string
	for i, label := range p.Grammar {
		word := ""
		if i < len(fields) {
			word = strings.Trim(fields[i], ".,!?;:") + "="
		}
		lines = append(lines, word+label)
	}
	return strings.Join(lines, "\n")
}
