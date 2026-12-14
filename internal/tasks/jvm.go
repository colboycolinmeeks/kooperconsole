// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package tasks

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// wrapper is how to run a build tool's wrapper script (gradlew, mvnw) in
// root from dir, if the project has one, or else the tool itself.
func wrapper(dir, root, script, tool string) string {
	if _, err := os.Stat(filepath.Join(root, script)); err != nil {
		return tool
	}
	rel, err := filepath.Rel(dir, root)
	if err != nil {
		return tool
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(rel, script) // .\gradlew finds gradlew.bat
	}
	if rel == "." {
		return "./" + script
	}
	return filepath.ToSlash(filepath.Join(rel, script))
}

// gradleCommands are the tasks every Gradle build has.
var gradleCommands = []Task{
	{Name: "build", Desc: "Assemble and test"},
	{Name: "test", Desc: "Run the tests"},
	{Name: "check", Desc: "Run every check"},
	{Name: "assemble", Desc: "Build without testing"},
	{Name: "clean", Desc: "Remove the build folder"},
	{Name: "tasks", Desc: "List every task"},
}

// gradleBuild is what kc needs from a build.gradle(.kts): the plugins
// that add tasks worth offering, and tasks the build registers.
type gradleBuild struct {
	plugins []Task
	tasks   []Task
}

var (
	gradleRegister = regexp.MustCompile(`tasks\.(?:register|create)(?:<[^>]*>)?\(\s*["']([\w.-]+)["']`)
	gradleTask     = regexp.MustCompile(`^\s*task\s+\(?["']?([A-Za-z][\w-]*)`)
	gradleDesc     = regexp.MustCompile(`^\s*description\s*=\s*["'](.+)["']`)
)

func parseGradle(b []byte) (gradleBuild, error) {
	s := string(b)
	var g gradleBuild
	for _, p := range []struct{ marker, task, desc string }{
		{"application", "run", "Run the application"},
		{"org.springframework.boot", "bootRun", "Run the Spring Boot application"},
		{"io.quarkus", "quarkusDev", "Run Quarkus in dev mode"},
		{"com.android.application", "installDebug", "Build and install the debug app"},
	} {
		if strings.Contains(s, p.marker) {
			g.plugins = append(g.plugins, Task{Name: p.task, Desc: p.desc})
		}
	}
	seen := map[string]bool{}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		m := gradleRegister.FindStringSubmatch(l)
		if m == nil {
			m = gradleTask.FindStringSubmatch(l)
		}
		if m == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		t := Task{Name: m[1]}
		// A description in the next few lines of its block.
		for j := i + 1; j < len(lines) && j < i+6; j++ {
			if d := gradleDesc.FindStringSubmatch(lines[j]); d != nil {
				t.Desc = d[1]
				break
			}
		}
		g.tasks = append(g.tasks, t)
	}
	return g, nil
}

// gradleTasks lists, for the nearest Gradle build: the tasks it
// registers, those its plugins add (run, bootRun…), and the common ones.
// The runner is the project's gradlew if it has one.
func gradleTasks(dir string) (Group, bool) {
	build := findUp(dir, "build.gradle.kts", "build.gradle")
	settings := findUp(dir, "settings.gradle.kts", "settings.gradle")
	if build == "" && settings == "" {
		return Group{}, false
	}
	// The wrapper is at the build's root, by the settings file; a build
	// with no settings file is its own root.
	root := filepath.Dir(build)
	if settings != "" {
		root = filepath.Dir(settings)
	}
	g := Group{Provider: "gradle", Runner: wrapper(dir, root, "gradlew", "gradle"), File: build}
	if build == "" {
		g.File = settings
	} else {
		b, _, err := loadAs(build, parseGradle)
		g.Err = err
		g.Tasks = append(g.Tasks, b.tasks...)
		g.Tasks = append(g.Tasks, b.plugins...)
	}
	g.Tasks = append(g.Tasks, gradleCommands...)
	return g, true
}

// mavenCommands are Maven's lifecycle phases, most used first.
var mavenCommands = []Task{
	{Name: "clean install", Desc: "Build from clean and install locally"},
	{Name: "package", Desc: "Build the jar or war"},
	{Name: "test", Desc: "Run the tests"},
	{Name: "verify", Desc: "Run the integration tests and checks"},
	{Name: "compile", Desc: "Compile the sources"},
	{Name: "install", Desc: "Install in the local repository"},
	{Name: "clean", Desc: "Remove the target folder"},
}

// parseMaven returns the goals the pom's plugins add that are worth
// offering.
func parseMaven(b []byte) ([]Task, error) {
	s := string(b)
	var out []Task
	for _, p := range []struct{ marker, goal, desc string }{
		{"spring-boot-maven-plugin", "spring-boot:run", "Run the Spring Boot application"},
		{"quarkus-maven-plugin", "quarkus:dev", "Run Quarkus in dev mode"},
		{"exec-maven-plugin", "exec:java", "Run the main class"},
		{"jetty-maven-plugin", "jetty:run", "Run in Jetty"},
	} {
		if strings.Contains(s, p.marker) {
			out = append(out, Task{Name: p.goal, Desc: p.desc})
		}
	}
	return out, nil
}

// mavenTasks lists, for the nearest pom.xml: its plugins' goals and the
// lifecycle phases, run with the project's mvnw if it has one.
func mavenTasks(dir string) (Group, bool) {
	p := findUp(dir, "pom.xml")
	if p == "" {
		return Group{}, false
	}
	goals, _, err := loadAs(p, parseMaven)
	// mvnw is at the top of a multi-module build: look up for it.
	root := filepath.Dir(p)
	if w := findUp(root, "mvnw"); w != "" {
		root = filepath.Dir(w)
	}
	g := Group{Provider: "maven", Runner: wrapper(dir, root, "mvnw", "mvn"), File: p, Err: err}
	g.Tasks = append(append(g.Tasks, goals...), mavenCommands...)
	return g, true
}
