// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package tasks

import (
	"os"
	"path/filepath"
	"strings"
)

// pyproject is what kc needs from a pyproject.toml.
type pyproject struct {
	scripts []Task // [project.scripts] and [tool.poetry.scripts]: entry points
	pdm     []Task // [tool.pdm.scripts]
	hatch   []Task // [tool.hatch.envs.*.scripts]: "name", or "env:name"
	poe     []Task // [tool.poe.tasks]
	tools   map[string]bool
	pytest  bool // the project uses pytest
}

func parsePyproject(b []byte) (pyproject, error) {
	p := pyproject{tools: map[string]bool{}, pytest: strings.Contains(string(b), "pytest")}
	type list struct {
		ts    *[]Task
		index map[string]int
	}
	lists := map[string]*list{}
	task := func(which string, ts *[]Task, name string) *Task {
		l := lists[which]
		if l == nil {
			l = &list{ts: ts, index: map[string]int{}}
			lists[which] = l
		}
		i, ok := l.index[name]
		if !ok {
			i = len(*ts)
			l.index[name] = i
			*ts = append(*ts, Task{Name: name})
		}
		return &(*ts)[i]
	}
	// set fills a task from "name = value": a command, a list of them, or
	// an inline table with the command and its help.
	set := func(t *Task, v string, keys ...string) {
		if fields := tomlInline(v); fields != nil {
			// tomlInline has read the strings already.
			t.Desc = fields["help"]
			for _, k := range keys {
				if t.Desc == "" {
					t.Desc = fields[k]
				}
			}
			return
		}
		if s, ok := tomlString(v); ok {
			t.Desc = s
		} else if cmd := tomlStrings(v); len(cmd) > 0 {
			t.Desc = strings.Join(cmd, " && ")
		}
	}
	cmdKeys := []string{"cmd", "shell", "call", "script", "composite", "sequence"}
	for _, e := range readTOML(b) {
		key := append(append([]string{}, e.Table...), e.Key...)
		if len(key) >= 2 && key[0] == "tool" {
			p.tools[key[1]] = true
		}
		switch {
		case len(key) == 3 && (key[0] == "project" && key[1] == "scripts"):
			set(task("scripts", &p.scripts, key[2]), e.Value)
		case len(key) == 4 && key[0] == "tool" && key[1] == "poetry" && key[2] == "scripts":
			set(task("scripts", &p.scripts, key[3]), e.Value, "callable")
		case len(key) >= 4 && key[0] == "tool" && key[1] == "pdm" && key[2] == "scripts":
			name := key[3]
			if name == "_" || strings.HasPrefix(name, "_") {
				continue // shared options, or a private script
			}
			t := task("pdm", &p.pdm, name)
			switch {
			case len(key) == 4:
				set(t, e.Value, cmdKeys...)
			case len(key) == 5 && key[4] == "help":
				t.Desc, _ = tomlString(e.Value)
			case len(key) == 5 && t.Desc == "" && contains(cmdKeys, key[4]):
				set(t, e.Value)
			}
		case len(key) >= 6 && key[0] == "tool" && key[1] == "hatch" && key[2] == "envs" && key[4] == "scripts":
			name := key[5]
			if key[3] != "default" {
				name = key[3] + ":" + name
			}
			set(task("hatch", &p.hatch, name), e.Value)
		case len(key) >= 4 && key[0] == "tool" && key[1] == "poe" && key[2] == "tasks":
			name := key[3]
			if strings.HasPrefix(name, "_") {
				continue
			}
			t := task("poe", &p.poe, name)
			switch {
			case len(key) == 4:
				set(t, e.Value, cmdKeys...)
			case len(key) == 5 && key[4] == "help":
				t.Desc, _ = tomlString(e.Value)
			case len(key) == 5 && t.Desc == "" && contains(cmdKeys, key[4]):
				set(t, e.Value)
			}
		}
	}
	return p, nil
}

func contains(list []string, s string) bool {
	for _, l := range list {
		if l == s {
			return true
		}
	}
	return false
}

// pythonRunner is the tool a Python project is run with: from its lock
// file, or else the tool its pyproject.toml configures; "" for none.
func pythonRunner(root string, p pyproject) string {
	for _, lf := range []struct{ file, tool string }{
		{"uv.lock", "uv"}, {"poetry.lock", "poetry"}, {"pdm.lock", "pdm"},
	} {
		if _, err := os.Stat(filepath.Join(root, lf.file)); err == nil {
			return lf.tool
		}
	}
	for _, t := range []string{"uv", "poetry", "pdm", "hatch"} {
		if p.tools[t] {
			return t
		}
	}
	return ""
}

// pythonCommands are offered for each tool, as cargo's are: a Python
// project's scripts are few, and these are what you run.
var pythonCommands = map[string][]Task{
	"uv":     {{Name: "sync", Desc: "Install the dependencies"}, {Name: "lock --upgrade", Desc: "Upgrade the locked dependencies"}, {Name: "build", Desc: "Build the package"}},
	"poetry": {{Name: "install", Desc: "Install the dependencies"}, {Name: "update", Desc: "Upgrade the dependencies"}, {Name: "build", Desc: "Build the package"}},
	"pdm":    {{Name: "install", Desc: "Install the dependencies"}, {Name: "update", Desc: "Upgrade the dependencies"}, {Name: "build", Desc: "Build the package"}},
	"hatch":  {{Name: "test", Desc: "Run the tests"}, {Name: "build", Desc: "Build the package"}, {Name: "shell", Desc: "Enter the project's environment"}},
}

// pythonTasks lists, for the nearest pyproject.toml: what its tool runs
// (`uv run`, `poetry run`, `pdm run`, `hatch run`): the project's scripts
// and, under pdm and hatch, their own; then the tool's common commands.
// With no tool, the entry points, which are on the PATH once installed.
func pythonTasks(dir string) (Group, bool) {
	p := findUp(dir, "pyproject.toml")
	if p == "" {
		return Group{}, false
	}
	m, _, err := loadAs(p, parsePyproject)
	tool := pythonRunner(filepath.Dir(p), m)
	g := pythonRun(p, m, tool)
	g.Err = err
	if tool == "" {
		return g, true
	}
	full := func(t Task) Task {
		t.Cmd = g.Runner + " " + t.Name
		return t
	}
	for i, t := range g.Tasks {
		g.Tasks[i] = full(t)
	}
	if m.pytest && tool != "hatch" {
		g.Tasks = append(g.Tasks, full(Task{Name: "pytest", Desc: "Run the tests"}))
	}
	for _, t := range pythonCommands[tool] {
		t.Cmd = tool + " " + t.Name
		g.Tasks = append(g.Tasks, t)
	}
	return g, true
}

// pythonRun is what `TOOL run` runs in the project at p.
func pythonRun(p string, m pyproject, tool string) Group {
	g := Group{Provider: "python", File: p}
	if tool != "" {
		g.Runner = tool + " run"
	}
	g.Tasks = append(g.Tasks, m.scripts...)
	switch tool {
	case "pdm":
		g.Tasks = append(g.Tasks, m.pdm...)
	case "hatch":
		g.Tasks = append(g.Tasks, m.hatch...)
	}
	return g
}

// pythonForTool is the scripts for `TOOL run`, typed.
func pythonForTool(dir, tool string) (Group, bool) {
	p := findUp(dir, "pyproject.toml")
	if p == "" {
		return Group{}, false
	}
	m, _, err := loadAs(p, parsePyproject)
	g := pythonRun(p, m, tool)
	g.Err = err
	if m.pytest && tool != "hatch" {
		g.Tasks = append(g.Tasks, Task{Name: "pytest", Desc: "Run the tests"})
	}
	return g, len(g.Tasks) > 0
}

// poeTasks reads the poethepoet tasks of the nearest pyproject.toml.
func poeTasks(dir string) (Group, bool) {
	p := findUp(dir, "pyproject.toml")
	if p == "" {
		return Group{}, false
	}
	m, _, err := loadAs(p, parsePyproject)
	if len(m.poe) == 0 && err == nil {
		return Group{}, false
	}
	return Group{Provider: "poe", Runner: "poe", File: p, Tasks: m.poe, Err: err}, true
}
