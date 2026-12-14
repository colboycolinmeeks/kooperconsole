// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/places"
)

// logFolder is where tabs are logged.
func (m *model) logFolder() string {
	dir := m.cfg.LogFolder
	if dir == "" {
		dir = "~/kc-logs"
	}
	return places.Expand(dir, m.cfg.Home)
}

// actLog turns logging on or off for every tab, now and next time.
func (m *model) actLog() tea.Cmd {
	m.logging = !m.logging
	m.save()
	if !m.logging {
		for _, t := range m.allPanes() {
			m.stopLog(t)
		}
		m.flash("Stopped logging tabs · kept for next time", false)
		return nil
	}
	var failed error
	for _, t := range m.allPanes() {
		if !t.exited {
			if err := m.startLog(t); err != nil {
				failed = err
			}
		}
	}
	if failed != nil {
		m.flash("Couldn't log: "+failed.Error(), true)
		return nil
	}
	m.flash("Logging every tab to "+m.tilde(m.logFolder())+" · kept for next time", false)
	return nil
}

// startLog starts logging the tab's output to a new file named after the
// tab (if you named it) and the date and time.
func (m *model) startLog(t *tab) error {
	if t.term == nil || t.term.Logging() != "" {
		return nil
	}
	base := m.now.Format("2006-01-02-150405")
	if name := strings.Trim(unsafeFileChars.ReplaceAllString(t.name, "-"), "-."); name != "" {
		base = name + "-" + base
	}
	dir := m.logFolder()
	for n := 1; ; n++ {
		p := filepath.Join(dir, base+".log")
		if n > 1 {
			p = filepath.Join(dir, base+"-"+strconv.Itoa(n)+".log")
		}
		err := t.term.StartLog(p)
		if !errors.Is(err, os.ErrExist) || n >= 100 {
			return err
		}
	}
}

// stopLog finishes the tab's log, if there is one.
func (m *model) stopLog(t *tab) {
	if t.term == nil || t.term.Logging() == "" {
		return
	}
	if path, err := t.term.StopLog(); err != nil {
		m.flash("The log "+m.tilde(path)+" may be incomplete: "+err.Error(), true)
	}
}
