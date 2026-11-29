package main

import (
	"archive/zip"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMakeDir(t *testing.T) {
	d := t.TempDir()
	p, err := makeDir(d, "  New one ")
	if err != nil || filepath.Base(p) != "New one" {
		t.Fatalf("%v %v", p, err)
	}
	if _, err := makeDir(d, "New one"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second create should fail: %v", err)
	}
	for _, bad := range []string{"", "  ", ".", "..", "a/b", "x\x00y", strings.Repeat("a", 300)} {
		if _, err := makeDir(d, bad); err == nil {
			t.Fatalf("%q should be refused", bad)
		}
	}
	if _, err := makeDir(filepath.Join(d, "nope"), "x"); err == nil {
		t.Fatal("missing parent should fail")
	}
}

func TestCopyTreeAndNeverOverwrite(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "src", "a.txt"), "A")
	put(t, filepath.Join(d, "src", "sub", "b.txt"), "B")
	put(t, filepath.Join(d, "dest", "a.txt"), "KEEP")
	os.MkdirAll(filepath.Join(d, "src", "empty"), 0o755)

	res, err := copyInto(context.Background(), filepath.Join(d, "dest"),
		[]string{filepath.Join(d, "src"), filepath.Join(d, "src", "a.txt"), filepath.Join(d, "src", "a.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 2 { // the duplicate source is ignored
		t.Fatalf("created %v", res.Created)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "dest", "a.txt")); string(b) != "KEEP" {
		t.Fatal("an existing file was overwritten")
	}
	if b, _ := os.ReadFile(filepath.Join(d, "dest", "a (copy).txt")); string(b) != "A" {
		t.Fatalf("expected a (copy).txt, got %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "dest", "src", "sub", "b.txt")); string(b) != "B" {
		t.Fatal("nested file missing")
	}
	if fi, err := os.Stat(filepath.Join(d, "dest", "src", "empty")); err != nil || !fi.IsDir() {
		t.Fatal("empty folder not copied")
	}
	// the same again: every name is now taken
	res, err = copyInto(context.Background(), filepath.Join(d, "dest"), []string{filepath.Join(d, "src")})
	if err != nil || res.Renamed != 1 || filepath.Base(res.Created[0]) != "src (copy)" {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestPasteIntoSelfRefused(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "f", "x.txt"), "x")
	res, err := copyInto(context.Background(), filepath.Join(d, "f"), []string{filepath.Join(d, "f")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 0 || len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0], "itself") {
		t.Fatalf("%+v", res)
	}
	os.MkdirAll(filepath.Join(d, "f", "inner"), 0o755)
	res, _ = copyInto(context.Background(), filepath.Join(d, "f", "inner"), []string{filepath.Join(d, "f")})
	if len(res.Created) != 0 {
		t.Fatalf("pasted a folder into its own subfolder: %+v", res)
	}
}

func TestSymlinkCopiedAsLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	d := t.TempDir()
	put(t, filepath.Join(d, "real", "big.txt"), "data")
	os.MkdirAll(filepath.Join(d, "src"), 0o755)
	if err := os.Symlink(filepath.Join(d, "real"), filepath.Join(d, "src", "loop")); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(d, "dest"), 0o755)
	if _, err := copyInto(context.Background(), filepath.Join(d, "dest"), []string{filepath.Join(d, "src")}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(filepath.Join(d, "dest", "src", "loop"))
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link was not preserved as a link: %v", err)
	}
}

func TestCopyFromArchiveAndNotIntoArchive(t *testing.T) {
	d := t.TempDir()
	zp := filepath.Join(d, "pack.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	fw, _ := zw.Create("docs/readme.txt")
	fw.Write([]byte("hello"))
	zw.Close()
	f.Close()
	os.MkdirAll(filepath.Join(d, "out"), 0o755)
	res, err := copyInto(context.Background(), filepath.Join(d, "out"), []string{filepath.Join(zp, "docs", "readme.txt")})
	if err != nil || len(res.Created) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "out", "readme.txt")); string(b) != "hello" {
		t.Fatalf("got %q", b)
	}
	if _, err := copyInto(context.Background(), filepath.Join(zp, "docs"), []string{filepath.Join(d, "out")}); err == nil {
		t.Fatal("pasting into an archive must be refused")
	}
	if _, err := makeDir(filepath.Join(zp, "docs"), "x"); err == nil {
		t.Fatal("making a folder inside an archive must be refused")
	}
}

func TestCancelledCopyLeavesNoPartialFile(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "a.txt"), strings.Repeat("x", 4<<20))
	os.MkdirAll(filepath.Join(d, "dest"), 0o755)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	copyInto(ctx, filepath.Join(d, "dest"), []string{filepath.Join(d, "a.txt")})
	if ents, _ := os.ReadDir(filepath.Join(d, "dest")); len(ents) != 0 {
		t.Fatalf("partial output left behind: %v", ents)
	}
}

func TestFileOpEndpointsNeedTokenAndJSON(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "a.txt"), "A")
	s, ts := testServer(t, d)
	post := func(path, token, ctype, body string) *http.Response {
		req, _ := http.NewRequest("POST", ts.URL+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("X-HELICAL-Token", token)
		}
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	mk := `{"parent":` + strconv.Quote(d) + `,"name":"made"}`
	if r := post("/api/mkdir", "", "application/json", mk); r.StatusCode != 403 {
		t.Fatalf("no token: %d", r.StatusCode)
	}
	if r := post("/api/mkdir", s.token, "text/plain", mk); r.StatusCode != 415 {
		t.Fatalf("wrong content type: %d", r.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(d, "made")); err == nil {
		t.Fatal("folder created without a valid request")
	}
	if r := post("/api/mkdir", s.token, "application/json", mk); r.StatusCode != 200 {
		t.Fatalf("mkdir: %d", r.StatusCode)
	}
	pb := `{"dest":` + strconv.Quote(filepath.Join(d, "made")) + `,"sources":[` + strconv.Quote(filepath.Join(d, "a.txt")) + `]}`
	if r := post("/api/paste", s.token, "application/json", pb); r.StatusCode != 200 {
		t.Fatalf("paste: %d", r.StatusCode)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "made", "a.txt")); string(b) != "A" {
		t.Fatal("pasted file missing")
	}
}

func TestNameDateAndExt(t *testing.T) {
	d := time.Date(2026, 12, 31, 23, 59, 0, 0, time.Local)
	for _, c := range []struct {
		stem, ext string
		date      bool
		want      string
	}{
		{"MyMix", "m3u", true, "MyMix_2026-12-31.m3u"},
		{"MyMix", "m3u", false, "MyMix.m3u"},
		{" notes ", "", true, "notes_2026-12-31"},
		{"Trip", "", false, "Trip"},
	} {
		if got := buildName(c.stem, c.ext, c.date, d); got != c.want {
			t.Errorf("buildName(%q,%q,%v) = %q, want %q", c.stem, c.ext, c.date, got, c.want)
		}
	}
	if d := dateStamp(time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)); d != "2026-01-05" {
		t.Errorf("date must be yyyy-MM-dd with zero padding, got %q", d)
	}
	for in, want := range map[string]string{".txt": "txt", " md ": "md", "": "", "c++": "c++"} {
		if got, err := cleanExt(in); err != nil || got != want {
			t.Errorf("cleanExt(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"a/b", "a b", "x.y", "toolongextension123", "é"} {
		if _, err := cleanExt(bad); err == nil {
			t.Errorf("cleanExt(%q) should fail", bad)
		}
	}
	for in, want := range map[string][2]string{"a.tar.gz": {"a.tar", "gz"}, ".bashrc": {".bashrc", ""}, "Makefile": {"Makefile", ""}, "x.": {"x.", ""}} {
		if s, e := splitExt(in); s != want[0] || e != want[1] {
			t.Errorf("splitExt(%q) = %q,%q want %v", in, s, e, want)
		}
	}
}

func TestMakeFileNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	p, err := makeFile(dir, "notes", ".txt", false)
	if err != nil || filepath.Base(p) != "notes.txt" {
		t.Fatalf("makeFile: %v %q", err, p)
	}
	if err := os.WriteFile(p, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := makeFile(dir, "notes", "txt", false); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second makeFile should refuse, got %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "keep me" {
		t.Fatal("existing file was changed")
	}
	if p2, err := makeFile(dir, "log", "txt", true); err != nil || !strings.HasSuffix(p2, "_"+dateStamp(time.Now())+".txt") {
		t.Fatalf("dated file: %v %q", err, p2)
	}
	if _, err := makeFile(dir, "../evil", "txt", false); err == nil {
		t.Fatal("a path in the name must be refused")
	}
	if _, err := makeFile(dir, "x", "a/b", false); err == nil {
		t.Fatal("a bad extension must be refused")
	}
	if _, err := makeFile(dir, "  ", "txt", false); err == nil {
		t.Fatal("an empty name must be refused")
	}
}

func TestRenameItem(t *testing.T) {
	dir := t.TempDir()
	w := func(n string) string { p := filepath.Join(dir, n); os.WriteFile(p, []byte(n), 0o644); return p }
	a, b := w("a.txt"), w("b.txt")
	if _, err := renameItem(a, "b.txt", false); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("rename onto an existing file must refuse, got %v", err)
	}
	if x, _ := os.ReadFile(b); string(x) != "b.txt" {
		t.Fatal("existing file was changed")
	}
	got, err := renameItem(a, "report.txt", true)
	if err != nil || filepath.Base(got) != "report_"+dateStamp(time.Now())+".txt" {
		t.Fatalf("dated rename: %v %q", err, got)
	}
	if _, err := os.Stat(a); err == nil {
		t.Fatal("the old name should be gone")
	}
	sub := filepath.Join(dir, "Pics")
	os.Mkdir(sub, 0o755)
	if got, err := renameItem(sub, "Pictures", true); err != nil || filepath.Base(got) != "Pictures_"+dateStamp(time.Now()) {
		t.Fatalf("folder rename: %v %q", err, got)
	}
	if _, err := renameItem(b, "sub/dir.txt", false); err == nil {
		t.Fatal("rename must not move into another folder")
	}
	if _, err := renameItem(b, "", false); err == nil {
		t.Fatal("empty name must be refused")
	}
	if p, err := renameItem(b, "b.txt", false); err != nil || p != b {
		t.Fatal("same name is a no-op")
	}
	if runtime.GOOS != "windows" { // a change of letter case only
		if p, err := renameItem(b, "B.txt", false); err != nil || filepath.Base(p) != "B.txt" {
			t.Fatalf("case change: %v %q", err, p)
		}
	}
}

func TestNewFileRenameEndpoints(t *testing.T) {
	d := t.TempDir()
	s, ts := testServer(t, d)
	post := func(path, body string) (int, string) {
		req, _ := http.NewRequest("POST", ts.URL+path, strings.NewReader(body))
		req.Header.Set("X-HELICAL-Token", s.token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b := make([]byte, 400)
		n, _ := resp.Body.Read(b)
		return resp.StatusCode, string(b[:n])
	}
	q := strconv.Quote
	if c, _ := post("/api/newfile", `{"parent":`+q(d)+`,"name":"notes","ext":".md","date":true}`); c != 200 {
		t.Fatalf("newfile: %d", c)
	}
	want := filepath.Join(d, "notes_"+dateStamp(time.Now())+".md")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("dated new file missing: %v", err)
	}
	if c, _ := post("/api/newfile", `{"parent":`+q(d)+`,"name":"notes","ext":"md","date":true}`); c != 400 {
		t.Fatalf("a second identical new file must be refused, got %d", c)
	}
	if c, _ := post("/api/mkdir", `{"parent":`+q(d)+`,"name":"Trip","date":true}`); c != 200 {
		t.Fatal("mkdir with date")
	}
	if fi, err := os.Stat(filepath.Join(d, "Trip_"+dateStamp(time.Now()))); err != nil || !fi.IsDir() {
		t.Fatal("dated folder missing")
	}
	if c, _ := post("/api/rename", `{"path":`+q(want)+`,"name":"journal.md","date":false}`); c != 200 {
		t.Fatalf("rename: %d", c)
	}
	if _, err := os.Stat(filepath.Join(d, "journal.md")); err != nil {
		t.Fatal("renamed file missing")
	}
	if c, _ := post("/api/rename", `{"path":`+q(filepath.Join(d, "journal.md"))+`,"name":"../escape.md"}`); c != 400 {
		t.Fatal("rename must not leave the folder")
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/rename", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Fatalf("rename without the token must be refused, got %d", resp.StatusCode)
	}
}
