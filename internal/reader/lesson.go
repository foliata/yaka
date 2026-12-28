package reader

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

type returnCard struct {
	position
	revealed bool
	tab      int
}

func (a *App) start(l *study.Lesson, i int) {
	a.source = nil
	if l != a.session && l.Module != "texts" && !slices.Contains(a.order(l), i) {
		a.clearScope()
	}
	a.move(l, i)
	a.router.Push(l.Path)
}

func (a *App) move(l *study.Lesson, i int) {
	a.revealed = false
	a.reference = 0
	a.undo = nil
	a.stayed = false
	a.word = -1
	a.jumping = false
	clear(a.opened)
	if a.current.Path != l.Path {
		a.filter = ""
	}
	i = max(0, min(i, len(l.Cards)-1))
	if l.Book > 0 {
		a.bookID = l.Book
	}
	if l.Module == "texts" {
		a.current = position{l.Path, i}
		return
	}
	a.remember(l.Path, i)
}

func (a *App) study(c *ui.Context, l *study.Lesson) {
	if a.source != nil && a.source.Path == l.Path {
		s := a.source
		a.source = nil
		a.move(l, s.Index)
		a.revealed, a.reference = s.revealed, s.tab
	}
	if l == a.session && a.Active != nil && a.current.Path != l.Path {
		a.move(l, a.Active.Index)
	}
	if a.current.Path != l.Path || a.current.Index < 0 || a.current.Index >= len(l.Cards) {
		a.move(l, a.Positions[l.Path].Index)
	}
	if l.Module == "texts" {
		a.reading(c, l)
		return
	}
	if l.Book > 0 {
		a.bookID = l.Book
	}
	order := a.order(l)
	at := slices.Index(order, a.current.Index)
	if at < 0 && len(order) > 0 {
		at = 0
		for j, i := range order {
			if i >= a.current.Index && !a.Prefs.Shuffle {
				at = j
				break
			}
		}
		a.move(l, order[at])
	}
	w, h := c.Size()
	large := w >= desktopMin
	railed := a.railed(c, l)
	wide := railed && l.Book > 0
	i := a.current.Index
	card := l.Cards[i]
	if railed {
		a.steerRails(c)
	}
	left, right := a.railsOpen(c)
	switch {
	case wide:
		ui.Row(c).Height(headerHeight).Padding(0, railEdge+12).AlignItems(ui.Center).Gap(12).Children(func() {
			a.barTitle(c, l, !left)
			if ui.ButtonBase(c).Label("返回").Gap(12).Height(actionHeight).Children(func() {
				image(c, a.logo).Size(36, 36)
				ui.Text(c, "Yaka").Bold().FontSize(18)
			}).Clicked() || a.key(c, ui.KeyEscape) {
				a.back()
			}
			ui.Spacer(c)
			a.modules(c, l)
			a.more(c)
		})
	case a.focus:
		ui.Row(c).Height(headerHeight).Padding(0, 8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			if iconButton(c, "退出专注", iconX, false) || a.key(c, ui.KeyEscape) {
				a.setFocus(false)
			}
		})
	default:
		bar := float32(8)
		if railed {
			bar = railEdge
		}
		title := fullTitle(l)
		sheet := "选择课次"
		if l.Book == 0 {
			sheet = ""
		}
		if card.Exercise != nil && l != a.session {
			title = l.Title + " · " + card.Exercise.SecTitle
		}
		ui.Column(c).Padding(0, bar).Children(func() { a.topBar(c, title, sheet, false) })
	}
	a.shortcuts(c, l, i, at, order)
	stage := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Justify(ui.Center)
	if railed {
		stage.Padding(0, railEdge)
	}
	stage.Children(func() {
		if railed {
			a.rail(c, true, left, func() { a.lessonsRail(c, l) })
		}
		center := ui.Column(c).Width(0).Grow(1).MinWidth(0)
		if large && !a.focus {
			center.Padding(16, 0).MaxWidth(cardWidth)
		}
		center.Children(func() {
			panel := ui.Column(c).Fill().Background(c.Theme().Surface).Clip()
			if large && !a.focus {
				panel.Radius(panelRadius)
			}
			if len(order) == 0 {
				panel.Center().Gap(12).Children(func() { a.nothing(c) })
				return
			}
			a.swipe(panel, l, at, order)
			shown := a.shown(l, card)
			panel.Children(func() {
				if !a.focus {
					ui.Box(c).Height(3).WidthPercent(100 * float32(at+1) / float32(len(order))).Background(stressColor).Radius(2)
				}
				side := railed || a.focus || a.quizzing(l)
				var refHeight float32
				if !side && shown && card.Phrase != nil && h >= 580 {
					refHeight = min(240, h*0.27)
				}
				ui.Scroll(c.Key(l.Path + strconv.Itoa(i))).Grow(1).MinHeight(0).Children(func() {
					height := h - headerHeight - 3 - 2*actionHeight - 44 - refHeight
					if large {
						height -= 32
					}
					ui.Column(c).MinHeight(max(0, height)).Justify(ui.Center).Gap(12).Padding(20, gutter).Children(func() { a.question(c, l, card, large) })
					if !side && shown && refHeight == 0 {
						ui.Column(c).Padding(32, 16, 16).Gap(12).Children(func() { a.references(c, l, card, false) })
					}
				})
				ui.Column(c).Gap(12).Padding(8, gutter, 24).FillWidth().MaxWidth(actionWidth + 2*gutter).AlignSelf(ui.Center).Children(func() {
					switch {
					case a.gapMode:
						ui.Row(c).Height(actionHeight).Center().Children(func() { caption(c, "点一下要记的词") })
						if primary(c, "挖好了").Clicked() {
							a.gapMode = false
						}
					case a.quizzing(l):
						a.quizActions(c, l, i, large)
					default:
						a.pager(c, l, at, order)
						a.actions(c, l, i, large, shown)
					}
				})
				if refHeight > 0 {
					ui.Column(c).Height(refHeight).Padding(0, gutter, 12).Gap(8).Children(func() { a.references(c, l, card, true) })
				}
			})
			if railed {
				a.tourKeys(c)
			}
		})
		if railed {
			a.rail(c, false, right, func() {
				if len(order) > 0 {
					a.cardsRail(c, l, card, order)
				}
			})
		}
	})
}

// barTitle names the lesson in the bar while the rail that shows it is away.
func (a *App) barTitle(c *ui.Context, l *study.Lesson, on bool) {
	if !on {
		return
	}
	w, _ := c.Size()
	title := fullTitle(l)
	if ui.ButtonBase(c.Key("bar title")).Label(title).KeepFocus().Absolute().Top(8).LeftPercent(50).TranslatePercent(-50, 0).
		MaxWidth(min(w, desktopWidth) - 720).Height(actionHeight).Gap(4).
		Transition(ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}}).
		Children(func() {
			ui.Text(c, title).FontSize(bodySize).FontWeight(600).SingleLine().MinWidth(0).Shrink(1)
			ui.Icon(c, iconChevronDown).Size(16, 16).TextColor(theme.TextMuted)
		}).Clicked() {
		a.openSheet("选择课次")
	}
}

func (a *App) setFocus(on bool) {
	a.focus = on
	a.focusMode = forward
	a.revealed = false
	a.sheetOpen = false
}

func (a *App) nothing(c *ui.Context) {
	text := "这一课没有待复习的卡片"
	switch {
	case a.filter != "":
		text = "没有找到「" + a.filter + "」"
	case a.Prefs.Scope == scopeNew:
		text = "这一课都学过了"
	}
	ui.Text(c, text).FontSize(18)
	if quiet(c, "看本课全部").Clicked() {
		a.clearScope()
	}
}

func (a *App) shortcuts(c *ui.Context, l *study.Lesson, i, at int, order []int) {
	if len(order) == 0 || a.sheetOpen {
		return
	}
	card := l.Cards[i]
	if a.gapMode {
		if a.key(c, ui.KeyG) {
			a.gapMode = false
		}
		return
	}
	if a.quizzing(l) {
		return
	}
	switch {
	case a.key(c, ui.KeySpace):
		a.revealed = !a.revealed
	case a.key(c, ui.KeyLeft):
		a.step(l, at, order, -1)
	case a.key(c, ui.KeyRight):
		a.step(l, at, order, 1)
	case a.key(c, ui.KeyM):
		a.rate(l, i, 3)
	case a.key(c, ui.KeyR):
		a.rate(l, i, 1)
	case a.key(c, ui.KeyF):
		a.setFocus(!a.focus)
	case a.key(c, ui.KeyS) && card.Phrase != nil:
		a.setPrefs(func(p *prefs) { p.Tap = !p.Tap })
	case a.key(c, ui.KeyG) && card.Phrase != nil:
		a.gapMode = true
	case !c.FocusTakesText() && c.Shortcut(ui.Shift, ui.KeySlash):
		a.openSheet("快捷键")
	case a.undo != nil && !c.FocusTakesText() && c.Shortcut(ui.Cmd, ui.KeyZ):
		a.undoRate(l)
	default:
		for g := range 4 {
			if a.key(c, ui.Key1+ui.Key(g)) {
				a.rate(l, i, g+1)
				return
			}
		}
	}
}

// step turns the page. Past the last card it offers the next lesson.
func (a *App) step(l *study.Lesson, at int, order []int, by int) {
	to := at + by
	if to < 0 {
		return
	}
	if to < len(order) {
		a.move(l, order[to])
		return
	}
	if l != a.session {
		a.openSheet("本课完成")
	}
}

// swipe turns the page with a finger, as a mouse drag selects text.
func (a *App) swipe(panel ui.Element, l *study.Lesson, at int, order []int) {
	if a.sheetOpen || a.gapMode || a.quizzing(l) {
		return
	}
	touches := panel.Touches()
	if len(touches) != 1 || touches[0].Phase != ui.TouchEnded {
		return
	}
	dx, dy := touches[0].X-touches[0].StartX, touches[0].Y-touches[0].StartY
	if max(dy, -dy) >= 42 {
		return
	}
	if dx < -52 {
		a.step(l, at, order, 1)
	} else if dx > 52 {
		a.step(l, at, order, -1)
	}
}

func stressed(c *ui.Context, text string) ui.Element {
	accent := stressColor
	if c.Theme().Dark {
		accent = focusStress
	}
	var spans []ui.Span
	start := 0
	for i, r := range text {
		end := i + utf8.RuneLen(r)
		if r == '́' || (r != 'ё' && r != 'Ё' && !strings.HasPrefix(text[end:], "́")) {
			continue
		}
		if strings.HasPrefix(text[end:], "́") {
			end += len("́")
		}
		if start < i {
			spans = append(spans, ui.Span{Text: text[start:i]})
		}
		spans = append(spans, ui.Span{Text: text[i:end], Color: accent})
		start = end
	}
	if start < len(text) {
		spans = append(spans, ui.Span{Text: text[start:]})
	}
	return ui.RichText(c, spans...).Font(russian)
}

func (a *App) question(c *ui.Context, l *study.Lesson, card study.Card, large bool) {
	if card.Exercise != nil {
		a.exercise(c, l, card, large)
		return
	}
	word := strings.HasPrefix(card.ID, "w:")
	tr := strings.HasPrefix(card.ID, "tr:")
	shown := a.shown(l, card)
	russianFirst := a.mode(l) != flipped
	if tr {
		// Words to put in order are Russian already, so they only go one way.
		russianFirst = !russianFirst && card.Tag != "连词成句"
	}
	if canSpeak && !a.gapMode && (shown || russianFirst && len(a.Gaps[card.ID]) == 0) {
		text := card.Front
		if tr {
			text = card.Back
		}
		a.speaker(c, text, card.Sound())
	}
	ru := func(front bool) {
		if tr {
			a.translation(c, card, textSize(card.Back, false, large, front), shown)
			return
		}
		size := textSize(card.Front, word, large, front)
		if card.Phrase != nil {
			a.phrase(c, card, size, shown, a.quizzing(l)) // a quiz gives no hints
			return
		}
		stressed(c, card.Front).FontSize(size).LineHeight(1.4).TextAlign(ui.Center).Selectable()
		caption(c, card.Note)
	}
	zh := func(front bool) {
		text := card.Back
		size := float32(22)
		if tr {
			text = card.Front
		}
		if front {
			size = textSize(text, false, large, true)
		}
		stressed(c, text).FontSize(size).LineHeight(1.5).TextAlign(ui.Center).Selectable()
	}
	if russianFirst {
		ru(true)
	} else {
		zh(true)
	}
	if tr && card.Tag == "连词成句" {
		caption(c, card.Note)
	}
	if !shown {
		return
	}
	ui.Box(c).Height(4)
	if russianFirst {
		zh(false)
	} else {
		ru(false)
	}
	if !word && !(tr && card.Tag == "连词成句") {
		caption(c, card.Note)
	}
	if len(card.Variants) > 0 {
		label := "同义"
		if tr {
			label = "也可以说"
		}
		ui.Column(c).AlignItems(ui.Center).Gap(4).Padding(8, 0, 0).Children(func() {
			ui.Text(c, label).FontSize(captionSize).TextColor(c.Theme().TextMuted)
			for _, v := range card.Variants {
				stressed(c, v).FontSize(17).LineHeight(1.5).TextAlign(ui.Center).Selectable()
			}
		})
	}
}

// textSize keeps short words large and long sentences readable.
func textSize(text string, word, large, front bool) float32 {
	n := utf8.RuneCountInString(study.Plain(text))
	size := float32(28)
	switch {
	case word && n <= 10:
		size = 44
	case word:
		size = 32
	case n > 32:
		size = 20
	case n > 20:
		size = 24
	}
	if large {
		size *= 1.4
	}
	if !front {
		size = max(20, size*0.8)
	}
	return float32(int(size))
}

// translation underlines the words the exercise asks for once the answer is out.
func (a *App) translation(c *ui.Context, card study.Card, size float32, shown bool) {
	if left, right, ok := strings.Cut(card.Back, card.Key); ok && card.Key != "" && shown {
		ui.RichText(c, ui.Span{Text: left}, ui.Span{Text: card.Key, Underline: true, DecorationColor: c.Theme().Accent, UnderlineOffset: 5}, ui.Span{Text: right}).
			Font(russian).FontSize(size).LineHeight(1.5).TextAlign(ui.Center).Selectable()
		return
	}
	stressed(c, card.Back).FontSize(size).LineHeight(1.5).TextAlign(ui.Center).Selectable()
}

func (a *App) exercise(c *ui.Context, l *study.Lesson, card study.Card, large bool) {
	q := card.Exercise
	text := q.Full
	if text == "" {
		text = card.Back
	}
	if canSpeak && a.revealed {
		a.speaker(c, text, card.Sound())
	}
	size := textSize(card.Front, false, large, true)
	left, right, blank := strings.Cut(card.Front, "___")
	cue := ""
	if q.Cue != "" && !strings.Contains(card.Front, q.Cue) {
		cue = "（" + q.Cue + "）"
	}
	spans := []ui.Span{{Text: card.Front}}
	if blank && a.revealed {
		spans = []ui.Span{{Text: left}, {Text: card.Back, Color: c.Theme().Accent, Weight: 700, Underline: true}, {Text: right}}
	}
	ui.RichText(c, spans...).Font(russian).FontSize(size).LineHeight(1.5).TextAlign(ui.Center).Selectable()
	if cue != "" {
		ui.Text(c, cue).Font(russian).FontSize(max(16, size*0.7)).LineHeight(1.5).TextAlign(ui.Center).TextColor(c.Theme().TextMuted).Selectable()
	}
	if a.mode(l) == flipped {
		ui.Text(c, q.Zh).FontSize(bodySize).LineHeight(1.5).TextAlign(ui.Center).Selectable()
	}
	caption(c, q.HintNote)
	if !a.revealed {
		return
	}
	line := func(text string) ui.Element {
		return ui.Text(c, text).Font(russian).LineHeight(1.6).Selectable()
	}
	ui.Column(c).Gap(12).FillWidth().MaxWidth(actionWidth).AlignSelf(ui.Center).Padding(8, 0, 0).Children(func() {
		if !blank {
			line(card.Back).FontSize(titleSize).Bold().TextColor(c.Theme().Accent)
			line(q.Full).FontSize(18)
		}
		if a.mode(l) != flipped && q.Zh != "" {
			line(q.Zh).FontSize(bodySize)
		}
		if q.Rule != "" {
			line(q.Rule).FontSize(15)
		}
		if q.Note != "" {
			line(q.Note).FontSize(15).TextColor(c.Theme().TextMuted)
		}
		if q.Trap != "" {
			ui.RichText(c, ui.Span{Text: "易错  ", Color: c.Theme().Accent, Weight: 600}, ui.Span{Text: q.Trap}).Font(russian).FontSize(15).LineHeight(1.6).Selectable()
		}
		if q.Src != "" && q.Src != q.Note {
			line(q.Src).FontSize(captionSize).TextColor(c.Theme().TextMuted)
		}
	})
}

// speaker reads the text aloud, and stays lit while it does.
func (a *App) speaker(c *ui.Context, text, audio string) {
	b := ui.ButtonBase(c.Key("speak "+text)).Label("朗读").KeepFocus().Size(actionHeight, actionHeight).AlignSelf(ui.Center)
	if b.Children(func() {
		icon := ui.Icon(c, iconVolume2).Size(18, 18)
		if a.speaking == text {
			icon.TextColor(c.Theme().Accent)
		}
	}).Clicked() {
		a.speak(text, audio)
	}
}

func (a *App) speak(text, audio string) {
	a.speaking = text
	speak(study.Plain(text), audio, func() {
		if a.speaking == text {
			a.speaking = ""
		}
	}, a.Window)
}

func caption(c *ui.Context, s string) {
	if strings.TrimSpace(s) != "" {
		ui.Text(c, s).Font(russian).FontSize(mutedSize).TextColor(c.Theme().TextMuted).LineHeight(1.5).TextAlign(ui.Center).Selectable()
	}
}

func (a *App) pager(c *ui.Context, l *study.Lesson, at int, order []int) {
	ui.Row(c).Height(actionHeight).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(72)
		ui.Row(c).Grow(1).Gap(4).Center().Children(func() {
			if iconButton(c, "上一页", iconArrowLeft, at == 0) {
				a.step(l, at, order, -1)
			}
			a.counter(c, l, at, order)
			if at+1 < len(order) || l != a.session {
				if iconButton(c, "下一页", iconArrowRight, false) {
					a.step(l, at, order, 1)
				}
			} else if quiet(c, "完成").Clicked() {
				h := a.history
				h.Active = nil
				h.Last = position{}
				if a.persist(h) {
					a.back()
				}
			}
		})
		ui.Row(c).Width(72).Justify(ui.End).Children(func() {
			if a.undo != nil && a.undo.path == l.Path && quiet(c, "撤销").Clicked() {
				a.undoRate(l)
			}
		})
	})
}

// counter turns into a field when tapped, to jump to a card by its number.
func (a *App) counter(c *ui.Context, l *study.Lesson, at int, order []int) {
	if !a.jumping {
		label := strconv.Itoa(at+1) + " / " + strconv.Itoa(len(order))
		if ui.ButtonBase(c).Label(label).Height(actionHeight).Padding(0, 12).Tooltip("跳到第几张").Children(func() {
			ui.Text(c, label).TextColor(c.Theme().TextMuted)
		}).Clicked() {
			a.jumping = true
			a.jump = ""
		}
		return
	}
	field := plain(ui.TextInput(c, &a.jump)).Label("跳到第几张").Placeholder(strconv.Itoa(at + 1)).Keyboard(ui.KeyboardNumber).AutoFocus().Width(72).Height(actionHeight)
	if field.Submitted() || field.FocusLeft() {
		a.jumping = false
		if n, err := strconv.Atoi(strings.TrimSpace(a.jump)); err == nil {
			a.move(l, order[max(0, min(n, len(order))-1)])
		}
	}
}

func (a *App) actions(c *ui.Context, l *study.Lesson, i int, large, shown bool) {
	if !shown {
		if primary(c, "显示答案").Clicked() {
			a.revealed = true
		}
		return
	}
	ui.Row(c).Gap(8).Children(func() {
		for j, label := range []string{"忘了", "模糊", "记得", "轻松"} {
			key := ""
			if large {
				key = strconv.Itoa(j + 1)
			}
			if choice(c, label, key, a.Progress[l.Cards[i].ID].Grade == j+1) {
				a.rate(l, i, j+1)
				return
			}
		}
	})
}

func choice(c *ui.Context, label, key string, on bool) bool {
	return ui.ButtonBase(c.Key(label)).Label(label).Height(actionHeight).Grow(1).Width(0).Background(soft(c)).Radius(radius).Gap(8).Children(func() {
		t := ui.Text(c, label).FontWeight(500)
		if on {
			t.TextColor(c.Theme().Accent)
		}
		if key != "" {
			ui.Text(c, key).FontSize(11).TextColor(c.Theme().TextMuted)
		}
	}).Clicked()
}

func (a *App) quizActions(c *ui.Context, l *study.Lesson, i int, large bool) {
	right, wrong, skipped := a.tally()
	score := "答对 " + strconv.Itoa(right) + " · 答错 " + strconv.Itoa(wrong)
	if skipped > 0 {
		score += " · 跳过 " + strconv.Itoa(skipped)
	}
	ui.Row(c).Height(actionHeight).Gap(12).Center().Children(func() {
		ui.Text(c, strconv.Itoa(i+1)+" / "+strconv.Itoa(len(l.Cards)))
		if right+wrong+skipped > 0 {
			ui.Text(c, score).TextColor(theme.TextMuted)
		}
	})
	keys := []string{"", ""}
	if large {
		keys = []string{"1", "2"}
	}
	ui.Row(c).Gap(8).Children(func() {
		if !a.revealed {
			if choice(c, "跳过", "", false) {
				a.answer(l, i, quizSkipped)
			} else if primary(c, "显示答案").Width(0).Grow(2).Clicked() || a.key(c, ui.KeySpace) || a.key(c, ui.KeyEnter) {
				a.revealed = true
			}
			return
		}
		if choice(c, "不记得", keys[0], false) || a.key(c, ui.Key1) {
			a.answer(l, i, quizWrong)
		} else if choice(c, "记得", keys[1], false) || a.key(c, ui.Key2) {
			a.answer(l, i, quizRight)
		}
	})
}
