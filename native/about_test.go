package main

import (
	"testing"
	"time"
)

func TestStartAboutOncePerDay(t *testing.T) {
	st := &stateStore{}
	g := &Game{}
	g.startAbout(options{splash: true}, st)
	if !g.about.open || !g.about.auto {
		t.Fatal("first start of the day should show the welcome card")
	}
	if st.snapshot().Splash != today() {
		t.Fatalf("the day was not recorded: %q", st.snapshot().Splash)
	}
	g2 := &Game{}
	g2.startAbout(options{splash: true}, st)
	if g2.about.open {
		t.Fatal("a second start the same day must not show it")
	}
	g3 := &Game{}
	g3.startAbout(options{splash: false}, &stateStore{})
	if g3.about.open {
		t.Fatal("-no-splash / screenshot runs must not show it")
	}
	g4 := &Game{}
	g4.startAbout(options{showAbout: true}, &stateStore{})
	if !g4.about.open || g4.about.auto {
		t.Fatal("About opens without a timer")
	}
}

func TestAboutClockAndHover(t *testing.T) {
	now := time.Now()
	g := &Game{mx: 700, my: 700}
	g.openAbout(true)
	g.about.last = now
	g.about.rect = [4]float64{100, 100, 200, 200}
	g.aboutInput(now.Add(3 * time.Second))
	if !g.about.open {
		t.Fatal("closed too early")
	}
	g.aboutInput(now.Add(8 * time.Second))
	if g.about.open {
		t.Fatal("should close after 7 seconds")
	}
	// the clock waits while the mouse is over the card
	g = &Game{mx: 150, my: 150}
	g.openAbout(true)
	g.about.last = now
	g.about.rect = [4]float64{100, 100, 200, 200}
	g.aboutInput(now.Add(20 * time.Second))
	if !g.about.open || g.about.left != splashFor {
		t.Fatalf("hovering must pause the clock (open=%v left=%v)", g.about.open, g.about.left)
	}
	// the About (no timer) never closes by itself
	g = &Game{mx: 700, my: 700}
	g.openAbout(false)
	g.aboutInput(now.Add(time.Hour))
	if !g.about.open {
		t.Fatal("the About has no timeout")
	}
}
