package main

import (
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
)

// drawPickList draws the Select list in the details panel (in place of the breakdowns) and returns the new y.
func (g *Game) drawPickList(dst *ebiten.Image, x, y, w, py, cph float64, visible func(top, h float64) bool) float64 {
	u := g.sc
	var bytes int64
	dirs := 0
	for i := range g.pickList {
		if g.pickList[i].Dir {
			dirs++
		} else {
			bytes += g.pickList[i].Size
		}
	}
	n := len(g.pickList)
	drawText(dst, "Selected", x, y+8*u, 13*u, colFg, true, alignLeft)
	y += 20 * u
	sum := fmtN(int64(n)) + " item"
	if n != 1 {
		sum += "s"
	}
	if dirs > 0 {
		sum += " · " + fmtN(int64(dirs)) + " folder"
		if dirs != 1 {
			sum += "s"
		}
	}
	sum += " · " + fmtBytes(bytes) + " in files"
	drawText(dst, ellipsize(sum, w, 12*u, false), x, y+6*u, 12*u, colMute, false, alignLeft)
	y += 22 * u

	const show = 400
	rowH := 38 * u
	for i := 0; i < n && i < show; i++ {
		e := g.pickList[i]
		top := y
		y += rowH
		if top+rowH < py || top > py+cph { // off screen: keep the layout, skip the drawing
			continue
		}
		path := e.Path
		fillRRect(dst, x, top+6*u, 10*u, 10*u, 3*u, g.colorOf(&e))
		size := "folder"
		if !e.Dir {
			size = fmtBytes(e.Size)
		}
		sw, _ := measure(size, 11.5*u, false)
		xw := 24 * u
		textW := w - 18*u - sw - xw - 10*u
		drawText(dst, ellipsize(e.Name, textW, 12.5*u, false), x+18*u, top+11*u, 12.5*u, colFg, false, alignLeft)
		parent := filepath.Dir(path)
		drawText(dst, ellipsize(parent, textW, 11*u, false), x+18*u, top+26*u, 11*u, colMute, false, alignLeft)
		drawText(dst, size, x+w-xw-sw-6*u, top+11*u, 11.5*u, colMute, false, alignLeft)
		drawText(dst, "×", x+w-xw/2, top+11*u, 16*u, colMute, false, alignCenter)
		rect(dst, x, top+rowH-u, w, u, withA(colAccent, 0.12))
		if visible(top, rowH) {
			g.addRegion(x+w-xw, top, xw, rowH, func() { g.unpick(path) })
			g.addRegion(x, top, w-xw-sw-8*u, rowH, func() { g.navigate(filepath.Dir(path), path, false) })
		}
	}
	if n > show {
		drawText(dst, "+ "+fmtN(int64(n-show))+" more not shown", x, y+6*u, 12*u, colMute, false, alignLeft)
		y += 20 * u
	}
	y += 8 * u
	var clr func()
	if visible(y, 30*u) {
		clr = func() { g.clearPicked() }
	}
	cw, _ := measure("Clear", 13*u, false)
	g.btn(dst, x, y, cw+30*u, 30*u, "Clear", false, false, false, clr)
	return y + 30*u + 8*u
}
