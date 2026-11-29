package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckAndFixM3U(t *testing.T) {
	r := t.TempDir()
	writeF(t, filepath.Join(r, "a.mp3"), "x")
	writeF(t, filepath.Join(r, "sub/B Song.mp3"), "x")
	writeF(t, filepath.Join(r, "c.mp3"), "x")
	// Latin-1 "é" (0xE9), CRLF/LF mix, no header, backslash, absolute-in-folder, moved file, gone file, repeat, orphan title
	pl := "#EXTINF:1,Caf\xe9\r\na.mp3\n" +
		"#EXTINF:2,Moved\r\nold\\B SONG.mp3\r\n" +
		"#EXTINF:3,Abs\r\n" + filepath.Join(r, "c.mp3") + "\r\n" +
		"gone.mp3\r\n" +
		"a.mp3\r\n" +
		"#EXTINF:9,Orphan\r\n"
	p := filepath.Join(r, "list.m3u")
	writeF(t, p, pl)
	rep, err := checkM3U(p)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, i := range rep.Issues {
		kinds[i.Kind] = i.Count
	}
	for _, k := range []string{"encoding", "header", "lineends", "orphan", "moved", "absolute", "missing", "duplicate"} {
		if kinds[k] == 0 {
			t.Errorf("no %q issue: %+v", k, rep.Issues)
		}
	}
	if rep.Tracks != 5 || rep.Missing != 1 || rep.Dups != 1 || !rep.CanFix || rep.Clean {
		t.Fatalf("%+v", rep)
	}
	res, err := fixM3U(p, m3uFixOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(res.Created) != "list (fixed).m3u" {
		t.Fatalf("name %s", res.Created)
	}
	if b, _ := os.ReadFile(p); string(b) != pl {
		t.Fatal("the original was changed")
	}
	b, _ := os.ReadFile(res.Created)
	got := string(b)
	for _, want := range []string{"#EXTM3U\r\n", "#EXTINF:1,Café\r\na.mp3\r\n", "sub/B Song.mp3\r\n", "#EXTINF:3,Abs\r\nc.mp3\r\n", "gone.mp3\r\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "Orphan") || strings.Contains(got, `\`) || strings.Contains(got, "\xe9") {
		t.Errorf("not repaired: %q", got)
	}
	if strings.Count(got, "a.mp3") != 2 {
		t.Errorf("repeat should stay without the option: %q", got)
	}
	// the repaired copy is clean apart from the missing file and the repeat; a second repair never overwrites
	res2, err := fixM3U(p, m3uFixOpts{RemoveMissing: true, RemoveDuplicates: true})
	if err != nil || filepath.Base(res2.Created) != "list (fixed 2).m3u" {
		t.Fatalf("%v %+v", err, res2)
	}
	b2, _ := os.ReadFile(res2.Created)
	if strings.Contains(string(b2), "gone.mp3") || strings.Count(string(b2), "a.mp3") != 1 || res2.Tracks != 3 {
		t.Errorf("options not applied: %q (%d)", b2, res2.Tracks)
	}
	// a clean playlist has nothing to fix
	good := filepath.Join(r, "good.m3u")
	writeF(t, good, "#EXTM3U\r\n#EXTINF:1,A\r\na.mp3\r\n")
	if rep, _ := checkM3U(good); !rep.Clean || rep.CanFix {
		t.Errorf("clean playlist reported %+v", rep)
	}
	if _, err := fixM3U(good, m3uFixOpts{}); err == nil {
		t.Error("fixing a clean playlist should say there is nothing to fix")
	}
}

func TestParseM3UResolvesPath(t *testing.T) {
	r := t.TempDir()
	writeF(t, filepath.Join(r, "x.mp3"), "x")
	writeF(t, filepath.Join(r, "p.m3u"), "x.mp3\r\nnope.mp3\r\nhttp://h/s\r\n")
	in, err := parseM3U(filepath.Join(r, "p.m3u"))
	if err != nil || len(in.Tracks) != 3 || in.Tracks[0].Path != filepath.Join(r, "x.mp3") || in.Tracks[1].Path != "" || in.Tracks[2].Path != "" {
		t.Fatalf("%v %+v", err, in)
	}
}
