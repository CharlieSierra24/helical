package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestHashFileKnownDigests(t *testing.T) {
	p := filepath.Join(t.TempDir(), "abc.txt")
	if err := os.WriteFile(p, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"md5":    "900150983cd24fb0d6963f7d28e17f72",
		"sha1":   "a9993e364706816aba3e25717850c26c9cd0d89d",
		"sha256": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"sha512": "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
	}
	for algo, w := range want {
		got, n, err := hashFile(context.Background(), p, algo)
		if err != nil || got != w || n != 3 {
			t.Errorf("%s: got %q n=%d err=%v, want %q", algo, got, n, err, w)
		}
	}
	if _, _, err := hashFile(context.Background(), p, "sha1024"); err == nil {
		t.Error("unknown algorithm should fail")
	}
	if _, _, err := hashFile(context.Background(), t.TempDir(), "md5"); err == nil {
		t.Error("a folder should fail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := hashFile(ctx, p, "md5"); err == nil {
		t.Error("cancelled context should stop the read")
	}
}
