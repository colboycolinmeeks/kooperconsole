// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package tasks

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

// rakeTasks reads the nearest Rakefile, as rake finds it.
func rakeTasks(dir string) (Group, bool) {
	p := findUp(dir, "Rakefile", "rakefile", "Rakefile.rb", "rakefile.rb")
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parseRakefile)
	g.Provider, g.Runner = "rake", "rake"
	return g, ok
}

var (
	rakeDesc      = regexp.MustCompile(`^\s*desc\s*\(?\s*["'](.*)["']`)
	rakeTask      = regexp.MustCompile(`^\s*(?:multi)?task\s*\(?\s*(?::([\w-]+)|["']([\w:-]+)["']|([\w-]+):)`)
	rakeNamespace = regexp.MustCompile(`^(\s*)namespace\s*\(?\s*(?::([\w-]+)|["']([\w-]+)["'])`)
	rakeEnd       = regexp.MustCompile(`^(\s*)end\b`)
)

// parseRakefile returns the tasks, inside their namespaces (db:migrate),
// with the desc above each. As `rake -T` does, if any task has a desc,
// only those are listed. Namespaces are followed by indentation: the end
// level with a namespace closes it.
func parseRakefile(b []byte) ([]Task, error) {
	type ns struct {
		indent int
		name   string
	}
	var stack []ns
	var all, described []Task
	desc := ""
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := sc.Text()
		if strings.TrimSpace(l) == "" || strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		if m := rakeEnd.FindStringSubmatch(l); m != nil {
			if n := len(stack); n > 0 && stack[n-1].indent == len(m[1]) {
				stack = stack[:n-1]
			}
			continue
		}
		if m := rakeNamespace.FindStringSubmatch(l); m != nil {
			stack = append(stack, ns{len(m[1]), m[2] + m[3]})
			continue
		}
		if m := rakeDesc.FindStringSubmatch(l); m != nil {
			desc = m[1]
			continue
		}
		if m := rakeTask.FindStringSubmatch(l); m != nil {
			name := m[1] + m[2] + m[3]
			for i := len(stack) - 1; i >= 0; i-- {
				name = stack[i].name + ":" + name
			}
			t := Task{Name: name, Desc: desc}
			all = append(all, t)
			if desc != "" {
				described = append(described, t)
			}
			desc = ""
		}
	}
	if len(described) > 0 {
		return described, sc.Err()
	}
	return all, sc.Err()
}
