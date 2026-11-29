package main

import (
	"archive/zip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkZip(t *testing.T, name string, parts map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, c := range parts {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(c))
	}
	zw.Close()
	f.Close()
	return p
}

func plain(blocks []block) string {
	var sb strings.Builder
	for _, b := range blocks {
		for _, r := range b.Runs {
			sb.WriteString(r.t())
		}
		sb.WriteString(b.Text + "|")
	}
	return sb.String()
}

func (r run) t() string { return r.T }

func TestMarkdown(t *testing.T) {
	d := newBuilder()
	parseMarkdown("# Hi\n\n**b** [ok](https://x.io) [bad](javascript:alert(1))\n\n- a\n- b\n", d)
	res := d.result("x.md", "md")
	if res.Blocks[0].K != "h" || res.Blocks[0].L != 1 {
		t.Fatalf("heading: %+v", res.Blocks[0])
	}
	for _, r := range res.Blocks[1].Runs {
		if strings.HasPrefix(r.Href, "javascript") {
			t.Fatal("unsafe link kept")
		}
	}
	if len(res.Blocks) != 4 || res.Blocks[2].K != "li" {
		t.Fatalf("blocks: %+v", res.Blocks)
	}
}

func TestDocx(t *testing.T) {
	doc := `<?xml version="1.0"?><w:document xmlns:w="w"><w:body>
<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Title</w:t></w:r></w:p>
<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>bold</w:t></w:r><w:r><w:t xml:space="preserve"> plain</w:t></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>c1</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
</w:body></w:document>`
	p := mkZip(t, "a.docx", map[string]string{"word/document.xml": doc})
	d := newBuilder()
	if err := parseDocx(p, d); err != nil {
		t.Fatal(err)
	}
	res := d.result("a.docx", "docx")
	if res.Blocks[0].K != "h" || !res.Blocks[1].Runs[0].B || res.Blocks[2].K != "table" {
		t.Fatalf("%+v", res.Blocks)
	}
}

func TestOdt(t *testing.T) {
	c := `<?xml version="1.0"?><office:document-content xmlns:office="o" xmlns:text="t"><office:body><office:text>
<text:h text:outline-level="2">Head</text:h><text:p>one<text:s text:c="2"/>two</text:p></office:text></office:body></office:document-content>`
	p := mkZip(t, "a.odt", map[string]string{"content.xml": c})
	d := newBuilder()
	if err := parseOdt(p, d); err != nil {
		t.Fatal(err)
	}
	res := d.result("a.odt", "odt")
	if res.Blocks[0].L != 2 || plain(res.Blocks[1:]) != "one  two|" {
		t.Fatalf("%+v", res.Blocks)
	}
}

func TestRTF(t *testing.T) {
	d := newBuilder()
	parseRTF([]byte("{\\rtf1\\ansi{\\fonttbl{\\f0 Arial;}}\\pard Hello \\b bold\\b0  caf\\'e9 \\u8364?\\par Second\\par}"), d)
	res := d.result("a.rtf", "rtf")
	got := plain(res.Blocks)
	if !strings.Contains(got, "Hello ") || !strings.Contains(got, "café €") || !strings.Contains(got, "Second") || strings.Contains(got, "Arial") {
		t.Fatalf("got %q", got)
	}
}

func TestZipBombRejected(t *testing.T) {
	p := mkZip(t, "b.docx", map[string]string{"word/document.xml": strings.Repeat("a", maxPartBytes+10)})
	if err := parseDocx(p, newBuilder()); err == nil {
		t.Fatal("expected error for oversized part")
	}
}

func TestNotAZip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.docx")
	_ = os.WriteFile(p, []byte("nope"), 0o600)
	if err := parseDocx(p, newBuilder()); err == nil {
		t.Fatal("expected error")
	}
}

func TestFileTokenRules(t *testing.T) {
	s, err := newServer(config{Start: t.TempDir(), State: &stateStore{}})
	if err != nil {
		t.Skip("cannot build server:", err)
	}
	s.hostOK = map[string]bool{"127.0.0.1:1": true}
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(f, []byte("hello"), 0o600)
	h := s.routes()
	host := ""
	for k := range s.hostOK {
		host = k
		break
	}
	get := func(path, tok string, hdr bool) int {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = host
		if hdr {
			r.Header.Set("X-HELICAL-Token", tok)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	q := url.QueryEscape(f)
	if c := get("/api/doc?path="+q+"&t="+s.token, s.token, false); c != http.StatusForbidden {
		t.Fatalf("query token must not work for /api/doc, got %d", c)
	}
	if c := get("/api/doc?path="+q, s.token, true); c != 200 {
		t.Fatalf("header token on /api/doc: %d", c)
	}
	img := filepath.Join(dir, "a.png")
	_ = os.WriteFile(img, []byte("x"), 0o600)
	if c := get("/api/file?path="+url.QueryEscape(img)+"&t="+s.token, "", false); c != 200 {
		t.Fatalf("query token on /api/file: %d", c)
	}
	if c := get("/api/file?path="+url.QueryEscape(img)+"&t=bad", "", false); c != http.StatusForbidden {
		t.Fatalf("bad token: %d", c)
	}
	var v map[string]any
	r := httptest.NewRequest("GET", "/api/doc?path="+q, nil)
	r.Host = host
	r.Header.Set("X-HELICAL-Token", s.token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if v["kind"] != "txt" {
		t.Fatalf("%v", v)
	}
}
