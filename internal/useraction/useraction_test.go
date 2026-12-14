// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package useraction

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	as, err := Parse(`# a file comment

# Commit everything
# and push it
action commit-push
  # $1: commit message
  # ${2}: branch
  git add .
  git commit -m "$1"
  # a comment among the commands
  git push origin $2

Action  tidy up
go mod tidy
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(as) != 2 {
		t.Fatalf("%d actions: %+v", len(as), as)
	}
	a := as[0]
	if a.Name != "commit-push" || a.Desc != "Commit everything and push it" {
		t.Errorf("name %q, desc %q", a.Name, a.Desc)
	}
	if want := []string{"git add .", `git commit -m "$1"`, "git push origin $2"}; !reflect.DeepEqual(a.Lines, want) {
		t.Errorf("lines %q", a.Lines)
	}
	if a.Labels[1] != "commit message" || a.Labels[2] != "branch" {
		t.Errorf("labels %v", a.Labels)
	}
	if as[1].Name != "tidy up" || len(as[1].Lines) != 1 || as[1].Desc != "" {
		t.Errorf("second: %+v", as[1])
	}
}

func TestParseErrors(t *testing.T) {
	for text, want := range map[string]string{
		"git status\n":                                                 "line 1: commands go under",
		"action\n  ls\n":                                               "needs a name",
		"action a\n  ls\naction A\n  pwd\n":                            "already an action called A",
		"action a\naction b\n  ls\n":                                   "action a has no commands",
		"action a\n  ls\naction b\n# nothing\n":                        "action b has no commands",
		"action a\n  # code: abc\n  ls\n":                              "line 2: a code is one or two letters or digits",
		"action a\n  # code: g-\n  ls\n":                               "one or two letters or digits",
		"action a\n  # code: g\n  # code: h\n  ls\n":                   "line 3: action a has a code already",
		"action a\n  # code: G\n  ls\naction b\n  # code: gu\n  ls\n":  "line 5: code gu clashes with a's code",
		"action a\n  # code: gu\n  ls\naction b\n  # code: GU\n  ls\n": "code GU clashes with a's code",
	} {
		if _, err := Parse(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
	// An indented "action" line is a command, as is "actions".
	as, err := Parse("action a\n  action b\nactions\n")
	if err != nil || len(as) != 1 || len(as[0].Lines) != 2 {
		t.Errorf("%+v %v", as, err)
	}
}

func TestCodes(t *testing.T) {
	text := "action git-update\n  # Code: gu\n  git pull\naction tag\n  # code=t\n  git tag $1\naction plain\n  ls\n"
	as, err := Parse(text)
	if err != nil || as[0].Code != "gu" || as[1].Code != "t" || as[2].Code != "" {
		t.Fatalf("%+v %v", as, err)
	}
	if a, ok := ByCode(as, "GU"); !ok || a.Name != "git-update" {
		t.Errorf("ByCode: %+v", a)
	}
	if _, ok := ByCode(as, "g"); ok {
		t.Errorf("g isn't a code")
	}
	if c := CodeClash(as, "g", ""); c != "git-update" {
		t.Errorf("g starts gu: %q", c)
	}
	if c := CodeClash(as, "gu", "git-update"); c != "" {
		t.Errorf("an action doesn't clash with itself: %q", c)
	}
	if got := strings.Join(as[0].Text(), "\n"); got != "action git-update\n  # code: gu\n  git pull" {
		t.Errorf("Text: %q", got)
	}

	file := filepath.Join(t.TempDir(), "actions")
	os.WriteFile(file, []byte(text), 0o644)
	if err := Save(file, "plain", Action{Name: "plain", Code: "tg", Lines: []string{"ls"}}); err == nil ||
		!strings.Contains(err.Error(), "clashes with tag's code") {
		t.Errorf("clash on save: %v", err)
	}
	if err := Save(file, "plain", Action{Name: "plain", Code: "p", Lines: []string{"ls"}}); err != nil {
		t.Fatal(err)
	}
	if as, _ := Load(file); as[2].Code != "p" {
		t.Errorf("saved: %+v", as[2])
	}
}

func TestVarsAndFill(t *testing.T) {
	a := Action{Lines: []string{`git commit -m "$1"`, "git push origin $2", `echo "${1} on $2, not $0 or $HOME"`, "echo $3$3"}}
	if v := a.Vars(); !reflect.DeepEqual(v, []int{1, 2, 3}) {
		t.Errorf("vars %v", v)
	}
	got := a.Fill(map[int]string{1: "fix: a $2 typo", 2: "main"})
	want := []string{`git commit -m "fix: a $2 typo"`, "git push origin main", `echo "fix: a $2 typo on main, not $0 or $HOME"`, "echo $3$3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fill:\n%q\nwant\n%q", got, want)
	}
	if v := (Action{Lines: []string{"ls"}}).Vars(); len(v) != 0 {
		t.Errorf("no vars: %v", v)
	}
}

func TestLoadAndExample(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "actions")
	if as, err := Load(f); as != nil || err != nil {
		t.Errorf("missing file: %v %v", as, err)
	}
	os.WriteFile(f, []byte(Example), 0o600)
	as, err := Load(f)
	if err != nil || len(as) != 1 || as[0].Name != "commit-push" || len(as[0].Vars()) != 2 {
		t.Errorf("example: %+v %v", as, err)
	}
}

const saved = `# my actions

# Say hello
action hello
  # $1: who
  echo hello $1
  # a note among the commands

# Tidy
action tidy
  go mod tidy
`

func TestSaveAndDelete(t *testing.T) {
	f := filepath.Join(t.TempDir(), "actions")
	os.WriteFile(f, []byte(saved), 0o600)
	read := func() string { b, _ := os.ReadFile(f); return string(b) }

	// Changing one keeps the rest of the file as it was.
	err := Save(f, "hello", Action{Name: " greet ", Desc: "Say\nhello", Lines: []string{"echo hi $1", " ", "echo bye $2"},
		Labels: map[int]string{1: "who", 3: "unused"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "# my actions\n\n# Say hello\naction greet\n  # $1: who\n  echo hi $1\n  echo bye $2\n\n# Tidy\naction tidy\n  go mod tidy\n"
	if read() != want {
		t.Fatalf("changed:\n%s", read())
	}
	// Windows has no Unix modes: the file is kept private by the profile folder's ACL.
	if st, _ := os.Stat(f); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}

	// A new one goes at the end; names are one each, in any case.
	if err := Save(f, "", Action{Name: "TIDY", Lines: []string{"ls"}}); err == nil || !strings.Contains(err.Error(), "already an action called tidy") {
		t.Errorf("same name: %v", err)
	}
	if err := Save(f, "", Action{Name: "list", Lines: []string{"ls"}}); err != nil {
		t.Fatal(err)
	}
	as, err := Load(f)
	if err != nil || len(as) != 3 || as[2].Name != "list" || as[0].Desc != "Say hello" {
		t.Fatalf("after adding: %+v %v", as, err)
	}

	// Deleting takes its description and a blank line with it.
	if err := Delete(f, "tidy"); err != nil {
		t.Fatal(err)
	}
	want = "# my actions\n\n# Say hello\naction greet\n  # $1: who\n  echo hi $1\n  echo bye $2\n\naction list\n  ls\n"
	if read() != want {
		t.Fatalf("deleted:\n%s", read())
	}
	if err := Delete(f, "list"); err != nil || strings.Contains(read(), "list") || strings.HasSuffix(read(), "\n\n") {
		t.Fatalf("deleted the last: %v\n%s", err, read())
	}
	if err := Delete(f, "nope"); err == nil {
		t.Error("deleted one that isn't there")
	}
	if err := Save(f, "nope", Action{Name: "x", Lines: []string{"ls"}}); err == nil {
		t.Error("changed one that isn't there")
	}

	// A file with a mistake in it isn't touched.
	os.WriteFile(f, []byte("ls\n"), 0o600)
	if err := Save(f, "", Action{Name: "x", Lines: []string{"ls"}}); err == nil || read() != "ls\n" {
		t.Errorf("broken file: %v %q", err, read())
	}
}

func TestSaveNewFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "kc", "actions")
	if err := Save(f, "", Action{Name: "x", Lines: []string{"ls"}}); err != nil {
		t.Fatal(err)
	}
	as, err := Load(f)
	if err != nil || len(as) != 1 || as[0].Name != "x" {
		t.Errorf("%+v %v", as, err)
	}
}

func TestClean(t *testing.T) {
	for _, c := range []struct {
		a    Action
		want string
	}{
		{Action{Name: " ", Lines: []string{"ls"}}, "needs a name"},
		{Action{Name: "#x", Lines: []string{"ls"}}, "can't start with #"},
		{Action{Name: "x", Lines: []string{" ", ""}}, "x needs a command"},
		{Action{Name: "x", Lines: []string{"# ls"}}, "a command can't start with #"},
	} {
		if _, err := c.a.Clean(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want %q", c.a, err, c.want)
		}
	}
	// What's saved reads back the same.
	a := Action{Name: "a b", Desc: "does things", Lines: []string{`echo "$1"`, "echo ${2}"}, Labels: map[int]string{2: "second"}}
	as, err := Parse(strings.Join(a.Text(), "\n"))
	if err != nil || len(as) != 1 || !reflect.DeepEqual(as[0], a) {
		t.Errorf("round trip: %+v %v", as, err)
	}
}

func TestCopy(t *testing.T) {
	a := Action{Name: "x", Lines: []string{"ls"}, Labels: map[int]string{1: "y"}}
	c := a.Copy()
	c.Lines[0], c.Labels[1] = "pwd", "z"
	if a.Lines[0] != "ls" || a.Labels[1] != "y" {
		t.Errorf("copy shares: %+v", a)
	}
	as := []Action{{Name: "x"}, {Name: "X-copy"}, {Name: "x-copy-2"}}
	if n := CopyName(as, "x"); n != "x-copy-3" {
		t.Errorf("copy name %q", n)
	}
}
