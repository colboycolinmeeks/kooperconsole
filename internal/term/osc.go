// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"encoding/base64"
	"strconv"
	"strings"
)

// KcOSC is the OSC number of kc's own sequences, sent by the shell
// integration and `kc status`:
//
//	ESC ] 7766 ; NONCE ; KIND ; PAYLOAD BEL
//
// Sequences whose NONCE isn't the tab's are ignored: any program can print
// escape sequences (`cat` a file), but only the tab's shell knows the nonce.
const KcOSC = 7766

// RequestKey is the key sequence that makes the shell integration read a
// request from the tab's folder (insert text into the command line). Nobody
// types it: there's no such key.
const RequestKey = "\x1b[9919~"

// RequestKeyF12 is the same for PowerShell, whose integration says "f12" in
// its hello: it only knows keys that exist, so it's F12 and then k.
const RequestKeyF12 = "\x1b[24~k"

// parseKc parses the data of a kc OSC (after "7766;"). ok is false when the
// nonce is wrong or the sequence is malformed.
func parseKc(data, nonce string) (kind, payload string, ok bool) {
	n, rest, found := strings.Cut(data, ";")
	if !found || nonce == "" || n != nonce {
		return "", "", false
	}
	kind, payload, _ = strings.Cut(rest, ";")
	return kind, payload, kind != ""
}

// decodeB64 decodes standard base64, with or without padding.
func decodeB64(s string) (string, bool) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	b, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// ParseProgramStatus parses an OSC 7501 report ("state=working:app=x:…"):
// fields separated by ':', title and msg in base64.
func ParseProgramStatus(data string) (Status, bool) {
	st := Status{Progress: -1}
	for _, f := range strings.Split(data, ":") {
		k, v, _ := strings.Cut(f, "=")
		switch k {
		case "state":
			st.State = v
		case "app":
			st.App = v
		case "kind":
			st.Kind = v
		case "progress":
			if p, err := strconv.Atoi(v); err == nil {
				st.Progress = max(0, min(100, p))
			}
		case "title":
			st.Title, _ = decodeB64(v)
		case "msg":
			st.Message, _ = decodeB64(v)
		}
	}
	switch st.State {
	case "idle", "working", "done", "blocked", "error", "clear":
		return st, true
	}
	return Status{}, false
}

// parseOSC9 parses OSC 9 data: "4;STATE;VALUE" is a progress report
// (ConEmu); anything else is a notification's text (iTerm2).
func parseOSC9(data string) (ev Event, ok bool) {
	if rest, found := strings.CutPrefix(data, "4;"); found {
		st, val, _ := strings.Cut(rest, ";")
		s, err := strconv.Atoi(st)
		if err != nil || s < 0 || s > 4 {
			return Event{}, false
		}
		v, _ := strconv.Atoi(val)
		return Event{Kind: EvProgress, Code: s, Value: max(0, min(100, v))}, true
	}
	// Other numbered ConEmu commands (9;1, 9;9 the folder, …) aren't
	// notifications.
	if i := strings.IndexByte(data, ';'); i > 0 {
		if _, err := strconv.Atoi(data[:i]); err == nil {
			return Event{}, false
		}
	}
	if data == "" {
		return Event{}, false
	}
	return Event{Kind: EvNotify, Text: data}, true
}

// parseOSC777 parses "notify;TITLE;BODY" (rxvt, used by Ghostty and others).
func parseOSC777(data string) (Event, bool) {
	rest, ok := strings.CutPrefix(data, "notify;")
	if !ok {
		return Event{}, false
	}
	title, body, _ := strings.Cut(rest, ";")
	return Event{Kind: EvNotify, Title: title, Text: body}, true
}

// parseOSC52 returns the text of a clipboard write ("c;BASE64"). Reads
// ("c;?") are refused: a program must not see what you copied elsewhere.
func parseOSC52(data string) (string, bool) {
	_, payload, ok := strings.Cut(data, ";")
	if !ok || payload == "?" {
		return "", false
	}
	return decodeB64(payload)
}
