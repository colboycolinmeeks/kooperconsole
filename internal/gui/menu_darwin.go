// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build cgo && darwin

package gui

// This file only declares: a file with //export can't define C.

/*
#include <stdlib.h>

void kcMenuAdd(const char *menu, const char *title, const char *key, int mods, int tag, const char *sel);
void kcMenuInstall(void);
*/
import "C"

import (
	"sync/atomic"
	"unsafe"

	"gioui.org/io/key"
)

// The modifiers of a menu item's key, as kcMenuAdd takes them.
const (
	macCmd = 1 << iota
	macShift
	macAlt
	macCtrl
)

// macItem is an item in the menu bar.
type macItem struct {
	menu, title string
	key         string // the key shown and taken, "" for none
	mods        int
	choice      menuChoice // what it does
	sel         string     // or AppKit's own action ("hide:"), or "services"
}

// cmd is an item that runs the window's shortcut ⌘ (and mods) k: the
// same code as pressing it.
func cmd(menu, title, k string, mods int) macItem {
	m := key.ModCommand
	if mods&macShift != 0 {
		m |= key.ModShift
	}
	return macItem{menu: menu, title: title, key: k, mods: macCmd | mods,
		choice: menuChoice{key: key.Event{Name: key.Name(k), Modifiers: m, State: key.Press}}}
}

// act is an item that runs the action with key k in kc's menu.
func act(menu, title, k string) macItem {
	return macItem{menu: menu, title: title, choice: menuChoice{run: k}}
}

// appkit is an item AppKit handles itself.
func appkit(menu, title, k string, mods int, sel string) macItem {
	return macItem{menu: menu, title: title, key: k, mods: mods, sel: sel}
}

func sep(menu string) macItem { return macItem{menu: menu} }

// macMenu is the menu bar: every shortcut of the window, and kc's menu's
// actions, where a Mac user looks for them.
var macMenu = []macItem{
	cmd("Kooper Console", "Settings…", ",", 0),
	sep("Kooper Console"),
	appkit("Kooper Console", "Services", "", 0, "services"),
	sep("Kooper Console"),
	appkit("Kooper Console", "Hide Kooper Console", "h", macCmd, "hide:"),
	appkit("Kooper Console", "Hide Others", "h", macCmd|macAlt, "hideOtherApplications:"),
	appkit("Kooper Console", "Show All", "", 0, "unhideAllApplications:"),
	sep("Kooper Console"),
	// kc's own quit: it asks if something's running, and keeps the tabs
	// for next time (AppKit's terminate: would just stop).
	cmd("Kooper Console", "Quit Kooper Console", "Q", 0),

	cmd("Shell", "New Tab", "T", 0),
	cmd("Shell", "Reopen Closed Tab", "T", macShift),
	sep("Shell"),
	cmd("Shell", "Rename Tab…", "R", 0),
	act("Shell", "Pin or Unpin Tab", "p"),
	act("Shell", "Tab Colour…", "k"),
	sep("Shell"),
	act("Shell", "Notify When Done", "n"),
	act("Shell", "Broadcast to Every Tab", "B"),
	act("Shell", "Record for asciinema", "R"),
	act("Shell", "Log Every Tab to a File", "l"),
	sep("Shell"),
	cmd("Shell", "Split Beside", "D", 0),
	cmd("Shell", "Split Below", "D", macShift),
	sep("Shell"),
	cmd("Shell", "Close Tab or Pane", "W", 0),

	cmd("Edit", "Cut", "X", 0),
	cmd("Edit", "Copy", "C", 0),
	cmd("Edit", "Paste", "V", 0),
	act("Edit", "Copy Last Output", "o"),
	sep("Edit"),
	cmd("Edit", "Find…", "F", 0),
	act("Edit", "Hints: URLs, Paths and Hashes", "space"),
	sep("Edit"),
	cmd("Edit", "Clear Scrollback", "K", 0),

	cmd("View", "kc Menu", "P", 0),
	sep("View"),
	cmd("View", "Bigger", "+", 0),
	cmd("View", "Smaller", "-", 0),
	cmd("View", "Actual Size", "0", 0),
	sep("View"),
	act("View", "Zen: Hide the Tab Bar", "z"),
	act("View", "Theme…", "c"),
	sep("View"),
	appkit("View", "Enter Full Screen", "f", macCmd|macCtrl, "toggleFullScreen:"),

	act("Go", "History…", "h"),
	act("Go", "Folders…", "f"),
	act("Go", "Jump to a Folder…", "j"),
	act("Go", "Scripts…", "s"),
	act("Go", "Actions…", "a"),
	act("Go", "Layouts…", "L"),
	sep("Go"),
	act("Go", "Previous Prompt", "up"),
	act("Go", "Next Prompt", "down"),
	sep("Go"),
	cmd("Go", "Previous Tab", "[", macShift),
	cmd("Go", "Next Tab", "]", macShift),

	appkit("Window", "Minimize", "m", macCmd, "performMiniaturize:"),
	appkit("Window", "Zoom", "", 0, "performZoom:"),
	sep("Window"),
	appkit("Window", "Bring All to Front", "", 0, "arrangeInFront:"),
	sep("Window"),
	act("Window", "Next Pane (⌘⌥ and an arrow: the pane that way)", ";"),
	act("Window", "Zoom Pane (⌘⇧↩)", "Z"),
	act("Window", "Equal Pane Sizes", "="),

	{menu: "Help", title: "Kooper Console Help", key: "?", mods: macCmd, choice: menuChoice{run: "?"}},
	act("Help", "What's New", "w"),
}

// chooser is the window the menu bar's choices go to.
var chooser atomic.Pointer[win]

// installMenu puts macMenu in the menu bar, in place of Gio's (which has
// only Hide and Quit).
func installMenu(g *win) {
	chooser.Store(g)
	str := func(s string) *C.char { return C.CString(s) }
	for i, it := range macMenu {
		menu, title, k, sel := str(it.menu), str(it.title), str(menuKey(it.key)), (*C.char)(nil)
		if it.sel != "" {
			sel = str(it.sel)
		}
		C.kcMenuAdd(menu, title, k, C.int(it.mods), C.int(i), sel)
		for _, p := range []*C.char{menu, title, k, sel} {
			if p != nil {
				C.free(unsafe.Pointer(p))
			}
		}
	}
	C.kcMenuInstall()
}

// menuKey is the key AppKit shows and matches for k: lower case, the
// shift in the item's modifiers.
func menuKey(k string) string {
	if len(k) == 1 && k[0] >= 'A' && k[0] <= 'Z' {
		return string(k[0] + 'a' - 'A')
	}
	return k
}

//export kcMenuChose
func kcMenuChose(tag C.int) { menuChose(int(tag)) }

// menuChose queues item i of macMenu for the window's next frame: AppKit
// calls on its own thread.
func menuChose(i int) {
	g := chooser.Load()
	if g == nil || i < 0 || i >= len(macMenu) {
		return
	}
	g.menuQ.mu.Lock()
	g.menuQ.choices = append(g.menuQ.choices, macMenu[i].choice)
	g.menuQ.mu.Unlock()
	// Not g.invalidate() here, on the main thread: Gio's Invalidate holds
	// its lock while it wakes the event loop, and on the main thread that
	// wakeup runs at once and takes the same lock: the app hangs. From
	// another goroutine the wakeup is queued for the main thread instead.
	go g.invalidate()
}
