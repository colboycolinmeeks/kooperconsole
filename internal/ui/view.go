// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

func (m *model) View() tea.View {
	s := &textScreen{}
	v := m.compose(s)
	v.Content = joinLines(s.lines)
	return v
}

// compose lays out kc's screen on s: the tab bar (unless a window draws
// it), the tab's terminal with anything open over it, the location line
// and the footer. It returns the view without its content, which is s's.
func (m *model) compose(s screenBuilder) tea.View {
	var v tea.View
	m.pane = PaneInfo{}
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true
	if m.quitting || m.width <= 0 || m.height <= 0 {
		return v
	}
	t := m.cur()
	if t == nil {
		return v
	}
	v.WindowTitle = "kc · " + textutil.OneLine(m.hostLabel(m.host()))
	if t.progress >= 0 {
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarDefault, t.progress)
		if t.progress == 0 {
			v.ProgressBar = tea.NewProgressBar(tea.ProgressBarIndeterminate, 0)
		}
	}
	if m.viewer != nil {
		for _, l := range m.viewerView() {
			s.line(l)
		}
		return v
	}

	top := m.paneTop()
	if !m.zen && !m.cfg.Chrome {
		s.line(m.tabBar())
	}
	pw, ph := m.paneSize()
	at := s.rows() // the pane area's first row
	f, r := m.drawPanes(s, t)
	m.pane = PaneInfo{Top: at + r.y, Rows: r.h, Left: r.x, Cols: r.w, Back: f.Scroll, Lines: f.Total}
	var cursor *tea.Cursor
	if !f.CursorHidden && t.scroll == 0 && m.confirm == nil && m.list == nil && m.rename == nil && m.search == nil && m.hints == nil {
		cursor = tea.NewCursor(f.CursorX+r.x, f.CursorY+top+r.y)
		cursor.Shape = tea.CursorShape(f.CursorShape)
		cursor.Blink = f.CursorBlink
	}
	m.drawMarks(s, at, r, t)
	m.drawHints(s, at, r, t)
	if t.scroll > 0 && m.search == nil && m.hints == nil {
		note := fmt.Sprintf(" ↑ %d lines back · shift+pgdn or a key returns ", t.scroll)
		if textutil.Width(note) > r.w {
			note = fmt.Sprintf(" ↑ %d back ", t.scroll)
		}
		box := render(m.theme.Bar, textutil.Width(note), seg{note, m.theme.BarDim})
		s.overlay([]string{box}, r.x+max(0, r.w-textutil.Width(note)), at+r.y)
	}
	switch {
	case m.list != nil && m.cfg.NativeWindows:
		cursor = nil // the window draws it, and its own caret
	case m.list != nil:
		box := m.listView()
		bw := ansi.StringWidth(box[0])
		x, y := max(0, (pw-bw)/2), min(1, max(0, ph-len(box)))
		s.overlay(box, x, at+y)
		filterW := textutil.Width(string(m.list.filter))
		cursor = tea.NewCursor(x+1+3+filterW, top+y+1)
	case t.scripts != nil && len(t.matches) > 0 && t.scroll == 0 && m.rename == nil:
		box := m.scriptsBox(t, r.w)
		bw := ansi.StringWidth(box[0])
		y := f.CursorY - len(box)
		if y < 0 {
			y = f.CursorY + 1
		}
		x := max(0, min(f.CursorX-textutil.Width(t.buffer)-1, r.w-bw))
		s.overlay(box, r.x+x, at+r.y+y)
	}
	if !m.zen {
		s.line(m.locationLine(t))
	}
	s.line(m.footer())
	if m.prefix {
		if !m.cfg.NativeWindows {
			// The menu goes over the whole screen, so it fits a small one.
			x, y := m.menuPlace(m.width, m.height)
			s.overlay(m.menuView(m.width, m.height, x, y), x, y)
		}
		cursor = nil
	}
	if m.search != nil {
		_, c := m.searchFooter()
		cursor = tea.NewCursor(min(c, m.width-1), m.height-1)
	}
	if m.rename != nil && !m.zen && !m.cfg.Chrome {
		if c := m.renameCursor(); c >= 0 {
			cursor = tea.NewCursor(c, 0)
		}
	}
	v.Cursor = cursor
	return v
}

// drawPanes adds the current tab's terminal to s, or its panes and the
// dividers between them when it's split. It returns the frame of pane t
// (the one with the keyboard) and where t is in the pane area.
func (m *model) drawPanes(s screenBuilder, t *tab) (term.Frame, rect) {
	pw, ph := m.paneSize()
	highlights := func(p *tab) term.Highlights {
		if m.hints != nil {
			return m.hintHighlights(p)
		}
		return m.searchHighlights(p)
	}
	panes, divs := m.paneLayout(m.host())
	if len(panes) == 1 {
		f := s.pane(t.term, m.theme.Pane, t.scroll, t.sel, highlights(t), pw, ph, m.paneBase())
		t.scroll = f.Scroll
		return f, rect{0, 0, pw, ph}
	}
	r := rect{0, 0, pw, ph}
	tiles := make([]paneTile, len(panes))
	for i, p := range panes {
		tiles[i] = paneTile{t: p.t.term, look: m.theme.Pane, scroll: p.t.scroll, sel: p.t.sel, hl: highlights(p.t), r: p.r}
		if p.t == t {
			r = p.r
		}
	}
	frames := s.tiles(tiles, m.divTiles(divs, r), pw, ph, m.paneBase())
	var f term.Frame
	for i, p := range panes {
		p.t.scroll = frames[i].Scroll
		if p.t == t {
			f = frames[i]
		}
	}
	return f, r
}

// divTiles are the dividers to draw: the parts of them beside the pane
// with the keyboard (at r) in the accent colour, so you can see which it
// is; the rest dim.
func (m *model) divTiles(divs []divider, r rect) []divTile {
	base := m.paneBase()
	dim := base.Foreground(m.theme.Border.GetForeground())
	lit := base.Foreground(m.theme.BarAccent.GetForeground())
	if _, none := m.theme.BarAccent.GetForeground().(lipgloss.NoColor); none {
		lit = base.Bold(true) // a theme without colours (bw): bold
	}
	var out []divTile
	for _, d := range divs {
		row := d.split.down
		// The span of d beside r, if d runs along r's edge.
		lo, hi := 0, 0
		switch {
		case !row && (d.r.x == r.x+r.w || d.r.x+1 == r.x):
			lo, hi = max(d.r.y, r.y), min(d.r.y+d.r.h, r.y+r.h)
		case row && (d.r.y == r.y+r.h || d.r.y+1 == r.y):
			lo, hi = max(d.r.x, r.x), min(d.r.x+d.r.w, r.x+r.w)
		}
		if lo >= hi {
			out = append(out, divTile{r: d.r, row: row, style: dim})
			continue
		}
		// Cut d in three: before the span, the span, after it.
		start, end := d.r.y, d.r.y+d.r.h
		if row {
			start, end = d.r.x, d.r.x+d.r.w
		}
		for _, part := range [][3]int{{start, lo, 0}, {lo, hi, 1}, {hi, end, 0}} {
			if part[0] >= part[1] {
				continue
			}
			pr := d.r
			if row {
				pr.x, pr.w = part[0], part[1]-part[0]
			} else {
				pr.y, pr.h = part[0], part[1]-part[0]
			}
			st := dim
			if part[2] == 1 {
				st = lit
			}
			out = append(out, divTile{r: pr, row: row, style: st})
		}
	}
	return out
}

// paneBase is the pane's own background, for filling.
func (m *model) paneBase() lipgloss.Style {
	if m.theme.Pane.BG != nil {
		return lipgloss.NewStyle().Background(m.theme.Pane.BG).Foreground(m.theme.Pane.FG)
	}
	return lipgloss.NewStyle()
}

// tabCell is a tab's place in the tab bar.
type tabCell struct {
	idx, x, w int
	segs      []seg
	base      lipgloss.Style // what the cell is filled with
}

type tabBarLayout struct {
	cells         []tabCell
	left, right   bool // tabs hidden to the left / right
	leftX, rightX int
	plusX         int
}

const maxTabLabel = 24

// tabLayout places the tabs in the tab bar: after " kc ", as many as fit,
// always including the current one, with ‹ › when some are hidden, and a +
// at the end for a new tab.
func (m *model) tabLayout() tabBarLayout {
	const lead = 4 // " kc "
	var cells []tabCell
	limit := maxTabLabel
	if n := len(m.tabs); n > 0 {
		limit = max(8, min(maxTabLabel, (m.width-lead-6)/n-4))
	}
	for i, t := range m.tabs {
		segs, base := m.tabSegs(i, t, limit)
		cells = append(cells, tabCell{idx: i, w: segsWidth(segs), segs: segs, base: base})
	}
	avail := m.width - lead - 3 - 2 // the + button, and ‹ ›
	total := 0
	for _, c := range cells {
		total += c.w
	}
	first, last := 0, len(cells)-1
	if total > avail {
		// Start from the current tab and add neighbours while they fit.
		first, last = m.active, m.active
		used := cells[m.active].w
		for {
			grew := false
			if last+1 < len(cells) && used+cells[last+1].w <= avail {
				last++
				used += cells[last].w
				grew = true
			}
			if first-1 >= 0 && used+cells[first-1].w <= avail {
				first--
				used += cells[first].w
				grew = true
			}
			if !grew {
				break
			}
		}
	}
	l := tabBarLayout{left: first > 0, right: last < len(cells)-1}
	x := lead
	if l.left {
		l.leftX = x
		x++
	}
	var out []tabCell
	for i := first; i <= last && i < len(cells); i++ {
		c := cells[i]
		c.x = x
		x += c.w
		out = append(out, c)
	}
	if l.right {
		l.rightX = x
		x++
	}
	l.cells = out
	l.plusX = x
	return l
}

// tabSegs is how tab i is drawn: number, pin, name (or the name being
// edited), state icon; and the style the whole tab is filled with, its
// colour if it has one.
func (m *model) tabSegs(i int, t *tab, limit int) ([]seg, lipgloss.Style) {
	th := m.theme
	active := i == m.active
	base := th.BarDim
	if active {
		base = th.TabActive
	}
	fill := th.Bar
	if active {
		fill = th.TabActive
	}
	coloured := false
	if st, ok := tabColourStyle(m.tabColour(t)); ok && th.Name != "bw" {
		// The whole tab takes its colour; the current one is underlined.
		base, coloured = st.Bold(active).Underline(active), true
		fill = base
	}
	num := ""
	if i < 9 {
		num = fmt.Sprint(i + 1)
	}
	pin := ""
	if t.pinned {
		pin = "◆"
	}
	label := m.hostLabel(t)
	if m.rename != nil && m.rename.id == t.id {
		label = string(m.rename.text) + " "
		if len(m.rename.text) == 0 {
			label = "…name "
		}
	} else {
		label = textutil.Truncate(textutil.OneLine(label), limit)
	}
	segs := []seg{{" " + num + pin + " ", base}, {label, base}}
	if t.term != nil && t.term.Recording() != "" {
		segs = append(segs, seg{" ⏺", th.Error.Inherit(base)})
	}
	icon, kind := m.stateIcon(m.hostState(t))
	if icon != "" {
		st := base
		switch kind {
		case 1:
			st = th.Warn.Inherit(base)
		case 2:
			st = th.Good.Inherit(base)
		case 3:
			st = th.Error.Inherit(base)
		}
		if coloured {
			st = base
		} else if th.Name == "blue" && !active && kind != 0 {
			// Coloured icons on the cyan bar: black reads best.
			st = th.BarAccent
		}
		segs = append(segs, seg{" " + icon, st})
	}
	return append(segs, seg{" ", base}), fill
}

func (m *model) tabBar() string {
	th := m.theme
	l := m.tabLayout()
	var b strings.Builder
	b.WriteString(render(th.Bar, 4, seg{" kc ", th.BarAccent}))
	used := 4
	if l.left {
		b.WriteString(render(th.Bar, 1, seg{"‹", th.BarAccent}))
		used++
	}
	for _, c := range l.cells {
		b.WriteString(render(c.base, c.w, c.segs...))
		used += c.w
	}
	if l.right {
		b.WriteString(render(th.Bar, 1, seg{"›", th.BarAccent}))
		used++
	}
	b.WriteString(render(th.Bar, max(0, m.width-used), seg{" + ", th.BarAccent}))
	return b.String()
}

// renameCursor is the column of the cursor while a tab's name is edited.
func (m *model) renameCursor() int {
	for _, c := range m.tabLayout().cells {
		if m.tabs[c.idx].id == m.rename.id {
			return c.x + segsWidth(c.segs[:1]) + textutil.Width(string(m.rename.text[:m.rename.cur]))
		}
	}
	return -1
}

// locationLine shows the tab's folder (each part clickable), its git
// branch, and what's going on in it.
func (m *model) locationLine(t *tab) string {
	th := m.theme
	base := th.Location
	bold := lipgloss.NewStyle().Bold(true)
	segs := []seg{{" " + m.tilde(t.folder), bold}}
	if t.branch != "" {
		segs = append(segs, seg{"  ⎇ " + t.branch, lipgloss.NewStyle()})
	}
	var info []string
	if t.fgName != "" && !m.isShellName(t.fgName) && !t.running {
		info = append(info, t.fgName)
	} else if t.shell != "" {
		info = append(info, t.shell)
	}
	if s := m.stateText(t); s != "" {
		info = append(info, s)
	}
	if t.notify {
		info = append(info, "notify when done")
	}
	if t.term != nil && t.term.Recording() != "" {
		info = append(info, "⏺ recording")
	}
	if col := m.tabColour(t); col != "" {
		info = append(info, col)
	}
	if t.pinned {
		info = append(info, "pinned")
	}
	if len(info) > 0 {
		segs = append(segs, seg{" · " + strings.Join(info, " · "), lipgloss.NewStyle()})
	}
	return render(base, m.width, segs...)
}

// footer shows the keys that matter now, as many as fit, and the date and
// time on the right.
func (m *model) footer() string {
	th := m.theme
	clock := "   " + m.now.Format(m.cfg.ClockFormat) + " "
	short := "   " + m.now.Format("15:04") + " "
	p := keyLabel(m.cfg.Prefix)
	var left []seg
	switch {
	case m.confirm != nil:
		left = []seg{{" " + m.confirm.question + "  ", th.BarAccent}, {"y", th.BarAccent}, {" yes  ", th.BarDim},
			{"n", th.BarAccent}, {" no", th.BarDim}}
	case m.search != nil:
		left, _ = m.searchFooter()
	case m.hints != nil:
		left = m.hintFooter()
	case m.rename != nil:
		left = keySegs(th, []menuItem{{"type", "the tab's name"}, {"enter", "keep it"}, {"esc", "cancel"}, {"empty", "automatic name"}})
	case m.broadcast && !m.prefix:
		n := len(m.keyTargets(m.cur()))
		left = []seg{{" BROADCAST ", th.Hint}, {" typing goes to " + textutil.Plural(n, "tab", "tabs") + " · ", th.BarAccent},
			{p + " B", th.BarAccent}, {" stops", th.BarDim}}
	case m.msg != "":
		st := th.BarAccent
		left = []seg{{" " + m.msg, st}}
	case m.prefix:
		left = []seg{{" kc menu: ", th.BarAccent}, {"press the key beside an action, or click it · ", th.BarDim}, {"esc", th.BarAccent}, {" closes", th.BarDim}}
	default:
		// The one key to know; the menu shows the rest.
		left = keySegs(th, []menuItem{{p, "menu"}})
		more := seg{"  tabs, history, folders, search, layouts, help…", th.BarDim}
		if segsWidth(append(left, more))+textutil.Width(short) <= m.width {
			left = append(left, more)
		}
	}
	lw := segsWidth(left)
	switch {
	case lw+textutil.Width(clock) <= m.width:
	case lw+textutil.Width(short) <= m.width:
		clock = short
	default:
		clock = ""
	}
	cw := textutil.Width(clock)
	return render(th.Bar, m.width-cw, left...) + render(th.Bar, cw, seg{clock, th.BarAccent})
}

func keySegs(th Theme, items []menuItem) []seg {
	segs := []seg{{" ", th.BarDim}}
	for i, k := range items {
		if i > 0 {
			segs = append(segs, seg{"  ", th.BarDim})
		}
		segs = append(segs, seg{k.key, th.BarAccent}, seg{" " + k.desc, th.BarDim})
	}
	return segs
}

// keyLabel writes a key name short: ctrl+] is ^].
func keyLabel(k string) string {
	if c, ok := strings.CutPrefix(k, "ctrl+"); ok && len([]rune(c)) == 1 {
		return "^" + strings.ToUpper(c)
	}
	return k
}

// scriptsBox is the small window of scripts shown above the line being
// typed.
func (m *model) scriptsBox(t *tab, pw int) []string {
	th := m.theme
	l := t.scripts
	rows := min(8, len(t.matches))
	nameW := 0
	for _, tk := range t.matches {
		nameW = max(nameW, textutil.Width(tk.Name))
	}
	nameW = min(nameW, 30)
	width := min(pw, max(54, nameW+40))
	inner := width - 2
	border := th.Border.Inherit(th.Body)
	title := " " + l.Runner + " · " + m.tilde(l.File) + " "
	out := []string{border.Render("┌─") + render(th.Body, inner-1, seg{title, th.Header}) + border.Render("┐")}
	first := 0
	if t.scrSel >= rows {
		first = t.scrSel - rows + 1
	}
	for i := first; i < first+rows; i++ {
		tk := t.matches[i]
		base := th.Body
		mark := "  "
		if i == t.scrSel {
			base, mark = th.Selected, "▶ "
		}
		row := render(base, inner, seg{" " + mark, lipgloss.NewStyle()}, seg{textutil.Pad(tk.Name, nameW), lipgloss.NewStyle()},
			seg{"  " + tk.Desc, th.Dim})
		out = append(out, border.Render("│")+row+border.Render("│"))
	}
	keys := []seg{{" ↑↓", th.Label}, {" choose  ", th.Dim}, {"tab", th.Label}, {" complete  ", th.Dim},
		{"enter", th.Label}, {" run  ", th.Dim}, {"esc", th.Label}, {" hide", th.Dim}}
	out = append(out, border.Render("│")+render(th.Body, inner, keys...)+border.Render("│"))
	out = append(out, border.Render("└"+strings.Repeat("─", inner)+"┘"))
	return out
}
