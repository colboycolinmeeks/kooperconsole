// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/image/math/fixed"

	"github.com/colboycolinmeeks/kooperconsole/internal/history"
	"github.com/colboycolinmeeks/kooperconsole/internal/session"
	"github.com/colboycolinmeeks/kooperconsole/internal/shellint"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// demoFiles is the made-up project in the README's screenshot.
var demoFiles = map[string]string{
	".zshrc":     "PROMPT='%F{14}%1~%f %# '\nunsetopt PROMPT_SP\n",
	".gitconfig": "[color \"diff\"]\n\tcommit = brightyellow\n[color \"decorate\"]\n\tHEAD = brightcyan\n\tbranch = brightgreen\n",
	"site/package.json": `{"name":"site","private":true,"scripts":{
  "dev":"node tools/dev.js",
  "build":"node tools/build.js",
  "test":"node tools/test.js",
  "lint":"node tools/lint.js"}}
`,
	"site/.npmrc":        "update-notifier=false\nloglevel=silent\n",
	"site/tools/dev.js":  "console.log('\\n  Serving at \\x1b[96mhttp://localhost:5173\\x1b[m\\n');setInterval(()=>{},1e6)\n",
	"site/tools/lint.js": "\n",
	"site/tools/build.js": `const ok='\x1b[92m✓\x1b[m';
for(const f of ['index.html','app.css','app.js'])console.log(ok,'dist/'+f);
setTimeout(()=>console.log('\x1b[92mBuilt 3 files\x1b[m'),2000);
`,
	"site/tools/test.js": `console.log('\x1b[92m✓\x1b[m opens the menu');
console.log('\x1b[31m✗\x1b[m saves the form');
console.log('  expected 200, got 500');
console.log('  at \x1b[96msrc/form.js:42:7\x1b[m');
process.exit(1);
`,
	"site/src/form.js": "// The form.\n",
	"site/src/menu.js": "// The menu.\n",
}

// TestScreenshots draws the README's screenshot and the social preview
// image into the folder $KC_SCREENSHOTS (make screenshots): kc's real
// window, drawn with no screen, with real shells in a made-up project.
func TestScreenshots(t *testing.T) {
	out := os.Getenv("KC_SCREENSHOTS")
	if out == "" {
		t.Skip("KC_SCREENSHOTS isn't set")
	}
	for _, p := range []string{"zsh", "git", "npm", "node"} {
		if _, err := exec.LookPath(p); err != nil {
			t.Fatal("this needs ", p)
		}
	}
	// Not t.TempDir, which fails the test if a shell that's closing still
	// writes there as it's removed.
	home, err := os.MkdirTemp("", "kc-screenshots")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 20 {
			if os.RemoveAll(home) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	if home, err = filepath.EvalSymlinks(home); err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(home, "site")
	for name, s := range demoFiles {
		p := filepath.Join(home, name)
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "LANG=en_US.UTF-8", "SHELL_SESSIONS_DISABLE=1",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_PAGER=cat", "GIT_AUTHOR_NAME=Demo", "GIT_AUTHOR_EMAIL=demo@example.com",
		"GIT_COMMITTER_NAME=Demo", "GIT_COMMITTER_EMAIL=demo@example.com"}
	git := func(args ...string) {
		c := exec.Command("git", args...)
		c.Dir, c.Env = site, env
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, b)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", "package.json", ".npmrc")
	git("commit", "-qm", "Start the site")
	git("add", "tools")
	git("commit", "-qm", "Add build and test scripts")
	git("add", "src/menu.js")
	git("commit", "-qm", "Open the menu from the keyboard")

	scripts, err := shellint.Install(filepath.Join(t.TempDir(), "integration"))
	if err != nil {
		t.Fatal(err)
	}
	zsh, _ := exec.LookPath("zsh")
	hist, _ := history.Open("")
	th, _ := ui.LookupTheme(ui.DefaultTheme)
	events := make(chan term.Event, 1024)
	eng, err := ui.NewEngine(ui.Config{
		Theme: th, Shell: zsh, Prefix: "ctrl+]", Restore: "none", Home: home, StartDir: site,
		Dirs:        session.Dirs{Config: filepath.Join(home, ".config"), State: filepath.Join(home, ".state"), Cache: filepath.Join(home, ".cache")},
		Integration: true, ScriptsDir: scripts, Env: env, Events: events, Dirty: func() {},
		ClockFormat: "Mon 2 Jan 15:04", TermProgram: "kc", History: hist, NativeWindows: true,
		Copy: func(string) error { return nil }, Paste: func() (string, error) { return "", nil },
		Notify: func(string, string) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	g := &win{eng: eng, focused: true, prefix: "ctrl+]", baseSize: 13, fontSize: 13}
	g.strip.hover, g.strip.drag = -1, -1
	g.mono = font.Font{Typeface: font.Typeface(fontList(""))}
	g.shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	t.Cleanup(func() { g.mu.Lock(); defer g.mu.Unlock(); eng.Shutdown() })
	go func() {
		for ev := range events {
			g.update(ui.EventMsg(ev))
		}
	}()
	g.run(eng.Init())

	const scale = 2
	size := image.Pt(1040*scale, 470*scale)
	r := new(input.Router)
	shoot := func() *image.RGBA {
		return render(t, size, func(ops *op.Ops) {
			g.frame(layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale},
				Constraints: layout.Exact(size), Now: time.Now(), Source: r.Source()})
			r.Frame(ops)
		})
	}
	run := func(k string) { g.do(func(e *ui.Engine) tea.Cmd { return e.Run(k) }) } // a key in kc's menu
	press := func(c rune) { g.update(tea.KeyPressMsg{Code: c}) }
	typed := func(s string) {
		for _, c := range s {
			if c == '\n' {
				press(tea.KeyEnter)
			} else {
				g.update(tea.KeyPressMsg{Code: c, Text: string(c)})
			}
		}
	}
	waitFor := func(s string) {
		t.Helper()
		for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if strings.Contains(ansi.Strip(g.content()), s) {
				time.Sleep(300 * time.Millisecond)
				return
			}
		}
		t.Fatalf("no %q:\n%s", s, ansi.Strip(g.content()))
	}
	name := func(s string) {
		run("r")
		for range 30 {
			press(tea.KeyBackspace)
		}
		typed(s + "\n")
	}
	shoot() // gives the terminals their size

	// A pinned tab with a server running, and one that rings the bell
	// while another's in front.
	waitFor("site %")
	typed("npm run dev\n")
	waitFor("Serving at")
	name("server")
	run("p")
	run("t")
	waitFor("site %")
	name("site")
	run("t")
	waitFor("site %")
	name("notes")
	typed("sleep 3; printf '\\a'\n")
	run("2")
	waitFor("site %")

	typed("npm run build\n")
	waitFor("Built 3 files")
	typed("npm test\n")
	waitFor("form.js:42")
	run("|")
	time.Sleep(time.Second)
	typed("git log --oneline\n")
	waitFor("Start the site")
	typed("git status --short\n")
	time.Sleep(700 * time.Millisecond)
	run("-")
	time.Sleep(time.Second)
	typed("npm run ")
	waitFor("tools/dev.js")
	time.Sleep(1500 * time.Millisecond)
	shot := shoot()
	writePNG(t, filepath.Join(out, "window.png"), shot)
	writePNG(t, filepath.Join(out, "social-preview.png"), g.socialPreview(t, shot))
}

// socialPreview is the picture shown with links to the repository: the
// size GitHub asks for, 1280 by 640.
func (g *win) socialPreview(t *testing.T, shot image.Image) *image.RGBA {
	f, err := os.Open("../../assets/icon-512.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	icon, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	size := image.Pt(1280, 640)
	navy := color.NRGBA{R: 15, G: 35, B: 80, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	return render(t, size, func(ops *op.Ops) {
		fill(ops, image.Rectangle{Max: size}, navy)
		// The icon's corners, outside its rounded square, are white.
		corners := clip.UniformRRect(image.Rect(65, 57, 183, 175), 27).Push(ops)
		drawImage(ops, icon, image.Pt(64, 56), 120)
		corners.Pop()
		bold := uiFont()
		bold.Weight = font.Bold
		g.drawText(ops, bold, fixed.I(60), "Kooper Console", 216, 112, 0, white)
		g.drawText(ops, uiFont(), fixed.I(27), "Tabs, split panes, searchable history and project scripts", 218, 160, 0, white)
		const w, x, y = 1040, 120, 220
		h := shot.Bounds().Dy() * w / shot.Bounds().Dx()
		fillRound(ops, image.Rect(x-2, y-2, x+w+2, y+h+2), 12, mix(navy, white, 0.35))
		c := clip.UniformRRect(image.Rect(x, y, x+w, y+h), 10).Push(ops)
		drawImage(ops, shot, image.Pt(x, y), w)
		c.Pop()
	})
}

// drawImage draws img at p, width wide.
func drawImage(ops *op.Ops, img image.Image, p image.Point, width int) {
	s := float32(width) / float32(img.Bounds().Dx())
	defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(float32(p.X), float32(p.Y)))).Push(ops).Pop()
	defer clip.Rect(img.Bounds()).Push(ops).Pop()
	paint.NewImageOp(img).Add(ops)
	paint.PaintOp{}.Add(ops)
}

// render is what draw draws, at size.
func render(t *testing.T, size image.Point, draw func(ops *op.Ops)) *image.RGBA {
	t.Helper()
	hw, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal("no GPU to draw with: ", err)
	}
	defer hw.Release()
	var ops op.Ops
	draw(&ops)
	if err := hw.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := hw.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
