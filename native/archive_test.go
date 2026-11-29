package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, c := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(c))
	}
	zw.Close()
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeTar(t *testing.T, p string, gz bool, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	var tw *tar.Writer
	var gw *gzip.Writer
	if gz {
		gw = gzip.NewWriter(&buf)
		tw = tar.NewWriter(gw)
	} else {
		tw = tar.NewWriter(&buf)
	}
	for n, c := range files {
		tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(c)), Typeflag: tar.TypeReg, ModTime: time.Now()})
		tw.Write([]byte(c))
	}
	tw.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	tw.Close()
	if gw != nil {
		gw.Close()
	}
	os.WriteFile(p, buf.Bytes(), 0o644)
}

func names(es []entry) string {
	var s []string
	for _, e := range es {
		n := e.Name
		if e.Dir {
			n += "/"
		}
		s = append(s, n)
	}
	sortEntries(es)
	s = s[:0]
	for _, e := range es {
		n := e.Name
		if e.Dir {
			n += "/"
		}
		s = append(s, n)
	}
	return strings.Join(s, ",")
}

func TestArchiveZipListAndExtract(t *testing.T) {
	d := t.TempDir()
	z := filepath.Join(d, "a.zip")
	writeZip(t, z, map[string]string{"top.txt": "hello", "docs/readme.md": "# Hi", "docs/deep/x.log": "log", "..\\..\\evil.txt": "x", "../evil2.txt": "x", "win\\file.txt": "w"})
	arch, inner, ok := splitVirtual(filepath.Join(z, "docs", "deep"))
	if !ok || arch != z || inner != "docs/deep" {
		t.Fatalf("split: %v %q %q", ok, arch, inner)
	}
	if _, _, ok := splitVirtual(filepath.Join(d, "nothing")); ok {
		t.Fatal("plain path treated as archive")
	}
	es, skipped, _, err := archiveList(z, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(es); got != "docs/,win/,top.txt" {
		t.Fatalf("root = %s", got)
	}
	if skipped != 2 {
		t.Fatalf("skipped = %d, want 2 (the two traversal names)", skipped)
	}
	es, _, _, _ = archiveList(z, "docs", true)
	if got := names(es); got != "deep/,readme.md" {
		t.Fatalf("docs = %s", got)
	}
	p, err := realFile(filepath.Join(z, "docs", "readme.md"))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "# Hi" || !strings.HasSuffix(p, ".md") || strings.HasPrefix(p, d) {
		t.Fatalf("extracted %q = %q", p, b)
	}
	if p2, _ := realFile(filepath.Join(z, "docs", "readme.md")); p2 != p {
		t.Fatal("second extraction not served from the cache")
	}
	if _, err := realFile(filepath.Join(z, "docs")); err == nil {
		t.Fatal("a folder inside an archive must not extract")
	}
	if _, err := realFile(filepath.Join(z, "nope.txt")); err == nil {
		t.Fatal("missing member must fail")
	}
	if got, err := realFile(z); err != nil || got != z {
		t.Fatalf("archive itself = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(d, "evil.txt")); err == nil {
		t.Fatal("traversal member escaped")
	}
}

func TestArchiveTarVariants(t *testing.T) {
	d := t.TempDir()
	files := map[string]string{"a.txt": "AAA", "sub/b.txt": "BBB"}
	for _, n := range []string{"x.tar", "x.tar.gz", "x.tgz"} {
		p := filepath.Join(d, n)
		writeTar(t, p, n != "x.tar", files)
		es, skipped, _, err := archiveList(p, "", true)
		if err != nil || names(es) != "sub/,a.txt" || skipped != 1 {
			t.Fatalf("%s: %v %v %d", n, names(es), err, skipped)
		}
		fp, err := realFile(filepath.Join(p, "sub", "b.txt"))
		if err != nil {
			t.Fatal(n, err)
		}
		if b, _ := os.ReadFile(fp); string(b) != "BBB" {
			t.Fatalf("%s content %q", n, b)
		}
	}
}

func TestArchiveSingleGz(t *testing.T) {
	d := t.TempDir()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	gw.Write([]byte("zzz"))
	gw.Close()
	p := filepath.Join(d, "notes.txt.gz")
	os.WriteFile(p, buf.Bytes(), 0o644)
	es, _, _, err := archiveList(p, "", true)
	if err != nil || names(es) != "notes.txt" {
		t.Fatalf("%v %v", names(es), err)
	}
	fp, err := realFile(filepath.Join(p, "notes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(fp); string(b) != "zzz" {
		t.Fatalf("%q", b)
	}
}

func TestArchiveNotAnArchive(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "fake.zip")
	os.WriteFile(p, []byte("this is not a zip"), 0o644)
	if _, _, _, err := archiveList(p, "", true); err == nil {
		t.Fatal("expected an error for a damaged zip")
	}
}

func TestArchiveNamesAndKinds(t *testing.T) {
	for n, want := range map[string]bool{"a.zip": true, "A.TAR.GZ": true, "x.tgz": true, "b.tar.bz2": true, "c.gz": true, "d.docx": false, "e.xlsx": false, "zip": false} {
		if isArchiveName(n) != want {
			t.Errorf("%s: %v", n, !want)
		}
	}
}
