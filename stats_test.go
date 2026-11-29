package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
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
			t.Errorf("%s: files = %+v, want size 1234 mod %d", name, n.files, mt.UnixMilli())
		}
		if len(n.subdirs) != 1 || n.subdirs[0] != uni {
			t.Errorf("%s: subdirs = %q, want %q", name, n.subdirs, uni)
		}
	}
}

func TestTotalsAndIndex(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a"), 100)
	write(t, filepath.Join(dir, "sub", "b"), 200)
	write(t, filepath.Join(dir, "sub", "deep", "c"), 300)
	ix := newIndex()
	p := &progress{}
	if err := ix.load(context.Background(), dir, p); err != nil {
		t.Fatal(err)
	}
	if p.files.Load() != 3 || p.bytes.Load() != 600 || p.dirs.Load() != 2 {
		t.Errorf("progress = %d files %d bytes %d dirs", p.files.Load(), p.bytes.Load(), p.dirs.Load())
	}
	st := ix.total(dir)
	if st.Bytes != 600 || st.Apparent != 600 || st.Files != 3 || st.Dirs != 2 || st.Newest == 0 {
		t.Errorf("total = %+v", st)
	}
	if len(ix.m) != 3 {
		t.Errorf("index has %d folders, want 3", len(ix.m))
	}
	// siblings may add up to more than the parent only through hard links; here they match.
	if sub := ix.total(filepath.Join(dir, "sub")); sub.Bytes != 500 {
		t.Errorf("sub = %+v", sub)
	}
	// expiry: after the TTL the folder is scanned again
	old := ix.m[dir]
	ix.now = func() time.Time { return time.Now().Add(indexTTL + time.Second) }
	if ix.node(dir) == old {
		t.Error("expired node was served from cache")
	}
	// cap: too many records and nothing expired -> reset
	ix2 := newIndex()
	saved := maxFileRecs
	maxFileRecs = 2
	defer func() { maxFileRecs = saved }()
	ix2.put("x", &dirNode{at: time.Now(), files: make([]fileRec, 3)})
	if len(ix2.m) != 0 || ix2.recs != 0 {
		t.Errorf("index not reset: %d folders, %d recs", len(ix2.m), ix2.recs)
	}
}

func TestEmptyFolderNewestZero(t *testing.T) {
	ix := newIndex()
	st := ix.total(t.TempDir())
	if st.Newest != 0 || st.Files != 0 || st.Bytes != 0 {
		t.Errorf("empty folder stats = %+v", st)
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
	if err := ix.load(context.Background(), dir, nil); err != nil {
		t.Fatal(err)
	}
	st := ix.total(dir)
	if st.Apparent != 3050 || st.Bytes != 1050 || st.Files != 2 {
		t.Errorf("whole tree = %+v, want apparent 3050 bytes 1050 files 2", st)
	}
	// each subfolder is unique on its own, so siblings add up to more than the parent
	one, two := ix.total(filepath.Join(dir, "one")), ix.total(filepath.Join(dir, "two"))
	if one.Bytes != 1000 || one.Apparent != 2000 || two.Bytes != 1050 || two.Apparent != 1050 {
		t.Errorf("one = %+v two = %+v", one, two)
	}
	if one.Bytes+two.Bytes <= st.Bytes {
		t.Error("siblings should add up to more than the parent")
	}
}

func TestLoadCancelled(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "sub", "a"), 10)
	ix := newIndex()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ix.load(ctx, dir, nil); err == nil {
		t.Error("load on a cancelled context returned nil")
	}
	if len(ix.m) != 0 {
		t.Errorf("cancelled load indexed %d folders", len(ix.m))
	}
}

func testServer(t *testing.T, start string) (*server, *httptest.Server) {
	t.Helper()
	s, err := newServer(config{Start: start})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	t.Cleanup(ts.Close)
	var port int
	fmt.Sscanf(ts.Listener.Addr().String()[strings.LastIndex(ts.Listener.Addr().String(), ":")+1:], "%d", &port)
	s.setPort(port)
	return s, ts
}

func get(t *testing.T, url, token, host string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("X-HELICAL-Token", token)
	}
	if host != "" {
		req.Host = host
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestStatsStream(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a", "x"), 10)
	write(t, filepath.Join(dir, "a", "inner", "y"), 20)
	write(t, filepath.Join(dir, "b", "z"), 30)
	write(t, filepath.Join(dir, "top"), 5)
	s, ts := testServer(t, dir)
	resp := get(t, ts.URL+"/api/stats?path="+dir, s.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	finals := map[string]dirStats{}
	sawDone := false
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		if m["done"] == true {
			sawDone = true
			continue
		}
		if sawDone {
			t.Fatal("record after done")
		}
		var st dirStats
		_ = json.Unmarshal(sc.Bytes(), &st)
		if !st.Partial {
			finals[st.Path] = st
		}
	}
	if !sawDone {
		t.Fatal("no done record")
	}
	want := map[string]int64{filepath.Join(dir, "a"): 30, filepath.Join(dir, "b"): 30, dir: 65}
	for p, b := range want {
		if finals[p].Bytes != b {
			t.Errorf("%s: bytes %d, want %d (%+v)", p, finals[p].Bytes, b, finals[p])
		}
	}
	if finals[dir].Files != 4 || finals[dir].Dirs != 3 {
		t.Errorf("own record = %+v", finals[dir])
	}
}

func TestSecurity(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "f.txt"), 1)
	s, ts := testServer(t, dir)
	if r := get(t, ts.URL+"/api/list?path="+dir, "", ""); r.StatusCode != 403 {
		t.Errorf("no token: %d", r.StatusCode)
	}
	if r := get(t, ts.URL+"/api/list?path="+dir, "wrong", ""); r.StatusCode != 403 {
		t.Errorf("wrong token: %d", r.StatusCode)
	}
	if r := get(t, ts.URL+"/api/list?path="+dir, s.token, "evil.example.com"); r.StatusCode != 403 {
		t.Errorf("foreign host: %d", r.StatusCode)
	}
	r := get(t, ts.URL+"/api/list?path="+dir, s.token, "")
	if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
		r.Header.Get("Cache-Control") != "no-store" || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("list: %d, headers %v", r.StatusCode, r.Header)
	}
	if r := get(t, ts.URL+"/api/list?path=relative", s.token, ""); r.StatusCode != 400 {
		t.Errorf("relative path: %d", r.StatusCode)
	}
	if r := get(t, ts.URL+"/api/list?path="+filepath.Join(dir, "nope"), s.token, ""); r.StatusCode != 404 {
		t.Errorf("missing path: %d", r.StatusCode)
	}
	// a blocked extension is refused before anything is launched
	bad := filepath.Join(dir, "x.exe")
	write(t, bad, 1)
	body, _ := json.Marshal(map[string]any{"path": bad})
	req, _ := http.NewRequest("POST", ts.URL+"/api/open", strings.NewReader(string(body)))
	req.Header.Set("X-HELICAL-Token", s.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 409 {
		t.Errorf("open .exe: %v %v", resp, err)
	}
	req, _ = http.NewRequest("POST", ts.URL+"/api/open", strings.NewReader(string(body)))
	req.Header.Set("X-HELICAL-Token", s.token)
	req.Header.Set("Content-Type", "text/plain")
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 415 {
		t.Errorf("wrong content type: %d", resp.StatusCode)
	}
	// index page: token injected, no inline script
	pg := get(t, ts.URL+"/", "", "")
	b := make([]byte, 8192)
	n, _ := pg.Body.Read(b)
	if !strings.Contains(string(b[:n]), s.token) {
		t.Error("token not injected into index page")
	}
}

func TestQuitEndpoint(t *testing.T) {
	s, ts := testServer(t, t.TempDir())
	quit := make(chan struct{}, 1)
	s.quit = func() { quit <- struct{}{} }
	if r := get(t, ts.URL+"/api/quit", s.token, ""); r.StatusCode != 405 {
		t.Errorf("GET quit: %d", r.StatusCode)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/quit", nil)
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Errorf("quit without token: %d", resp.StatusCode)
	}
	req, _ = http.NewRequest("POST", ts.URL+"/api/quit", nil)
	req.Header.Set("X-HELICAL-Token", s.token)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 200 {
		t.Fatalf("quit: %v %v", resp, err)
	}
	select {
	case <-quit:
	case <-time.After(2 * time.Second):
		t.Error("quit was not called")
	}
}

// A fake "chromium" on PATH records its arguments, proving the standalone-window command line.
func TestLaunchWindowArgs(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses a shell-script stand-in for the browser")
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "args.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + log + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "chromium"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	cmd, cleanup, err := launchWindow("http://127.0.0.1:1234/", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	cleanup()
	got, _ := os.ReadFile(log)
	for _, want := range []string{"--app=http://127.0.0.1:1234/", "--user-data-dir=", "--no-first-run"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("args missing %q:\n%s", want, got)
		}
	}
	// no browser at all: an error, so the caller falls back to the default browser
	t.Setenv("PATH", t.TempDir())
	if _, _, err := launchWindow("http://127.0.0.1:1234/", nil); err == nil {
		t.Error("expected an error when no browser is installed")
	}
}

func postJSON(t *testing.T, url, token, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(body))
	req.Header.Set("X-HELICAL-Token", token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestRememberWindowAndFolder(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "cfg", "state.json")
	old := statePath
	statePath = func() (string, error) { return cfg, nil }
	defer func() { statePath = old }()

	st := loadState()
	s, err := newServer(config{Start: t.TempDir(), State: st})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	s.setPort(ts.Listener.Addr().(*net.TCPAddr).Port)

	dir := t.TempDir()
	if r := postJSON(t, ts.URL+"/api/window", s.token, `{"x":120,"y":80,"w":1000,"h":700,"max":false}`); r.StatusCode != 200 {
		t.Fatalf("window: %d", r.StatusCode)
	}
	if r := postJSON(t, ts.URL+"/api/last", s.token, fmt.Sprintf(`{"path":%q,"focus":%q}`, dir, filepath.Join(dir, "f.txt"))); r.StatusCode != 200 {
		t.Fatalf("last: %d", r.StatusCode)
	}
	// bad input is rejected and changes nothing
	for _, body := range []string{`{"x":0,"y":0,"w":10,"h":10}`, `{"x":99999,"y":0,"w":800,"h":600}`, `nope`} {
		if r := postJSON(t, ts.URL+"/api/window", s.token, body); r.StatusCode != 400 {
			t.Errorf("window %s: %d", body, r.StatusCode)
		}
	}
	if r := postJSON(t, ts.URL+"/api/last", s.token, `{"path":"relative"}`); r.StatusCode != 400 {
		t.Errorf("relative path: %d", r.StatusCode)
	}
	if r := postJSON(t, ts.URL+"/api/window", "", `{"x":1,"y":1,"w":800,"h":600}`); r.StatusCode != 403 {
		t.Errorf("no token: %d", r.StatusCode)
	}
	// maximizing keeps the previous bounds and only sets the flag
	postJSON(t, ts.URL+"/api/window", s.token, `{"x":0,"y":0,"w":1920,"h":1080,"max":true}`)

	// a "new run" reads it back
	got := loadState().snapshot()
	if got.Window == nil || got.Window.X != 120 || got.Window.Y != 80 || got.Window.W != 1000 || got.Window.H != 700 || !got.Window.Max {
		t.Errorf("window = %+v", got.Window)
	}
	if got.Path != dir || got.Focus != filepath.Join(dir, "f.txt") {
		t.Errorf("last = %q / %q", got.Path, got.Focus)
	}
	if fi, err := os.Stat(cfg); err != nil || fi.Size() == 0 {
		t.Errorf("state file missing: %v", err)
	}
	// a corrupt file is ignored
	_ = os.WriteFile(cfg, []byte("{not json"), 0o600)
	if loadState().snapshot().Window != nil {
		t.Error("corrupt state should be ignored")
	}
}

func TestLaunchWindowRestoresBounds(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses a shell-script stand-in for the browser")
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "args.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + log + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "chromium"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, tc := range []struct {
		win  *winState
		want []string
		not  string
	}{
		{&winState{X: -300, Y: 40, W: 900, H: 640}, []string{"--window-position=-300,40", "--window-size=900,640"}, "--start-maximized"},
		{&winState{X: 10, Y: 10, W: 900, H: 640, Max: true}, []string{"--start-maximized", "--window-size=900,640"}, ""},
		{nil, []string{"--window-size=1280,820"}, "--window-position"},
	} {
		cmd, cleanup, err := launchWindow("http://127.0.0.1:1/", tc.win)
		if err != nil {
			t.Fatal(err)
		}
		_ = cmd.Wait()
		cleanup()
		got, _ := os.ReadFile(log)
		for _, w := range tc.want {
			if !strings.Contains(string(got), w) {
				t.Errorf("%+v: missing %q in\n%s", tc.win, w, got)
			}
		}
		if tc.not != "" && strings.Contains(string(got), tc.not) {
			t.Errorf("%+v: unexpected %q", tc.win, tc.not)
		}
	}
}
