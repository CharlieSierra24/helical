package main

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMakePlaylist(t *testing.T) {
	r := t.TempDir()
	writeF(t, filepath.Join(r, "Album/02 Two.mp3"), "x")
	writeF(t, filepath.Join(r, "Album/01 One.FLAC"), "x")
	writeF(t, filepath.Join(r, "Album/cover.jpg"), "x")
	_ = os.MkdirAll(filepath.Join(r, "Album/sub"), 0o755)
	src := []string{filepath.Join(r, "Album/02 Two.mp3"), filepath.Join(r, "Album/01 One.FLAC"), filepath.Join(r, "Album/cover.jpg"), filepath.Join(r, "Album/sub")}
	res, err := makePlaylist(context.Background(), filepath.Join(r, "Album"), src)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(res.Created[0]) != "Album.m3u" || res.Items != 2 || len(res.Skipped) != 1 {
		t.Fatalf("%+v", res)
	}
	b, _ := os.ReadFile(res.Created[0])
	want := "#EXTM3U\r\n#EXTINF:-1,02 Two\r\n02 Two.mp3\r\n#EXTINF:-1,01 One\r\n01 One.FLAC\r\n"
	if string(b) != want {
		t.Errorf("content %q", b)
	}
	res2, _ := makePlaylist(context.Background(), filepath.Join(r, "Album"), src)
	if filepath.Base(res2.Created[0]) == "Album.m3u" {
		t.Error("overwrote an existing playlist")
	}
	if _, err := makePlaylist(context.Background(), filepath.Join(r, "Album"), src[2:]); err == nil {
		t.Error("no music should be an error")
	}
	writeF(t, filepath.Join(r, "B/song.mp3"), "x")
	res3, _ := makePlaylist(context.Background(), r, []string{src[0], filepath.Join(r, "B/song.mp3")})
	if filepath.Base(res3.Created[0]) != "Playlist.m3u" {
		t.Errorf("mixed folders name: %v", res3.Created)
	}
}

func TestCopyFromArchive(t *testing.T) {
	r := t.TempDir()
	zp := filepath.Join(r, "pack.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	for n, d := range map[string]string{"top.txt": "T", "songs/a.mp3": "A", "songs/deep/b.mp3": "B"} {
		w, _ := zw.Create(n)
		w.Write([]byte(d))
	}
	zw.Close()
	f.Close()
	_ = os.MkdirAll(filepath.Join(r, "out"), 0o755)
	res, err := copyInto(context.Background(), filepath.Join(r, "out"), []string{filepath.Join(zp, "top.txt"), filepath.Join(zp, "songs")})
	if err != nil || len(res.Skipped) != 0 {
		t.Fatalf("%v %+v", err, res)
	}
	for p, want := range map[string]string{"top.txt": "T", "songs/a.mp3": "A", "songs/deep/b.mp3": "B"} {
		if b, _ := os.ReadFile(filepath.Join(r, "out", p)); string(b) != want {
			t.Errorf("%s = %q", p, b)
		}
	}
	// the playlist can list files that are inside an archive
	pr, err := makePlaylist(context.Background(), filepath.Join(r, "out"), []string{filepath.Join(zp, "songs/a.mp3")})
	if err != nil || !strings.Contains(string(mustRead(t, pr.Created[0])), "\r\na.mp3\r\n") {
		t.Errorf("playlist from archive: %v", err)
	}
}

func mustRead(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseM3U(t *testing.T) {
	r := t.TempDir()
	writeF(t, filepath.Join(r, "a.mp3"), "x")
	writeF(t, filepath.Join(r, "sub/b.mp3"), "x")
	pl := "\xef\xbb\xbf#EXTM3U\r\n#EXTINF:-1,Alpha\r\na.mp3\r\nsub\\b.mp3\r\n#EXTINF:12,Gone\r\nnope.mp3\r\nhttp://x.example/s.mp3\r\n"
	writeF(t, filepath.Join(r, "list.m3u"), pl)
	in, err := parseM3U(filepath.Join(r, "list.m3u"))
	if err != nil || len(in.Tracks) != 4 {
		t.Fatalf("%v %+v", err, in)
	}
	if in.Tracks[0].Title != "Alpha" || in.Tracks[1].Title != "b" || in.Tracks[1].Missing {
		t.Errorf("tracks %+v", in.Tracks)
	}
	if !in.Tracks[2].Missing || in.Tracks[3].Missing || in.Missing != 1 {
		t.Errorf("missing %+v", in)
	}
	// Latin-1 playlist
	writeF(t, filepath.Join(r, "old.m3u"), "caf\xe9.mp3\n")
	in, _ = parseM3U(filepath.Join(r, "old.m3u"))
	if len(in.Tracks) != 1 || in.Tracks[0].File != "café.mp3" {
		t.Errorf("latin1 %+v", in)
	}
}

func TestPlaylistNamedWithDate(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "a.mp3")
	if err := os.WriteFile(song, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := makePlaylistNamed(context.Background(), dir, []string{song}, "MyMix", true)
	if err != nil || len(res.Created) != 1 {
		t.Fatalf("makePlaylistNamed: %v", err)
	}
	if want := "MyMix_" + dateStamp(time.Now()) + ".m3u"; filepath.Base(res.Created[0]) != want {
		t.Fatalf("got %q want %q", filepath.Base(res.Created[0]), want)
	}
	res2, err := makePlaylistNamed(context.Background(), dir, []string{song}, "MyMix", true)
	if err != nil || !strings.Contains(filepath.Base(res2.Created[0]), "(copy)") {
		t.Fatalf("an existing playlist must not be replaced: %v %v", err, res2)
	}
	if _, err := makePlaylistNamed(context.Background(), dir, []string{song}, "a/b", false); err == nil {
		t.Fatal("a path in the playlist name must be refused")
	}
}
