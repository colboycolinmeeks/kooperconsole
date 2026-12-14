// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package tasks

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// denoTasks reads the "tasks" of the nearest deno.json or deno.jsonc.
func denoTasks(dir string) (Group, bool) {
	p := findUp(dir, "deno.json", "deno.jsonc")
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parseDenoJSON)
	g.Provider, g.Runner = "deno", "deno task"
	return g, ok
}

// parseDenoJSON returns the tasks in the order they're written. A task is
// a command, or {"command": …, "description": …}.
func parseDenoJSON(b []byte) ([]Task, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(stripJSONC(b), &top); err != nil {
		return nil, fmt.Errorf("deno.json: %v", err)
	}
	raw, ok := top["tasks"]
	if !ok {
		return nil, nil
	}
	var out []Task
	err := eachMember(raw, func(name string, v json.RawMessage) {
		var t struct{ Command, Description string }
		if json.Unmarshal(v, &t.Command) != nil {
			json.Unmarshal(v, &t)
		}
		desc := t.Description
		if desc == "" {
			desc = t.Command
		}
		out = append(out, Task{Name: name, Desc: desc})
	})
	if err != nil {
		return out, fmt.Errorf("deno.json: tasks %v", err)
	}
	return out, nil
}

// stripJSONC turns JSON with comments and trailing commas (deno.jsonc)
// into JSON.
func stripJSONC(b []byte) []byte {
	out := make([]byte, 0, len(b))
	inString := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case inString:
			out = append(out, c)
			if c == '\\' && i+1 < len(b) {
				i++
				out = append(out, b[i])
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
			out = append(out, c)
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
			i--
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := strings.Index(string(b[i+2:]), "*/")
			if end < 0 {
				return out
			}
			i += end + 3
		case c == '}' || c == ']':
			// Drop a comma before the close: `{"a": 1,}`.
			j := len(out) - 1
			for j >= 0 && strings.ContainsRune(" \t\r\n", rune(out[j])) {
				j--
			}
			if j >= 0 && out[j] == ',' {
				out = append(out[:j], out[j+1:]...)
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

// composerScripts reads the "scripts" of the nearest composer.json.
func composerScripts(dir string) (Group, bool) {
	p := findUp(dir, "composer.json")
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parseComposerJSON)
	g.Provider, g.Runner = "composer", "composer run"
	return g, ok
}

// parseComposerJSON returns the scripts in the order they're written,
// described by "scripts-descriptions" or else by their commands.
func parseComposerJSON(b []byte) ([]Task, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, fmt.Errorf("composer.json: %v", err)
	}
	raw, ok := top["scripts"]
	if !ok {
		return nil, nil
	}
	var descs map[string]string
	json.Unmarshal(top["scripts-descriptions"], &descs)
	var out []Task
	err := eachMember(raw, func(name string, v json.RawMessage) {
		desc := descs[name]
		if desc == "" {
			var cmds []string
			var cmd string
			if json.Unmarshal(v, &cmd) == nil {
				cmds = []string{cmd}
			} else {
				json.Unmarshal(v, &cmds)
			}
			desc = strings.Join(cmds, " && ")
		}
		out = append(out, Task{Name: name, Desc: desc})
	})
	if err != nil {
		return out, fmt.Errorf("composer.json: scripts %v", err)
	}
	return out, nil
}

// miseTasks reads the tasks of the nearest mise config file.
func miseTasks(dir string) (Group, bool) {
	p := findUp(dir, "mise.toml", ".mise.toml",
		filepath.Join(".config", "mise.toml"), filepath.Join(".config", "mise", "config.toml"), filepath.Join("mise", "config.toml"))
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parseMiseToml)
	g.Provider, g.Runner = "mise", "mise run"
	return g, ok
}

// parseMiseToml returns the tasks of a mise.toml, as [tasks.name] tables
// or `name = …` under [tasks], with their description or else their
// command. Hidden tasks are left out.
func parseMiseToml(b []byte) ([]Task, error) {
	var out []Task
	index := map[string]int{}
	hidden := map[string]bool{}
	task := func(name string) *Task {
		i, ok := index[name]
		if !ok {
			i = len(out)
			index[name] = i
			out = append(out, Task{Name: name})
		}
		return &out[i]
	}
	run := map[string]string{}
	for _, e := range readTOML(b) {
		key := append(append([]string{}, e.Table...), e.Key...)
		if len(key) < 2 || key[0] != "tasks" || e.Index >= 0 {
			continue
		}
		name, rest := key[1], key[2:]
		t := task(name)
		switch {
		case len(rest) == 0:
			if fields := tomlInline(e.Value); fields != nil {
				t.Desc, run[name] = fields["description"], fields["run"]
				hidden[name] = strings.TrimSpace(fields["hide"]) == "true"
			} else {
				run[name] = strings.Join(tomlStrings(e.Value), " && ")
			}
		case len(rest) == 1 && rest[0] == "description":
			t.Desc, _ = tomlString(e.Value)
		case len(rest) == 1 && rest[0] == "run":
			run[name] = strings.Join(tomlStrings(e.Value), " && ")
		case len(rest) == 1 && rest[0] == "hide":
			hidden[name] = strings.TrimSpace(e.Value) == "true"
		}
	}
	var shown []Task
	for _, t := range out {
		if hidden[t.Name] {
			continue
		}
		if t.Desc == "" {
			t.Desc = strings.TrimSpace(strings.SplitN(run[t.Name], "\n", 2)[0])
		}
		shown = append(shown, t)
	}
	return shown, nil
}
