// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLockRunning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "running.lock")
	open := func() *os.File {
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	a := open()
	if alone, ok := lockRunning(a); !alone || !ok {
		t.Fatalf("first kc: alone %v ok %v", alone, ok)
	}
	b := open()
	if alone, ok := lockRunning(b); alone || !ok {
		t.Fatalf("second kc, with the first open: alone %v ok %v", alone, ok)
	}
	a.Close()
	c := open()
	if alone, ok := lockRunning(c); alone || !ok {
		t.Fatalf("third kc, with the second still open: alone %v ok %v", alone, ok)
	}
	b.Close()
	c.Close()
	d := open()
	defer d.Close()
	if alone, ok := lockRunning(d); !alone || !ok {
		t.Fatalf("with every kc closed: alone %v ok %v", alone, ok)
	}
}

// TestMarkRunningAcrossProcesses runs this test binary as a second kc.
func TestMarkRunningAcrossProcesses(t *testing.T) {
	if dir := os.Getenv("KC_TEST_RUNNING_DIR"); dir != "" {
		if MarkRunning(dir) {
			os.Stdout.WriteString("alone\n")
		} else {
			os.Stdout.WriteString("not alone\n")
		}
		return
	}
	// Not t.TempDir: this process holds the lock until it exits, and Windows
	// won't delete a file that's open.
	dir, err := os.MkdirTemp("", "kc-running")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	child := func() string {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMarkRunningAcrossProcesses$")
		cmd.Env = append(os.Environ(), "KC_TEST_RUNNING_DIR="+dir)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.SplitN(string(out), "\n", 2)[0]
	}
	if got := child(); got != "alone" {
		t.Fatalf("with no kc open: %q", got)
	}
	if !MarkRunning(dir) {
		t.Fatal("this process should be the only kc")
	}
	if got := child(); got != "not alone" {
		t.Fatalf("with this kc open: %q", got)
	}
}
