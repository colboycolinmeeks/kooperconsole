// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// action is one of kc's own actions: the key that does it in the menu
// (ctrl+] opens it), the direct key that does it where the terminal
// can tell it apart (kitty keyboard protocol), and what it does. The menu,
// the help and the footer are all made from this list, so they can't
// disagree.
type action struct {
	key    string // in the menu
	direct []string
	desc   string // for the help
	label  string // for the menu: a few words
	group  string // the menu's column
	run    func(m *model) tea.Cmd
}

// The menu's groups, in order.
const (
	groupTabs  = "Tabs"
	groupPanes = "Panes"
	groupFind  = "Find and copy"
	groupGo    = "Go and run"
	groupKc    = "kc"
)

var menuGroups = []string{groupTabs, groupFind, groupGo, groupPanes, groupKc}

// actions is filled in by init: some actions (help) read the list.
var actions []action

func init() { actions = actionList() }

func actionList() []action {
	return []action{
		{"t", []string{"ctrl+shift+t"}, "new tab, in this tab's folder", "new tab", groupTabs, (*model).actNewTab},
		{"x", []string{"ctrl+shift+w"}, "close the tab (not a pinned one) or pane", "close tab", groupTabs, (*model).actClose},
		{"r", []string{"ctrl+shift+r"}, "rename the tab (empty: automatic name)", "rename", groupTabs, (*model).actRename},
		{"p", []string{"ctrl+shift+p"}, "pin or unpin the tab", "pin", groupTabs, (*model).actPin},
		{"k", nil, "choose this tab's colour", "tab colour", groupTabs, (*model).actTabColour},
		{"1-9", []string{"alt+1-9"}, "go to tab 1 to 9", "go to tab", groupTabs, nil},
		{"← →", []string{"ctrl+shift+tab", "ctrl+tab"}, "previous / next tab", "previous / next", groupTabs, nil},
		{"< >", []string{"ctrl+shift+pgup", "ctrl+shift+pgdown"}, "move the tab left / right", "move left / right", groupTabs, nil},
		{"u", nil, "reopen the last closed tab", "reopen closed", groupTabs, (*model).actReopen},
		{"n", nil, "notify when this command or Claude is done", "notify when done", groupTabs, (*model).actNotify},
		{"B", nil, "broadcast: type into every tab (or stop)", "broadcast", groupTabs, (*model).actBroadcast},

		{"|", nil, "split: a new shell beside this one (⌘D)", "split beside", groupPanes, (*model).actSplitRight},
		{"-", nil, "split: a new shell below this one (⌘⇧D)", "split below", groupPanes, (*model).actSplitDown},
		{"⇧←→", nil, "go to the pane that way (shift+arrows)", "go to pane", groupPanes, nil},
		{";", nil, "go to the next pane", "next pane", groupPanes, (*model).actNextPane},
		{"⌃←→", nil, "move the divider that way (ctrl+arrows)", "resize pane", groupPanes, nil},
		{"=", nil, "give the panes equal room", "equal sizes", groupPanes, (*model).actEqualize},
		{"Z", nil, "zoom: let the pane fill the tab (or stop)", "zoom pane", groupPanes, (*model).actZoomPane},

		{"/", nil, "search the scrollback", "search", groupFind, (*model).actSearch},
		{"space", nil, "hints: copy or paste a URL, path or hash", "hints", groupFind, (*model).actHints},
		{"y", []string{"ctrl+shift+c", "super+c"}, "copy the selection", "copy", groupFind, (*model).actCopy},
		{"X", []string{"ctrl+shift+x", "super+x"}, "cut the selection from the command line", "cut", groupFind, (*model).actCut},
		{"v", []string{"ctrl+shift+v", "super+v"}, "paste the clipboard", "paste", groupFind, (*model).actPaste},
		{"o", nil, "copy the last command's output", "copy last output", groupFind, (*model).actCopyOutput},
		{"K", nil, "clear the scrollback (⌘K in the window)", "clear scrollback", groupFind, (*model).actClearScrollback},
		{"↑ ↓", nil, "scroll to the previous / next prompt", "prev / next prompt", groupFind, nil},

		{"h", []string{"ctrl+shift+h"}, "history: every command you've run", "history", groupGo, (*model).actHistory},
		{"f", []string{"ctrl+shift+f"}, "folders: browse, and go there", "folders", groupGo, (*model).actFolders},
		{"j", []string{"ctrl+shift+j"}, "jump to a folder you use often", "jump to a folder", groupGo, (*model).actJump},
		{"s", []string{"ctrl+shift+s"}, "scripts: npm, make, cargo, uv, gradle…", "scripts", groupGo, (*model).actScripts},
		{"a", nil, "actions: your commands, a line at a time", "actions", groupGo, (*model).actActions},
		{"L", []string{"ctrl+shift+l"}, "layouts: open or save a set of tabs", "layouts", groupGo, (*model).actLayouts},

		{"z", nil, "zen: hide the tab bar and location line", "zen", groupKc, (*model).actZen},
		{"c", nil, "choose kc's colours (the theme)", "colours / theme", groupKc, (*model).actTheme},
		{"S", nil, "settings: change and save them", "settings", groupKc, (*model).actSettings},
		{"R", nil, "record the tab for asciinema (or stop)", "record", groupKc, (*model).actRecord},
		{"l", nil, "log every tab to a text file (or stop)", "log to files", groupKc, (*model).actLog},
		{"w", nil, "what's new", "what's new", groupKc, (*model).actWhatsNew},
		{"?", []string{"f1"}, "help: every key", "help", groupKc, (*model).actHelp},
		{"q", nil, "quit kc", "quit", groupKc, (*model).actQuit},
	}
}

// runPrefixed runs the action for key k pressed after the prefix.
func (m *model) runPrefixed(k string) tea.Cmd {
	m.prefix, m.menuMiss = false, ""
	switch k {
	case m.cfg.Prefix:
		// The prefix twice sends it to the program.
		if t := m.cur(); t != nil {
			t.term.SendKey(prefixKey(m.cfg.Prefix))
		}
		return nil
	case "left", "shift+tab":
		m.selectTab((m.active - 1 + len(m.tabs)) % len(m.tabs))
		return nil
	case "right", "tab":
		m.selectTab((m.active + 1) % len(m.tabs))
		return nil
	case "<", ",":
		m.moveTab(-1)
		return nil
	case ">", ".":
		m.moveTab(1)
		return nil
	case "shift+left", "shift+right", "shift+up", "shift+down":
		m.focusToward(arrow(k))
		return nil
	case "ctrl+left", "ctrl+right", "ctrl+up", "ctrl+down":
		m.moveDivider(arrow(k))
		return nil
	case "up":
		m.jumpPrompt(-1)
		return nil
	case "down":
		m.jumpPrompt(1)
		return nil
	case "esc", "ctrl+c", "ctrl+g":
		return nil
	}
	if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
		m.selectTab(int(k[0] - '1'))
		return nil
	}
	for _, a := range actions {
		if a.key == k && a.run != nil {
			return a.run(m)
		}
	}
	// Not in the menu: say so, and leave the menu open.
	m.prefix = true
	m.menuMiss = k
	return nil
}

// runDirect runs the action bound to a direct key, if k is one.
func (m *model) runDirect(k string) (tea.Cmd, bool) {
	switch k {
	case "ctrl+tab":
		m.selectTab((m.active + 1) % len(m.tabs))
		return nil, true
	case "ctrl+shift+tab":
		m.selectTab((m.active - 1 + len(m.tabs)) % len(m.tabs))
		return nil, true
	case "ctrl+shift+pgup":
		m.moveTab(-1)
		return nil, true
	case "ctrl+shift+pgdown":
		m.moveTab(1)
		return nil, true
	}
	if n, ok := strings.CutPrefix(k, "alt+"); ok && len(n) == 1 && n[0] >= '1' && n[0] <= '9' {
		m.selectTab(int(n[0] - '1'))
		return nil, true
	}
	for _, a := range actions {
		for _, d := range a.direct {
			if d == k && a.run != nil {
				return a.run(m), true
			}
		}
	}
	return nil, false
}

// prefixKey is the prefix as a key press, to send to the program.
func prefixKey(name string) keyPress {
	return parseKey(name)
}
