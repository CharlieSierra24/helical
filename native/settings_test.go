package main

import (
	"os"
	"path/filepath"
	"testing"
)

func testGameWithState(t *testing.T) (*Game, string) {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "native-state.json")
	old := statePath
	statePath = func() (string, error) { return cfg, nil }
	t.Cleanup(func() { statePath = old; colFg, colMute = normalFg, normalMute })
	g := &Game{st: loadState(), opt: options{max: 20000}}
	g.applyPrefs(g.st.snapshot().Prefs)
	return g, cfg
}

func TestSettingsEffectsAndPersistence(t *testing.T) {
	g, _ := testGameWithState(t)
	if g.reduced() || g.uiScale() != 1 || g.limit() != defaultLimit {
		t.Fatal("defaults wrong")
	}
	g.toggleReduce()
	g.pickScale(150)
	g.pickLimit(50000)
	g.toggleContrast()
	if !g.reduced() || g.uiScale() != 1.5 || g.limit() != 50000 || colFg == normalFg {
		t.Fatalf("not applied: %v %v %v", g.reduced(), g.uiScale(), g.limit())
	}
	// remembered across a restart
	g2 := &Game{st: loadState(), opt: options{max: 20000}}
	g2.applyPrefs(g2.st.snapshot().Prefs)
	if !g2.reduced() || g2.uiScale() != 1.5 || g2.limit() != 50000 || !g2.prefs.HighContrast {
		t.Fatal("not remembered")
	}
	g2.resetSettings()
	if g2.reduced() || g2.uiScale() != 1 || g2.limit() != defaultLimit || colFg != normalFg {
		t.Fatal("reset did not restore the defaults")
	}
	// toggling off goes back to "follow the system" (nil), not a stored false
	g.toggleReduce()
	if g.prefs.ReduceMotion != nil {
		t.Fatal("reduce motion off should be unset")
	}
}

func TestSettingsLimitFixedByFlagAndChoiceStepping(t *testing.T) {
	g, _ := testGameWithState(t)
	g.opt = options{max: 123, maxFixed: true}
	g.pickLimit(5000)
	if g.limit() != 123 || g.prefs.Limit != 0 {
		t.Fatalf("-max must win and the dialog must not change it: %d", g.limit())
	}
	if stepChoice(scaleChoices, 100, -1) != 100 || stepChoice(scaleChoices, 200, 1) != 200 || stepChoice(scaleChoices, 100, 1) != 125 {
		t.Fatal("stepping must stop at the ends")
	}
}

func TestSettingsDamagedFileIsSanitised(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "native-state.json")
	_ = os.WriteFile(cfg, []byte(`{"prefs":{"limit":3,"scale":77,"highContrast":true}}`), 0o600)
	old := statePath
	statePath = func() (string, error) { return cfg, nil }
	defer func() { statePath = old }()
	p := loadState().snapshot().Prefs
	if p.Limit != 0 || p.Scale != 0 || !p.HighContrast {
		t.Fatalf("%+v", p)
	}
	colFg, colMute = normalFg, normalMute
}
