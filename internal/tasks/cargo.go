// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package tasks

import (
	"os"
	"path/filepath"
	"strings"
)

// cargoCommands are the cargo commands offered in every Rust project:
// cargo has no scripts of its own, so these are what you run.
var cargoCommands = []Task{
	{Name: "build", Desc: "Compile the package"},
	{Name: "build --release", Desc: "Compile with optimisations"},
	{Name: "check", Desc: "Check for errors without building"},
	{Name: "run", Desc: "Build and run the binary"},
	{Name: "run --release", Desc: "Build with optimisations and run"},
	{Name: "test", Desc: "Run the tests"},
	{Name: "bench", Desc: "Run the benchmarks"},
	{Name: "clippy", Desc: "Lint with Clippy"},
	{Name: "fmt", Desc: "Format the code"},
	{Name: "doc --open", Desc: "Build the documentation and open it"},
	{Name: "update", Desc: "Update the dependencies in Cargo.lock"},
	{Name: "clean", Desc: "Remove the target folder"},
}

// cargoManifest is what kc needs from a Cargo.toml.
type cargoManifest struct {
	pkg      string // [package] name; "" in a workspace's own Cargo.toml
	bins     []Task // [[bin]]: name, and path as the description
	examples []Task // [[example]]
}

func parseCargoToml(b []byte) (cargoManifest, error) {
	var m cargoManifest
	for _, e := range readTOML(b) {
		if len(e.Table) != 1 || len(e.Key) != 1 {
			continue
		}
		s, ok := tomlString(e.Value)
		if !ok {
			continue
		}
		switch {
		case e.Table[0] == "package" && e.Key[0] == "name":
			m.pkg = s
		case e.Index >= 0 && (e.Table[0] == "bin" || e.Table[0] == "example"):
			list := &m.bins
			if e.Table[0] == "example" {
				list = &m.examples
			}
			for len(*list) <= e.Index {
				*list = append(*list, Task{})
			}
			switch e.Key[0] {
			case "name":
				(*list)[e.Index].Name = s
			case "path":
				(*list)[e.Index].Desc = s
			}
		}
	}
	return m, nil
}

// parseCargoConfig returns the [alias] commands of a .cargo/config.toml.
func parseCargoConfig(b []byte) ([]Task, error) {
	var out []Task
	for _, e := range readTOML(b) {
		key := append(append([]string{}, e.Table...), e.Key...)
		if len(key) != 2 || key[0] != "alias" {
			continue
		}
		if cmd := tomlStrings(e.Value); len(cmd) > 0 {
			out = append(out, Task{Name: key[1], Desc: strings.Join(cmd, " ")})
		}
	}
	return out, nil
}

// cargoTasks lists, for the nearest Cargo.toml (cargo looks up, too): the
// aliases in .cargo/config.toml, the common cargo commands, then
// `run --bin` for each binary if there's more than one, and `run
// --example` for each example.
func cargoTasks(dir string) (Group, bool) {
	p := findUp(dir, "Cargo.toml")
	if p == "" {
		return Group{}, false
	}
	m, _, err := loadAs(p, parseCargoToml)
	g := Group{Provider: "cargo", Runner: "cargo", File: p, Err: err}
	if c := findUp(dir, filepath.Join(".cargo", "config.toml"), filepath.Join(".cargo", "config")); c != "" {
		aliases, _, _ := loadAs(c, parseCargoConfig)
		g.Tasks = append(g.Tasks, aliases...)
	}
	g.Tasks = append(g.Tasks, cargoCommands...)
	root := filepath.Dir(p)
	if bins := cargoBins(root, m); len(bins) > 1 {
		for _, b := range bins {
			g.Tasks = append(g.Tasks, Task{Name: "run --bin " + b.Name, Desc: b.Desc})
		}
	}
	for _, e := range cargoExamples(root, m) {
		g.Tasks = append(g.Tasks, Task{Name: "run --example " + e.Name, Desc: e.Desc})
	}
	return g, true
}

// cargoTargets lists the binaries or examples, for `cargo run --bin `
// and `cargo run --example `.
func cargoTargets(dir, kind string) (Group, bool) {
	p := findUp(dir, "Cargo.toml")
	if p == "" {
		return Group{}, false
	}
	m, _, err := loadAs(p, parseCargoToml)
	g := Group{Provider: "cargo", File: p, Err: err}
	if kind == "example" {
		g.Tasks = cargoExamples(filepath.Dir(p), m)
	} else {
		g.Tasks = cargoBins(filepath.Dir(p), m)
	}
	return g, true
}

// cargoBins finds a package's binaries as cargo does: src/main.rs (named
// after the package), src/bin/*.rs, src/bin/*/main.rs and [[bin]].
func cargoBins(root string, m cargoManifest) []Task {
	var auto []Task
	if m.pkg != "" {
		if _, err := os.Stat(filepath.Join(root, "src", "main.rs")); err == nil {
			auto = append(auto, Task{Name: m.pkg, Desc: "src/main.rs"})
		}
	}
	auto = append(auto, rustTargets(root, "src/bin")...)
	return mergeTargets(m.bins, auto)
}

// cargoExamples finds examples/*.rs, examples/*/main.rs and [[example]].
func cargoExamples(root string, m cargoManifest) []Task {
	return mergeTargets(m.examples, rustTargets(root, "examples"))
}

// rustTargets lists the *.rs files and */main.rs folders in dir, as
// cargo's automatic targets.
func rustTargets(root, dir string) []Task {
	des, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return nil
	}
	var out []Task
	for _, d := range des {
		n := d.Name()
		switch {
		case !d.IsDir() && strings.HasSuffix(n, ".rs"):
			out = append(out, Task{Name: strings.TrimSuffix(n, ".rs"), Desc: dir + "/" + n})
		case d.IsDir():
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir), n, "main.rs")); err == nil {
				out = append(out, Task{Name: n, Desc: dir + "/" + n + "/main.rs"})
			}
		}
	}
	return out
}

// mergeTargets returns the declared targets, then the automatic ones
// whose name or file isn't declared.
func mergeTargets(declared, auto []Task) []Task {
	var out []Task
	seen := map[string]bool{}
	for _, t := range declared {
		if t.Name == "" {
			continue
		}
		out = append(out, t)
		seen[t.Name] = true
		if t.Desc != "" {
			seen["file:"+filepath.ToSlash(t.Desc)] = true
		}
	}
	for _, t := range auto {
		if !seen[t.Name] && !seen["file:"+t.Desc] {
			out = append(out, t)
			seen[t.Name] = true
		}
	}
	return out
}
