package main

import "testing"

func TestCtxMenuStepSkipsSeparators(t *testing.T) {
	m := &ctxMenu{items: []ctxItem{{label: "A"}, {sep: true}, {label: "B"}}, focus: -1}
	if i := m.step(-1, 1); i != 0 {
		t.Fatalf("first step = %d, want 0", i)
	}
	if i := m.step(0, 1); i != 2 {
		t.Fatalf("step over separator = %d, want 2", i)
	}
	if i := m.step(2, 1); i != 0 {
		t.Fatalf("wrap = %d, want 0", i)
	}
	if i := m.step(0, -1); i != 2 {
		t.Fatalf("wrap back = %d, want 2", i)
	}
}

func TestCtxItemsPasteAndRename(t *testing.T) {
	g := &Game{}
	e := &entry{Name: "x.txt", Path: "/tmp/x.txt"}
	var paste, rename *ctxItem
	rows := g.ctxItems(e)
	for i := range rows {
		switch rows[i].label {
		case "Paste":
			paste = &rows[i]
		case "Rename":
			rename = &rows[i]
		}
	}
	if paste == nil || !paste.off {
		t.Fatal("Paste should be listed and off with an empty clipboard")
	}
	if rename == nil || rename.off || rename.key != "F2" {
		t.Fatal("Rename should be on with F2 for one item")
	}
	g.flat = true
	for _, r := range g.ctxItems(e) {
		if r.label == "Rename" && !r.off {
			t.Fatal("Rename should be off in a flat list")
		}
	}
}
