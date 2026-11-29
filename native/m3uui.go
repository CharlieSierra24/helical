package main

import (
	"image/color"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
)

// The File Details panel lists the tracks of a playlist (.m3u / .m3u8): number, title and the file as written, with
// missing files in red.
type m3uView struct {
	mu        sync.Mutex
	path      string
	mod, size int64
	info      *m3uInfo
	err       string
	loading   bool

	// Check playlist
	rep               *m3uReport
	chkBusy, fixBusy  bool
	chkErr, fixMsg    string
	rmMissing, rmDups bool
}

func (g *Game) drawM3U(dst *ebiten.Image, e *entry, x, y, w, py, cph float64, visible func(top, h float64) bool) float64 {
	u := g.sc
	v := &g.m3u
	v.mu.Lock()
	if v.path != e.Path || v.mod != e.Mod || v.size != e.Size {
		v.path, v.mod, v.size, v.info, v.err, v.loading = e.Path, e.Mod, e.Size, nil, "", true
		v.rep, v.chkBusy, v.fixBusy, v.chkErr, v.fixMsg, v.rmMissing, v.rmDups = nil, false, false, "", "", false, false
		p := e.Path
		go func() {
			info, err := parseM3U(p)
			v.mu.Lock()
			if v.path == p {
				v.info, v.loading = info, false
				if err != nil {
					v.err = err.Error()
				}
			}
			v.mu.Unlock()
			ebiten.ScheduleFrame()
		}()
	}
	info, errs, loading := v.info, v.err, v.loading
	v.mu.Unlock()

	drawText(dst, "Playlist", x, y+8*u, 12.5*u, colMute, false, alignLeft)
	y += 20 * u
	if loading {
		drawText(dst, "reading…", x, y+6*u, 12*u, colMute, false, alignLeft)
		return y + 20*u
	}
	if errs != "" || info == nil {
		drawText(dst, ellipsize(errs, w, 12*u, false), x, y+6*u, 12*u, color.NRGBA{255, 138, 128, 255}, false, alignLeft)
		return y + 20*u
	}
	n := len(info.Tracks)
	sum := fmtN(int64(n)) + " track"
	if n != 1 {
		sum += "s"
	}
	if info.Missing > 0 {
		sum += " · " + fmtN(int64(info.Missing)) + " missing"
	}
	drawText(dst, sum, x, y+6*u, 12*u, colMute, false, alignLeft)
	y += 22 * u
	y = g.drawM3UCheck(dst, e, x, y, w, visible)
	const show = 500
	rowH, numW := 34*u, 34*u
	red := color.NRGBA{255, 138, 128, 255}
	for i := 0; i < n && i < show; i++ {
		t := info.Tracks[i]
		top := y
		y += rowH
		if top+rowH < py || top > py+cph {
			continue
		}
		tc, fc := colFg, colMute
		file := t.File
		if t.Missing {
			tc, fc, file = red, red, file+" · missing"
		}
		drawText(dst, strconv.Itoa(i+1), x+numW-6*u, top+11*u, 11.5*u, colMute, false, alignRight)
		drawText(dst, ellipsize(t.Title, w-numW-6*u, 12.5*u, false), x+numW+4*u, top+11*u, 12.5*u, tc, false, alignLeft)
		drawText(dst, ellipsize(file, w-numW-6*u, 11*u, false), x+numW+4*u, top+25*u, 11*u, fc, false, alignLeft)
		rect(dst, x, top+rowH-u, w, u, withA(colAccent, 0.12))
	}
	if n > show {
		drawText(dst, "+ "+fmtN(int64(n-show))+" more not shown", x, y+6*u, 12*u, colMute, false, alignLeft)
		y += 20 * u
	}
	_ = visible
	return y + 4*u
}

// drawM3UCheck draws the Check playlist button and, after a check, what it found with the Fix button.
func (g *Game) drawM3UCheck(dst *ebiten.Image, e *entry, x, y, w float64, visible func(top, h float64) bool) float64 {
	u := g.sc
	v := &g.m3u
	v.mu.Lock()
	rep, busy, fixBusy, cerr, rmM, rmD := v.rep, v.chkBusy, v.fixBusy, v.chkErr, v.rmMissing, v.rmDups
	v.mu.Unlock()
	path := e.Path
	bw, bh := 132*u, 26*u
	var chkFn func()
	if visible(y, bh) && !busy {
		chkFn = func() {
			v.mu.Lock()
			v.chkBusy, v.chkErr, v.fixMsg = true, "", ""
			v.mu.Unlock()
			go func() {
				r, err := checkM3U(path)
				v.mu.Lock()
				if v.path == path {
					v.chkBusy, v.rep = false, r
					if err != nil {
						v.chkErr = err.Error()
					}
				}
				v.mu.Unlock()
				ebiten.ScheduleFrame()
			}()
		}
	}
	g.btn(dst, x, y, bw, bh, "Check playlist", false, false, busy, chkFn)
	var addFn func()
	if visible(y, bh) {
		addFn = func() { g.m3uSelectTracks(path) }
	}
	g.btn(dst, x+bw+8*u, y, 110*u, bh, "Select tracks", false, false, false, addFn)
	y += bh + 8*u
	red := color.NRGBA{255, 138, 128, 255}
	switch {
	case busy:
		drawText(dst, "checking…", x, y+6*u, 12*u, colMute, false, alignLeft)
		y += 22 * u
	case cerr != "":
		drawText(dst, ellipsize(cerr, w, 12*u, false), x, y+6*u, 12*u, red, false, alignLeft)
		y += 22 * u
	case rep != nil:
		bad := 0
		for _, i := range rep.Issues {
			if i.Level == "problem" {
				bad++
			}
		}
		head := "No problems found · " + fmtN(int64(rep.Tracks)) + " tracks"
		if !rep.Clean {
			head = fmtN(int64(bad)) + " problem"
			if bad != 1 {
				head += "s"
			}
			if n := len(rep.Issues) - bad; n > 0 {
				head += " and " + fmtN(int64(n)) + " note"
				if n != 1 {
					head += "s"
				}
			}
			head += ":"
		}
		drawText(dst, head, x, y+6*u, 12.5*u, colFg, true, alignLeft)
		y += 22 * u
		for _, i := range rep.Issues {
			c := colFg
			if i.Level == "problem" {
				c = red
			}
			text := i.Text
			if i.Count > 1 || i.Kind == "missing" || i.Kind == "duplicate" {
				text = fmtN(int64(i.Count)) + " · " + text
			}
			rect(dst, x, y, 3*u, 14*u, withA(c, 0.9))
			for _, l := range wrap(text, w-12*u, 12*u) {
				drawText(dst, l, x+10*u, y+7*u, 12*u, c, false, alignLeft)
				y += 16 * u
			}
			for _, ex := range i.Example {
				drawText(dst, ellipsize(ex, w-12*u, 11*u, false), x+10*u, y+6*u, 11*u, colMute, false, alignLeft)
				y += 15 * u
			}
			y += 6 * u
		}
		box := func(label string, on bool, toggle func()) {
			bs := 18 * u
			fillRRect(dst, x, y, bs, bs, 4*u, colAccent)
			fillRRect(dst, x+u, y+u, bs-2*u, bs-2*u, 3*u, color.NRGBA{0, 0, 0, 120})
			if on {
				var b batch
				b.line(x+4*u, y+9.5*u, x+7.5*u, y+13*u, 2*u, colAccent)
				b.line(x+7.5*u, y+13*u, x+14*u, y+5*u, 2*u, colAccent)
				b.flush(dst)
			}
			drawText(dst, ellipsize(label, w-bs-10*u, 12.5*u, false), x+bs+8*u, y+bs/2, 12.5*u, colFg, false, alignLeft)
			if visible(y, bs) {
				g.addRegion(x, y, w, bs, toggle)
			}
			y += bs + 8*u
		}
		if rep.Missing > 0 {
			box("Also remove the "+fmtN(int64(rep.Missing))+" missing file(s)", rmM, func() { v.mu.Lock(); v.rmMissing = !v.rmMissing; v.mu.Unlock() })
		}
		if rep.Dups > 0 {
			box("Also remove "+fmtN(int64(rep.Dups))+" repeated track(s)", rmD, func() { v.mu.Lock(); v.rmDups = !v.rmDups; v.mu.Unlock() })
		}
		if !rep.InArch && (rep.CanFix || rep.Missing > 0 || rep.Dups > 0) {
			var fixFn func()
			if visible(y, bh) && !fixBusy {
				opts := m3uFixOpts{RemoveMissing: rmM, RemoveDuplicates: rmD}
				fixFn = func() {
					v.mu.Lock()
					v.fixBusy = true
					v.mu.Unlock()
					go func() {
						res, err := fixM3U(path, opts)
						v.mu.Lock()
						v.fixBusy = false
						v.mu.Unlock()
						m := opMsg{dest: filepath.Dir(path), kind: "m3ufix", err: err}
						if err == nil {
							m.res = &opResult{Created: []string{res.Created}, Skipped: []string{"Saved “" + baseName(res.Created) + "” next to the original (" + fmtN(int64(res.Tracks)) + " tracks): " + strings.Join(res.Changes, ", ") + ". Original kept."}}
						}
						g.opCh <- m
						ebiten.ScheduleFrame()
					}()
				}
			}
			g.btn(dst, x, y, 210*u, bh, "Fix: save a corrected copy", false, true, fixBusy, fixFn)
			y += bh + 6*u
			for _, l := range wrap("The original is never changed: the repaired playlist is saved beside it as “… (fixed)”.", w, 11.5*u) {
				drawText(dst, l, x, y+6*u, 11.5*u, colMute, false, alignLeft)
				y += 15 * u
			}
			y += 4 * u
		}
		if rep.InArch {
			drawText(dst, "This playlist is inside an archive. Copy it out to repair it.", x, y+6*u, 11.5*u, colMute, false, alignLeft)
			y += 20 * u
		}
	}
	return y + 6*u
}

// m3uSelectTracks puts the playlist's files on the Select list: a head start on a new playlist, or to Copy them with it.
func (g *Game) m3uSelectTracks(path string) {
	info, err := parseM3U(path)
	if err != nil {
		g.toast(err.Error())
		return
	}
	added, have := 0, 0
	for _, t := range info.Tracks {
		if t.Path == "" {
			continue
		}
		have++
		if !g.picked[t.Path] {
			e := t.asEntry()
			g.pick(&e)
			added++
		}
	}
	msg := fmtN(int64(added)) + " track"
	if added != 1 {
		msg += "s"
	}
	msg += " added to the Select list"
	if have-added > 0 {
		msg += " (" + fmtN(int64(have-added)) + " already there)"
	}
	if left := len(info.Tracks) - have; left > 0 {
		msg += " · " + fmtN(int64(left)) + " missing or web entries left out"
	}
	g.toast(msg)
}
