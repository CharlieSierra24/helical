package main

import (
	"math"
	"testing"
	"time"
)

func TestWheelGainSlowIsGentleFastAccelerates(t *testing.T) {
	var w wheelState
	t0 := time.Unix(1000, 0)
	// An isolated notch (100 px) after idle: about 0.8 of an item, which the snap rounds to one item.
	g := w.gain(100, t0)
	if items := 100.0 / 80 * g; items < 0.7 || items > 0.95 {
		t.Fatalf("isolated notch moved %.2f items, want about 0.8", items)
	}
	// Notches 350 ms apart stay gentle every time.
	for i := 1; i <= 5; i++ {
		g = w.gain(100, t0.Add(time.Duration(i)*350*time.Millisecond))
		if g > 0.75 {
			t.Fatalf("slow notch %d gain %.2f, want <= 0.75", i, g)
		}
	}
	// A fast spin (a notch every 20 ms) speeds up towards 1.5.
	var f wheelState
	var last float64
	for i := 0; i < 30; i++ {
		last = f.gain(100, t0.Add(time.Duration(i)*20*time.Millisecond))
	}
	if last < 1.3 || last > 1.5+1e-9 {
		t.Fatalf("fast spin gain %.2f, want 1.3 to 1.5", last)
	}
	// A trackpad (10 px every 16 ms) stays proportional and never jumps.
	var p wheelState
	for i := 0; i < 40; i++ {
		last = p.gain(10, t0.Add(time.Duration(i)*16*time.Millisecond))
	}
	if last > 0.8 {
		t.Fatalf("trackpad gain %.2f, want gentle", last)
	}
	// Direction does not matter.
	var a, b wheelState
	if math.Abs(a.gain(100, t0)-b.gain(-100, t0)) > 1e-12 {
		t.Fatal("gain depends on direction")
	}
}
