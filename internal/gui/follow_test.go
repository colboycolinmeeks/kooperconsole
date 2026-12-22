// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gui

import "testing"

// The tab menu and a drag stay with their tab when others close, and end
// when it does.
func TestMenuFollowsItsTab(t *testing.T) {
	g, r := testWin(t, "blue")
	g.eng.Run("t")
	g.eng.Run("t")
	g.menu = &tabMenu{tab: 2, id: g.tabID(2), sel: -1}
	g.strip.drag, g.strip.dragID = 2, g.tabID(2)
	g.eng.CloseTab(0)
	g.followTabs()
	if g.menu == nil || g.menu.tab != 1 || g.strip.drag != 1 {
		t.Fatalf("after an earlier tab closed: menu %+v, drag %d, want tab 1", g.menu, g.strip.drag)
	}
	g.draw(t, r, 900, 500)
	g.eng.CloseTab(1)
	g.draw(t, r, 900, 500)
	if g.menu != nil || g.strip.drag != -1 {
		t.Errorf("after its tab closed: menu %+v, drag %d", g.menu, g.strip.drag)
	}
}
