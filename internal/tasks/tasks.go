// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package tasks finds the scripts a folder offers: a project's own
// commands in its .kc file, npm scripts in package.json, deno tasks,
// composer scripts, make targets, just recipes, Taskfile and mise tasks,
// cargo's commands, Python projects' scripts (uv, poetry, pdm, hatch,
// poe), Gradle and Maven tasks, and rake tasks. kc shows them when you type `npm run`, `make`,
// `cargo` and so on, and under ctrl+] s.
package tasks

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// Task is something that can be run.
type Task struct {
	Name string
	Desc string // the command it runs, or its description
	Cmd  string // the whole command line, for a .kc command; "" runs Name with the group's runner
}

// Group is the tasks from one file.
type Group struct {
	Provider string // kc, npm, deno, composer, make, just, task, mise, cargo, python, poe, gradle, maven, rake
	Runner   string // the command that runs one: "npm run", "pnpm run", "make"
	File     string // the file they came from
	Tasks    []Task
	Err      error // the file couldn't be read
}

// Command is the line that runs task t.
func (g Group) Command(t Task) string {
	if t.Cmd != "" {
		return t.Cmd
	}
	if g.Runner == "" {
		return t.Name // a program of its own: an installed entry point
	}
	return g.Runner + " " + t.Name
}

// Line is a command line that asks for a task.
type Line struct {
	Group
	Prefix string // what's typed of the task's name so far
}

// Matching returns the tasks whose names start with l.Prefix (ignoring
// case), then those that contain it.
func (l Line) Matching() []Task {
	p := strings.ToLower(l.Prefix)
	var starts, contains []Task
	for _, t := range l.Tasks {
		n := strings.ToLower(t.Name)
		switch {
		case strings.HasPrefix(n, p):
			starts = append(starts, t)
		case strings.Contains(n, p):
			contains = append(contains, t)
		}
	}
	return append(starts, contains...)
}

var (
	npmLine  = regexp.MustCompile(`^\s*(npm|pnpm|yarn|bun)\s+(run|run-script)(\s+(\S*))?$`)
	shortRun = regexp.MustCompile(`^\s*(pnpm|yarn)\s+(\S*)$`)
	makeLine = regexp.MustCompile(`^\s*(make|just|task|cargo)\s+(\S*)$`)
	runLine  = regexp.MustCompile(`^\s*(deno\s+task|composer\s+run(?:-script)?|mise\s+run)(\s+(\S*))?$`)
	cargoRun = regexp.MustCompile(`^\s*(cargo\s+(?:run|build)\s+--(bin|example))\s+(\S*)$`)
	pyRun    = regexp.MustCompile(`^\s*(uv|poetry|pdm|hatch)\s+run(\s+(\S*))?$`)
	toolLine = regexp.MustCompile(`^\s*(poe|(?:\S*/)?gradlew(?:\.bat)?|gradle|(?:\S*/)?mvnw(?:\.cmd)?|mvn|(?:bundle\s+exec\s+)?rake)\s+(\S*)$`)
)

// ForLine reads a command line being typed in dir and, if it asks for a
// task (`npm run b`, `make te`), returns the tasks it could mean.
func ForLine(line, dir string) (Line, bool) {
	if m := npmLine.FindStringSubmatch(line); m != nil {
		g, ok := npmScripts(dir)
		if !ok {
			return Line{}, false
		}
		g.Runner = m[1] + " " + m[2]
		return Line{Group: g, Prefix: m[4]}, true
	}
	if m := shortRun.FindStringSubmatch(line); m != nil {
		// `pnpm build` and `yarn build` run scripts too, but `yarn add` is
		// no script: offer only names that match.
		g, ok := npmScripts(dir)
		if !ok {
			return Line{}, false
		}
		g.Runner = m[1]
		l := Line{Group: g, Prefix: m[2]}
		if len(l.Matching()) == 0 {
			return Line{}, false
		}
		return l, true
	}
	if m := makeLine.FindStringSubmatch(line); m != nil {
		var g Group
		var ok bool
		switch m[1] {
		case "make":
			g, ok = makeTargets(dir)
		case "just":
			g, ok = justRecipes(dir)
		case "task":
			g, ok = taskfileTasks(dir)
		case "cargo":
			g, ok = cargoTasks(dir)
		}
		if !ok {
			return Line{}, false
		}
		return Line{Group: g, Prefix: m[2]}, true
	}
	if m := runLine.FindStringSubmatch(line); m != nil {
		var g Group
		var ok bool
		switch runner := strings.Fields(m[1]); runner[0] {
		case "deno":
			g, ok = denoTasks(dir)
		case "composer":
			g, ok = composerScripts(dir)
		case "mise":
			g, ok = miseTasks(dir)
		}
		if !ok {
			return Line{}, false
		}
		g.Runner = strings.Join(strings.Fields(m[1]), " ") // as typed: `composer run-script`
		return Line{Group: g, Prefix: m[3]}, true
	}
	if m := cargoRun.FindStringSubmatch(line); m != nil {
		// `cargo run --bin ` and `--example `: the binaries or examples.
		g, ok := cargoTargets(dir, m[2])
		if !ok {
			return Line{}, false
		}
		g.Runner = strings.Join(strings.Fields(m[1]), " ")
		return Line{Group: g, Prefix: m[3]}, true
	}
	if m := pyRun.FindStringSubmatch(line); m != nil {
		g, ok := pythonForTool(dir, m[1])
		if !ok {
			return Line{}, false
		}
		return Line{Group: g, Prefix: m[3]}, true
	}
	if m := toolLine.FindStringSubmatch(line); m != nil {
		runner := strings.Join(strings.Fields(m[1]), " ")
		var g Group
		var ok bool
		words := strings.Fields(runner)
		tool := filepath.Base(words[len(words)-1]) // rake, of bundle exec rake
		tool = strings.TrimSuffix(strings.TrimSuffix(tool, ".bat"), ".cmd")
		switch tool {
		case "poe":
			g, ok = poeTasks(dir)
		case "gradle", "gradlew":
			g, ok = gradleTasks(dir)
		case "mvn", "mvnw":
			g, ok = mavenTasks(dir)
		case "rake":
			g, ok = rakeTasks(dir)
		}
		if !ok {
			return Line{}, false
		}
		g.Runner = runner // as typed: ./gradlew, bundle exec rake
		return Line{Group: g, Prefix: m[2]}, true
	}
	return Line{}, false
}

// All returns every group of tasks for dir, for ctrl+] s.
func All(dir string) []Group {
	var out []Group
	for _, f := range []func(string) (Group, bool){
		kcCommands, npmScripts, denoTasks, composerScripts, makeTargets, justRecipes, taskfileTasks, miseTasks, cargoTasks,
		pythonTasks, poeTasks, gradleTasks, mavenTasks, rakeTasks,
	} {
		if g, ok := f(dir); ok {
			out = append(out, g)
		}
	}
	return out
}

// cache keeps parsed files until their modification time or size changes.
var cache = struct {
	sync.Mutex
	m map[string]cached
}{m: map[string]cached{}}

type cached struct {
	mod  int64
	size int64
	val  any
	err  error
}

// loadAs reads and parses the file at path, or returns what it parsed
// last time if the file hasn't changed. found is false if there's no
// such file; err is the file's own error.
func loadAs[T any](path string, parse func([]byte) (T, error)) (v T, found bool, err error) {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return v, false, nil
	}
	cache.Lock()
	c, ok := cache.m[path]
	cache.Unlock()
	if ok && c.mod == st.ModTime().UnixNano() && c.size == st.Size() {
		if cv, ok := c.val.(T); ok {
			return cv, true, c.err
		}
	}
	b, err := os.ReadFile(path)
	if err == nil {
		v, err = parse(b)
	}
	cache.Lock()
	cache.m[path] = cached{st.ModTime().UnixNano(), st.Size(), v, err}
	cache.Unlock()
	return v, true, err
}

func load(path string, parse func([]byte) ([]Task, error)) (Group, bool) {
	ts, found, err := loadAs(path, parse)
	if !found {
		return Group{}, false
	}
	return Group{File: path, Tasks: ts, Err: err}, true
}

// findUp returns the first of names found in dir or a folder above it.
func findUp(dir string, names ...string) string {
	for d := dir; ; {
		for _, n := range names {
			p := filepath.Join(d, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			return ""
		}
		d = parent
	}
}

// npmScripts reads the scripts of the nearest package.json, as npm finds
// it, and picks the runner from the lock file beside it.
func npmScripts(dir string) (Group, bool) {
	p := findUp(dir, "package.json")
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parsePackageJSON)
	if !ok {
		return g, false
	}
	g.Provider = "npm"
	g.Runner = "npm run"
	root := filepath.Dir(p)
	for _, lf := range []struct{ file, runner string }{
		{"pnpm-lock.yaml", "pnpm run"}, {"yarn.lock", "yarn run"}, {"bun.lockb", "bun run"}, {"bun.lock", "bun run"},
	} {
		if _, err := os.Stat(filepath.Join(root, lf.file)); err == nil {
			g.Runner = lf.runner
			break
		}
	}
	return g, true
}

// parsePackageJSON returns the "scripts" in the order they're written.
func parsePackageJSON(b []byte) ([]Task, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, fmt.Errorf("package.json: %v", err)
	}
	raw, ok := top["scripts"]
	if !ok {
		return nil, nil
	}
	var out []Task
	err := eachMember(raw, func(name string, v json.RawMessage) {
		var cmd string
		json.Unmarshal(v, &cmd)
		out = append(out, Task{Name: name, Desc: cmd})
	})
	if err != nil {
		return out, fmt.Errorf("package.json: scripts %v", err)
	}
	return out, nil
}

// eachMember calls f with the members of a JSON object, in the order
// they're written (a map would lose it).
func eachMember(raw json.RawMessage, f func(name string, v json.RawMessage)) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return fmt.Errorf("is not an object")
	}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return err
		}
		name, _ := k.(string)
		f(name, v)
	}
	return nil
}

func makeTargets(dir string) (Group, bool) {
	// make's own order. Names are compared exactly, as make does, even on
	// a disk that ignores case.
	p := ""
	names := map[string]bool{}
	if des, err := os.ReadDir(dir); err == nil {
		for _, d := range des {
			if !d.IsDir() {
				names[d.Name()] = true
			}
		}
	}
	for _, n := range []string{"GNUmakefile", "makefile", "Makefile"} {
		if names[n] {
			p = filepath.Join(dir, n)
			break
		}
	}
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parseMakefile)
	g.Provider, g.Runner = "make", "make"
	return g, ok
}

var makeTarget = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9_./-]*(?:\s+[A-Za-z0-9][A-Za-z0-9_./-]*)*)\s*:([^=]|$)`)

// parseMakefile returns the targets defined at the start of a line, with
// the text after "##" as the description (the `make help` convention). A
// Makefile that documents any target with ## lists only those.
func parseMakefile(b []byte) ([]Task, error) {
	var all, documented []Task
	seen := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		m := makeTarget.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		desc := ""
		if _, d, ok := strings.Cut(l, "##"); ok {
			desc = strings.TrimSpace(d)
		}
		for _, name := range strings.Fields(m[1]) {
			if seen[name] || strings.HasPrefix(name, ".") || strings.Contains(name, "%") {
				continue
			}
			seen[name] = true
			t := Task{Name: name, Desc: desc}
			all = append(all, t)
			if desc != "" {
				documented = append(documented, t)
			}
		}
	}
	if len(documented) > 0 {
		return documented, sc.Err()
	}
	return all, sc.Err()
}

func justRecipes(dir string) (Group, bool) {
	p := findUp(dir, "justfile", "Justfile", ".justfile")
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parseJustfile)
	g.Provider, g.Runner = "just", "just"
	return g, ok
}

var justRecipe = regexp.MustCompile(`^@?([A-Za-z_][A-Za-z0-9_-]*)(\s[^:]*)?:([^=]|$)`)

// parseJustfile returns recipes, with the comment line above each as its
// description. Recipes starting with _ are private.
func parseJustfile(b []byte) ([]Task, error) {
	var out []Task
	comment := ""
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := sc.Text()
		if strings.HasPrefix(l, "#") {
			comment = strings.TrimSpace(strings.TrimLeft(l, "#"))
			continue
		}
		if m := justRecipe.FindStringSubmatch(l); m != nil && !strings.HasPrefix(m[1], "_") &&
			!strings.HasPrefix(l, "set ") && !strings.HasPrefix(l, "export ") && !strings.HasPrefix(l, "alias ") {
			out = append(out, Task{Name: m[1], Desc: comment})
		}
		comment = ""
	}
	return out, sc.Err()
}

// kcCommands reads the nearest .kc file: a project's own commands.
func kcCommands(dir string) (Group, bool) {
	p := findUp(dir, ".kc")
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parseKcFile)
	g.Provider = "kc"
	return g, ok
}

var kcCommand = regexp.MustCompile(`^([\w.\-]+)\s*:\s*(\S.*)$`)

// parseKcFile reads a .kc file: one command per line, "name: command",
// with the comment lines above it as its description.
//
//	# Deploy the site to staging
//	deploy: ./scripts/deploy.sh staging
//	logs: kubectl logs -f deploy/web
func parseKcFile(b []byte) ([]Task, error) {
	var out []Task
	var comment []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		l := strings.TrimSpace(sc.Text())
		switch {
		case l == "":
			comment = nil
		case strings.HasPrefix(l, "#"):
			comment = append(comment, strings.TrimSpace(strings.TrimLeft(l, "#")))
		default:
			m := kcCommand.FindStringSubmatch(l)
			if m == nil {
				return out, fmt.Errorf("line %d: write commands as \"name: command\"", n)
			}
			t := Task{Name: m[1], Cmd: m[2], Desc: strings.Join(comment, " ")}
			if t.Desc == "" {
				t.Desc = t.Cmd
			}
			out = append(out, t)
			comment = nil
		}
	}
	return out, sc.Err()
}

func taskfileTasks(dir string) (Group, bool) {
	p := findUp(dir, "Taskfile.yml", "Taskfile.yaml", "taskfile.yml", "taskfile.yaml")
	if p == "" {
		return Group{}, false
	}
	g, ok := load(p, parseTaskfile)
	g.Provider, g.Runner = "task", "task"
	return g, ok
}

// parseTaskfile reads the keys under "tasks:" and their "desc:", without a
// YAML library: Taskfiles are regular enough for that.
func parseTaskfile(b []byte) ([]Task, error) {
	var out []Task
	in := false
	indent := -1
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := sc.Text()
		trim := strings.TrimSpace(l)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		lead := len(l) - len(strings.TrimLeft(l, " "))
		if lead == 0 {
			in = trim == "tasks:"
			indent = -1
			continue
		}
		if !in {
			continue
		}
		if indent < 0 {
			indent = lead
		}
		switch {
		case lead == indent && strings.HasSuffix(trim, ":"):
			out = append(out, Task{Name: strings.Trim(strings.TrimSuffix(trim, ":"), `"'`)})
		case lead > indent && strings.HasPrefix(trim, "desc:") && len(out) > 0 && out[len(out)-1].Desc == "":
			out[len(out)-1].Desc = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trim, "desc:")), `"'`)
		}
	}
	return out, sc.Err()
}
