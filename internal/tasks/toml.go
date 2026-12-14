// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package tasks

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
)

// tomlEntry is one "key = value" of a TOML file, with the table it's in.
// It's just enough TOML for Cargo and mise files, without a library: the
// value is kept as written, and read with tomlString, tomlStrings and
// tomlInline.
type tomlEntry struct {
	Table []string // [tasks.build] → tasks, build; [[bin]] → bin
	Index int      // which [[bin]] this is, from 0; -1 in a plain [table]
	Key   []string // alias.b = … → alias, b
	Value string
}

// readTOML returns the entries of a TOML file in order. Lines it can't
// make sense of are skipped.
func readTOML(b []byte) []tomlEntry {
	var out []tomlEntry
	var table []string
	index := -1
	count := map[string]int{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		l := strings.TrimSpace(tomlUncomment(sc.Text()))
		switch {
		case l == "":
		case strings.HasPrefix(l, "[["):
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(l, "[["), "]]"))
			table, index = tomlKey(name), count[name]
			count[name]++
		case strings.HasPrefix(l, "["):
			table, index = tomlKey(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(l, "["), "]"))), -1
		default:
			parts := splitTop(l, '=')
			if len(parts) < 2 {
				continue
			}
			v := strings.TrimSpace(strings.Join(parts[1:], "="))
			// A value can go on over more lines: """…""", '''…''' or […].
			for !tomlComplete(v) && sc.Scan() {
				next := sc.Text()
				if !strings.HasPrefix(v, `"""`) && !strings.HasPrefix(v, `'''`) {
					next = strings.TrimSpace(tomlUncomment(next))
				}
				v += "\n" + next
			}
			out = append(out, tomlEntry{Table: table, Index: index, Key: tomlKey(parts[0]), Value: v})
		}
	}
	return out
}

// tomlComplete says whether a value has all its lines.
func tomlComplete(v string) bool {
	for _, q := range []string{`"""`, `'''`} {
		if strings.HasPrefix(v, q) {
			return strings.Count(v, q) >= 2
		}
	}
	if strings.HasPrefix(v, "[") {
		return tomlDepth(v) == 0
	}
	return true
}

// tomlDepth is how many brackets and braces are left open, outside strings.
func tomlDepth(s string) int {
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		}
	}
	return depth
}

// tomlUncomment cuts a # comment off a line, leaving # inside strings.
func tomlUncomment(l string) string {
	var quote byte
	for i := 0; i < len(l); i++ {
		c := l[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#':
			return l[:i]
		}
	}
	return l
}

// splitTop splits s at sep where it's outside strings, brackets and
// braces.
func splitTop(s string, sep byte) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		case c == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// tomlKey splits a dotted key or table name into its parts, unquoted.
func tomlKey(s string) []string {
	var out []string
	for _, p := range splitTop(s, '.') {
		p = strings.TrimSpace(p)
		if u, ok := tomlString(p); ok {
			p = u
		}
		out = append(out, p)
	}
	return out
}

// tomlString reads a string value in any of TOML's four quotings.
func tomlString(v string) (string, bool) {
	v = strings.TrimSpace(v)
	switch {
	case len(v) >= 6 && strings.HasPrefix(v, `"""`) && strings.HasSuffix(v, `"""`):
		s := strings.TrimPrefix(v[3:len(v)-3], "\n")
		if u, err := strconv.Unquote(`"` + strings.ReplaceAll(s, "\n", `\n`) + `"`); err == nil {
			return u, true
		}
		return s, true
	case len(v) >= 6 && strings.HasPrefix(v, `'''`) && strings.HasSuffix(v, `'''`):
		return strings.TrimPrefix(v[3:len(v)-3], "\n"), true
	case len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"':
		if u, err := strconv.Unquote(v); err == nil {
			return u, true
		}
		return v[1 : len(v)-1], true
	case len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'':
		return v[1 : len(v)-1], true
	}
	return "", false
}

// tomlStrings reads a string, or an array of strings.
func tomlStrings(v string) []string {
	v = strings.TrimSpace(v)
	if s, ok := tomlString(v); ok {
		return []string{s}
	}
	if !strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]") {
		return nil
	}
	var out []string
	for _, p := range splitTop(v[1:len(v)-1], ',') {
		if s, ok := tomlString(p); ok {
			out = append(out, s)
		}
	}
	return out
}

// tomlInline reads an inline table, { run = "x", description = "y" }:
// strings (an array of them joined by &&), and other values as written.
func tomlInline(v string) map[string]string {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "{") || !strings.HasSuffix(v, "}") {
		return nil
	}
	out := map[string]string{}
	for _, p := range splitTop(v[1:len(v)-1], ',') {
		kv := splitTop(p, '=')
		if len(kv) < 2 {
			continue
		}
		k := strings.Join(tomlKey(kv[0]), ".")
		raw := strings.TrimSpace(strings.Join(kv[1:], "="))
		if ss := tomlStrings(raw); len(ss) > 0 {
			out[k] = strings.Join(ss, " && ")
		} else {
			out[k] = raw
		}
	}
	return out
}
