// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// A tab can be split into panes, each a shell of its own. Every pane is a
// *tab (it has a terminal, a folder, a prompt…); the tab's first pane is
// the one in m.tabs, and keeps the tab's name, pin and colour. A split
// tab's panes share a paneGroup: a tree of splits, and the pane with the
// keyboard. m.cur() is that pane.

// splitNode is a pane (a leaf), or a split in two.
type splitNode struct {
	pane  *tab
	down  bool    // b is below a; otherwise beside it
	ratio float64 // a's share of the room
	a, b  *splitNode
}

// paneGroup is a split tab's panes.
type paneGroup struct {
	root  *splitNode
	focus *tab
	zoom  bool // the focused pane fills the tab for now
}

// rect is a part of the pane area, in cells.
type rect struct{ x, y, w, h int }

func (r rect) has(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }

// paneRect is a pane and where it's drawn.
type paneRect struct {
	t *tab
	r rect
}

// divider is the line between the two sides of split, which takes up r
// (a column, or a row when split.down) in a split that takes up all.
type divider struct {
	r, all rect
	split  *splitNode
}

// leaves are the panes under n, left to right and top to bottom.
func (n *splitNode) leaves() []*tab {
	if n == nil {
		return nil
	}
	if n.pane != nil {
		return []*tab{n.pane}
	}
	return append(n.a.leaves(), n.b.leaves()...)
}

// path is the nodes from n down to t's leaf, or nil.
func (n *splitNode) path(t *tab) []*splitNode {
	if n == nil {
		return nil
	}
	if n.pane == t {
		return []*splitNode{n}
	}
	if n.pane != nil {
		return nil
	}
	for _, c := range []*splitNode{n.a, n.b} {
		if p := c.path(t); p != nil {
			return append([]*splitNode{n}, p...)
		}
	}
	return nil
}

// layoutSplit places n's panes and dividers in r. Each side gets a cell
// at least, whatever the ratio.
func layoutSplit(n *splitNode, r rect, panes *[]paneRect, divs *[]divider) {
	if n.pane != nil {
		*panes = append(*panes, paneRect{n.pane, r})
		return
	}
	size := r.w
	if n.down {
		size = r.h
	}
	a := int(float64(size-1)*n.ratio + 0.5)
	a = max(1, min(a, size-2))
	if size < 3 {
		a = max(0, size-1) // no room: b gets nothing to speak of
	}
	ra, rd, rb := r, r, r
	if n.down {
		ra.h, rd.y, rd.h = a, r.y+a, 1
		rb.y, rb.h = r.y+a+1, max(1, r.h-a-1)
	} else {
		ra.w, rd.x, rd.w = a, r.x+a, 1
		rb.x, rb.w = r.x+a+1, max(1, r.w-a-1)
	}
	layoutSplit(n.a, ra, panes, divs)
	*divs = append(*divs, divider{r: rd, all: r, split: n})
	layoutSplit(n.b, rb, panes, divs)
}

// host is the current tab: the first pane, which keeps the tab's name,
// pin and colour.
func (m *model) host() *tab {
	if m.active < 0 || m.active >= len(m.tabs) {
		return nil
	}
	return m.tabs[m.active]
}

// panesOf are the panes of the tab whose first pane is h.
func panesOf(h *tab) []*tab {
	if h.group == nil {
		return []*tab{h}
	}
	return h.group.root.leaves()
}

// hostLabel is the tab bar's name for the tab whose first pane is h: its
// name, or what's in the pane with the keyboard.
func (m *model) hostLabel(h *tab) string {
	if h.name == "" && h.group != nil && h.group.focus != nil {
		return m.tabLabel(h.group.focus)
	}
	return m.tabLabel(h)
}

// hostState is the state the tab's icon shows: its most important pane's.
func (m *model) hostState(h *tab) state {
	s := stIdle
	for _, p := range panesOf(h) {
		s = max(s, m.tabState(p))
	}
	return s
}

// allPanes is every pane of every tab.
func (m *model) allPanes() []*tab {
	var out []*tab
	for _, h := range m.tabs {
		out = append(out, panesOf(h)...)
	}
	return out
}

// hostOf is the tab pane t is in, and its index; nil, -1 if none.
func (m *model) hostOf(t *tab) (*tab, int) {
	for i, h := range m.tabs {
		if h == t {
			return h, i
		}
		if h.group != nil && h.group.root.path(t) != nil {
			return h, i
		}
	}
	return nil, -1
}

// paneLayout is where the panes of the tab h go in the pane area, and
// the dividers between them. A tab of one pane, or a zoomed one, is its
// pane, the whole area.
func (m *model) paneLayout(h *tab) ([]paneRect, []divider) {
	pw, ph := m.paneSize()
	all := rect{0, 0, pw, ph}
	if h.group == nil {
		return []paneRect{{h, all}}, nil
	}
	if h.group.zoom {
		return []paneRect{{h.group.focus, all}}, nil
	}
	var panes []paneRect
	var divs []divider
	layoutSplit(h.group.root, all, &panes, &divs)
	return panes, divs
}

// focusRect is where the current pane is in the pane area.
func (m *model) focusRect() rect { return m.rectOf(m.cur()) }

// rectOf is where pane t of the current tab is in the pane area (all of
// it if t isn't showing).
func (m *model) rectOf(t *tab) rect {
	pw, ph := m.paneSize()
	if h := m.host(); h != nil {
		panes, _ := m.paneLayout(h)
		for _, p := range panes {
			if p.t == t {
				return p.r
			}
		}
	}
	return rect{0, 0, pw, ph}
}

// focusSize is the size of the current pane's terminal.
func (m *model) focusSize() (int, int) {
	r := m.focusRect()
	return r.w, r.h
}

// newPane starts a shell in dir for a pane that isn't in the tab bar.
func (m *model) newPane(dir string, restore []byte) (*tab, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = m.cfg.Home
	}
	m.nextID++
	t := &tab{
		id:       fmt.Sprintf("%d-%s", m.nextID, newSecret()[:6]),
		folder:   dir,
		nonce:    newSecret(),
		progress: -1,
		restore:  restore,
	}
	if err := m.startShell(t); err != nil {
		return nil, err
	}
	return t, nil
}

// split splits the current pane in two, beside it or (down) below it,
// with a new shell in the same folder in the new half, which gets the
// keyboard.
func (m *model) split(down bool) tea.Cmd {
	h, t := m.host(), m.cur()
	if t == nil {
		return nil
	}
	if h.group != nil && h.group.zoom {
		h.group.zoom = false
	}
	r := m.focusRect()
	if down && r.h < 5 || !down && r.w < 20 {
		m.flash("No room to split this pane", true)
		return nil
	}
	p, err := m.newPane(t.folder, nil)
	if err != nil {
		m.flash(err.Error(), true)
		return nil
	}
	m.splitWith(h, t, p, down, 0.5)
	m.focusPane(p)
	m.resizeAll()
	m.save()
	return nil
}

// splitWith puts pane p beside (or below) pane t of the tab h.
func (m *model) splitWith(h, t, p *tab, down bool, ratio float64) {
	if h.group == nil {
		h.group = &paneGroup{root: &splitNode{pane: h}, focus: h}
	}
	g := h.group
	path := g.root.path(t)
	leaf := path[len(path)-1]
	*leaf = splitNode{down: down, ratio: ratio, a: &splitNode{pane: t}, b: &splitNode{pane: p}}
	p.group = g
	t.group = g
}

// focusPane gives pane p, of the current tab, the keyboard.
func (m *model) focusPane(p *tab) {
	h := m.host()
	if h == nil || h.group == nil || h.group.focus == p {
		return
	}
	if old := h.group.focus; old != nil && old.term != nil {
		old.term.Focus(false)
	}
	h.group.focus = p
	p.attention, p.badge = false, 0
	m.search, m.hints = nil, nil
	if p.term != nil {
		p.term.Focus(true)
	}
}

// closePane closes pane p: what was beside it takes its place. The last
// pane of a tab closes the tab, as closing the tab does.
func (m *model) closePane(p *tab, force bool) tea.Cmd {
	h, i := m.hostOf(p)
	if h == nil {
		return nil
	}
	if h.group == nil {
		return m.closeTab(i, force)
	}
	g := h.group
	path := g.root.path(p)
	if len(path) < 2 {
		return m.closeTab(i, force)
	}
	parent := path[len(path)-2]
	sibling := parent.a
	if sibling.pane == p {
		sibling = parent.b
	}
	*parent = *sibling
	m.endPane(p)
	p.group = nil
	if g.focus == p {
		g.focus = parent.leaves()[0]
		if g.focus.term != nil && h == m.host() {
			g.focus.term.Focus(true)
		}
	}
	g.zoom = false
	left := g.root.leaves()
	if p == h {
		// The tab's first pane went: the next keeps the tab's name, pin
		// and colour.
		nh := left[0]
		nh.name, nh.pinned, nh.colour = h.name, h.pinned, h.colour
		m.tabs[i] = nh
	}
	if len(left) == 1 {
		left[0].group = nil
	}
	m.search, m.hints = nil, nil
	m.resizeAll()
	m.save()
	return nil
}

// busyPane is a pane of the tab h that's running something, or nil.
func (m *model) busyPane(h *tab) *tab {
	for _, p := range panesOf(h) {
		if p.running || p.fgName != "" && !m.isShellName(p.fgName) {
			return p
		}
	}
	return nil
}

// closeWholeTab closes the current tab, every pane of it, asking first
// if something's running in one.
func (m *model) closeWholeTab() tea.Cmd {
	h := m.host()
	if h == nil || h.group == nil {
		return m.actClose()
	}
	if h.pinned {
		m.flash("This tab is pinned: ctrl+] p unpins it first", true)
		return nil
	}
	if p := m.busyPane(h); p != nil {
		panes := panesOf(h)
		m.confirm = &confirmState{
			question: fmt.Sprintf("Close the tab? %s is still running in it.", cmp.Or(p.fgName, p.cmd)),
			yes:      func(m *model) tea.Cmd { return m.closeTabOf(panes...) },
		}
		return nil
	}
	return m.closeTab(m.active, false)
}

// closeTabOf closes the tab that has any of panes in it, wherever it is
// now: while you were asked, other tabs may have closed or moved, and so
// may the tab's first pane. If they've all gone it closes nothing.
func (m *model) closeTabOf(panes ...*tab) tea.Cmd {
	for _, p := range panes {
		if h, i := m.hostOf(p); h != nil {
			return m.closeTab(i, false)
		}
	}
	return nil
}

// endPane stops what pane p had going and closes its terminal.
func (m *model) endPane(p *tab) {
	m.stopRecording(p)
	m.stopLog(p)
	if p.term != nil {
		p.term.Close()
	}
	if p.dir != "" {
		os.RemoveAll(p.dir)
	}
}

// focusToward moves the keyboard to the pane next to the current one in
// direction dx, dy: the one beside it that overlaps it most.
func (m *model) focusToward(dx, dy int) {
	h := m.host()
	if h == nil || h.group == nil || h.group.zoom {
		return
	}
	panes, _ := m.paneLayout(h)
	cur := m.focusRect()
	var best *tab
	bestDist, bestOverlap := 1<<30, -1
	for _, p := range panes {
		r := p.r
		var dist, overlap int
		switch {
		case dx > 0 && r.x >= cur.x+cur.w:
			dist, overlap = r.x-(cur.x+cur.w), min(r.y+r.h, cur.y+cur.h)-max(r.y, cur.y)
		case dx < 0 && r.x+r.w <= cur.x:
			dist, overlap = cur.x-(r.x+r.w), min(r.y+r.h, cur.y+cur.h)-max(r.y, cur.y)
		case dy > 0 && r.y >= cur.y+cur.h:
			dist, overlap = r.y-(cur.y+cur.h), min(r.x+r.w, cur.x+cur.w)-max(r.x, cur.x)
		case dy < 0 && r.y+r.h <= cur.y:
			dist, overlap = cur.y-(r.y+r.h), min(r.x+r.w, cur.x+cur.w)-max(r.x, cur.x)
		default:
			continue
		}
		if overlap <= 0 {
			continue
		}
		if dist < bestDist || dist == bestDist && overlap > bestOverlap {
			best, bestDist, bestOverlap = p.t, dist, overlap
		}
	}
	if best != nil {
		m.focusPane(best)
	}
}

// focusNext moves the keyboard to the next pane (d = 1) or the one
// before (d = -1), round the end.
func (m *model) focusNext(d int) {
	h := m.host()
	if h == nil || h.group == nil {
		return
	}
	panes := h.group.root.leaves()
	for i, p := range panes {
		if p == h.group.focus {
			m.focusPane(panes[(i+d+len(panes))%len(panes)])
			if h.group.zoom {
				m.resizeAll()
			}
			return
		}
	}
}

// moveDivider moves the divider nearest the current pane that runs
// across direction dx, dy, by a few cells that way.
func (m *model) moveDivider(dx, dy int) {
	h, t := m.host(), m.cur()
	if h == nil || h.group == nil || h.group.zoom {
		return
	}
	down := dy != 0
	path := h.group.root.path(t)
	for i := len(path) - 2; i >= 0; i-- {
		n := path[i]
		if n.down != down {
			continue
		}
		_, divs := m.paneLayout(h)
		for _, d := range divs {
			if d.split != n {
				continue
			}
			size := d.all.w
			step := dx
			if down {
				size, step = d.all.h, dy
			}
			cells := 4
			if down {
				cells = 2
			}
			n.ratio = clampRatio(n.ratio + float64(step*cells)/float64(max(1, size-1)))
		}
		m.resizeAll()
		m.save()
		return
	}
}

// arrow is the direction of the arrow key k ("shift+left"…).
func arrow(k string) (int, int) {
	switch k[strings.LastIndex(k, "+")+1:] {
	case "left":
		return -1, 0
	case "right":
		return 1, 0
	case "up":
		return 0, -1
	}
	return 0, 1
}

func clampRatio(r float64) float64 { return max(0.05, min(0.95, r)) }

// equalize gives the panes of the current tab equal room: three side by
// side get a third each.
func (m *model) equalize() {
	h := m.host()
	if h == nil || h.group == nil {
		return
	}
	var weigh func(n *splitNode, down bool) int
	weigh = func(n *splitNode, down bool) int {
		if n.pane != nil || n.down != down {
			return 1
		}
		return weigh(n.a, down) + weigh(n.b, down)
	}
	var walk func(n *splitNode)
	walk = func(n *splitNode) {
		if n.pane != nil {
			return
		}
		a, b := weigh(n.a, n.down), weigh(n.b, n.down)
		n.ratio = float64(a) / float64(a+b)
		walk(n.a)
		walk(n.b)
	}
	walk(h.group.root)
	m.resizeAll()
	m.save()
}

// toggleZoom lets the current pane fill the tab, or puts it back.
func (m *model) toggleZoom() {
	h := m.host()
	if h == nil || h.group == nil {
		return
	}
	h.group.zoom = !h.group.zoom
	m.resizeAll()
}

func (m *model) actSplitRight() tea.Cmd { return m.split(false) }
func (m *model) actSplitDown() tea.Cmd  { return m.split(true) }
func (m *model) actNextPane() tea.Cmd   { m.focusNext(1); return nil }
func (m *model) actZoomPane() tea.Cmd   { m.toggleZoom(); return nil }
func (m *model) actEqualize() tea.Cmd   { m.equalize(); return nil }

// dividerAt is the divider at cell x, y of the pane area, if any.
func (m *model) dividerAt(x, y int) (divider, bool) {
	h := m.host()
	if h == nil || h.group == nil || h.group.zoom {
		return divider{}, false
	}
	_, divs := m.paneLayout(h)
	for _, d := range divs {
		if d.r.has(x, y) {
			return d, true
		}
	}
	return divider{}, false
}

// paneAt is the pane at cell x, y of the pane area, if any.
func (m *model) paneAt(x, y int) *tab {
	h := m.host()
	if h == nil {
		return nil
	}
	panes, _ := m.paneLayout(h)
	for _, p := range panes {
		if p.r.has(x, y) {
			return p.t
		}
	}
	return nil
}

// dragDivider puts the divider being dragged at cell x, y of the pane
// area.
func (m *model) dragDivider(x, y int) {
	d := m.dragging
	if d == nil {
		return
	}
	at, size := x-d.all.x, d.all.w
	if d.split.down {
		at, size = y-d.all.y, d.all.h
	}
	d.split.ratio = clampRatio(float64(at) / float64(max(1, size-1)))
	m.resizeAll()
}
