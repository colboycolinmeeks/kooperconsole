// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package useraction reads actions: named lists of commands you write
// yourself, that ctrl+] a runs one line after another, asking first for
// the values of $1, $2 and so on. An action can have a code of one or two
// letters or digits: typing it in the actions window starts the action,
// so ctrl+] a gu runs the action whose code is gu.
//
// Actions are kept in one text file, actions in kc's config folder:
//
//	# Commit everything and push it
//	action commit-push
//	  # code: cp
//	  # $1: commit message
//	  # $2: branch
//	  git add .
//	  git commit -m "$1"
//	  git push origin $2
//
// An unindented `action NAME` line starts an action; the lines after it,
// indented or not, are its commands, until the next. Comment lines just
// above an action describe it, `# $N: text` inside one says what $N is
// for, and `# code: XY` gives it a code. Other blank and # lines are
// ignored. No two actions have the same code, nor one code that starts
// another (g and gu): typing a code starts its action at once.
//
// $N (or ${N}), for N from 1, is replaced by the value given when the
// action runs. The same $N may appear any number of times: it's asked for
// once. Values are put in as typed, without quoting: write "$1" where the
// shell needs quotes.
//
// Save and Delete change one action in the file and keep the rest of it
// as it was.
package useraction

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/colboycolinmeeks/kooperconsole/internal/session"
)

// Action is one action: its commands, run in order.
type Action struct {
	Name   string
	Code   string         // typed in the actions window, starts it; "" none
	Desc   string         // from the comment lines above it
	Lines  []string       // the commands, as written
	Labels map[int]string // what $N is for, from "# $N: text"
}

// File is where actions are kept.
func File(d session.Dirs) string { return filepath.Join(d.Config, "actions") }

// header is what a new actions file starts with, before its actions.
const header = `# kc actions: ctrl+] a runs one, a line at a time, and stops if a line fails.
#
# "action NAME" starts an action; the lines after it are its commands.
# $1, $2… are asked for when it runs (the same one can be used again);
# "# $1: text" says what to ask. "# code: XY" gives an action a code of
# one or two letters or digits: ctrl+] a XY runs it. Comment lines just
# above an action describe it in the actions window.
`

// Example is what a new actions file starts with when you open it
// yourself.
const Example = header + `
# Commit everything and push it
action commit-push
  # code: cp
  # $1: commit message
  # $2: branch
  git add .
  git commit -m "$1"
  git push origin $2
`

// Load reads the actions in file. A file that isn't there has none.
func Load(file string) ([]Action, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(string(b))
}

var (
	varRef   = regexp.MustCompile(`\$(?:(\d+)|\{(\d+)\})`)
	labelRef = regexp.MustCompile(`^#\s*\$\{?(\d+)\}?\s*[:=]\s*(.*)$`)
	codeRef  = regexp.MustCompile(`(?i)^#\s*code\s*[:=]\s*(.*)$`)
)

// CheckCode says what's wrong with code as an action's code, if anything:
// it's one or two letters or digits. "" (no code) is fine.
func CheckCode(code string) error {
	if code == "" {
		return nil
	}
	if len(code) > 2 {
		return fmt.Errorf("a code is one or two letters or digits, not %q", code)
	}
	for _, r := range code {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return fmt.Errorf("a code is one or two letters or digits, not %q", code)
		}
	}
	return nil
}

// CodeClash is the action in as, other than the one called except, whose
// code can't be had with code: the same, or one starting the other (as g
// and gu do, which would leave gu impossible to type). "" if none.
func CodeClash(as []Action, code, except string) string {
	c := strings.ToLower(code)
	if c == "" {
		return ""
	}
	for _, a := range as {
		o := strings.ToLower(a.Code)
		if a.Name == except || o == "" {
			continue
		}
		if strings.HasPrefix(o, c) || strings.HasPrefix(c, o) {
			return a.Name
		}
	}
	return ""
}

// ByCode is the action whose code is code, ignoring case.
func ByCode(as []Action, code string) (Action, bool) {
	for _, a := range as {
		if a.Code != "" && strings.EqualFold(a.Code, code) {
			return a, true
		}
	}
	return Action{}, false
}

// Parse reads actions from the text of an actions file.
func Parse(text string) ([]Action, error) {
	as, _, err := parse(text)
	return as, err
}

// span is where an action is in its file's lines: from its description
// (or its action line) up to the next action's, less blank lines at the
// end.
type span struct{ start, end int }

func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1] // the newline that ends the last line
	}
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, "\r")
	}
	return lines
}

func parse(text string) ([]Action, []span, error) {
	var out []Action
	var spans []span
	var comment []string // comment lines waiting for an action to describe
	commentAt := -1      // the line the first of them is on
	seen := map[string]bool{}
	lines := splitLines(text)
	for i, raw := range lines {
		n := i + 1
		line := strings.TrimSpace(raw)
		indented := line != "" && raw[0] != line[0]
		switch {
		case line == "":
			comment, commentAt = nil, -1
		case strings.HasPrefix(line, "#"):
			if m := labelRef.FindStringSubmatch(line); m != nil && len(out) > 0 {
				if v, err := strconv.Atoi(m[1]); err == nil && v > 0 {
					out[len(out)-1].Labels[v] = strings.TrimSpace(m[2])
				}
				continue
			}
			if m := codeRef.FindStringSubmatch(line); m != nil && len(out) > 0 {
				a := &out[len(out)-1]
				code := strings.TrimSpace(m[1])
				if err := CheckCode(code); err != nil {
					return out, spans, fmt.Errorf("line %d: %w", n, err)
				}
				if a.Code != "" {
					return out, spans, fmt.Errorf("line %d: action %s has a code already", n, a.Name)
				}
				if other := CodeClash(out[:len(out)-1], code, ""); other != "" {
					return out, spans, fmt.Errorf("line %d: code %s clashes with %s's code: typing one would start the other", n, code, other)
				}
				a.Code = code
				continue
			}
			if commentAt < 0 {
				commentAt = i
			}
			comment = append(comment, strings.TrimSpace(strings.TrimLeft(line, "#")))
		case !indented && isActionLine(line):
			name := strings.TrimSpace(line[len("action"):])
			if name == "" {
				return out, spans, fmt.Errorf("line %d: an action needs a name: \"action NAME\"", n)
			}
			if seen[strings.ToLower(name)] {
				return out, spans, fmt.Errorf("line %d: there's already an action called %s", n, name)
			}
			seen[strings.ToLower(name)] = true
			if len(out) > 0 && len(out[len(out)-1].Lines) == 0 {
				return out, spans, fmt.Errorf("action %s has no commands", out[len(out)-1].Name)
			}
			start := i
			if commentAt >= 0 {
				start = commentAt
			}
			if len(spans) > 0 {
				spans[len(spans)-1].end = start
			}
			out = append(out, Action{Name: name, Desc: strings.Join(comment, " "), Labels: map[int]string{}})
			spans = append(spans, span{start: start})
			comment, commentAt = nil, -1
		default:
			if len(out) == 0 {
				return out, spans, fmt.Errorf("line %d: commands go under an \"action NAME\" line", n)
			}
			a := &out[len(out)-1]
			a.Lines = append(a.Lines, line)
			comment, commentAt = nil, -1
		}
	}
	if len(out) > 0 && len(out[len(out)-1].Lines) == 0 {
		return out, spans, fmt.Errorf("action %s has no commands", out[len(out)-1].Name)
	}
	if len(spans) > 0 {
		spans[len(spans)-1].end = len(lines)
	}
	for i := range spans {
		for spans[i].end > spans[i].start && strings.TrimSpace(lines[spans[i].end-1]) == "" {
			spans[i].end--
		}
	}
	return out, spans, nil
}

// isActionLine reports whether line starts an action: "action" and a
// space, in any case.
func isActionLine(line string) bool {
	f := strings.Fields(line)
	return len(f) > 0 && strings.EqualFold(f[0], "action") &&
		(len(f) == 1 || len(line) > len("action") && (line[len("action")] == ' ' || line[len("action")] == '\t'))
}

// Vars are the variables the action uses, each once, lowest first.
func (a Action) Vars() []int {
	seen := map[int]bool{}
	var out []int
	for _, l := range a.Lines {
		for _, m := range varRef.FindAllStringSubmatch(l, -1) {
			if v := varNumber(m); v > 0 && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	sort.Ints(out)
	return out
}

// Fill is the action's lines with each variable that has a value replaced
// by it. Variables without one are left as they are.
func (a Action) Fill(vals map[int]string) []string {
	out := make([]string, len(a.Lines))
	for i, l := range a.Lines {
		out[i] = varRef.ReplaceAllStringFunc(l, func(s string) string {
			if v, ok := vals[varNumber(varRef.FindStringSubmatch(s))]; ok {
				return v
			}
			return s
		})
	}
	return out
}

// Summary is the action's commands on one line.
func (a Action) Summary() string { return strings.Join(a.Lines, " ; ") }

func varNumber(m []string) int {
	s := m[1]
	if s == "" {
		s = m[2]
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return v
}

// Text is the action as written in the actions file: its description,
// its action line, what each $N is for, and its commands.
func (a Action) Text() []string {
	var out []string
	if a.Desc != "" {
		out = append(out, "# "+a.Desc)
	}
	out = append(out, "action "+a.Name)
	if a.Code != "" {
		out = append(out, "  # code: "+a.Code)
	}
	var ns []int
	for n, l := range a.Labels {
		if l != "" {
			ns = append(ns, n)
		}
	}
	sort.Ints(ns)
	for _, n := range ns {
		out = append(out, fmt.Sprintf("  # $%d: %s", n, a.Labels[n]))
	}
	for _, l := range a.Lines {
		out = append(out, "  "+l)
	}
	return out
}

// Clean is the action tidied up to be saved, or why it can't be: a name
// on one line, a description on one line, commands without blank ones,
// and what to ask only for the variables it uses.
func (a Action) Clean() (Action, error) {
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	out := Action{Name: oneLine(a.Name), Code: strings.TrimSpace(a.Code), Desc: oneLine(a.Desc), Labels: map[int]string{}}
	if out.Name == "" {
		return out, errors.New("an action needs a name")
	}
	if err := CheckCode(out.Code); err != nil {
		return out, err
	}
	if strings.HasPrefix(out.Name, "#") {
		return out, errors.New("an action's name can't start with #")
	}
	for _, l := range a.Lines {
		for _, l := range strings.Split(l, "\n") {
			l = strings.TrimSpace(l)
			switch {
			case l == "":
			case strings.HasPrefix(l, "#"):
				return out, fmt.Errorf("a command can't start with #: %s", l)
			default:
				out.Lines = append(out.Lines, l)
			}
		}
	}
	if len(out.Lines) == 0 {
		return out, fmt.Errorf("action %s needs a command", out.Name)
	}
	for _, n := range out.Vars() {
		if l := oneLine(a.Labels[n]); l != "" {
			out.Labels[n] = l
		}
	}
	return out, nil
}

// Copy is a copy of the action that shares nothing with it.
func (a Action) Copy() Action {
	a.Lines = append([]string(nil), a.Lines...)
	labels := map[int]string{}
	for n, l := range a.Labels {
		labels[n] = l
	}
	a.Labels = labels
	return a
}

// CopyName is a name for a copy of the action called name that none of
// as has: name-copy, then name-copy-2 and so on.
func CopyName(as []Action, name string) string {
	taken := func(n string) bool {
		for _, a := range as {
			if strings.EqualFold(a.Name, n) {
				return true
			}
		}
		return false
	}
	n := name + "-copy"
	for i := 2; taken(n); i++ {
		n = fmt.Sprintf("%s-copy-%d", name, i)
	}
	return n
}

// Save writes a to file in place of the action called old, or after the
// others when old is "". The rest of the file is kept as it was. A file
// with a mistake in it isn't changed.
func Save(file, old string, a Action) error {
	a, err := a.Clean()
	if err != nil {
		return err
	}
	text, err := read(file)
	if err != nil {
		return err
	}
	as, spans, err := parse(text)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	at := -1
	for i, x := range as {
		if old != "" && x.Name == old {
			at = i
			continue
		}
		if strings.EqualFold(x.Name, a.Name) {
			return fmt.Errorf("there's already an action called %s", x.Name)
		}
	}
	if other := CodeClash(as, a.Code, old); other != "" {
		return fmt.Errorf("code %s clashes with %s's code: typing one would start the other", a.Code, other)
	}
	if old != "" && at < 0 {
		return fmt.Errorf("there's no action called %s now: was the file changed?", old)
	}
	lines := splitLines(text)
	if at >= 0 {
		s := spans[at]
		lines = append(lines[:s.start:s.start], append(a.Text(), lines[s.end:]...)...)
	} else {
		if len(lines) == 0 && text == "" {
			lines = splitLines(header)
		}
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		lines = append(lines, a.Text()...)
	}
	return write(file, lines)
}

// Delete takes the action called name, and its description, out of file.
func Delete(file, name string) error {
	text, err := read(file)
	if err != nil {
		return err
	}
	as, spans, err := parse(text)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	for i, a := range as {
		if a.Name != name {
			continue
		}
		lines := splitLines(text)
		s := spans[i]
		// Take a blank line with it, so two don't meet.
		if s.end < len(lines) && strings.TrimSpace(lines[s.end]) == "" &&
			(s.start == 0 || strings.TrimSpace(lines[s.start-1]) == "") {
			s.end++
		} else if s.end == len(lines) && s.start > 0 && strings.TrimSpace(lines[s.start-1]) == "" {
			s.start--
		}
		return write(file, append(lines[:s.start:s.start], lines[s.end:]...))
	}
	return fmt.Errorf("there's no action called %s now: was the file changed?", name)
}

func read(file string) (string, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// write puts lines in file, by way of a file beside it, so a failure
// leaves the old one.
func write(file string, lines []string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	text := strings.Join(lines, "\n")
	if text != "" {
		text += "\n"
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(file); err == nil {
		mode = st.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(file), ".actions-*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), mode)
	}
	if err == nil {
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
