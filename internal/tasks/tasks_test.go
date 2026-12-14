// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func names(ts []Task) string {
	var n []string
	for _, t := range ts {
		n = append(n, t.Name)
	}
	return strings.Join(n, ",")
}

func TestNpmLines(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"package.json": `{"name":"x","scripts":{"dev":"vite","build":"tsc && vite build","test":"vitest","prebuild":"rm -rf dist"}}`,
		"src/a.ts":     "",
	})
	sub := filepath.Join(dir, "src")
	cases := []struct {
		line, prefix, runner, want string
		ok                         bool
	}{
		{"npm run", "", "npm run", "dev,build,test,prebuild", true},
		{"npm run ", "", "npm run", "dev,build,test,prebuild", true},
		{"npm run b", "b", "npm run", "build,prebuild", true},
		{"  pnpm run te", "te", "pnpm run", "test", true},
		{"yarn bu", "bu", "yarn", "build,prebuild", true},
		{"yarn add", "", "", "", false}, // not a script
		{"npm install", "", "", "", false},
		{"npm run build --watch", "", "", "", false},
	}
	for _, c := range cases {
		l, ok := ForLine(c.line, sub) // package.json is found from a folder below
		if ok != c.ok {
			t.Errorf("%q: ok %v", c.line, ok)
			continue
		}
		if !ok {
			continue
		}
		if l.Prefix != c.prefix || l.Runner != c.runner || names(l.Matching()) != c.want {
			t.Errorf("%q: prefix %q runner %q matching %s", c.line, l.Prefix, l.Runner, names(l.Matching()))
		}
	}
	// The lock file picks the runner for ctrl+] s.
	write(t, dir, map[string]string{"pnpm-lock.yaml": ""})
	gs := All(dir)
	if len(gs) != 1 || gs[0].Command(gs[0].Tasks[0]) != "pnpm run dev" {
		t.Errorf("All: %+v", gs)
	}
}

func TestBrokenPackageJSON(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"package.json": `{"scripts": {`})
	gs := All(dir)
	if len(gs) != 1 || gs[0].Err == nil {
		t.Errorf("a broken package.json should report its error: %+v", gs)
	}
}

func TestMakefile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"Makefile": `BINARY := kc
.PHONY: build
build: ## Build ./bin/kc
	go build
test: build ## Run the tests
	go test
%.o: %.c
	cc
internal-thing:
	true
VAR = x:y
`})
	l, ok := ForLine("make ", dir)
	if !ok || names(l.Matching()) != "build,test" || l.Tasks[0].Desc != "Build ./bin/kc" {
		t.Errorf("documented targets only: %+v %v", l, ok)
	}
	l, _ = ForLine("make te", dir)
	if names(l.Matching()) != "test" {
		t.Errorf("make te: %s", names(l.Matching()))
	}
	if _, ok := ForLine("make", dir); ok {
		t.Error("plain make (no space) shouldn't offer targets: enter must still run make")
	}
	undocumented := t.TempDir()
	write(t, undocumented, map[string]string{"Makefile": "all: x\nx:\n\ttrue\nclean:\n\trm\n"})
	l, _ = ForLine("make ", undocumented)
	if names(l.Matching()) != "all,x,clean" {
		t.Errorf("all targets when none are documented: %s", names(l.Matching()))
	}
}

func TestJustAndTask(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"justfile":     "set shell := [\"bash\", \"-c\"]\n# Build everything\nbuild:\n  go build\n_private:\n  true\ntest arg='x': build\n  go test\n",
		"Taskfile.yml": "version: '3'\ntasks:\n  lint:\n    desc: Lint the code\n    cmds:\n      - golangci-lint run\n  serve:\n    cmds: [x]\n",
	})
	l, ok := ForLine("just ", dir)
	if !ok || names(l.Tasks) != "build,test" || l.Tasks[0].Desc != "Build everything" {
		t.Errorf("just: %+v", l.Tasks)
	}
	l, ok = ForLine("task ", dir)
	if !ok || names(l.Tasks) != "lint,serve" || l.Tasks[0].Desc != "Lint the code" {
		t.Errorf("task: %+v", l.Tasks)
	}
}

func TestKcFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		".kc":          "# Deploy the site\n# to staging\ndeploy: ./scripts/deploy.sh staging\n\nlogs: kubectl logs -f deploy/web\n",
		"package.json": `{"scripts":{"dev":"vite"}}`,
		"sub/x":        "",
	})
	gs := All(filepath.Join(dir, "sub"))
	if len(gs) != 2 || gs[0].Provider != "kc" {
		t.Fatalf("the project's own commands come first: %+v", gs)
	}
	ts := gs[0].Tasks
	if len(ts) != 2 || ts[0].Desc != "Deploy the site to staging" || gs[0].Command(ts[0]) != "./scripts/deploy.sh staging" ||
		ts[1].Desc != "kubectl logs -f deploy/web" {
		t.Errorf("tasks: %+v", ts)
	}
	write(t, dir, map[string]string{".kc": "deploy ./x\n"})
	if gs := All(dir); gs[0].Err == nil || !strings.Contains(gs[0].Err.Error(), "line 1") {
		t.Errorf("a bad line: %+v", gs[0])
	}
}

func TestCargo(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"Cargo.toml": `[package]
name = "kc-rs" # the package
version = "0.1.0"

[[bin]]
name = "tool"
path = "src/tools/tool.rs"

[[example]]
name = "demo"
`,
		".cargo/config.toml":   "[alias]\nb = \"build\"\nrr = [\"run\", \"--release\"]\n",
		"src/main.rs":          "fn main() {}",
		"src/bin/helper.rs":    "fn main() {}",
		"src/tools/tool.rs":    "fn main() {}",
		"examples/demo.rs":     "fn main() {}",
		"examples/big/main.rs": "fn main() {}",
	})
	sub := filepath.Join(dir, "src")
	l, ok := ForLine("cargo ", sub) // Cargo.toml is found from a folder below
	if !ok || l.Runner != "cargo" || l.Tasks[0].Name != "b" || l.Tasks[1].Desc != "run --release" {
		t.Fatalf("cargo: %v %+v", ok, l.Tasks)
	}
	if got := names(l.Matching()); !strings.Contains(got, "run --bin tool,run --bin kc-rs,run --bin helper,run --example demo,run --example big") {
		t.Errorf("targets: %s", got)
	}
	l, _ = ForLine("cargo run", dir)
	if got := names(l.Matching()); !strings.HasPrefix(got, "run,run --release,run --bin tool") {
		t.Errorf("cargo run: %s", got)
	}
	if l.Command(l.Matching()[1]) != "cargo run --release" {
		t.Errorf("command: %q", l.Command(l.Matching()[1]))
	}
	l, ok = ForLine("cargo run --bin h", dir)
	if !ok || l.Runner != "cargo run --bin" || names(l.Matching()) != "helper" || l.Command(l.Matching()[0]) != "cargo run --bin helper" {
		t.Errorf("cargo run --bin: %v %+v", ok, l)
	}
	l, _ = ForLine("cargo  build   --example ", dir)
	if l.Runner != "cargo build --example" || names(l.Matching()) != "demo,big" {
		t.Errorf("cargo build --example: %q %s", l.Runner, names(l.Matching()))
	}
	if _, ok := ForLine("cargo", dir); ok {
		t.Error("plain cargo (no space) shouldn't offer anything")
	}
	if _, ok := ForLine("cargo ", t.TempDir()); ok {
		t.Error("no Cargo.toml, no cargo commands")
	}
	// One binary: plain `cargo run` is enough, so no `run --bin`.
	one := t.TempDir()
	write(t, one, map[string]string{"Cargo.toml": "[package]\nname = \"one\"\n", "src/main.rs": ""})
	l, _ = ForLine("cargo run", one)
	if names(l.Matching()) != "run,run --release" {
		t.Errorf("one binary: %s", names(l.Matching()))
	}
}

func TestDenoAndComposer(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"deno.jsonc": `{
  // tasks for the site
  "tasks": {
    "dev": "deno run --watch main.ts", /* the server */
    "build": {"command": "deno run -A build.ts", "description": "Build the site"},
  },
  "imports": {"x": "https://deno.land/x/y/mod.ts"}
}`,
		"composer.json": `{"scripts":{"test":"phpunit","lint":["phpcs","phpstan"],"post-install-cmd":"@lint"},
"scripts-descriptions":{"test":"Run the tests"}}`,
	})
	l, ok := ForLine("deno task", dir)
	if !ok || l.Runner != "deno task" || names(l.Tasks) != "dev,build" || l.Tasks[0].Desc != "deno run --watch main.ts" || l.Tasks[1].Desc != "Build the site" {
		t.Errorf("deno: %v %+v %v", ok, l.Tasks, l.Err)
	}
	l, ok = ForLine("composer run-script li", dir)
	if !ok || l.Runner != "composer run-script" || names(l.Matching()) != "lint" || l.Tasks[0].Desc != "Run the tests" || l.Tasks[1].Desc != "phpcs && phpstan" {
		t.Errorf("composer: %v %+v", ok, l)
	}
	write(t, dir, map[string]string{"deno.jsonc": `{"tasks": [`})
	if l, _ := ForLine("deno task ", dir); l.Err == nil {
		t.Error("a broken deno.json should report its error")
	}
}

func TestMise(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"mise.toml": `[tools]
node = "22"

[tasks]
fmt = "prettier -w ."
lint = { run = "eslint .", description = "Lint the code" }
secret = { run = "x", hide = true }

[tasks.build]
description = "Build it" # with a comment
run = "npm run build"

[tasks."test:e2e"]
run = [
  "playwright install",
  "playwright test",
]

[tasks.deploy]
run = """
./deploy.sh
echo done
"""
`})
	l, ok := ForLine("mise run ", dir)
	if !ok || l.Runner != "mise run" || names(l.Tasks) != "fmt,lint,build,test:e2e,deploy" {
		t.Fatalf("mise: %v %+v", ok, l.Tasks)
	}
	want := []string{"prettier -w .", "Lint the code", "Build it", "playwright install && playwright test", "./deploy.sh"}
	for i, w := range want {
		if l.Tasks[i].Desc != w {
			t.Errorf("%s: desc %q, want %q", l.Tasks[i].Name, l.Tasks[i].Desc, w)
		}
	}
}

func TestAllOrder(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		".kc": "x: y\n", "package.json": `{}`, "deno.json": `{}`, "composer.json": `{}`, "Makefile": "a:\n",
		"justfile": "", "Taskfile.yml": "", "mise.toml": "", "Cargo.toml": "",
	})
	var got []string
	for _, g := range All(dir) {
		got = append(got, g.Provider)
	}
	if strings.Join(got, ",") != "kc,npm,deno,composer,make,just,task,mise,cargo" {
		t.Errorf("order: %v", got)
	}
}

func TestPython(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"pyproject.toml": `[project]
name = "app"
dependencies = ["httpx"]

[project.scripts]
serve = "app.web:main"   # the web server
migrate = "app.db:migrate"

[dependency-groups]
dev = ["pytest>=8"]

[tool.pdm.scripts]
_ = { env_file = ".env" }
lint = "ruff check ."
fmt = { cmd = ["ruff", "format", "."], help = "Format the code" }
_private = "echo no"

[tool.pdm.scripts.docs]
shell = "mkdocs serve"
help = "Serve the docs"

[tool.poe.tasks]
check = "pyright"
bench = { script = "app.bench:run", help = "Run the benchmarks" }
`,
		"uv.lock":  "",
		"app/x.py": "",
	})
	sub := filepath.Join(dir, "app")

	// uv.lock: uv runs it; its scripts and the common commands.
	all := All(sub)
	var py, poe Group
	for _, g := range all {
		switch g.Provider {
		case "python":
			py = g
		case "poe":
			poe = g
		}
	}
	if py.Runner != "uv run" || names(py.Tasks) != "serve,migrate,pytest,sync,lock --upgrade,build" {
		t.Fatalf("uv: %q %s", py.Runner, names(py.Tasks))
	}
	if got := py.Command(py.Tasks[0]); got != "uv run serve" || py.Tasks[0].Desc != "app.web:main" {
		t.Errorf("serve: %q %q", got, py.Tasks[0].Desc)
	}
	if got := py.Command(py.Tasks[3]); got != "uv sync" {
		t.Errorf("sync: %q", got)
	}
	if names(poe.Tasks) != "check,bench" || poe.Tasks[1].Desc != "Run the benchmarks" || poe.Command(poe.Tasks[0]) != "poe check" {
		t.Errorf("poe: %s %q", names(poe.Tasks), poe.Tasks)
	}

	// Typing `pdm run`: pdm's scripts too, private ones and _ left out.
	l, ok := ForLine("pdm run d", sub)
	if !ok || l.Runner != "pdm run" || names(l.Tasks) != "serve,migrate,lint,fmt,docs,pytest" || names(l.Matching()) != "docs" {
		t.Fatalf("pdm run d: %v %q %s / %s", ok, l.Runner, names(l.Tasks), names(l.Matching()))
	}
	for _, tk := range l.Tasks {
		want := map[string]string{"lint": "ruff check .", "fmt": "Format the code", "docs": "Serve the docs"}[tk.Name]
		if want != "" && tk.Desc != want {
			t.Errorf("%s: %q, want %q", tk.Name, tk.Desc, want)
		}
	}
	if l, ok := ForLine("uv run ", dir); !ok || names(l.Tasks) != "serve,migrate,pytest" {
		t.Errorf("uv run: %v %s", ok, names(l.Tasks))
	}
	if l, ok := ForLine("poe b", dir); !ok || names(l.Matching()) != "bench" {
		t.Errorf("poe b: %v %s", ok, names(l.Matching()))
	}

	// Poetry and hatch, found by their tables.
	write(t, dir, map[string]string{"pyproject.toml": `[tool.poetry]
name = "x"
[tool.poetry.scripts]
cli = "x.cli:app"
[tool.hatch.envs.default.scripts]
cov = "pytest --cov"
[tool.hatch.envs.docs.scripts]
build = ["mkdocs build", "echo done"]
`})
	os.Remove(filepath.Join(dir, "uv.lock"))
	if l, ok := ForLine("hatch run ", dir); !ok || names(l.Tasks) != "cli,cov,docs:build" || l.Tasks[2].Desc != "mkdocs build && echo done" {
		t.Errorf("hatch run: %v %s %q", ok, names(l.Tasks), l.Tasks)
	}
	for _, g := range All(dir) {
		if g.Provider == "python" && (g.Runner != "poetry run" || g.Command(g.Tasks[0]) != "poetry run cli") {
			t.Errorf("poetry project: %q %q", g.Runner, g.Command(g.Tasks[0]))
		}
	}

	// No tool: the entry points, run by name.
	write(t, dir, map[string]string{"pyproject.toml": "[project.scripts]\ntool = \"t:main\"\n"})
	for _, g := range All(dir) {
		if g.Provider == "python" && g.Command(g.Tasks[0]) != "tool" {
			t.Errorf("plain project: %q", g.Command(g.Tasks[0]))
		}
	}
}

func TestGradleAndMaven(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"settings.gradle.kts": `rootProject.name = "x"`,
		"gradlew":             "#!/bin/sh",
		"app/build.gradle.kts": `plugins {
    application
}
tasks.register<Copy>("bundle") {
    description = "Bundle the assets"
}
tasks.register("smoke") { }
`,
	})
	app := filepath.Join(dir, "app")
	// At the root of a multi-project build: the common tasks.
	l, ok := ForLine("./gradlew b", dir)
	if !ok || l.Runner != "./gradlew" || names(l.Matching()) != "build,assemble" {
		t.Errorf("at the root: %v %q %s", ok, l.Runner, names(l.Matching()))
	}
	l, ok = ForLine("../gradlew ", app)
	if !ok || l.Runner != "../gradlew" || !strings.HasPrefix(names(l.Tasks), "bundle,smoke,run,build,test") || l.Tasks[0].Desc != "Bundle the assets" {
		t.Fatalf("gradle in the module: %v %q %s %q", ok, l.Runner, names(l.Tasks), l.Tasks)
	}
	for _, g := range All(app) {
		// ..\gradlew on Windows, as cmd and PowerShell need.
		if g.Provider == "gradle" && g.Runner != filepath.FromSlash("../gradlew") {
			t.Errorf("the wrapper from the module: %q", g.Runner)
		}
	}

	m := t.TempDir()
	write(t, m, map[string]string{
		"pom.xml":         "<project><build><plugins><plugin><artifactId>spring-boot-maven-plugin</artifactId></plugin></plugins></build></project>",
		"mvnw":            "",
		"core/pom.xml":    "<project/>",
		"core/src/a.java": "",
	})
	l, ok = ForLine("mvn sp", m)
	if !ok || l.Runner != "mvn" || names(l.Matching()) != "spring-boot:run" {
		t.Errorf("mvn sp: %v %q %s", ok, l.Runner, names(l.Matching()))
	}
	for _, g := range All(filepath.Join(m, "core")) {
		if g.Provider == "maven" && (g.Runner != filepath.FromSlash("../mvnw") || !strings.HasSuffix(g.File, filepath.Join("core", "pom.xml"))) {
			t.Errorf("maven module: %q %q", g.Runner, g.File)
		}
	}
}

func TestRake(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"Rakefile": `require "rake"

desc "Run the specs"
task :spec do
  sh "rspec"
end

namespace :db do
  desc "Migrate the database"
  task migrate: :environment do
  end

  namespace "seed" do
    desc 'Load the demo data'
    task "demo" do
    end
  end
end

task :internal
desc "Build the gem"
task(:build)
`})
	l, ok := ForLine("bundle exec rake d", dir)
	if !ok || l.Runner != "bundle exec rake" || names(l.Tasks) != "spec,db:migrate,db:seed:demo,build" || names(l.Matching()) != "db:migrate,db:seed:demo,build" {
		t.Fatalf("rake: %v %q %s / %s", ok, l.Runner, names(l.Tasks), names(l.Matching()))
	}
	if l.Tasks[2].Desc != "Load the demo data" {
		t.Errorf("desc: %q", l.Tasks[2].Desc)
	}
	// Without any desc, every task.
	write(t, dir, map[string]string{"Rakefile": "task :a\ntask b: [:a]\n"})
	if l, ok := ForLine("rake ", dir); !ok || names(l.Tasks) != "a,b" {
		t.Errorf("undescribed: %v %s", ok, names(l.Tasks))
	}
}
