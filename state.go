package main

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// winState is the app window's outer bounds in CSS pixels, as the page reports them.
type winState struct {
	X   int  `json:"x"`
	Y   int  `json:"y"`
	W   int  `json:"w"`
	H   int  `json:"h"`
	Max bool `json:"max"`
}

func (w winState) valid() bool {
	return w.W >= 320 && w.W <= 16000 && w.H >= 240 && w.H <= 16000 &&
		w.X >= -16000 && w.X <= 16000 && w.Y >= -16000 && w.Y <= 16000
}

// savedState is what is remembered between runs: window placement and the last folder.
type savedState struct {
	Window *winState `json:"window,omitempty"`
	Path   string    `json:"path,omitempty"`   // last folder
	Focus  string    `json:"focus,omitempty"`  // item that was focused in it
	Splash string    `json:"splash,omitempty"` // the day (YYYY-MM-DD) the welcome card was last shown
}

// stateStore keeps savedState in a small JSON file in the user's config directory
// (Linux ~/.config, macOS ~/Library/Application Support, Windows %AppData%).
// An empty path keeps everything in memory only (used by tests).
type stateStore struct {
	mu   sync.Mutex
	path string
	cur  savedState
}

// statePath is a variable so tests can point it elsewhere.
var statePath = func() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "helical", "state.json"), nil
}

func loadState() *stateStore {
	st := &stateStore{}
	p, err := statePath()
	if err != nil {
		return st
	}
	st.path = p
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &st.cur)
	}
	if st.cur.Window != nil && !st.cur.Window.valid() {
		st.cur.Window = nil
	}
	if st.cur.Path != "" && !filepath.IsAbs(st.cur.Path) {
		st.cur.Path, st.cur.Focus = "", ""
	}
	return st
}

func (st *stateStore) snapshot() savedState {
	st.mu.Lock()
	defer st.mu.Unlock()
	c := st.cur
	if c.Window != nil {
		w := *c.Window
		c.Window = &w
	}
	return c
}

// save writes the file atomically (caller holds the lock). Failures are ignored: remembering is best effort.
func (st *stateStore) save() {
	if st.path == "" {
		return
	}
	b, err := json.MarshalIndent(st.cur, "", "  ")
	if err != nil || os.MkdirAll(filepath.Dir(st.path), 0o700) != nil {
		return
	}
	tmp := st.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) != nil {
		return
	}
	if os.Rename(tmp, st.path) != nil {
		_ = os.Remove(tmp)
	}
}

// setWindow records new window bounds. While the window is maximized the bounds from before
// maximizing are kept, so un-maximizing later restores a sensible size.
func (st *stateStore) setWindow(w winState) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if w.Max && st.cur.Window != nil {
		if st.cur.Window.Max {
			return
		}
		c := *st.cur.Window
		c.Max = true
		st.cur.Window = &c
	} else {
		if st.cur.Window != nil && *st.cur.Window == w {
			return
		}
		st.cur.Window = &w
	}
	st.save()
}

func (st *stateStore) setLast(path, focus string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cur.Path == path && st.cur.Focus == focus {
		return
	}
	st.cur.Path, st.cur.Focus = path, focus
	st.save()
}

// setSplash records the day the welcome card was shown, so it appears once a day.
func (st *stateStore) setSplash(day string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cur.Splash == day {
		return
	}
	st.cur.Splash = day
	st.save()
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method", "POST only")
		return false
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "content_type", "Content-Type must be application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "body too large")
		} else {
			writeErr(w, http.StatusBadRequest, "bad_json", "invalid JSON")
		}
		return false
	}
	return true
}

// POST /api/window {x,y,w,h,max}
func (s *server) handleWindow(w http.ResponseWriter, r *http.Request) {
	var req winState
	if !decodeJSON(w, r, &req) {
		return
	}
	if !req.valid() {
		writeErr(w, http.StatusBadRequest, "bad_window", "window bounds out of range")
		return
	}
	s.state.setWindow(req)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/last {path,focus}
func (s *server) handleLast(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path  string `json:"path"`
		Focus string `json:"focus"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err1 := cleanAbs(req.Path)
	f, err2 := cleanAbs(req.Focus)
	if err1 != nil || err2 != nil || p == "" || len(p) > 4096 || len(f) > 4096 {
		writeErr(w, http.StatusBadRequest, "bad_path", "absolute paths are required")
		return
	}
	s.state.setLast(p, f)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
