package main

import (
	"path/filepath"
	"testing"
)

func TestSplashOncePerStart(t *testing.T) {
	st := &stateStore{}
	s := &server{state: st}
	if s.takeSplash() {
		t.Fatal("not due: must not show")
	}
	s.splash.Store(true)
	if !s.takeSplash() {
		t.Fatal("due: first ask should show it")
	}
	if s.takeSplash() {
		t.Fatal("a reload of the page must not show it again")
	}
	if st.snapshot().Splash != today() {
		t.Fatalf("the day was not recorded: %q", st.snapshot().Splash)
	}
}

func TestSplashDayIsRemembered(t *testing.T) {
	old := statePath
	defer func() { statePath = old }()
	p := filepath.Join(t.TempDir(), "cfg", "state.json")
	statePath = func() (string, error) { return p, nil }
	st := loadState()
	st.setSplash("2026-11-26")
	if got := loadState().snapshot().Splash; got != "2026-11-26" {
		t.Fatalf("not saved across runs: %q", got)
	}
}
