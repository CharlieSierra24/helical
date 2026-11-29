package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFlatList(t *testing.T) {
	r := t.TempDir()
	mk := func(rel, data string) {
		p := filepath.Join(r, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("top.txt", "1")
	mk("a/one.txt", "22")
	mk("a/deep/two.txt", "333")
	mk("b/zip.zip", "x")
	mk(".hid/secret.txt", "s")
	mk("a/.dot", "d")
	_ = os.Symlink(filepath.Join(r, "a"), filepath.Join(r, "linkdir")) // must not be followed or listed
	es, skipped, trunc, err := flatList(context.Background(), r, false, 100)
	if err != nil || trunc || skipped != 0 {
		t.Fatalf("err=%v trunc=%v skipped=%d", err, trunc, skipped)
	}
	var got []string
	for _, e := range es {
		if e.Dir {
			t.Errorf("folders must not be listed: %v", e.Name)
		}
		got = append(got, filepath.Join(e.Rel, e.Name))
	}
	want := []string{"top.txt", filepath.Join("a", "one.txt"), filepath.Join("a", "deep", "two.txt"), filepath.Join("b", "zip.zip")}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	m := map[string]bool{}
	for _, g := range got {
		m[g] = true
	}
	for _, w := range want {
		if !m[w] {
			t.Errorf("missing %s in %v", w, got)
		}
	}
	if es[0].Rel != "" || es[0].Name != "top.txt" {
		t.Errorf("top-level files come first: %+v", es[0])
	}
	all, _, _, _ := flatList(context.Background(), r, true, 100)
	if len(all) != len(want)+2 { // plus the hidden folder's file and a/.dot
		t.Errorf("with hidden: %d entries", len(all))
	}
	few, _, trunc, _ := flatList(context.Background(), r, false, 2)
	if len(few) != 2 || !trunc {
		t.Errorf("limit: %d trunc=%v", len(few), trunc)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := flatList(ctx, r, false, 100); err == nil {
		t.Error("a cancelled walk should stop")
	}
}

func TestFlatListProgress(t *testing.T) {
	r := t.TempDir()
	for i := 0; i < 40; i++ {
		d := filepath.Join(r, "d", string(rune('a'+i%4)))
		_ = os.MkdirAll(d, 0o755)
		if err := os.WriteFile(filepath.Join(d, "f"+string(rune('A'+i%26))+string(rune('a'+i/26))+".txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var n atomic.Int64
	es, _, trunc, err := flatList(withProgress(context.Background(), &n), r, false, 100)
	if err != nil || trunc || len(es) != 40 {
		t.Fatalf("err=%v trunc=%v got=%d", err, trunc, len(es))
	}
	if n.Load() != 40 {
		t.Fatalf("progress counted %d files, want 40", n.Load())
	}
	// without a counter the walk is unchanged
	if es2, _, _, _ := flatList(context.Background(), r, false, 100); len(es2) != 40 {
		t.Fatalf("no-counter walk returned %d", len(es2))
	}
}

// A folder that is itself a link (like a Music folder pointing at another disk) must flatten to its contents, with
// paths under the name the person opened.
func TestFlatListRootIsLink(t *testing.T) {
	real := t.TempDir()
	if err := os.MkdirAll(filepath.Join(real, "Artist", "Album"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"x.mp3", filepath.Join("Artist", "Album", "t1.mp3")} {
		if err := os.WriteFile(filepath.Join(real, f), []byte("d"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(t.TempDir(), "Music")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("cannot make a symbolic link here:", err)
	}
	es, _, _, err := flatList(context.Background(), link, false, 100)
	if err != nil || len(es) != 2 {
		t.Fatalf("want 2 files through the link, got %d (err %v)", len(es), err)
	}
	for _, e := range es {
		if !strings.HasPrefix(e.Path, link+string(filepath.Separator)) {
			t.Fatalf("path %q should be under the link %q", e.Path, link)
		}
	}
}
