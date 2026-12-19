// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"bytes"
	"path/filepath"
	"testing"
)

// shellOnly are the events only the shell integration may cause: they
// need the tab's nonce.
var shellOnly = map[EventKind]bool{EvCwd: true, EvPrompt: true, EvCommand: true, EvDone: true, EvBuffer: true, EvTyped: true, EvHello: true}

// FuzzFeed feeds a tab arbitrary output, in two reads split anywhere, with
// recording and logging on: nothing panics, and output that doesn't carry
// the tab's nonce never acts as its shell. Run longer with
// go test -fuzz FuzzFeed ./internal/term
func FuzzFeed(f *testing.F) {
	const nonce = "s3cr3t"
	for _, seed := range []string{
		"hello\r\n",
		"\x1b]7766;s3cr3t;cwd;L3RtcA==\x07",
		"\x1b]7766;wrong;cmd;bHM=\x07\x1b]7766;;prompt\x1b\\",
		"\x1b]7766;s3cr3t;done;1\x07\x1b]7766;s3cr3t;buf;3;bHMg\x07",
		"\x1b]7766;s3cr3t;prompt;\x07$ \x1b]7766;s3cr3t;input;\x07npm run a long line\x1b[3J\r\n",
		"\x1b]7501;state=working;message=hi\x07\x1b]9;4;1;50\x07\x1b]777;notify;a;b\x07",
		"\x1b]52;c;aGk=\x07\x1b]52;c;?\x07\x1b]0;title\x07\x1b]8;;http://x\x07link\x1b]8;;\x07",
		"\x1b[?1049h\x1b[2J\x1b[H vim \x1b[?1049l\x1b[31mred\x1b[m\r\x1b[K\b\t\xe2\x9c",
		"\x1bP+q544e\x1b\\\x1b_G\x1b\\\x1b[?u\x1b[c\x1b[6n\x1b[>0q",
	} {
		f.Add([]byte(seed), uint16(len(seed)/2))
	}
	f.Fuzz(func(t *testing.T, data []byte, split uint16) {
		ev := make(chan Event, 4096)
		tm := New(Options{ID: "t", Cols: 20, Rows: 5, Nonce: nonce, Events: ev})
		defer tm.Close()
		dir := t.TempDir()
		if err := tm.StartRecording(filepath.Join(dir, "r.cast"), "t", nil); err != nil {
			t.Fatal(err)
		}
		if err := tm.StartLog(filepath.Join(dir, "t.log")); err != nil {
			t.Fatal(err)
		}
		i := int(split) % (len(data) + 1)
		tm.Feed(data[:i])
		tm.Feed(data[i:])
		tm.Resize(7, 3)
		tm.Render(Look{}, 1, Selection{})
		tm.Search("a")
		tm.StopRecording()
		tm.StopLog()
		if bytes.Contains(data, []byte(nonce)) {
			return
		}
		for _, e := range drain(ev) {
			if shellOnly[e.Kind] {
				t.Fatalf("output without the nonce acted as the shell: %+v", e)
			}
		}
	})
}

// FuzzParseKc: a kc sequence is only accepted with the right, non-empty
// nonce.
func FuzzParseKc(f *testing.F) {
	f.Add("n;cwd;eA==", "n")
	f.Add(";cwd;x", "")
	f.Add("nn;cwd", "n")
	f.Fuzz(func(t *testing.T, data, nonce string) {
		_, _, ok := parseKc(data, nonce)
		if ok && (nonce == "" || len(data) <= len(nonce) || data[:len(nonce)+1] != nonce+";") {
			t.Fatalf("accepted %q with nonce %q", data, nonce)
		}
		decodeB64(data)
		ParseProgramStatus(data)
		parseOSC9(data)
		parseOSC777(data)
		parseOSC52(data)
	})
}
