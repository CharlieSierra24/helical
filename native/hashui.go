package main

import (
	"context"
	"image/color"
	"strconv"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
)

// Checksum buttons in the File Details panel. Nothing is read until a button is clicked. Click shows the checksum,
// Shift-click copies it (calculating it first if needed). Results are remembered per file (path, size, modified time).
type hashUI struct {
	mu      sync.Mutex
	res     map[string]string // key -> digest
	errs    map[string]string // key -> message
	shown   map[string]string // path -> algorithm key shown for it
	busyKey string
	busyP   string
	cancel  context.CancelFunc
	note    string
}

func hkey(e *entry, algo string) string {
	return e.Path + "|" + algo + "|" + strconv.FormatInt(e.Size, 10) + "|" + strconv.FormatInt(e.Mod, 10)
}

func (h *hashUI) init() {
	if h.res == nil {
		h.res, h.errs, h.shown = map[string]string{}, map[string]string{}, map[string]string{}
	}
}

func (h *hashUI) copyOut(label, sum string) {
	go func() {
		msg := "Copied " + label + " checksum"
		if err := copyToClipboard(sum); err != nil {
			msg = "Could not copy: " + err.Error()
		}
		h.mu.Lock()
		h.note = msg
		h.mu.Unlock()
		ebiten.ScheduleFrame()
	}()
}

func (h *hashUI) click(e entry, a hashAlgo, copy bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.init()
	k := hkey(&e, a.Key)
	h.shown[e.Path] = a.Key
	if sum, ok := h.res[k]; ok {
		if copy {
			h.copyOut(a.Label, sum)
		}
		return
	}
	if h.busyKey == k {
		return
	}
	if h.cancel != nil {
		h.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel, h.busyKey, h.busyP = cancel, k, e.Path
	delete(h.errs, k)
	go func() {
		sum, _, err := hashFile(ctx, e.Path, a.Key)
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.busyKey == k {
			h.busyKey, h.busyP, h.cancel = "", "", nil
		}
		if ctx.Err() != nil {
			ebiten.ScheduleFrame()
			return
		}
		if err != nil {
			h.errs[k] = err.Error()
		} else {
			h.res[k] = sum
			if copy {
				h.copyOut(a.Label, sum)
			}
		}
		ebiten.ScheduleFrame()
	}()
}

// drawHash draws the Checksum row for a file and returns the height used.
func (g *Game) drawHash(dst *ebiten.Image, e *entry, x, y, w float64, visible func(top, h float64) bool) float64 {
	u := g.sc
	h := &g.hu
	h.mu.Lock()
	h.init()
	if h.cancel != nil && h.busyP != e.Path { // moved to another file: stop reading this one
		h.cancel()
	}
	if h.note != "" {
		g.toast(h.note)
		h.note = ""
	}
	shown := h.shown[e.Path]
	busy := h.busyKey != ""
	h.mu.Unlock()

	y0 := y
	drawText(dst, "Checksum", x, y+8*u, 12.5*u, colMute, false, alignLeft)
	y += 20 * u
	bh, gap := 17*u, 4*u // small "chiclet" buttons
	bx := x
	vis := visible(y, bh)
	for _, a := range hashAlgos {
		a := a
		tw, _ := measure(a.Label, 10.5*u, false)
		bw := tw + 12*u
		if bx+bw > x+w {
			bx, y = x, y+bh+gap
			vis = visible(y, bh)
		}
		on := shown == a.Key
		hot := vis && g.mx >= bx && g.mx < bx+bw && g.my >= y && g.my < y+bh && g.np == nil
		fill := color.NRGBA{255, 255, 255, 22}
		if hot {
			fill = color.NRGBA{255, 255, 255, 48}
		}
		if on {
			fill = withA(colAccent, 0.85)
		}
		fillRRect(dst, bx, y, bw, bh, 4*u, fill)
		tc := colFg
		if on {
			tc = colInk
		}
		drawText(dst, a.Label, bx+bw/2, y+bh/2, 10.5*u, tc, false, alignCenter)
		if vis {
			g.addRegion(bx, y, bw, bh, func() { h.click(*e, a, ebiten.IsKeyPressed(ebiten.KeyShift)) })
			g.addRightRegion(bx, y, bw, bh, func() { h.click(*e, a, true) }) // right-click: copy the value
		}
		bx += bw + gap
	}
	y += bh + 6*u
	if shown != "" {
		label := ""
		for _, a := range hashAlgos {
			if a.Key == shown {
				label = a.Label
			}
		}
		k := hkey(e, shown)
		h.mu.Lock()
		sum, ok := h.res[k]
		emsg := h.errs[k]
		h.mu.Unlock()
		txt, col := sum, colFg
		switch {
		case !ok && emsg != "":
			txt, col = emsg, withA(colFg, 0.7)
		case !ok && busy:
			txt, col = "calculating…", colMute
		case !ok:
			txt, col = "", colMute
		}
		_ = ok
		drawText(dst, label, x, y+7*u, 12*u, colMute, false, alignLeft)
		if ok { // a Copy button, so copying needs neither Shift nor a right-click
			cw, _ := measure("Copy", 10.5*u, false)
			cbw := cw + 12*u
			cbx := x + w - cbw
			chot := g.mx >= cbx && g.mx < cbx+cbw && g.my >= y-4*u && g.my < y-4*u+bh && g.np == nil && g.modal == nil
			cf := color.NRGBA{255, 255, 255, 22}
			if chot {
				cf = color.NRGBA{255, 255, 255, 48}
			}
			fillRRect(dst, cbx, y-4*u, cbw, bh, 4*u, cf)
			drawText(dst, "Copy", cbx+cbw/2, y-4*u+bh/2, 10.5*u, colFg, false, alignCenter)
			if visible(y-4*u, bh) {
				g.addRegion(cbx, y-4*u, cbw, bh, func() {
					for _, a := range hashAlgos {
						if a.Key == shown {
							h.click(*e, a, true)
						}
					}
				})
			}
		}
		y += 15 * u
		for _, l := range wrap(txt, w, 12*u) {
			drawText(dst, l, x, y+7*u, 12*u, col, false, alignLeft)
			y += 15 * u
		}
		y += 2 * u
	}
	return y - y0 + 8*u
}
