package main

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	ehex "encoding/hex"
	"errors"
	"hash"
	"io"
	"os"
)

// Checksums for the File Details panel. Nothing here runs until the user asks for it: a file is read only when a
// checksum button is clicked. These are for checking that a copy or download is intact, not for security.
type hashAlgo struct{ Key, Label string }

var hashAlgos = []hashAlgo{{"md5", "MD5"}, {"sha1", "SHA-1"}, {"sha256", "SHA-256"}, {"sha512", "SHA-512"}}

func newHash(key string) hash.Hash {
	switch key {
	case "md5":
		return md5.New()
	case "sha1":
		return sha1.New()
	case "sha256":
		return sha256.New()
	case "sha512":
		return sha512.New()
	}
	return nil
}

// ctxReader stops a long read as soon as its context is cancelled (the file changed, the page went away).
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// hashFile returns the lowercase hex digest of a regular file (or an archive member, which is extracted first).
func hashFile(ctx context.Context, p, algo string) (string, int64, error) {
	h := newHash(algo)
	if h == nil {
		return "", 0, errors.New("unknown checksum type")
	}
	rp, err := realFile(p)
	if err != nil {
		return "", 0, err
	}
	f, err := os.Open(rp)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	if !fi.Mode().IsRegular() {
		return "", 0, errors.New("not a regular file")
	}
	n, err := io.CopyBuffer(h, ctxReader{ctx, f}, make([]byte, 1<<20))
	if err != nil {
		return "", 0, err
	}
	return ehex.EncodeToString(h.Sum(nil)), n, nil
}
