// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gui

import (
	"slices"
	"testing"
	"time"
)

func TestNotifyOneAtATime(t *testing.T) {
	started, finish := make(chan string), make(chan bool)
	n := newNotifier(func(title, _ string) { started <- title; <-finish })
	n.notify("one", "")
	if got := <-started; got != "one" {
		t.Fatalf("shows %q first", got)
	}
	for i := 0; i < 1000; i++ { // more than there's room for: it never waits
		n.notify("two", "")
	}
	select {
	case <-started:
		t.Error("a second is shown before the first has ended")
	case <-time.After(50 * time.Millisecond):
	}
	finish <- true
	if got := <-started; got != "two" {
		t.Errorf("shows %q next", got)
	}
	finish <- true
}

func TestNotifyCommand(t *testing.T) {
	if got := notifyCommand("linux", "--title", "--hint=x"); !slices.Equal(got[len(got)-3:], []string{"--", "--title", "--hint=x"}) {
		t.Errorf("text that looks like options: %q", got)
	}
	if got := notifyCommand("darwin", `t"`, `b\" & quit`); got[2] != `display notification "b\\\" & quit" with title "t\""` {
		t.Errorf("text with quotes: %s", got[2])
	}
	if notifyCommand("windows", "t", "b") != nil {
		t.Error("nothing to run on Windows")
	}
}
