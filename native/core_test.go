package main

// These tests exercise the non-graphical core. Importing Ebitengine initialises the windowing system,
// so on a headless Linux machine run them under a virtual display: xvfb-run go test ./...

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScannerUnicodeSizeMtime(t *testing.T) {
	dir := t.TempDir()
	uni := filepath.Join(dir, "résumé 日本語 📁")
	write(t, filepath.Join(dir, "файл ü.txt"), 1234)
	if err := os.Mkdir(uni, 0o755); err != nil {
		t.Fatal(err)
	}
	mt := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "файл ü.txt"), mt, mt); err != nil {
		t.Fatal(err)
	}
	for name, scan := range map[string]func(string) (*dirNode, error){"os": scanOS, "generic": scanGeneric} {
		n, err := scan(dir)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(n.files) != 1 || n.files[0].size != 1234 || n.files[0].mod != mt.UnixMilli() {
			t.Errorf("%s: files = %+v", name, n.files)
		}
		if len(n.subdirs) != 1 || n.subdirs[0] != uni {
			t.Errorf("%s: subdirs = %q", name, n.subdirs)
		}
	}
}

func TestTotalsIndexAndCancel(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a"), 100)
	write(t, filepath.Join(dir, "sub", "b"), 200)
	write(t, filepath.Join(dir, "sub", "deep", "c"), 300)
	ix := newIndex()
	if err := ix.load(context.Background(), dir, nil); err != nil {
		t.Fatal(err)
	}
	st := ix.total(dir)
	if st.Bytes != 600 || st.Apparent != 600 || st.Files != 3 || st.Dirs != 2 || st.Newest == 0 {
		t.Errorf("total = %+v", st)
	}
	if e := newIndex().total(t.TempDir()); e.Newest != 0 || e.Files != 0 {
		t.Errorf("empty folder = %+v", e)
	}
	ix2 := newIndex()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ix2.load(ctx, dir, nil); err == nil || len(ix2.m) != 0 {
		t.Errorf("cancelled load: err=%v folders=%d", err, len(ix2.m))
	}
	saved := maxFileRecs
	maxFileRecs = 2
	defer func() { maxFileRecs = saved }()
	ix3 := newIndex()
	ix3.put("x", &dirNode{at: time.Now(), files: make([]fileRec, 3)})
	if len(ix3.m) != 0 {
		t.Error("index over the cap was not reset")
	}
}

func TestHardLinks(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "one", "orig.bin")
	write(t, orig, 1000)
	write(t, filepath.Join(dir, "two", "keep.bin"), 50)
	if err := os.Link(orig, filepath.Join(dir, "one", "same-folder.bin")); err != nil {
		t.Skip("hard links not supported:", err)
	}
	if err := os.Link(orig, filepath.Join(dir, "two", "other-folder.bin")); err != nil {
		t.Skip("hard links not supported:", err)
	}
	ix := newIndex()
	_ = ix.load(context.Background(), dir, nil)
	all := ix.total(dir)
	if all.Apparent != 3050 || all.Bytes != 1050 || all.Files != 2 {
		t.Errorf("tree = %+v", all)
	}
	one, two := ix.total(filepath.Join(dir, "one")), ix.total(filepath.Join(dir, "two"))
	if one.Bytes != 1000 || one.Apparent != 2000 || two.Bytes != 1050 || one.Bytes+two.Bytes <= all.Bytes {
		t.Errorf("one = %+v two = %+v", one, two)
	}
}

func TestRunStats(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a", "x"), 10)
	write(t, filepath.Join(dir, "a", "inner", "y"), 20)
	write(t, filepath.Join(dir, "b", "z"), 30)
	write(t, filepath.Join(dir, "top"), 5)
	finals := map[string]dirStats{}
	runStats(context.Background(), newIndex(), dir, func(r dirStats) {
		if !r.Partial {
			finals[r.Path] = r
		}
	})
	want := map[string]int64{filepath.Join(dir, "a"): 30, filepath.Join(dir, "b"): 30, dir: 65}
	for p, b := range want {
		if finals[p].Bytes != b {
			t.Errorf("%s: bytes %d, want %d", p, finals[p].Bytes, b)
		}
	}
	if finals[dir].Files != 4 || finals[dir].Dirs != 3 {
		t.Errorf("own record = %+v", finals[dir])
	}
}

func TestListDir(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "b.txt"), 5)
	write(t, filepath.Join(dir, "A.pdf"), 7)
	write(t, filepath.Join(dir, ".hidden"), 1)
	write(t, filepath.Join(dir, "zdir", "inner"), 1)
	if err := os.Mkdir(filepath.Join(dir, "Adir"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := listDir(dir, false, 100)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range r.Entries {
		names = append(names, e.Name)
	}
	if got := strings.Join(names, ","); got != "Adir,zdir,A.pdf,b.txt" {
		t.Errorf("order/hidden = %s", got)
	}
	if r2, _ := listDir(dir, true, 100); len(r2.Entries) != 5 {
		t.Errorf("with hidden: %d entries", len(r2.Entries))
	}
	if r3, _ := listDir(dir, true, 2); len(r3.Entries) != 2 || !r3.Truncated {
		t.Errorf("truncation: %+v", r3.Truncated)
	}
	if r.Entries[2].Ext != "pdf" || r.Entries[2].Size != 7 || !r.HasParent || len(r.Crumbs) < 2 {
		t.Errorf("entry/parent/crumbs wrong: %+v", r.Entries[2])
	}
	if _, err := listDir(filepath.Join(dir, "nope"), false, 10); !os.IsNotExist(err) {
		t.Errorf("missing folder: %v", err)
	}
	if err := os.Symlink(filepath.Join(dir, "b.txt"), filepath.Join(dir, "lnk.txt")); err == nil {
		r4, _ := listDir(dir, false, 100)
		for _, e := range r4.Entries {
			if e.Name == "lnk.txt" && (!e.Link || e.Size != 5) {
				t.Errorf("symlink = %+v", e)
			}
		}
	}
}

func TestBlockedAndMissing(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "x.exe"), 1)
	write(t, filepath.Join(dir, "run.SH"), 1)
	for _, f := range []string{"x.exe", "run.SH"} {
		if err := openPath(filepath.Join(dir, f), false, false); err != errBlocked {
			t.Errorf("%s: %v, want errBlocked", f, err)
		}
	}
	if err := openPath(filepath.Join(dir, "gone.txt"), false, false); err == nil {
		t.Error("missing file should fail")
	}
	if err := openPath("relative.txt", false, false); err == nil {
		t.Error("relative path should fail")
	}
}

func TestStateRoundTrip(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "cfg", "native-state.json")
	old := statePath
	statePath = func() (string, error) { return cfg, nil }
	defer func() { statePath = old }()
	st := loadState()
	st.setWindow(winState{X: 120, Y: 80, W: 1000, H: 700})
	st.setLast("/tmp", "/tmp/f.txt")
	st.setWindow(winState{X: 0, Y: 0, W: 1920, H: 1080, Max: true}) // keeps the old bounds, sets the flag
	got := loadState().snapshot()
	if got.Window == nil || got.Window.X != 120 || got.Window.W != 1000 || !got.Window.Max || got.Path != "/tmp" || got.Focus != "/tmp/f.txt" {
		t.Errorf("state = %+v / %+v", got, got.Window)
	}
	_ = os.WriteFile(cfg, []byte("{broken"), 0o600)
	if loadState().snapshot().Window != nil {
		t.Error("corrupt state should be ignored")
	}
	if (winState{W: 10, H: 10}).valid() || !(winState{X: -300, Y: 5, W: 800, H: 600}).valid() {
		t.Error("winState.valid")
	}
}

func TestFormattingAndBands(t *testing.T) {
	for in, want := range map[int64]string{0: "0 B", 512: "512 B", 2048: "2.0 KB", 5 * 1024 * 1024: "5.0 MB", 130 << 30: "130 GB"} {
		if got := fmtBytes(in); got != want {
			t.Errorf("fmtBytes(%d) = %q, want %q", in, got, want)
		}
	}
	if fmtN(3456) != "3,456" || fmtN(1234567) != "1,234,567" || fmtN(12) != "12" {
		t.Error("fmtN")
	}
	if rel(time.Now().Add(-3*365*24*time.Hour).UnixMilli()) != "3 years ago" {
		t.Error("rel years")
	}
	if bandOf(sizeBands, 50*1024).Key != "s0" || bandOf(sizeBands, 5*mb).Key != "s2" || bandOf(sizeBands, 500*mb).Key != "s4" {
		t.Error("size bands")
	}
	if bandOf(ageBands, 5).Key != "a0" || bandOf(ageBands, 400).Key != "a2" || bandOf(ageBands, 9000).Key != "a4" {
		t.Error("age bands")
	}
	if catOf(&entry{Ext: "docx"}) != "doc" || catOf(&entry{Ext: "xyz"}) != "other" || catOf(&entry{Dir: true}) != "folder" {
		t.Error("categories")
	}
	if s := iconScale(0); s != 0.75 {
		t.Errorf("iconScale(0) = %v", s)
	}
	if iconScale(1<<40) > 1.7 {
		t.Error("iconScale max")
	}
}
