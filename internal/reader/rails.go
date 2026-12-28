package reader

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

// The rails stand beside the card on a wide window: the lessons on its left, the
// cards of this one and what there is to know about the answer on its right.
type rails struct {
	cards    ui.ListState
	at       string // the card the list last scrolled to
	home     string // the lesson the left rail last scrolled to
	tour     time.Time
	touring  bool
	from     position
	session  *study.Lesson
	sections []section
}

// section is the part of a session that comes from one lesson.
type section struct {
	lesson *study.Lesson
	cards  []int
}

// railMotion is a spring, so a rail called back halfway turns round where it is.
var railMotion = ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond}}

// The first visit plays the keys once: each side by itself, then both out and in.
var tour = []struct {
	at          time.Duration
	key         string
	left, right bool
}{
	{0, "", false, false},
	{1200 * time.Millisecond, "[", true, false},
	{2100 * time.Millisecond, "]", true, true},
	{3500 * time.Millisecond, `\`, false, false},
	{4600 * time.Millisecond, `\`, true, true},
}

const (
	tourEnd   = 8 * time.Second
	tourPress = 260 * time.Millisecond
	railFade  = 1.6 // it is all there before it stops, so the way it comes in shows
)

// railed reports whether l has rails here. A quiz has none, as they would give answers away.
func (a *App) railed(c *ui.Context, l *study.Lesson) bool {
	w, _ := c.Size()
	return w >= desktopMin && l.Module != "texts" && !a.focus && !a.quizzing(l)
}

// railsOpen tells which rails show now, on the tour or as the learner left them.
func (a *App) railsOpen(c *ui.Context) (left, right bool) {
	if !a.rails.touring || c.Preferences().ReduceMotion {
		return !a.Prefs.HideLeft, !a.Prefs.HideRight
	}
	step := a.tourStep(c)
	return tour[step].left, tour[step].right
}

func (a *App) tourStep(c *ui.Context) int {
	step := 0
	for i, s := range tour {
		if c.Now().Sub(a.rails.tour) >= s.at {
			step = i
		}
	}
	return step
}

func (a *App) setRails(left, right bool) {
	a.rails.touring = false
	a.setPrefs(func(p *prefs) { p.HideLeft, p.HideRight = !left, !right })
}

func (a *App) toggleRails(c *ui.Context) {
	left, right := a.railsOpen(c)
	a.setRails(!left && !right, !left && !right)
}

// steerRails takes the keys, and runs the tour until it ends or the learner gets to work.
func (a *App) steerRails(c *ui.Context) {
	left, right := a.railsOpen(c)
	switch {
	case a.key(c, ui.KeyBracketLeft):
		a.setRails(!left, right)
	case a.key(c, ui.KeyBracketRight):
		a.setRails(left, !right)
	case a.key(c, ui.KeyBackslash):
		a.toggleRails(c)
	}
	r := &a.rails
	if !a.SeenRails && !a.readOnly {
		h := a.history
		h.SeenRails = true
		if a.persist(h) && a.platform < 2 { // the keys mean nothing on a tablet
			r.touring, r.tour, r.from = true, c.Now(), a.current
		}
	}
	if !r.touring {
		return
	}
	past := c.Now().Sub(r.tour)
	if past >= tourEnd || a.current != r.from || a.revealed || a.sheetOpen || a.gapMode {
		r.touring = false
		return
	}
	next := tourEnd
	for _, s := range tour {
		for _, at := range []time.Duration{s.at, s.at + tourPress} {
			if at > past {
				next = min(next, at)
			}
		}
	}
	c.After(next - past)
}

// tourKeys names the keys over the card, each going down as its rail moves.
func (a *App) tourKeys(c *ui.Context) {
	if !a.rails.touring {
		return
	}
	step := a.tourStep(c)
	down := ""
	if !c.Preferences().ReduceMotion && c.Now().Sub(a.rails.tour) < tour[step].at+tourPress {
		down = tour[step].key
	}
	ui.Row(c.Key("rail keys")).Absolute().Top(36).LeftPercent(50).TranslatePercent(-50, 0).
		Background(fill).Radius(radius).Padding(8, 16, 8, 8).Gap(20).AlignItems(ui.Center).
		Transition(ui.ElementTransition{Duration: 240 * time.Millisecond, Enter: &ui.Motion{Y: -8}, Exit: &ui.Motion{Y: -8}}).
		Children(func() {
			for _, k := range [][2]string{{"[", "左侧"}, {`\`, "两侧"}, {"]", "右侧"}} {
				ui.Row(c.Key(k[0])).Gap(8).AlignItems(ui.Center).Children(func() {
					bg, fg := theme.Surface, theme.Text
					if down == k[0] {
						bg, fg = theme.Text, theme.Surface
					}
					press := ui.Animation{Duration: 120 * time.Millisecond}
					box := ui.Box(c).Size(28, 28).Radius(8).Center()
					box.Background(box.AnimateColor("cap", bg, press)).Children(func() {
						ui.Text(c, k[0]).FontSize(mutedSize).FontWeight(600).TextColor(box.AnimateColor("letter", fg, press))
					})
					ui.Text(c, k[1]).FontSize(mutedSize).TextColor(theme.TextMuted)
				})
			}
		})
}

func railRoom(c *ui.Context) float32 {
	w, _ := c.Size()
	return min(railWidth, max(railMin, w*0.2))
}

// rail builds one side. Its slot is the room the card leaves it: wide windows
// have that room anyway, so there the card stays still while the rail comes in.
func (a *App) rail(c *ui.Context, left, open bool, content func()) {
	w, _ := c.Size()
	w = min(w, desktopWidth) - 2*railEdge
	width := railRoom(c)
	full := width + railGap
	rest := min(full, (w-cardWidth)/2)
	rest = max(rest, railGap)

	key, side := "right rail", float32(1)
	label, hint := "右侧导航", "]"
	if left {
		key, side = "left rail", -1
		label, hint = "左侧导航", "["
	}
	slot := ui.Box(c.Key(key)).Shrink(0)
	target := float32(0)
	if open {
		target = 1
	}
	p := max(0, min(1, slot.AnimateTo("open", target, railMotion)))
	slot.Width(rest + (full-rest)*p)
	slot.Children(func() {
		if p > 0 {
			panel := ui.Column(c.Key("panel")).Absolute().Top(0).Bottom(0).Width(width).Padding(16, 0).
				Opacity(min(1, p*railFade)).Translate(side*railSlide*(1-p), 0)
			if left {
				panel.Right(railGap)
			} else {
				panel.Left(railGap)
			}
			panel.Children(content)
		}
		grip := ui.ButtonBase(c.Key("grip")).Label(label).KeepFocus().Absolute().Width(railGap).Height(gripArea).TopPercent(50).TranslatePercent(0, -50)
		if left {
			grip.Right(0)
		} else {
			grip.Left(0)
		}
		verb := "展开"
		if open {
			verb = "收起"
		}
		grip.Tooltip(verb + label + "  " + hint)
		color := railGrip
		if grip.Hovered() {
			color = theme.TextMuted
		}
		if grip.Children(func() { ui.Box(c).Size(4, 32).Radius(2).Background(color) }).Clicked() {
			l, r := a.railsOpen(c)
			if left {
				a.setRails(!l, r)
			} else {
				a.setRails(l, !r)
			}
		}
	})
}

// lessonsRail lists the lessons to go to. In a session they are the ones it was dealt from.
func (a *App) lessonsRail(c *ui.Context, l *study.Lesson) {
	var list []*study.Lesson
	var sections []section
	switch {
	case l == a.session:
		sections = a.sections()
	case l.Book > 0:
		list = a.library.Books[l.Book-1].Lessons[l.Module]
	default:
		for _, d := range a.library.Lessons {
			if d.Book == 0 && d.DeckID != "" {
				list = append(list, d)
			}
		}
	}
	ui.Row(c).Height(actionHeight).Shrink(0).Padding(0, 12).AlignItems(ui.Center).Children(func() {
		name, unit := "课次", "课"
		if l.Book == 0 && l != a.session {
			name, unit = "我的卡组", "组"
		}
		ui.Text(c, name).Bold().Grow(1)
		ui.Textf(c, "%d %s", len(list)+len(sections), unit).TextColor(theme.TextMuted).FontSize(captionSize)
	})
	ui.Scroll(c.Key(l.Path[:strings.LastIndexByte(l.Path, '/')+1])).Grow(1).MinHeight(0).Children(func() {
		if l != a.session {
			a.lessonRows(c, list, l)
			return
		}
		mixed := slices.ContainsFunc(sections, func(s section) bool { return lessonName(s.lesson) != lessonName(sections[0].lesson) })
		name := ""
		for _, s := range sections {
			if n := lessonName(s.lesson); mixed && n != name {
				name = n
				ui.Text(c.Key("of "+n), n).FontSize(captionSize).TextColor(theme.TextMuted).Padding(12, 12, 4)
			}
			here := slices.Contains(s.cards, a.current.Index)
			cards := make([]study.Card, len(s.cards))
			for j, i := range s.cards {
				cards[j] = l.Cards[i]
			}
			b := a.lessonRow(c, s.lesson, cards, here)
			if here && a.rails.home != s.lesson.Path {
				a.rails.home = s.lesson.Path
				b.ScrollIntoView()
			}
			if b.Clicked() && !here {
				a.move(l, a.nextIn(s))
			}
		}
	})
}

// nextIn is the first card of the section the learner has not graded in this session.
func (a *App) nextIn(s section) int {
	for _, i := range s.cards {
		if a.Active == nil || a.Active.Answers[a.session.Cards[i].ID] == 0 {
			return i
		}
	}
	return s.cards[0]
}

// sections sorts the cards of the session by lesson. A card kept by several
// lessons goes with the ones picked in the plan, or else with the card before it.
func (a *App) sections() []section {
	r := &a.rails
	if r.session == a.session {
		return r.sections
	}
	homes := map[string][]*study.Lesson{}
	for _, l := range a.library.Lessons {
		if l.Module != "texts" {
			for _, card := range l.Cards {
				homes[card.ID] = append(homes[card.ID], l)
			}
		}
	}
	var out []section
	at := map[*study.Lesson]int{}
	var last *study.Lesson
	for i, card := range a.session.Cards {
		found := homes[card.ID]
		if len(found) == 0 {
			continue
		}
		home := found[0]
		if j := slices.IndexFunc(found, func(l *study.Lesson) bool { return a.Plan.Units[l.DeckID] }); j >= 0 {
			home = found[j]
		}
		if last != nil && slices.Contains(found, last) {
			home = last
		}
		last = home
		j, ok := at[home]
		if !ok {
			j = len(out)
			at[home] = j
			out = append(out, section{lesson: home})
		}
		out[j].cards = append(out[j].cards, i)
	}
	r.session, r.sections = a.session, out
	return out
}

// cardsRail lists the cards in play, and holds the references once the answer is out.
func (a *App) cardsRail(c *ui.Context, l *study.Lesson, card study.Card, order []int) {
	labels := referenceLabels(card)
	cardsLabel := labels[len(labels)-1]
	// Phrase cards lead with what the learner is studying. Other cards still
	// start on the lesson's own list, with the references after it.
	if card.Phrase == nil {
		labels = append([]string{cardsLabel}, labels[:len(labels)-1]...)
	}
	at := slices.Index(labels, a.Prefs.Rail)
	if at < 0 {
		at = 0
	}
	picked := at
	ui.Column(c).Shrink(0).Padding(0, 12).Children(func() { picked = referenceTabs(c, labels, at) })
	if picked != at {
		a.setPrefs(func(p *prefs) { p.Rail = labels[picked] })
		at = picked
	}
	if labels[at] != cardsLabel {
		a.rails.at = ""
		if a.shown(l, card) {
			ui.Scroll(c.Key(labels[at]+card.ID)).Grow(1).MinHeight(0).Gap(12).Padding(0, 12).Children(func() { a.referenceBody(c, l, card, labels[at], railRoom(c)-24) })
		}
		return
	}
	group := l.Path
	if l == a.session {
		for _, s := range a.sections() {
			if slices.Contains(s.cards, a.current.Index) {
				order, group = s.cards, s.lesson.Path
				break
			}
		}
	}
	row := slices.Index(order, a.current.Index)
	if key := group + " " + strconv.Itoa(a.current.Index); key != a.rails.at {
		if old, _, _ := strings.Cut(a.rails.at, " "); old == group {
			a.rails.cards.ScrollIntoView(row)
		} else {
			a.rails.cards = ui.ListState{}
			a.rails.cards.ScrollTo(row, ui.Center)
		}
		a.rails.at = key
	}
	now := time.Now().UnixMilli()
	ui.List(c.Key(group), &a.rails.cards, len(order), func(j int) {
		i := order[j]
		item := l.Cards[i]
		text, more := a.prompt(l, item)
		b := ui.ButtonBase(c).Label(text).KeepFocus().FillWidth().MinHeight(actionHeight).Padding(8, 12).Gap(8).Radius(radius).Justify(ui.Start)
		color := theme.Text
		if i == a.current.Index {
			b.Background(theme.Surface)
			color = theme.Accent
		}
		if b.Children(func() {
			ui.Column(c).Grow(1).Width(0).AlignItems(ui.Start).Gap(4).Children(func() {
				ui.Text(c, text).Font(russian).LineHeight(1.4).TextColor(color).MaxLines(2)
				if more != "" {
					ui.Text(c, more).Font(russian).FontSize(captionSize).TextColor(theme.TextMuted)
				}
			})
			gradeDot(c, a.Progress[item.ID], now)
		}).Clicked() && i != a.current.Index {
			a.show(l, i)
		}
	}).Grow(1).MinHeight(0)
}

// prompt is the side of the card the learner sees first, so that the list never
// gives an answer away. Reading both sides at once shows them both here too.
func (a *App) prompt(l *study.Lesson, card study.Card) (text, more string) {
	front := card.Front
	if marks := a.Gaps[card.ID]; len(marks) > 0 && a.mode(l) != both {
		words := tokens(card)
		parts := make([]string, len(words))
		for i, t := range words {
			parts[i] = t.text
			if slices.Contains(marks, i) {
				parts[i] = "···"
			}
		}
		front = strings.Join(parts, " ")
	}
	// Words to put in order are Russian already, so they only go one way.
	oneWay := card.Exercise != nil || card.Tag == "连词成句"
	switch {
	case a.mode(l) == both && card.Exercise == nil:
		return front, card.Back
	case a.mode(l) == flipped && !oneWay:
		return card.Back, ""
	}
	return front, ""
}

func gradeDot(c *ui.Context, rec record, now int64) {
	if rec.Grade == 0 {
		return
	}
	dot := ui.Box(c).Size(8, 8).Radius(4).Shrink(0).Background(theme.TextMuted)
	if due(rec, now) {
		dot.Background(theme.Accent)
	}
}
