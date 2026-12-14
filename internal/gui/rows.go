// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"encoding/binary"
	"image/color"

	"gioui.org/font"
	"gioui.org/op"
	uv "github.com/charmbracelet/ultraviolet"
)

// rowCache keeps kc's screen rows drawn between frames (their backgrounds,
// text and underlines recorded as a macro), by what the row shows. A row
// that shows what it did in the last frame is only replayed, not shaped
// again; output that scrolls the screen moves rows, which show the same,
// so they are found too.
type rowCache struct {
	env   rowEnv
	rows  map[string]*cachedRow // by rowKey
	key   []byte                // rowKey's buffer
	frame uint64
}

// rowEnv is what a row's drawing depends on besides its cells and height.
// When any of it changes, every row is drawn again.
type rowEnv struct {
	m         metrics
	pal       palette
	cols      int
	width     int // the window's width: a bar reaches its edges
	left      int // where the grid starts
	mono      font.Font
	ligatures bool
}

type cachedRow struct {
	ops   op.Ops
	call  op.CallOp
	frame uint64 // the frame it was last used in
}

// begin starts a frame: rows drawn for another font, size or theme are
// dropped.
func (c *rowCache) begin(env rowEnv) {
	c.frame++
	if c.rows == nil || env != c.env {
		c.rows = map[string]*cachedRow{}
		c.env = env
	}
}

// end drops the rows this frame didn't use.
func (c *rowCache) end() {
	for k, r := range c.rows {
		if r.frame != c.frame {
			delete(c.rows, k)
		}
	}
}

// get returns the drawing of a row of cells height pixels high, drawing it
// with draw if it isn't kept.
func (c *rowCache) get(cells uv.Line, height int, draw func(ops *op.Ops)) op.CallOp {
	c.key = rowKey(c.key[:0], cells, height)
	r := c.rows[string(c.key)]
	if r == nil {
		r = &cachedRow{}
		m := op.Record(&r.ops)
		draw(&r.ops)
		r.call = m.Stop()
		c.rows[string(c.key)] = r
	}
	r.frame = c.frame
	return r.call
}

// rowKey appends to b everything a row's drawing shows, so two rows have
// the same key exactly when they look the same: each cell's text, width,
// attributes, underline, colours (by value) and link, then the height.
func rowKey(b []byte, l uv.Line, height int) []byte {
	str := func(s string) {
		b = binary.AppendUvarint(b, uint64(len(s)))
		b = append(b, s...)
	}
	col := func(c color.Color) {
		if c == nil {
			b = append(b, 0)
			return
		}
		r, g, bl, a := c.RGBA()
		b = append(b, 1)
		b = binary.LittleEndian.AppendUint64(b, uint64(r)<<48|uint64(g)<<32|uint64(bl)<<16|uint64(a))
	}
	for i := range l {
		c := &l[i]
		str(c.Content)
		b = binary.AppendUvarint(b, uint64(c.Width))
		b = append(b, byte(c.Style.Attrs), byte(c.Style.Underline))
		col(c.Style.Fg)
		col(c.Style.Bg)
		col(c.Style.UnderlineColor)
		str(c.Link.URL)
		str(c.Link.Params)
	}
	return binary.AppendUvarint(b, uint64(height))
}
