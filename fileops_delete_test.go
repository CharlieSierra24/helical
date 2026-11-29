package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDeleteItems(t *testing.T) {
	r := t.TempDir()
	writeF(t, filepath.Join(r, "a.txt"), "aaaa")
	writeF(t, filepath.Join(r, "dir/x.txt"), "xx")
	writeF(t, filepath.Join(r, "dir/sub/y.txt"), "yyy")
	writeF(t, filepath.Join(r, "keep/k.txt"), "k")
	pv := previewDelete(context.Background(), []string{filepath.Join(r, "a.txt"), filepath.Join(r, "dir")})
	if pv.Files != 3 || pv.Dirs != 2 || pv.Bytes != 9 {
		t.Fatalf("preview %+v", pv)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(r, "keep"), filepath.Join(r, "link")); err != nil {
			t.Fatal(err)
		}
	}
	paths := []string{filepath.Join(r, "a.txt"), filepath.Join(r, "dir"), filepath.Join(r, "missing")}
	if runtime.GOOS != "windows" {
		paths = append(paths, filepath.Join(r, "link"))
	}
	res, err := deleteItems(context.Background(), paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"a.txt", "dir"} {
		if _, e := os.Lstat(filepath.Join(r, gone)); e == nil {
			t.Errorf("%s still there", gone)
		}
	}
	if runtime.GOOS != "windows" {
		if _, e := os.Lstat(filepath.Join(r, "link")); e == nil {
			t.Error("the link should be gone")
		}
		if _, e := os.Stat(filepath.Join(r, "keep/k.txt")); e != nil {
			t.Error("deleting a link must not touch what it points to")
		}
	}
	if len(res.Skipped) != 1 || res.Items < 2 {
		t.Errorf("%+v", res)
	}
}

func TestDeleteRefuses(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	writeF(t, filepath.Join(home, "f.txt"), "x")
	root := string(filepath.Separator)
	if runtime.GOOS == "windows" {
		root = filepath.VolumeName(home) + `\`
	}
	for _, p := range []string{root, home, "relative/path"} {
		if deleteRefusal(p) == "" {
			t.Errorf("%q should be refused", p)
		}
	}
	if _, err := deleteItems(context.Background(), []string{home}); err == nil {
		t.Error("deleting the home folder must fail")
	}
	if _, e := os.Stat(filepath.Join(home, "f.txt")); e != nil {
		t.Error("home folder was touched")
	}
}

func TestDeleteEndpointNeedsConfirm(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "gone.txt"), "G")
	s, ts := testServer(t, d)
	post := func(path, body string) int {
		req, _ := http.NewRequest("POST", ts.URL+path, strings.NewReader(body))
		req.Header.Set("X-HELICAL-Token", s.token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	b := `{"paths":[` + strconv.Quote(filepath.Join(d, "gone.txt")) + `]`
	if c := post("/api/delete", b+`}`); c != 400 {
		t.Fatalf("no confirm: %d", c)
	}
	if _, e := os.Stat(filepath.Join(d, "gone.txt")); e != nil {
		t.Fatal("deleted without confirm")
	}
	if c := post("/api/delete", b+`,"confirm":true}`); c != 200 {
		t.Fatalf("confirmed: %d", c)
	}
	if _, e := os.Stat(filepath.Join(d, "gone.txt")); e == nil {
		t.Fatal("still there after a confirmed delete")
	}
}
