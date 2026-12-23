// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/clipboard"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
	"github.com/colboycolinmeeks/kooperconsole/internal/weblink"
)

// fileRef splits path:line:column, as compilers print.
var fileRef = regexp.MustCompile(`^(.+?)(?::(\d+))?(?::(\d+))?$`)

// openHint opens what text, picked from tab t's screen, names: a web
// address in the browser, a file in your editor, a folder by going there.
func (m *model) openHint(t *tab, text string) tea.Cmd {
	short := textutil.Truncate(text, 60)
	if weblink.Openable(text) {
		if clipboard.Remote() {
			// The browser would be on the machine kc runs on.
			if err := m.copyText(text); err != nil {
				m.flash("Couldn't copy: "+err.Error(), true)
				return nil
			}
			m.flash("kc is running over ssh, so it can't open your browser: copied "+short, false)
			return nil
		}
		if err := m.cfg.OpenURL(text); err != nil {
			m.flash("Couldn't open "+short+": "+err.Error(), true)
			return nil
		}
		m.flash("Opened "+short, false)
		return nil
	}
	if strings.Contains(text, "://") {
		m.flash("kc opens only web addresses and files: "+short, true)
		return nil
	}
	if t.fgName == "ssh" || t.fgName == "mosh-client" {
		m.flash("That's on the machine you're connected to: kc can only open files on this one", true)
		return nil
	}
	ref := fileRef.FindStringSubmatch(text)
	file, isDir, ok := m.findFile(t.folder, ref[1])
	atPrompt := t.atPrompt && !t.running && !t.exited
	switch {
	case !ok:
		m.flash("There's no file "+textutil.Truncate(ref[1], 60)+" in "+m.tilde(t.folder), true)
		return nil
	case isDir && !atPrompt:
		m.flash("That's a folder: kc can go there when the tab is at a prompt", true)
		return nil
	case isDir:
		m.cd(t, file)
		return nil
	}
	line, _ := strconv.Atoi(ref[2])
	col, _ := strconv.Atoi(ref[3])
	cmd := m.editCommand(file, line, col)
	if atPrompt {
		m.runLine(t, cmd)
		return nil
	}
	// Something's running here, so in a tab of its own.
	nt, err := m.openTab(t.folder, "", false, m.active+1)
	if err != nil {
		m.flash(err.Error(), true)
		return nil
	}
	nt.startCmd = cmd
	m.resizeAll()
	m.selectTab(m.active)
	return nil
}

// findFile is the whole path of the file or folder name, as printed in
// folder dir: relative to it, or to a folder above it up to the top of the
// git repository, as tools run from there print; or with git diff's a/ or
// b/ before it.
func (m *model) findFile(dir, name string) (path string, isDir, ok bool) {
	var tries []string
	switch {
	case name == "~" || strings.HasPrefix(name, "~/"):
		tries = []string{m.cfg.Home + name[1:]}
	case filepath.IsAbs(name):
		tries = []string{name}
	default:
		names := []string{name}
		if rest, cut := strings.CutPrefix(name, "a/"); cut {
			names = append(names, rest)
		} else if rest, cut := strings.CutPrefix(name, "b/"); cut {
			names = append(names, rest)
		}
		for _, d := range upToRepo(dir) {
			for _, n := range names {
				tries = append(tries, filepath.Join(d, n))
			}
		}
	}
	for _, p := range tries {
		if st, err := os.Stat(p); err == nil {
			return filepath.Clean(p), st.IsDir(), true
		}
	}
	return "", false, false
}

// upToRepo is dir and the folders above it up to the top of its git
// repository, or only dir if it isn't in one.
func upToRepo(dir string) []string {
	var out []string
	for d := dir; ; d = filepath.Dir(d) {
		out = append(out, d)
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return out
		}
		if d == filepath.Dir(d) {
			return []string{dir}
		}
	}
}

// editor is the command that edits files: the editor setting, or $EDITOR
// as kc was started with it, or vi (notepad on Windows).
func (m *model) editor() string {
	if m.cfg.Editor != "" {
		return m.cfg.Editor
	}
	if e := os.Getenv("EDITOR"); e != "" {
		return e
	}
	if runtime.GOOS == "windows" || m.cmdShell() {
		return "notepad"
	}
	return "vi"
}

// editCommand is the command line that opens file in your editor, at line
// and column if they're known (not 0) and kc knows how that editor is told.
// It starts with a space, which keeps it out of the history.
func (m *model) editCommand(file string, line, col int) string {
	editor := m.editor()
	at := file // with the line and column, as many editors take them
	if line > 0 {
		at += fmt.Sprintf(":%d", line)
		if col > 0 {
			at += fmt.Sprintf(":%d", col)
		}
	}
	if line > 0 {
		name := editor
		if f := strings.Fields(editor); len(f) > 0 {
			name = f[0]
		}
		name = strings.ToLower(name[strings.LastIndexAny(name, `/\`)+1:])
		name = strings.TrimSuffix(strings.TrimSuffix(name, ".exe"), ".cmd")
		switch name {
		case "vi", "vim", "nvim", "view", "gvim", "mvim", "nano", "pico", "emacs", "emacsclient", "micro", "kak", "joe", "jed", "ne", "mg":
			return fmt.Sprintf(" %s +%d %s", editor, line, m.quote(file))
		case "code", "code-insiders", "codium", "vscodium", "cursor", "windsurf":
			return " " + editor + " -g " + m.quote(at)
		case "hx", "helix", "subl", "zed":
			return " " + editor + " " + m.quote(at)
		case "mate":
			return fmt.Sprintf(" %s -l %d %s", editor, line, m.quote(file))
		}
	}
	return " " + editor + " " + m.quote(file)
}
