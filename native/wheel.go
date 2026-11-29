package main

import "time"

// wheelState turns mouse-wheel and trackpad movement into helix movement with a speed-sensitive gain:
// slow scrolling is gentle (one wheel notch moves about one item), fast scrolling speeds up.
// The browser build has the identical curve in web/assets/app.js (wheelGain); keep the two in step.
type wheelState struct {
	last time.Time
	v    float64 // smoothed speed, px per second (one notch = 100 px)
}

// gain returns the multiplier for an event of px pixels at time now.
func (w *wheelState) gain(px float64, now time.Time) float64 {
	dt := float64(now.Sub(w.last)) / float64(time.Millisecond)
	if dt < 8 {
		dt = 8
	} else if dt > 250 {
		dt = 250 // idle counts as slow
	}
	w.last = now
	if px < 0 {
		px = -px
	}
	w.v = w.v*0.6 + (px/dt*1000)*0.4
	k := clamp(w.v/2400, 0, 1)
	return 0.6 + 0.9*k*k*(3-2*k)
}
