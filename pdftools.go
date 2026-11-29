package main

import (
	"bytes"
	"context"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Optional poppler tools. They are run as separate programs, never linked, and only when installed.
func havePDFText() bool { _, err := exec.LookPath("pdftotext"); return err == nil }

const maxPDFText = 3_000_000

// pdfText extracts the text layer of a PDF. abs must be an absolute path.
func pdfText(abs string) (string, bool, error) {
	if !filepath.IsAbs(abs) {
		return "", false, exec.ErrNotFound
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pdftotext", "-layout", "-q", "-enc", "UTF-8", abs, "-")
	var out bytes.Buffer
	cmd.Stdout = &limitW{b: &out, max: maxPDFText + 4}
	if err := cmd.Run(); err != nil && out.Len() == 0 {
		return "", false, err
	}
	s := out.Bytes()
	trunc := len(s) > maxPDFText
	if trunc {
		s = s[:maxPDFText]
		for len(s) > 0 && !utf8.Valid(s) {
			s = s[:len(s)-1]
		}
	}
	return strings.ReplaceAll(strings.ReplaceAll(string(s), "\f", "\n\n"), "\r\n", "\n"), trunc, nil
}

// limitW stops buffering once max bytes are held (and discards the rest) so a huge PDF cannot exhaust memory.
type limitW struct {
	b   *bytes.Buffer
	max int
}

func (l *limitW) Write(p []byte) (int, error) {
	if room := l.max - l.b.Len(); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		l.b.Write(p[:room])
	}
	return len(p), nil
}

func (s *server) handleCaps(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"pdftext": havePDFText(), "version": version, "splash": s.takeSplash()})
}

func (s *server) handlePDFText(w http.ResponseWriter, r *http.Request) {
	f, fi, p, ok := s.regularFile(w, r)
	if !ok {
		return
	}
	f.Close()
	if extOf(filepath.Base(p)) != "pdf" || !havePDFText() {
		writeErr(w, http.StatusUnsupportedMediaType, "unsupported", "text view is not available for this file")
		return
	}
	if fi.Size() > 200<<20 {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "this PDF is too large to read as text")
		return
	}
	txt, trunc, err := pdfText(p)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "unreadable", "the text of this PDF could not be read")
		return
	}
	if strings.TrimSpace(txt) == "" {
		writeErr(w, http.StatusUnprocessableEntity, "no_text", "this PDF has no text layer (it may be a scan)")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": txt, "truncated": trunc})
}
