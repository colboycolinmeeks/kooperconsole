// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"image"
	"image/color"

	"gioui.org/op"
)

// Lines and blocks are drawn, not taken from the font, so they meet
// across cells and rows whatever the line spacing (as Ghostty and kitty
// do).

// arms are a box-drawing character's lines from the cell's centre: up,
// right, down, left; 1 light, 2 heavy, 3 double.
type arms [4]uint8

var boxChars = map[rune]arms{
	'─': {0, 1, 0, 1}, '━': {0, 2, 0, 2}, '│': {1, 0, 1, 0}, '┃': {2, 0, 2, 0},
	'┌': {0, 1, 1, 0}, '┏': {0, 2, 2, 0}, '┐': {0, 0, 1, 1}, '┓': {0, 0, 2, 2},
	'└': {1, 1, 0, 0}, '┗': {2, 2, 0, 0}, '┘': {1, 0, 0, 1}, '┛': {2, 0, 0, 2},
	'├': {1, 1, 1, 0}, '┣': {2, 2, 2, 0}, '┤': {1, 0, 1, 1}, '┫': {2, 0, 2, 2},
	'┬': {0, 1, 1, 1}, '┳': {0, 2, 2, 2}, '┴': {1, 1, 0, 1}, '┻': {2, 2, 0, 2},
	'┼': {1, 1, 1, 1}, '╋': {2, 2, 2, 2},
	'═': {0, 3, 0, 3}, '║': {3, 0, 3, 0}, '╔': {0, 3, 3, 0}, '╗': {0, 0, 3, 3},
	'╚': {3, 3, 0, 0}, '╝': {3, 0, 0, 3}, '╠': {3, 3, 3, 0}, '╣': {3, 0, 3, 3},
	'╦': {0, 3, 3, 3}, '╩': {3, 3, 0, 3}, '╬': {3, 3, 3, 3},
	'╭': {0, 1, 1, 0}, '╮': {0, 0, 1, 1}, '╯': {1, 0, 0, 1}, '╰': {1, 1, 0, 0},
	'╴': {0, 0, 0, 1}, '╵': {1, 0, 0, 0}, '╶': {0, 1, 0, 0}, '╷': {0, 0, 1, 0},
	'╸': {0, 0, 0, 2}, '╹': {2, 0, 0, 0}, '╺': {0, 2, 0, 0}, '╻': {0, 0, 2, 0},
}

// drawBox draws s in cell r if it's a line or block character, and
// reports whether it was.
func drawBox(ops *op.Ops, s string, r image.Rectangle, c color.NRGBA) bool {
	rs := []rune(s)
	if len(rs) != 1 {
		return false
	}
	ch := rs[0]
	w, h := r.Dx(), r.Dy()
	if a, ok := boxChars[ch]; ok {
		thin := max(1, (w+4)/9)
		cx, cy := r.Min.X+w/2, r.Min.Y+h/2
		line := func(weight uint8, horizontal bool, from, to, at int) {
			draw := func(off, t int) {
				if horizontal {
					fill(ops, image.Rect(from, at+off-t/2, to, at+off-t/2+t), c)
				} else {
					fill(ops, image.Rect(at+off-t/2, from, at+off-t/2+t, to), c)
				}
			}
			switch weight {
			case 1:
				draw(0, thin)
			case 2:
				draw(0, thin*2)
			case 3:
				draw(-thin, thin)
				draw(thin, thin)
			}
		}
		// Each arm reaches past the centre by half the width of the
		// lines across it, so they join without poking out.
		half := func(w1, w2 uint8) int {
			switch max(w1, w2) {
			case 1:
				return (thin + 1) / 2
			case 2:
				return thin
			case 3:
				return thin + (thin+1)/2
			}
			return 0
		}
		across, along := half(a[1], a[3]), half(a[0], a[2])
		line(a[0], false, r.Min.Y, cy+across, cx)
		line(a[2], false, cy-across, r.Max.Y, cx)
		line(a[1], true, cx-along, r.Max.X, cy)
		line(a[3], true, r.Min.X, cx+along, cy)
		return true
	}
	switch {
	case isBraille(ch):
		drawBraille(ops, ch, r, c)
	case ch == '█':
		fill(ops, r, c)
	case ch == '▀':
		fill(ops, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+h/2), c)
	case ch == '▔':
		fill(ops, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+max(1, h/8)), c)
	case ch >= '▁' && ch <= '▇': // lower eighths
		n := int(ch-'▁') + 1
		fill(ops, image.Rect(r.Min.X, r.Max.Y-h*n/8, r.Max.X, r.Max.Y), c)
	case ch >= '▉' && ch <= '▏': // left eighths, from seven down to one
		n := 7 - int(ch-'▉')
		fill(ops, image.Rect(r.Min.X, r.Min.Y, r.Min.X+w*n/8, r.Max.Y), c)
	case ch == '▐':
		fill(ops, image.Rect(r.Min.X+w/2, r.Min.Y, r.Max.X, r.Max.Y), c)
	case ch == '▕':
		fill(ops, image.Rect(r.Max.X-max(1, w/8), r.Min.Y, r.Max.X, r.Max.Y), c)
	case ch >= '░' && ch <= '▓':
		shade := c
		shade.A = uint8(int(c.A) * (int(ch-'░') + 1) / 4)
		fill(ops, r, shade)
	case ch >= '▖' && ch <= '▟':
		// Quadrants: upper left, upper right, lower left, lower right.
		quads := map[rune]uint8{'▖': 4, '▗': 8, '▘': 1, '▙': 1 | 4 | 8, '▚': 1 | 8, '▛': 1 | 2 | 4,
			'▜': 1 | 2 | 8, '▝': 2, '▞': 2 | 4, '▟': 2 | 4 | 8}
		q := quads[ch]
		mx, my := r.Min.X+w/2, r.Min.Y+h/2
		if q&1 != 0 {
			fill(ops, image.Rect(r.Min.X, r.Min.Y, mx, my), c)
		}
		if q&2 != 0 {
			fill(ops, image.Rect(mx, r.Min.Y, r.Max.X, my), c)
		}
		if q&4 != 0 {
			fill(ops, image.Rect(r.Min.X, my, mx, r.Max.Y), c)
		}
		if q&8 != 0 {
			fill(ops, image.Rect(mx, my, r.Max.X, r.Max.Y), c)
		}
	default:
		return false
	}
	return true
}

// isBraille reports whether ch is a braille pattern (U+2800–28FF), the
// dots that spinners are made of.
func isBraille(ch rune) bool { return ch >= 0x2800 && ch <= 0x28FF }

// brailleDots are each dot's bit in a braille pattern, by column and row
// (dots 1–3 and 7 on the left, 4–6 and 8 on the right).
var brailleDots = [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}

// drawBraille draws braille pattern ch in r as round dots, two across and
// four down. Few fonts have braille (the window's don't, on macOS), and
// without it a spinner such as ⠋⠙⠹ shows as the same empty box every frame.
func drawBraille(ops *op.Ops, ch rune, r image.Rectangle, c color.NRGBA) {
	w, h := r.Dx(), r.Dy()
	d := max(1, min(w/3, h/5))
	bits := ch - 0x2800
	for col := range 2 {
		for row := range 4 {
			if bits&brailleDots[col][row] == 0 {
				continue
			}
			cx := r.Min.X + w*(2*col+1)/4
			cy := r.Min.Y + h*(2*row+1)/8
			dot := image.Rect(cx-d/2, cy-d/2, cx-d/2+d, cy-d/2+d)
			fillRound(ops, dot, d/2, c)
		}
	}
}
