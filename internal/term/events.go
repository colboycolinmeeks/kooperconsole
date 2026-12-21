// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import "time"

// EventKind says what happened in a tab.
type EventKind int

// The events a Term reports. They are sent from the tab's reader goroutine,
// in the order the program wrote them.
const (
	EvTitle     EventKind = iota // the program set the title (Text)
	EvBell                       // BEL outside an escape sequence
	EvNotify                     // a desktop notification (OSC 9 or 777): Text, Title
	EvProgress                   // OSC 9;4 progress: State (0 off, 1 set, 2 error, 3 busy, 4 paused), Value
	EvStatus                     // OSC 7501 or kc status: Status
	EvCwd                        // the shell's folder (Text), from kc's integration
	EvPrompt                     // the shell is showing its prompt
	EvCommand                    // a command started (Text)
	EvDone                       // the command finished (Code)
	EvBuffer                     // the line being typed (Text) and cursor (Value), from zsh
	EvTyped                      // the same, read off the screen: bash can't report it
	EvExit                       // the shell exited (Code)
	EvClipboard                  // the program set the clipboard with OSC 52 (Text)
	EvHello                      // the shell integration loaded: the shell (Text), what it can do (Title)
)

// Event is something that happened in a tab, for the UI.
type Event struct {
	Tab    string // the tab's ID
	Kind   EventKind
	Text   string
	Title  string
	Code   int
	Value  int
	Status Status
	At     time.Time
}

// Status is a program's own report of its state: OSC 7501 (the Program
// Status Protocol) or `kc status`.
type Status struct {
	State   string // idle, working, done, blocked, error, clear
	App     string
	Kind    string // for blocked: permission, question, auth
	Title   string
	Message string
	// Progress is 0–100, or -1 when not given.
	Progress int
}
