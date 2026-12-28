//go:build js

package web

import (
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// MyGo 0.11.1 draws on a canvas in browsers and tells assistive technology nothing.
// cmd/site adds this file to it for the browser build: the window's access tree
// becomes elements of the page lying over the canvas, where screen readers and the
// browser's own search find the text. They are transparent and let the pointer through.

// accessRest is how long the content keeps still before the page follows it.
const accessRest = 120 * time.Millisecond

// accessLag is how far the page falls behind content that never rests.
const accessLag = 1500 * time.Millisecond

// accessDelay leaves the opening frames to the card.
const accessDelay = 400 * time.Millisecond

type accessPage struct {
	root    js.Value
	live    js.Value // reads news out
	nodes   map[uint64]*accessElement
	tree    *platform.AccessTree
	timer   *time.Timer
	pending bool
	since   time.Time // when the oldest change not yet written came
	press   js.Func
}

type accessElement struct {
	el   js.Value
	node platform.AccessNode
	at   int
	up   uint64
	seen bool
}

var accessRoles = map[platform.AccessRole]string{
	platform.RoleGroup: "group", platform.RoleButton: "button", platform.RoleLink: "link", platform.RoleCheckBox: "checkbox",
	platform.RoleRadio: "radio", platform.RoleSwitch: "switch", platform.RoleSlider: "slider", platform.RoleProgress: "progressbar",
	platform.RoleTextField: "textbox", platform.RoleImage: "img", platform.RoleList: "list", platform.RoleListItem: "listitem",
	platform.RoleDialog: "dialog", platform.RoleTabList: "tablist", platform.RoleTab: "tab", platform.RoleTabPanel: "tabpanel",
	platform.RoleRadioGroup: "radiogroup", platform.RoleStatus: "status", platform.RoleAlert: "alert", platform.RoleHeading: "heading",
	platform.RoleRegion: "region", platform.RoleNavigation: "navigation", platform.RoleMain: "main", platform.RoleToggleButton: "button",
}

// startAccess asks the content to describe its frames.
func (s *surface) startAccess() {
	if s.closed || s.access != nil {
		return
	}
	doc := js.Global().Get("document")
	p := &accessPage{nodes: map[uint64]*accessElement{}, root: doc.Call("createElement", "div")}
	p.root.Set("id", "mygo-access")
	p.root.Set("lang", "zh-CN")
	p.live = doc.Call("createElement", "div")
	p.live.Call("setAttribute", "aria-live", "polite")
	s.canvas.Call("setAttribute", "aria-hidden", "true")
	s.access = p
	s.w.el.Call("append", p.root, p.live)
	p.press = js.FuncOf(func(_ js.Value, args []js.Value) any {
		target := args[0].Get("target").Call("closest", "[data-id]")
		if !target.Truthy() {
			return nil
		}
		id, _ := strconv.ParseUint(target.Get("dataset").Get("id").String(), 10, 64)
		s.w.b.sync(func() {
			if !s.closed {
				s.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: id, Action: platform.AccessPress})
			}
		})
		return nil
	})
	p.root.Call("addEventListener", "click", p.press)
	s.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
}

// UpdateAccessibility keeps the newest tree and writes it once the content rests, as
// touching the page every frame would cost a scroll its smoothness.
func (s *surface) UpdateAccessibility(t *platform.AccessTree) {
	p := s.access
	if p == nil {
		return
	}
	p.tree = t
	if p.pending {
		if time.Since(p.since) < accessLag {
			p.timer.Reset(accessRest)
		}
		return
	}
	p.pending = true
	p.since = time.Now()
	p.timer = time.AfterFunc(accessRest, func() {
		s.w.b.sync(func() {
			p.pending = false
			if !s.closed {
				p.write()
			}
		})
	})
}

func (p *accessPage) write() {
	doc := js.Global().Get("document")
	for _, e := range p.nodes {
		e.seen = false
	}
	place := map[uint64]int{} // the next free place under each parent
	for i := range p.tree.Nodes {
		n := p.tree.Nodes[i]
		up, box := uint64(0), platform.RectF{}
		under := p.root
		if n.Parent >= 0 {
			parent := &p.tree.Nodes[n.Parent]
			up, box = parent.ID, parent.Bounds
			under = p.nodes[up].el
		}
		e := p.nodes[n.ID]
		fresh := e == nil
		if fresh {
			e = &accessElement{el: doc.Call("createElement", "div")}
			e.el.Get("dataset").Set("id", strconv.FormatUint(n.ID, 10))
			p.nodes[n.ID] = e
		}
		at := place[up]
		place[up]++
		if fresh || e.up != up || e.at != at {
			under.Call("insertBefore", e.el, under.Get("children").Index(at))
			e.up, e.at = up, at
		}
		e.seen = true
		e.fill(n, box, fresh)
	}
	for id, e := range p.nodes {
		if !e.seen {
			e.el.Call("remove")
			delete(p.nodes, id)
		}
	}
	for _, text := range append(p.tree.Alerts, p.tree.Announcements...) {
		p.live.Set("textContent", text)
	}
}

func (e *accessElement) fill(n platform.AccessNode, box platform.RectF, fresh bool) {
	old := e.node
	e.node = n
	n.Bounds.X -= box.X
	n.Bounds.Y -= box.Y
	set := func(name, value, before string) {
		if fresh && value != "" || !fresh && value != before {
			if value == "" {
				e.el.Call("removeAttribute", name)
			} else {
				e.el.Call("setAttribute", name, value)
			}
		}
	}
	style := func(n platform.AccessNode) string {
		b := n.Bounds
		var s strings.Builder
		for _, kv := range [...]struct {
			k string
			v float64
		}{{"left:", b.X}, {"px;top:", b.Y}, {"px;width:", b.W}, {"px;height:", b.H}} {
			s.WriteString(kv.k)
			s.WriteString(strconv.FormatFloat(kv.v, 'f', 1, 64))
		}
		return s.String() + "px"
	}
	e.node.Bounds = n.Bounds
	set("style", style(n), style(old))
	if text := n.Role == platform.RoleText; text {
		if fresh || n.Label != old.Label {
			e.el.Set("textContent", n.Label)
		}
	} else {
		set("role", accessRoles[n.Role], accessRoles[old.Role])
		set("aria-label", n.Label, old.Label)
		set("aria-valuetext", n.Value, old.Value)
	}
	flag := func(s platform.AccessStates, bit platform.AccessStates, able bool) string {
		if s&bit != 0 {
			return "true"
		} else if able {
			return "false"
		}
		return ""
	}
	set("aria-disabled", flag(n.States, platform.AccessDisabled, false), flag(old.States, platform.AccessDisabled, false))
	set("aria-checked", flag(n.States, platform.AccessChecked, checks(n.Role)), flag(old.States, platform.AccessChecked, checks(old.Role)))
	focusable := func(n platform.AccessNode) string {
		if n.Actions&platform.ActionPress != 0 {
			return "-1"
		}
		return ""
	}
	set("tabindex", focusable(n), focusable(old))
}

func checks(r platform.AccessRole) bool {
	return r == platform.RoleCheckBox || r == platform.RoleRadio || r == platform.RoleSwitch
}
