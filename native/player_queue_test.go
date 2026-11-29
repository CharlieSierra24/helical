package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAudioOpenQueue(t *testing.T) {
	r := t.TempDir()
	for _, n := range []string{"a.mp3", "b.ogg", "c.flac"} {
		if err := os.WriteFile(filepath.Join(r, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pl := filepath.Join(r, "p.m3u")
	_ = os.WriteFile(pl, []byte("#EXTM3U\r\n#EXTINF:1,Alpha\r\na.mp3\r\ngone.mp3\r\nc.flac\r\nb.ogg\r\nhttp://h/s.mp3\r\n"), 0o644)
	a := &audioState{path: pl}
	if !a.openQueue() {
		t.Fatalf("openQueue failed: %q", a.err)
	}
	if len(a.queue) != 2 || a.queue[0].title != "Alpha" || a.queue[1].ext != "ogg" {
		t.Fatalf("%+v", a.queue)
	}
	if a.note == "" || !a.isList() || !canPlayExt("m3u") || !isAudio(&entry{Ext: "m3u8"}) {
		t.Fatalf("note %q", a.note)
	}
	b := &audioState{path: filepath.Join(r, "none.m3u")}
	_ = os.WriteFile(b.path, []byte("gone.mp3\r\n"), 0o644)
	if b.openQueue() || b.err == "" {
		t.Fatal("an unplayable playlist should say so")
	}
}
