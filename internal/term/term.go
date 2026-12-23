// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package term runs one tab's terminal: a shell in a PTY, a terminal
// emulator (charm.land/cvt) that keeps its screen and scrollback, and the
// goroutines that move bytes between them. It reports what the program
// says about itself (titles, bells, the shell integration's sequences) as
// Events, and renders its screen for the UI.
package term

import (
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Options say how to start a Term.
type Options struct {
	ID    string   // the tab's ID, copied into every Event
	Argv  []string // the program and its arguments; Argv[0] is the path
	Arg0  string   // what the program sees as its name ("-zsh" for a login shell); "" for Argv[0]
	Dir   string
	Env   []string
	Cols  int
	Rows  int
	Nonce string // the tab's secret for kc's own sequences

	Scrollback int // lines kept; 0 for cvt's default (10,000)

	// Restore is text (from Snapshot) to show above what the program
	// writes: a tab's screen from the last time kc ran. It goes in once the
	// Term has its real size (the first Resize), so its lines are laid out
	// at the window's width; the program's output waits until then.
	Restore []byte

	// Events receives what happens in the tab. It may be nil (tests).
	Events chan<- Event
	// Dirty is called, from the reader goroutine, after new output has been
	// applied to the screen. It must not block.
	Dirty func()
}

// Term is one tab's terminal. Its methods are safe to call from any
// goroutine.
type Term struct {
	id    string
	nonce string

	mu     sync.Mutex // guards emu and the fields below it
	emu    *cvt.Emulator
	modes  map[ansi.Mode]bool
	title  string
	cursor struct {
		shape cvt.CursorStyle
		blink bool
	}
	// Lines (absolute, see Point) where the shell integration marked a
	// prompt, and where the last command's output began and ended.
	prompts             []int
	outStart, outEnd    int
	outStarted, outEnd2 bool
	sem                 semantic  // prompt marks from shells other than kc's own (semantic.go)
	typed               typedLine // the line being typed, read off the screen
	rec                 *recorder // recording the output, or nil
	log                 *logger   // logging the output as text, or nil
	marks               []CommandMark
	restore             []byte // text waiting for the real size (Options.Restore)
	held                []byte // the program's output meanwhile
	holding             bool
	changes             uint64 // goes up when any line may have changed
	limit               int    // lines of scrollback kept
	gone                int    // lines dropped before the emulator's first (lines.go)

	pasting atomic.Bool // what the emulator sends now is a paste

	ptmx   ptyConn // nil for a Term with no process (tests)
	cmd    *exec.Cmd
	out    inputQueue // bytes for the program, written in order
	events chan<- Event
	evq    eventQueue // events the UI hasn't had room for
	dirty  func()

	lastOut  atomic.Int64  // when output last arrived, Unix nanoseconds
	done     chan struct{} // closed when the program has exited and output is drained
	closing  atomic.Bool
	exitCode atomic.Int32
	exited   atomic.Bool
}

// New makes a Term with no program, for feeding output by hand (tests, and
// a pinned tab whose shell has exited).
func New(o Options) *Term {
	if o.Cols <= 0 {
		o.Cols = 80
	}
	if o.Rows <= 0 {
		o.Rows = 24
	}
	t := &Term{
		id:     o.ID,
		nonce:  o.Nonce,
		emu:    cvt.NewEmulator(o.Cols, o.Rows),
		modes:  map[ansi.Mode]bool{},
		out:    inputQueue{ready: make(chan struct{}, 1)},
		events: o.Events,
		dirty:  o.Dirty,
		done:   make(chan struct{}),
	}
	t.setScrollback(o.Scrollback)
	t.install()
	if len(o.Restore) > 0 {
		t.holdForRestore(o.Restore)
	}
	// Whatever the emulator sends back to the program (key presses,
	// answers to queries) goes into t.out, in order. It's sent through a
	// pipe with t.mu held, so this must always go back to reading it.
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := t.emu.Read(buf)
			if n > 0 {
				t.send(append([]byte(nil), buf[:n]...), !t.pasting.Load())
			}
			if err != nil {
				return
			}
		}
	}()
	return t
}

// Start starts o.Argv in a new PTY.
func Start(o Options) (*Term, error) {
	if len(o.Argv) == 0 {
		return nil, errors.New("no program to run")
	}
	t := New(o)
	cmd := exec.Command(o.Argv[0], o.Argv[1:]...)
	if o.Arg0 != "" {
		cmd.Args[0] = o.Arg0
	}
	cmd.Dir = o.Dir
	cmd.Env = o.Env
	ptmx, err := startPty(cmd, t.emu.Width(), t.emu.Height())
	if err != nil {
		t.emu.Close()
		return nil, err
	}
	t.ptmx, t.cmd = ptmx, cmd
	go t.writeLoop()
	go t.readLoop()
	return t, nil
}

// send queues bytes for the program, without waiting for it to read them.
// If limited, they're dropped when too much is waiting already (see
// maxUnread). It drops them once the Term is closed.
func (t *Term) send(b []byte, limited bool) {
	if t.closing.Load() || t.exited.Load() {
		return
	}
	t.out.add(b, limited)
}

func (t *Term) writeLoop() {
	for {
		b := t.out.next()
		if b == nil {
			select {
			case <-t.out.ready:
				continue
			case <-t.done:
				return
			}
		}
		if _, err := t.ptmx.Write(b); err != nil {
			return
		}
	}
}

func (t *Term) readLoop() {
	buf := make([]byte, 32*1024)
	for {
		n, err := t.ptmx.Read(buf)
		if n > 0 {
			t.Feed(buf[:n])
		}
		if err != nil {
			break
		}
	}
	code := 0
	if err := waitCmd(t.cmd); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	t.exitCode.Store(int32(code))
	t.exited.Store(true)
	t.emit(Event{Kind: EvExit, Code: code})
	close(t.done)
	t.ptmx.Close()
}

// Feed applies program output to the screen, as if the program had written
// it. The reader goroutine calls it; tests call it directly.
func (t *Term) Feed(b []byte) {
	if t.closing.Load() {
		return
	}
	t.lastOut.Store(time.Now().UnixNano())
	t.mu.Lock()
	if t.holding {
		t.held = append(t.held, b...)
		t.mu.Unlock()
		return
	}
	if t.rec != nil {
		t.rec.output(b)
	}
	if t.log != nil {
		t.log.output(b)
	}
	t.emu.Write(b)
	t.trim()
	t.changes++
	t.reportTyped()
	t.mu.Unlock()
	if t.dirty != nil {
		t.dirty()
	}
}

// install connects the emulator's callbacks and kc's OSC handlers. They
// run inside Feed, with t.mu held.
func (t *Term) install() {
	t.emu.SetCallbacks(cvt.Callbacks{
		Bell: func() { t.emit(Event{Kind: EvBell}) },
		Title: func(s string) {
			t.title = s
			t.emit(Event{Kind: EvTitle, Text: s})
		},
		CursorStyle: func(s cvt.CursorStyle, blink bool) {
			t.cursor.shape, t.cursor.blink = s, blink
		},
		EnableMode:  func(m ansi.Mode) { t.modes[m] = true },
		DisableMode: func(m ansi.Mode) { delete(t.modes, m) },
	})
	// Called before the emulator's own handler, which does the erasing.
	t.emu.RegisterCsiHandler('J', func(params ansi.Params) bool {
		n, _, _ := params.Param(0, 0)
		t.eraseMarks(n)
		return false
	})
	t.emu.RegisterOscHandler(KcOSC, func(data []byte) bool {
		t.handleKc(oscArg(data))
		return true
	})
	t.emu.RegisterOscHandler(133, func(data []byte) bool {
		t.handleSemantic(oscArg(data))
		return true
	})
	t.emu.RegisterOscHandler(7501, func(data []byte) bool {
		if st, ok := ParseProgramStatus(oscArg(data)); ok {
			t.emit(Event{Kind: EvStatus, Status: st})
		}
		return true
	})
	t.emu.RegisterOscHandler(9, func(data []byte) bool {
		if ev, ok := parseOSC9(oscArg(data)); ok {
			t.emit(ev)
		}
		return true
	})
	t.emu.RegisterOscHandler(777, func(data []byte) bool {
		if ev, ok := parseOSC777(oscArg(data)); ok {
			t.emit(ev)
		}
		return true
	})
	t.emu.RegisterOscHandler(52, func(data []byte) bool {
		if s, ok := parseOSC52(oscArg(data)); ok {
			t.emit(Event{Kind: EvClipboard, Text: s})
		}
		return true
	})
}

// oscArg is an OSC's data after its number: cvt passes "2;title" for
// OSC 2.
func oscArg(data []byte) string {
	s := string(data)
	if _, rest, ok := strings.Cut(s, ";"); ok {
		return rest
	}
	return ""
}

func (t *Term) handleKc(data string) {
	kind, payload, ok := parseKc(data, t.nonce)
	if !ok {
		return
	}
	switch kind {
	case "cwd":
		if s, ok := decodeB64(payload); ok && s != "" {
			t.emit(Event{Kind: EvCwd, Text: s})
		}
	case "hello":
		t.sem.kc = true
		shell, caps, _ := cutString(payload)
		t.emit(Event{Kind: EvHello, Text: shell, Title: caps})
	case "prompt":
		t.sem = semantic{kc: true}
		t.addPrompt(t.cursorLine())
		t.typed = typedLine{armed: true}
		t.emit(Event{Kind: EvPrompt})
	case "input":
		// The end of the prompt, from a shell that can't send buf.
		t.markTyped()
	case "cmd":
		t.typed = typedLine{}
		t.outStart, t.outStarted, t.outEnd2 = t.cursorLine(), true, false
		t.sem = semantic{kc: true, running: true, start: t.outStart}
		t.addMark(CommandMark{OutStart: t.outStart, Started: time.Now()})
		if s, ok := decodeB64(payload); ok {
			t.emit(Event{Kind: EvCommand, Text: s})
		}
	case "done":
		if t.sem.inner {
			t.outStart = t.sem.start // not that of a command inside this one
		}
		t.sem = semantic{kc: true}
		if t.outStarted {
			t.outEnd, t.outEnd2 = t.cursorLine(), true
		}
		code, err := strconv.Atoi(payload)
		if err != nil {
			code = 0
		}
		if mk := t.openMark(false); mk != nil {
			mk.Done, mk.Exit, mk.OutEnd, mk.Ended = true, code, t.cursorLine(), time.Now()
		}
		t.emit(Event{Kind: EvDone, Code: code})
	case "buf":
		// CURSOR;TEXT, the text as typed (control characters already
		// replaced by the shell), so it's cheap to send on every key.
		cur, text, _ := cutInt(payload)
		t.emit(Event{Kind: EvBuffer, Text: text, Value: cur})
	case "status":
		// STATE;BASE64 MESSAGE, from `kc status`.
		state, msg, _ := cutString(payload)
		m, _ := decodeB64(msg)
		st := Status{State: state, Message: m, Progress: -1}
		switch state {
		case "working", "idle", "done", "blocked", "error", "clear":
			t.emit(Event{Kind: EvStatus, Status: st})
		}
	}
}

func cutString(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == ';' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

func cutInt(s string) (int, string, bool) {
	a, b, ok := cutString(s)
	n, err := strconv.Atoi(a)
	if err != nil {
		return 0, s, false
	}
	return n, b, ok
}

// Resize changes the screen size of the emulator and of the PTY.
func (t *Term) Resize(cols, rows int) {
	if cols < 1 || rows < 1 {
		return
	}
	t.mu.Lock()
	changed := cols != t.emu.Width() || rows != t.emu.Height()
	if changed {
		t.emu.Resize(cols, rows)
		t.changes++
		if t.rec != nil {
			t.rec.resized(cols, rows)
		}
	}
	t.mu.Unlock()
	if changed && t.ptmx != nil {
		_ = t.ptmx.Resize(cols, rows)
	}
	t.placeRestore()
}

// Size is the screen's width and height.
func (t *Term) Size() (int, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.emu.Width(), t.emu.Height()
}

// SendKey encodes a key press for the program, as its modes ask.
func (t *Term) SendKey(k uv.KeyPressEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.emu.SendKey(k)
}

// SendMouse sends a mouse event in screen coordinates to the program, if it
// asked for mouse events.
func (t *Term) SendMouse(m uv.MouseEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.emu.SendMouse(m)
}

// Paste sends text as a paste: bracketed if the program asked for that.
// Escape characters are removed first, so pasted text can't end the paste
// early and be run as typed keys.
func (t *Term) Paste(s string) {
	s = SanitizePaste(s)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pasting.Store(true)
	t.emu.Paste(s)
	// An empty write returns once the pipe's reader is back for more: the
	// whole paste is in t.out, and what comes next isn't part of it.
	_, _ = t.emu.InputPipe().Write(nil)
	t.pasting.Store(false)
}

// SanitizePaste removes ESC and the C1 control characters from s, and
// turns "\r\n" and "\n" into "\r", as a terminal sends Enter.
func SanitizePaste(s string) string {
	out := make([]rune, 0, len(s))
	for i, r := range []rune(s) {
		switch {
		case r == 0x1b, r >= 0x80 && r <= 0x9f:
			continue
		case r == '\n':
			if i > 0 && len(out) > 0 && out[len(out)-1] == '\r' {
				continue
			}
			out = append(out, '\r')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}

// SendText writes bytes to the program as they are, as if typed.
func (t *Term) SendText(s string) {
	if s != "" {
		t.send([]byte(s), false)
	}
}

// Focus tells the program the tab gained (true) or lost focus, if it asked
// to know.
func (t *Term) Focus(in bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if in {
		t.emu.Focus()
	} else {
		t.emu.Blur()
	}
}

// Modes is what the program has asked of the terminal.
type Modes struct {
	Mouse          bool // the program wants mouse events
	BracketedPaste bool
	AltScreen      bool
}

// Modes returns the program's current modes.
func (t *Term) Modes() Modes {
	t.mu.Lock()
	defer t.mu.Unlock()
	return Modes{
		Mouse: t.modes[ansi.ModeMouseNormal] || t.modes[ansi.ModeMouseButtonEvent] ||
			t.modes[ansi.ModeMouseAnyEvent] || t.modes[ansi.ModeMouseX10],
		BracketedPaste: t.modes[ansi.ModeBracketedPaste],
		AltScreen:      t.emu.IsAltScreen(),
	}
}

// Title is the last title the program set.
func (t *Term) Title() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.title
}

// Exited reports whether the program has exited, and its exit status.
func (t *Term) Exited() (bool, int) {
	return t.exited.Load(), int(t.exitCode.Load())
}

// Pid is the shell's process id, or 0.
func (t *Term) Pid() int {
	if t.cmd == nil || t.cmd.Process == nil {
		return 0
	}
	return t.cmd.Process.Pid
}

// Close ends the program (SIGHUP to its process group, as a terminal does
// when its window closes) and releases the PTY.
func (t *Term) Close() {
	if t.closing.Swap(true) {
		return
	}
	if t.cmd != nil && t.cmd.Process != nil && !t.exited.Load() {
		hangup(t.cmd.Process)
		// A program that ignores SIGHUP gets SIGKILL after a moment.
		pid := t.cmd.Process.Pid
		go func() {
			select {
			case <-t.done:
			case <-time.After(2 * time.Second):
				kill(pid)
			}
		}()
	}
	if t.ptmx == nil {
		select {
		case <-t.done:
		default:
			close(t.done)
		}
	}
	t.emu.Close()
}

// cursorLine is the cursor's absolute line; t.mu must be held.
func (t *Term) cursorLine() int {
	return t.screenTop() + t.emu.CursorPosition().Y
}

// Prompts returns the absolute lines where prompts were shown, oldest
// first, leaving out those on lines that are gone.
func (t *Term) Prompts() []int {
	t.mu.Lock()
	defer t.mu.Unlock()
	top := t.top()
	var out []int
	for _, p := range t.prompts {
		if p >= top {
			out = append(out, p)
		}
	}
	return out
}

// LastCommandOutput is the selection of what the last finished command
// printed.
func (t *Term) LastCommandOutput() (Selection, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.outEnd2 {
		return Selection{}, false
	}
	// The command ended with the cursor at the start of the line after its
	// output, where the next prompt now is; nothing between means no output.
	start, end := t.outStart, t.outEnd-1
	if end < start || end < t.top() {
		return Selection{}, false
	}
	return Selection{Start: Point{start, 0}, End: Point{end, t.emu.Width() - 1}, Active: true}, true
}

// CommandMark is a command the shell ran: the line it was typed on, where
// its output is, and how it ended.
type CommandMark struct {
	Line             int // absolute, as Point
	OutStart, OutEnd int // its output is lines OutStart to OutEnd-1
	Started, Ended   time.Time
	Exit             int
	Done             bool
	NoExit           bool // the shell didn't say how it ended
	inner            bool // from OSC 133, not kc's integration
}

// Output is the selection of the command's output, if it printed any.
func (c CommandMark) Output(width int) (Selection, bool) {
	if !c.Done || c.OutEnd <= c.OutStart {
		return Selection{}, false
	}
	return Selection{Start: Point{c.OutStart, 0}, End: Point{c.OutEnd - 1, width - 1}, Active: true}, true
}

// CommandMarks returns the commands typed on lines first to last
// (absolute) that are still there, or none on the alternate screen, where
// they aren't shown.
func (t *Term) CommandMarks(first, last int) []CommandMark {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.emu.IsAltScreen() {
		return nil
	}
	first = max(first, t.top())
	var out []CommandMark
	for _, mk := range t.marks {
		if mk.Line >= first && mk.Line <= last {
			out = append(out, mk)
		}
	}
	return out
}

// LastOutput is when the program last wrote something.
func (t *Term) LastOutput() time.Time {
	n := t.lastOut.Load()
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}

// Done is closed when the program has exited.
func (t *Term) Done() <-chan struct{} { return t.done }

var _ io.Writer = (*cvt.Emulator)(nil)

// ClearScrollback forgets the lines scrolled off the top of the screen,
// as ⌘K does in other terminals; the screen itself stays. Prompts and
// commands on the lines forgotten are forgotten too.
func (t *Term) ClearScrollback() {
	t.mu.Lock()
	t.gone += t.emu.ScrollbackLen()
	t.emu.ClearScrollback()
	t.changes++
	t.mu.Unlock()
	if t.dirty != nil {
		t.dirty()
	}
}

// Unsent takes what was sent to a Term that has no program (as in tests),
// which nothing writes anywhere: the keys and text "typed" so far.
func (t *Term) Unsent() []byte {
	if t.ptmx != nil {
		return nil
	}
	var b []byte
	for p := t.out.next(); p != nil; p = t.out.next() {
		b = append(b, p...)
	}
	return b
}

// eraseMarks keeps the prompts and commands with their lines when a
// program is about to erase the display (ED n), as clear and ctrl+L do;
// t.mu must be held.
func (t *Term) eraseMarks(n int) {
	if t.emu.IsAltScreen() {
		return
	}
	switch n {
	case 2:
		// The emulator moves the screen into the scrollback without its
		// blank lines, so what's below a blank line moves up.
		sb, h := t.screenTop(), t.emu.Height()
		above := make([]int, h+1) // lines kept above each row
		for y := 0; y < h; y++ {
			above[y+1] = above[y]
			if t.lineText(sb+y, 0, t.emu.Width()-1) != "" {
				above[y+1]++
			}
		}
		moved := func(line int) int {
			if line < sb {
				return line
			}
			return sb + above[min(line-sb, h)]
		}
		for i, p := range t.prompts {
			t.prompts[i] = moved(p)
		}
		for i := range t.marks {
			mk := &t.marks[i]
			mk.Line, mk.OutStart, mk.OutEnd = moved(mk.Line), moved(mk.OutStart), moved(mk.OutEnd)
		}
		t.outStart, t.outEnd = moved(t.outStart), moved(t.outEnd)
		t.sem.start = moved(t.sem.start)
	case 3:
		// The scrollback and the screen both go, and every line with
		// them, even that of the command doing it.
		t.gone += t.emu.ScrollbackLen()
		t.prompts, t.marks = t.prompts[:0], t.marks[:0]
		t.outStart, t.outEnd, t.outEnd2 = 0, 0, false
		t.sem.start = 0
	}
}
