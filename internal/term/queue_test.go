// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"bytes"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

// within fails the test if f takes longer than d: it's waiting for good.
func within(t *testing.T, d time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s: still waiting after %v", what, d)
	}
}

// TestFeedNeverWaitsForEvents floods a tab whose events nobody takes: its
// output must still be applied, and its screen drawn.
func TestFeedNeverWaitsForEvents(t *testing.T) {
	random := make([]byte, 1<<20)
	rand.New(rand.NewSource(1)).Read(random)
	for name, out := range map[string][]byte{
		"bells":         bytes.Repeat([]byte("\a"), 50000),
		"titles":        bytes.Repeat([]byte("\x1b]2;hi\a"), 5000),
		"notifications": bytes.Repeat([]byte("\x1b]9;hi\a"), 5000),
		"statuses":      bytes.Repeat([]byte("\x1b]7501;state=working\a\x1b]7501;state=done\a"), 5000),
		"random":        random,
	} {
		t.Run(name, func(t *testing.T) {
			ev := make(chan Event, 1)
			tm := New(Options{ID: "t", Cols: 80, Rows: 24, Nonce: "n", Events: ev})
			within(t, 20*time.Second, "Feed", func() { tm.Feed(out) })
			within(t, 5*time.Second, "Render", func() { tm.Render(Look{}, 0, Selection{}) })
			tm.evq.mu.Lock()
			n := len(tm.evq.waiting)
			tm.evq.mu.Unlock()
			if n > 3*maxEvents {
				t.Errorf("%d events waiting: they should be merged", n)
			}
			tm.Close()
			for quiet := false; !quiet; { // let passEvents finish
				select {
				case <-ev:
				case <-time.After(50 * time.Millisecond):
					quiet = true
				}
			}
		})
	}
}

// TestEventsKeepTheirOrder: with the UI behind, everything the shell
// reports arrives, in order, and the last title with it.
func TestEventsKeepTheirOrder(t *testing.T) {
	ev := make(chan Event)
	tm := New(Options{ID: "t", Nonce: "n", Events: ev})
	defer tm.Close()
	var want []string
	for i := 0; i < 200; i++ {
		tm.Feed([]byte(fmt.Sprintf("\x1b]7766;n;cmd;%s\a\x1b]2;a\a\x1b]2;t%d\a\x1b]7766;n;done;%d\a", "bHM=", i, i)))
		want = append(want, "cmd", fmt.Sprintf("t%d", i), fmt.Sprintf("done %d", i))
	}
	var got []string
	for len(got) < len(want) {
		select {
		case e := <-ev:
			switch e.Kind {
			case EvCommand:
				got = append(got, "cmd")
			case EvTitle:
				if e.Text != "a" { // the first may be on its way already
					got = append(got, e.Text)
				}
			case EvDone:
				got = append(got, fmt.Sprintf("done %d", e.Code))
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of %d events came", len(got), len(want))
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("out of order: %v", got)
	}
}

// TestInputNeverWaitsForTheProgram: a program that doesn't read can't hold
// up the tab. Key presses and answers are dropped past maxUnread; a paste
// is kept whole.
func TestInputNeverWaitsForTheProgram(t *testing.T) {
	tm := New(Options{Cols: 80, Rows: 24})
	defer tm.Close()
	within(t, 10*time.Second, "answering queries", func() { tm.Feed(bytes.Repeat([]byte("\x1b[c"), 50000)) })
	big := strings.Repeat("x", 3<<20)
	within(t, 10*time.Second, "Paste", func() { tm.Paste(big) })
	within(t, 5*time.Second, "Render", func() { tm.Render(Look{}, 0, Selection{}) })
	tm.SendText("\r")
	got := string(tm.Unsent())
	if n := len(got) - len(big) - 1; n <= 0 || n > maxUnread {
		t.Errorf("%d bytes of answers waiting, want at most %d", n, maxUnread)
	}
	if !strings.HasSuffix(got, big+"\r") {
		t.Error("the paste should be whole, with what was sent after it last")
	}
	// Read at last, there's room again.
	tm.Feed([]byte("\x1b[c"))
	time.Sleep(50 * time.Millisecond)
	if len(tm.Unsent()) == 0 {
		t.Error("no answer once the program had read")
	}
}

// TestSearchFrom: starting from earlier results, and after changes, finds
// what a new search does.
func TestSearchFrom(t *testing.T) {
	tm := New(Options{Cols: 30, Rows: 5})
	defer tm.Close()
	for i := 0; i < 1500; i++ {
		tm.Feed([]byte(fmt.Sprintf("Error %d 日本 İx éÉ\r\n", i)))
	}
	var prev Results
	for _, q := range []string{"e", "er", "error 1", "error 12", "error 12 ", "r 12", "Error 12", "本 i", "é", " 日", "zzz", "zzzz", " "} {
		r, ok := tm.SearchFrom(q, prev, nil)
		if !ok || !reflect.DeepEqual(r.Matches, tm.Search(q)) {
			t.Errorf("%q from %q: %d matches, a new search finds %d", q, prev.query, len(r.Matches), len(tm.Search(q)))
		}
		prev = r
	}
	prev, _ = tm.SearchFrom("err", Results{}, nil)
	if !tm.Current(prev) {
		t.Error("nothing changed")
	}
	tm.Feed([]byte("error new\r\n"))
	if tm.Current(prev) {
		t.Error("output came: the results are old")
	}
	r, _ := tm.SearchFrom("error", prev, nil)
	if len(r.Matches) != 1501 {
		t.Errorf("%d matches, want the new line's too", len(r.Matches))
	}
	if _, ok := tm.SearchFrom("error", Results{}, func() bool { return true }); ok {
		t.Error("stop should stop it")
	}
}

func BenchmarkSearch(b *testing.B) {
	tm := New(Options{Cols: 200, Rows: 50})
	defer tm.Close()
	line := []byte(strings.Repeat("some output text ", 11) + "\r\n")
	for i := 0; i < 10100; i++ {
		tm.Feed(line)
	}
	for _, q := range []string{"zzz", "e"} {
		b.Run(q, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				tm.Search(q)
			}
		})
	}
}
