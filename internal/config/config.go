// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package config reads and writes kc's config file: "name = value" lines,
// with # starting a comment. Writing changes a setting's own line and
// leaves every other line, comments included, as it was.
package config

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/colboycolinmeeks/kooperconsole/internal/session"
)

// Keys are the settings kc knows, in the order kc --help gives them.
var Keys = []string{
	"theme", "shell", "prefix", "restore", "restore-content", "integration",
	"scrollback", "copy-on-select", "paste-confirm", "clipboard-write", "clock-format",
	"history-on-up", "esc-clears", "term-program", "layout", "notify-after",
	"tab-colours", "tab-colors", "record-folder", "log-folder", "editor", "command-marks",
	"ui", "font", "font-size", "font-ligatures", "action-review",
}

// known reports whether k is a setting kc knows.
func known(k string) bool {
	for _, n := range Keys {
		if n == k {
			return true
		}
	}
	return false
}

// Read reads the config file at path. A missing file is no settings.
func Read(path string) (map[string]string, error) {
	conf := map[string]string{}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return conf, nil
	}
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		k, v, ok, isSetting := parseLine(sc.Text())
		if !isSetting {
			continue
		}
		if !ok || !known(k) {
			return nil, fmt.Errorf("%s line %d: %q isn't a setting kc knows (see kc --help)", path, n, strings.TrimSpace(sc.Text()))
		}
		conf[k] = v
	}
	return conf, sc.Err()
}

// parseLine reads one line: isSetting is false for a blank line or a
// comment, and ok is false for a line that isn't "name = value".
func parseLine(line string) (k, v string, ok, isSetting bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false, false
	}
	k, v, ok = strings.Cut(line, "=")
	k = strings.TrimSpace(k)
	v = strings.TrimSpace(v)
	if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return k, strings.Trim(v, `"`), ok, true
}

// Set saves key = value in the config file at path: on the line that set
// it before (keeping that line's comment), or else at the end. value ""
// removes the setting, so kc uses its default. The file is made, private,
// if there's none.
func Set(path, key, value string) error {
	if !known(key) {
		return fmt.Errorf("%q isn't a setting kc knows", key)
	}
	if strings.Contains(value, " #") || strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("%s can't contain a line break or \" #\" (that starts a comment)", key)
	}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	same := func(k string) bool {
		return k == key || (key == "tab-colours" || key == "tab-colors") && (k == "tab-colours" || k == "tab-colors")
	}
	line := key + " = " + value
	var out []string
	done := false
	for _, l := range strings.SplitAfter(string(b), "\n") {
		if l == "" {
			continue
		}
		k, _, ok, isSetting := parseLine(l)
		if !isSetting || !ok || !same(k) {
			out = append(out, l)
			continue
		}
		if done || value == "" {
			continue // set twice before: the last one counted; keep one
		}
		comment := ""
		if i := strings.Index(l, " #"); i >= 0 && strings.Contains(l[:i], "=") {
			comment = " " + strings.TrimSpace(l[i:])
		}
		out = append(out, line+comment+"\n")
		done = true
	}
	if !done && value != "" {
		if n := len(out); n > 0 && !strings.HasSuffix(out[n-1], "\n") {
			out[n-1] += "\n"
		}
		out = append(out, line+"\n")
	}
	return session.WriteAtomic(path, []byte(strings.Join(out, "")))
}

// Bool reads the setting key as true or false, def if it isn't set.
func Bool(conf map[string]string, key string, def bool) bool {
	switch strings.ToLower(conf[key]) {
	case "true", "yes", "on", "1":
		return true
	case "false", "no", "off", "0":
		return false
	}
	return def
}

// ClockLayout turns the clock-format setting into a Go time layout. It
// takes a Go layout as it is, or strftime's %a %d %-d %b %H %M %S %I %p %Y %m
// %e.
func ClockLayout(s string) string {
	if s == "" {
		return "Mon 2 Jan 15:04"
	}
	if !strings.Contains(s, "%") {
		return s
	}
	r := strings.NewReplacer("%a", "Mon", "%A", "Monday", "%-d", "2", "%e", "_2", "%d", "02", "%b", "Jan", "%B", "January",
		"%H", "15", "%-H", "15", "%I", "03", "%-I", "3", "%M", "04", "%S", "05", "%p", "PM", "%Y", "2006", "%y", "06",
		"%m", "01", "%-m", "1", "%%", "%")
	return r.Replace(s)
}
