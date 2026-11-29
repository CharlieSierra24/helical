package main

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeF(t *testing.T, p, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestMoveInto(t *testing.T) {
	r := t.TempDir()
	writeF(t, filepath.Join(r, "src/a.txt"), "A")
	writeF(t, filepath.Join(r, "src/dir/b.txt"), "B")
	writeF(t, filepath.Join(r, "dst/a.txt"), "existing")
	res, err := moveInto(context.Background(), filepath.Join(r, "dst"), []string{
		filepath.Join(r, "src/a.txt"), filepath.Join(r, "src/dir"), filepath.Join(r, "dst/a.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(r, "src/a.txt")) || exists(filepath.Join(r, "src/dir")) {
		t.Error("originals should be gone")
	}
	if b, _ := os.ReadFile(filepath.Join(r, "dst/a.txt")); string(b) != "existing" {
		t.Error("existing file was overwritten")
	}
	if b, _ := os.ReadFile(filepath.Join(r, "dst/a (copy).txt")); string(b) != "A" {
		t.Error("moved file should be renamed, not overwrite")
	}
	if b, _ := os.ReadFile(filepath.Join(r, "dst/dir/b.txt")); string(b) != "B" {
		t.Error("folder not moved with contents")
	}
	if res.Moved != 2 || len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0], "already in this folder") {
		t.Errorf("result %+v", res)
	}
	// a folder cannot go into itself
	res, _ = moveInto(context.Background(), filepath.Join(r, "dst/dir"), []string{filepath.Join(r, "dst")})
	if res.Moved != 0 || !exists(filepath.Join(r, "dst/dir/b.txt")) || len(res.Skipped) != 1 {
		t.Errorf("into itself: %+v", res)
	}
}

func TestZipInto(t *testing.T) {
	r := t.TempDir()
	writeF(t, filepath.Join(r, "w/one.txt"), "111")
	writeF(t, filepath.Join(r, "w/sub/two.txt"), "2222")
	writeF(t, filepath.Join(r, "other/one.txt"), "same name")
	_ = os.Symlink(filepath.Join(r, "w/one.txt"), filepath.Join(r, "w/sub/link"))
	src := []string{filepath.Join(r, "w/one.txt"), filepath.Join(r, "w/sub"), filepath.Join(r, "other/one.txt")}
	res, err := zipInto(context.Background(), filepath.Join(r, "w"), src, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 1 || filepath.Base(res.Created[0]) != "w.zip" {
		t.Fatalf("created %v", res.Created)
	}
	zr, err := zip.OpenReader(res.Created[0])
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string]bool{}
	for _, f := range zr.File {
		got[f.Name] = true
	}
	for _, w := range []string{"one.txt", "sub/", "sub/two.txt", "one.txt (2)"} {
		if !got[w] {
			t.Errorf("missing %q in %v", w, got)
		}
	}
	if got["sub/link"] || len(res.Skipped) != 1 {
		t.Errorf("link should be skipped and reported: %v", res.Skipped)
	}
	if !exists(filepath.Join(r, "w/one.txt")) || exists(filepath.Join(r, "w/w.zip.part")) {
		t.Error("send to zip must keep originals and leave no .part")
	}
	// never overwrite a zip that exists
	res2, _ := zipInto(context.Background(), filepath.Join(r, "w"), src[:1], false)
	if filepath.Base(res2.Created[0]) != "one.zip" {
		t.Errorf("single file zip name: %v", res2.Created)
	}
	res3, _ := zipInto(context.Background(), filepath.Join(r, "w"), src[:1], false)
	if filepath.Base(res3.Created[0]) == "one.zip" {
		t.Error("existing zip overwritten")
	}
}

func TestMoveToZip(t *testing.T) {
	r := t.TempDir()
	writeF(t, filepath.Join(r, "a.txt"), "A")
	writeF(t, filepath.Join(r, "d/b.txt"), "B")
	_ = os.Symlink(filepath.Join(r, "a.txt"), filepath.Join(r, "d/ln"))
	writeF(t, filepath.Join(r, "keep/c.txt"), "C")
	res, err := zipInto(context.Background(), r, []string{filepath.Join(r, "a.txt"), filepath.Join(r, "d"), filepath.Join(r, "keep")}, true)
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(r, "a.txt")) || exists(filepath.Join(r, "keep")) {
		t.Error("fully zipped originals should be removed")
	}
	if !exists(filepath.Join(r, "d/b.txt")) {
		t.Error("a folder with a skipped link must be kept")
	}
	if res.Moved != 2 {
		t.Errorf("moved %d", res.Moved)
	}
	// cancelled: nothing created, nothing removed
	writeF(t, filepath.Join(r, "x.txt"), "X")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := zipInto(ctx, r, []string{filepath.Join(r, "x.txt")}, true); err == nil || !exists(filepath.Join(r, "x.txt")) {
		t.Error("cancel must keep the original")
	}
	ents, _ := os.ReadDir(r)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Error("leftover .part")
		}
	}
	// a source that contains the zip is not removed
	writeF(t, filepath.Join(r, "in/f.txt"), "F")
	res, err = zipInto(context.Background(), filepath.Join(r, "in"), []string{filepath.Join(r, "in")}, true)
	if err != nil || !exists(filepath.Join(r, "in/f.txt")) || len(res.Created) != 1 || !exists(res.Created[0]) {
		t.Errorf("zip inside its own source: %v %+v", err, res)
	}
}
