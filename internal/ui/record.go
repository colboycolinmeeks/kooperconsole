// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"path/filepath"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/places"
)

// unsafeFileChars are left out of recording file names.
var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// actRecord starts recording the tab to an asciinema file, or stops.
func (m *model) actRecord() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	if t.term.Recording() != "" {
		m.stopRecording(t)
		return nil
	}
	dir := m.cfg.RecordFolder
	if dir == "" {
		dir = "~/kc-recordings"
	}
	dir = places.Expand(dir, m.cfg.Home)
	name := strings.Trim(unsafeFileChars.ReplaceAllString(m.tabLabel(t), "-"), "-.")
	if name == "" {
		name = "tab"
	}
	path := filepath.Join(dir, name+"-"+m.now.Format("2006-01-02-150405")+".cast")
	env := map[string]string{"SHELL": m.cfg.Shell, "TERM": "xterm-256color"}
	if err := t.term.StartRecording(path, m.tabLabel(t), env); err != nil {
		m.flash("Couldn't record: "+err.Error(), true)
		return nil
	}
	m.flash("Recording this tab to "+m.tilde(path)+" · ctrl+] R stops", false)
	return nil
}

// stopRecording finishes the tab's recording, if there is one, and says
// where it is.
func (m *model) stopRecording(t *tab) {
	if t.term == nil || t.term.Recording() == "" {
		return
	}
	path, err := t.term.StopRecording()
	if err != nil {
		m.flash("The recording "+m.tilde(path)+" may be incomplete: "+err.Error(), true)
		return
	}
	m.flash("Saved the recording: "+m.tilde(path)+" (asciinema play plays it)", false)
}
