package main

import "testing"

// Move mode is the same as holding Shift, for people who cannot hold a key.
func TestMoveModeEqualsShift(t *testing.T) {
	g := &Game{}
	if g.moving() {
		t.Fatal("moving without Shift or Move mode")
	}
	g.moveLatch = true
	if !g.moving() || zipLabel(g.moving()) != "Move to Zip" {
		t.Fatal("Move mode should read as Move to Zip")
	}
	g.moveLatch, g.shiftHeld = false, true
	if !g.moving() {
		t.Fatal("Shift should still work")
	}
}
