// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gui

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// notifier shows desktop notifications one at a time, in order.
type notifier struct {
	waiting chan [2]string // titles and bodies
}

// newNotifier starts a notifier that shows each with show.
func newNotifier(show func(title, body string)) *notifier {
	n := &notifier{waiting: make(chan [2]string, 64)}
	go func() {
		for w := range n.waiting {
			show(w[0], w[1])
		}
	}()
	return n
}

// notify shows a notification once those before it have been. It never
// waits: with too many to come, as when the system's tool is stuck, it's
// dropped.
func (n *notifier) notify(title, body string) {
	select {
	case n.waiting <- [2]string{title, body}:
	default:
	}
}

// showNotification shows a desktop notification, with the system's own
// tool, and waits for the tool to end. Where there's none it does nothing.
func showNotification(title, body string) {
	args := notifyCommand(runtime.GOOS, title, body)
	if args == nil {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	_ = exec.CommandContext(ctx, args[0], args[1:]...).Run()
}

// notifyCommand is the command that shows a notification: osascript on
// macOS, notify-send on Linux and the BSDs, nil on Windows.
func notifyCommand(goos, title, body string) []string {
	switch goos {
	case "darwin":
		q := func(s string) string {
			return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
		}
		return []string{"osascript", "-e", "display notification " + q(body) + " with title " + q(title)}
	case "windows":
		return nil
	}
	// After --, text that starts with a dash isn't taken for an option.
	return []string{"notify-send", "--app-name=Kooper Console", "--", title, body}
}
