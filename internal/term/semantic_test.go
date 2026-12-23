// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"fmt"
	"strings"
	"testing"
)

func osc133(s string) string { return "\x1b]133;" + s + "\a" }

func kcSeq(s string) string { return "\x1b]7766;n;" + s + "\a" }

func lastOutput(tm *Term) string {
	sel, ok := tm.LastCommandOutput()
	if !ok {
		return ""
	}
	return tm.Text(sel)
}

// TestSemanticPrompts: OSC 133 alone gives prompts, marks and output, but
// no events: anything can print it.
func TestSemanticPrompts(t *testing.T) {
	tm, ev := collect(t, "n")
	tm.Feed([]byte(osc133("A") + "$ " + osc133("B") + "make\r\n" + osc133("C") + "one\r\ntwo\r\n" + osc133("D;2") +
		osc133("A;aid=7") + "$ " + osc133("B") + "printf x\r\n" + osc133("C") + "x" + osc133("D;0;aid=7") + "\r\n" +
		osc133("A;k=s") + "> \r\n" + // a continuation line isn't a prompt
		osc133("D") + osc133("A") + "$ "))
	if got := fmt.Sprint(tm.Prompts()); got != "[0 3 6]" {
		t.Errorf("prompts %s", got)
	}
	mks := tm.CommandMarks(0, 100)
	if len(mks) != 2 || !mks[0].Done || mks[0].Exit != 2 || mks[0].Line != 0 || mks[1].Exit != 0 || mks[1].NoExit {
		t.Fatalf("marks %+v", mks)
	}
	if sel, _ := mks[0].Output(80); tm.Text(sel) != "one\ntwo" {
		t.Errorf("first output %q", tm.Text(sel))
	}
	if got := lastOutput(tm); got != "x" {
		t.Errorf("last output, with no newline: %q", got)
	}
	for len(ev) > 0 {
		switch e := <-ev; e.Kind {
		case EvPrompt, EvCommand, EvDone:
			t.Errorf("OSC 133 made an event: %+v", e)
		}
	}
}

// TestSemanticPromptsInACommand: in ssh, the far shell's marks are used,
// and when it ends, kc's own carry on.
func TestSemanticPromptsInACommand(t *testing.T) {
	tm := New(Options{Cols: 80, Rows: 30, Nonce: "n"})
	// The tab's own shell sends both: only kc's count at its prompt.
	tm.Feed([]byte(kcSeq("prompt;") + osc133("A") + "% " + osc133("B") + "ssh far\r\n" + kcSeq("cmd;c3No") + osc133("C") + "Welcome\r\n"))
	if n := len(tm.CommandMarks(0, 100)); n != 1 {
		t.Fatalf("%d marks for one command", n)
	}
	tm.Feed([]byte(osc133("A") + "far$ " + osc133("B") + "ls\r\n" + osc133("C") + "file\r\n" + osc133("D;1")))
	if got := lastOutput(tm); got != "file" {
		t.Errorf("the far command's output: %q", got)
	}
	// A shell that sends no D: the next prompt ends the command.
	tm.Feed([]byte(osc133("A") + "far$ pwd\r\n" + osc133("C") + "/far\r\n" + osc133("A") + "far$ exit\r\n" + osc133("C")))
	mks := tm.CommandMarks(0, 100)
	if len(mks) != 4 || mks[1].Exit != 1 || !mks[2].NoExit || mks[3].Done || mks[0].Done {
		t.Fatalf("marks %+v", mks)
	}
	tm.Feed([]byte("bye\r\n" + osc133("D;0") + kcSeq("done;3") + kcSeq("prompt;") + osc133("A") + "% "))
	mks = tm.CommandMarks(0, 100)
	if !mks[0].Done || mks[0].Exit != 3 {
		t.Errorf("ssh itself: %+v", mks[0])
	}
	if got := lastOutput(tm); !strings.HasPrefix(got, "Welcome\n") || !strings.HasSuffix(got, "bye") {
		t.Errorf("ssh's output: %q", got)
	}
	if got := fmt.Sprint(tm.Prompts()); got != "[0 2 4 6 8]" {
		t.Errorf("prompts %s", got)
	}
}

// TestTypedLineLeavesOutSuggestions: what PowerShell suggests, faint after
// the cursor, hasn't been typed.
func TestTypedLineLeavesOutSuggestions(t *testing.T) {
	tm, ev := collect(t, "n")
	tm.Feed([]byte(promptSeq + "PS> " + inputSeq + "npm r\x1b[97;2;3mun build\x1b[m\x1b[8D"))
	if got := typedNow(ev, Event{}); got.Text != "npm r" || got.Value != 5 {
		t.Errorf("got %q at %d", got.Text, got.Value)
	}
}
