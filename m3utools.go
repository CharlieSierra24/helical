package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Checking and repairing playlists (.m3u / .m3u8). The check only reads. The repair never touches the original: it
// writes a corrected copy next to it, named "<name> (fixed).m3u".

type m3uIssue struct {
	Kind    string   `json:"kind"`
	Level   string   `json:"level"` // "problem" (something a player may choke on) or "note" (worth knowing)
	Text    string   `json:"text"`
	Count   int      `json:"count"`
	Fixable bool     `json:"fixable"`           // the repair deals with it by itself
	Option  string   `json:"option,omitempty"`  // "missing" or "duplicate": only removed when you choose to
	Example []string `json:"example,omitempty"` // up to three of the entries concerned
}

type m3uReport struct {
	Tracks  int        `json:"tracks"`
	Issues  []m3uIssue `json:"issues"`
	Clean   bool       `json:"clean"`   // nothing to report at all
	CanFix  bool       `json:"canFix"`  // the repair would change something without removing anything
	Missing int        `json:"missing"` // entries whose file cannot be found even by searching the playlist's folder
	Dups    int        `json:"dups"`
	InArch  bool       `json:"inArchive,omitempty"`
}

type m3uFixOpts struct {
	RemoveMissing    bool `json:"removeMissing"`
	RemoveDuplicates bool `json:"removeDuplicates"`
}

type m3uFixResult struct {
	Created string   `json:"created"`
	Tracks  int      `json:"tracks"`
	Changes []string `json:"changes"`
}

type m3uRec struct {
	extinf string
	notes  []string
	entry  string
	// worked out by analyse
	web     bool
	found   string // the file on disk (absolute), "" when web or missing
	rewrite string // the entry as the repaired playlist will write it
	reloc   bool   // found by searching, not where the playlist said
	bslash  bool
	absIn   bool // an absolute path inside the playlist's folder, written back as a relative one
	absOut  bool
	notAud  bool
	dup     bool
	missing bool
}

type m3uDoc struct {
	recs                []m3uRec
	header, bom, latin1 bool
	mixed               bool
	orphans             int
	trailing            []string
	base                string
	inArch              bool
}

func readM3UDoc(p string) (*m3uDoc, error) {
	rp, err := realFile(p)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(rp)
	if err != nil {
		return nil, err
	}
	if len(raw) > m3uMaxBytes {
		return nil, errors.New("this playlist is larger than 4 MB, which is far more than a playlist needs")
	}
	d := &m3uDoc{base: filepath.Dir(rp)}
	_, _, d.inArch = splitVirtual(p)
	if d.inArch {
		d.base = ""
	}
	if bytes.HasPrefix(raw, []byte("\xef\xbb\xbf")) {
		d.bom = true
		raw = raw[3:]
	}
	text := string(raw)
	if !utf8.ValidString(text) {
		d.latin1 = true
		r := make([]rune, len(raw))
		for i, b := range raw {
			r[i] = rune(b)
		}
		text = string(r)
	}
	crlf := strings.Count(text, "\r\n")
	lf := strings.Count(text, "\n") - crlf
	cr := strings.Count(text, "\r") - crlf
	kinds := 0
	for _, n := range []int{crlf, lf, cr} {
		if n > 0 {
			kinds++
		}
	}
	d.mixed = kinds > 1
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var extinf string
	var notes []string
	first := true
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if first {
			first = false
			if strings.EqualFold(line, "#EXTM3U") || strings.HasPrefix(strings.ToUpper(line), "#EXTM3U ") {
				d.header = true
				continue
			}
		}
		switch {
		case strings.HasPrefix(line, "#EXTINF:"):
			if extinf != "" {
				d.orphans++
			}
			extinf = line
		case strings.HasPrefix(line, "#"):
			notes = append(notes, line)
		default:
			d.recs = append(d.recs, m3uRec{extinf: extinf, notes: notes, entry: line})
			extinf, notes = "", nil
		}
	}
	if extinf != "" {
		d.orphans++
	}
	d.trailing = notes
	return d, nil
}

// findIndex maps lower-case file names to the files of that name below dir (a few levels deep, capped): used to find
// files that have moved.
func findIndex(dir string) map[string][]string {
	idx := map[string][]string{}
	n := 0
	root := filepath.Clean(dir)
	_ = filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if de.IsDir() {
			if rel, e := filepath.Rel(root, p); e == nil && rel != "." && strings.Count(rel, string(filepath.Separator)) >= 3 {
				return filepath.SkipDir
			}
			return nil
		}
		if n++; n > 30000 {
			return filepath.SkipAll
		}
		k := strings.ToLower(de.Name())
		idx[k] = append(idx[k], p)
		return nil
	})
	return idx
}

func bareName(s string) string {
	s = strings.ReplaceAll(s, `\`, "/")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// pickMoved chooses among files of the right name the one whose folders match the end of the entry best; "" when
// nothing is clearly best.
func pickMoved(entry string, cands []string) string {
	if len(cands) == 1 {
		return cands[0]
	}
	want := strings.Split(strings.ToLower(strings.ReplaceAll(entry, `\`, "/")), "/")
	best, bestN, tie := "", -1, false
	for _, c := range cands {
		have := strings.Split(strings.ToLower(filepath.ToSlash(c)), "/")
		n := 0
		for i, j := len(want)-1, len(have)-1; i >= 0 && j >= 0 && want[i] == have[j]; i, j = i-1, j-1 {
			n++
		}
		switch {
		case n > bestN:
			best, bestN, tie = c, n, false
		case n == bestN:
			tie = true
		}
	}
	if tie || bestN < 1 {
		return ""
	}
	return best
}

func (d *m3uDoc) analyse() {
	var idx map[string][]string
	seen := map[string]bool{}
	for i := range d.recs {
		r := &d.recs[i]
		line := r.entry
		r.rewrite = line
		if strings.Contains(line, "://") && !strings.HasPrefix(strings.ToLower(line), "file://") {
			r.web = true
		} else if !d.inArch {
			q := line
			if len(q) > 7 && strings.EqualFold(q[:7], "file://") {
				q = q[7:]
			}
			abs := filepath.IsAbs(q) || strings.HasPrefix(q, "/")
			full := q
			if !abs {
				full = filepath.Join(d.base, q)
			}
			conv := filepath.FromSlash(strings.ReplaceAll(full, `\`, "/"))
			switch {
			case statOK(full):
				r.found = full
			case statOK(conv):
				r.found = conv
			}
			r.bslash = strings.Contains(line, `\`)
			if r.found == "" {
				if idx == nil {
					idx = findIndex(d.base)
				}
				if m := pickMoved(line, idx[strings.ToLower(bareName(line))]); m != "" {
					r.found, r.reloc = m, true
				} else {
					r.missing = true
				}
			}
			if r.found != "" {
				if rel, err := filepath.Rel(d.base, r.found); err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
					if abs || r.reloc || r.bslash {
						r.rewrite = filepath.ToSlash(rel)
					}
					r.absIn = abs && !r.reloc
				} else if abs {
					r.absOut = true
				}
			}
			if !r.web && !playlistExts[strings.ToLower(strings.TrimPrefix(filepath.Ext(bareName(line)), "."))] {
				r.notAud = true
			}
		}
		key := r.found
		if key == "" {
			key = line
		}
		if r.web {
			key = strings.ToLower(line)
		}
		if seen[key] && !r.missing {
			r.dup = true
		}
		seen[key] = true
	}
}

func addEx(ex []string, s string) []string {
	if len(ex) < 3 {
		ex = append(ex, s)
	}
	return ex
}

// checkM3U reads a playlist and says what is wrong with it. Nothing is changed.
func checkM3U(p string) (*m3uReport, error) {
	d, err := readM3UDoc(p)
	if err != nil {
		return nil, err
	}
	d.analyse()
	rep := &m3uReport{Tracks: len(d.recs), Issues: []m3uIssue{}, InArch: d.inArch}
	add := func(i m3uIssue) { rep.Issues = append(rep.Issues, i) }
	if len(d.recs) == 0 {
		add(m3uIssue{Kind: "empty", Level: "problem", Text: "The playlist has no tracks.", Count: 1})
	}
	if d.latin1 {
		add(m3uIssue{Kind: "encoding", Level: "problem", Text: "Not saved as UTF-8 (read as Latin-1): accented letters can show wrongly in some players.", Count: 1, Fixable: true})
	}
	if d.bom {
		add(m3uIssue{Kind: "bom", Level: "note", Text: "Starts with a byte-order mark, which some players show as stray characters.", Count: 1, Fixable: true})
	}
	hasInf := false
	for _, r := range d.recs {
		if r.extinf != "" {
			hasInf = true
		}
	}
	if !d.header && hasInf {
		add(m3uIssue{Kind: "header", Level: "problem", Text: "Has track titles (#EXTINF) but no #EXTM3U first line, so players may ignore them.", Count: 1, Fixable: true})
	}
	if d.mixed {
		add(m3uIssue{Kind: "lineends", Level: "note", Text: "Mixed line endings.", Count: 1, Fixable: true})
	}
	if d.orphans > 0 {
		add(m3uIssue{Kind: "orphan", Level: "problem", Text: "Track titles (#EXTINF) with no file after them.", Count: d.orphans, Fixable: true})
	}
	var bs, rel, absOut, notAud, web, miss, dups, moved m3uIssue
	bs = m3uIssue{Kind: "backslash", Level: "note", Text: "Paths written with backslashes, which only Windows reads.", Fixable: true}
	moved = m3uIssue{Kind: "moved", Level: "problem", Text: "Files that are not where the playlist says, but were found in this folder under the same name.", Fixable: true}
	rel = m3uIssue{Kind: "absolute", Level: "note", Text: "Full paths to files inside this folder: written as short paths, the playlist works wherever the folder is copied.", Fixable: true}
	absOut = m3uIssue{Kind: "absoluteOut", Level: "note", Text: "Full paths to files outside this folder: the playlist only works on this computer."}
	notAud = m3uIssue{Kind: "notaudio", Level: "note", Text: "Entries that do not look like music files."}
	web = m3uIssue{Kind: "web", Level: "note", Text: "Web addresses (streams), which are not checked."}
	miss = m3uIssue{Kind: "missing", Level: "problem", Text: "Files that cannot be found.", Option: "missing"}
	dups = m3uIssue{Kind: "duplicate", Level: "note", Text: "Tracks listed more than once.", Option: "duplicate"}
	for _, r := range d.recs {
		switch {
		case r.web:
			web.Count++
			web.Example = addEx(web.Example, r.entry)
		case r.missing:
			miss.Count++
			miss.Example = addEx(miss.Example, r.entry)
		case r.reloc:
			moved.Count++
			moved.Example = addEx(moved.Example, r.entry+"  →  "+r.rewrite)
		}
		if r.bslash && !r.missing {
			bs.Count++
			bs.Example = addEx(bs.Example, r.entry)
		}
		if r.absIn {
			rel.Count++
			rel.Example = addEx(rel.Example, r.entry)
		}
		if r.absOut {
			absOut.Count++
			absOut.Example = addEx(absOut.Example, r.entry)
		}
		if r.notAud {
			notAud.Count++
			notAud.Example = addEx(notAud.Example, r.entry)
		}
		if r.dup {
			dups.Count++
			dups.Example = addEx(dups.Example, r.entry)
		}
	}
	for _, i := range []m3uIssue{miss, moved, dups, bs, rel, absOut, notAud, web} {
		if i.Count > 0 {
			add(i)
		}
	}
	rep.Missing, rep.Dups = miss.Count, dups.Count
	for _, i := range rep.Issues {
		if i.Fixable {
			rep.CanFix = true
		}
	}
	if d.inArch {
		rep.CanFix = false
	}
	rep.Clean = len(rep.Issues) == 0
	return rep, nil
}

// fixM3U writes a corrected copy of the playlist next to it and leaves the original alone: UTF-8, a #EXTM3U first line,
// CRLF line ends, forward slashes, moved files found again, stray titles dropped, and, when asked, missing files and
// repeats removed.
func fixM3U(p string, o m3uFixOpts) (*m3uFixResult, error) {
	d, err := readM3UDoc(p)
	if err != nil {
		return nil, err
	}
	if d.inArch {
		return nil, errors.New("this playlist is inside an archive: copy it out first, then repair the copy")
	}
	d.analyse()
	var changes []string
	note := func(n int, s string) {
		if n > 0 {
			changes = append(changes, fmt.Sprintf(s, n))
		}
	}
	if d.latin1 {
		changes = append(changes, "converted to UTF-8")
	}
	if d.bom {
		changes = append(changes, "removed the byte-order mark")
	}
	if !d.header {
		changes = append(changes, "added the #EXTM3U first line")
	}
	if d.mixed {
		changes = append(changes, "made the line endings the same")
	}
	note(d.orphans, "dropped %d title line(s) that had no file")
	var b strings.Builder
	b.WriteString("#EXTM3U\r\n")
	kept, nBS, nReloc, nAbs, nMiss, nDup := 0, 0, 0, 0, 0, 0
	for _, r := range d.recs {
		if r.missing && o.RemoveMissing {
			nMiss++
			continue
		}
		if r.dup && o.RemoveDuplicates {
			nDup++
			continue
		}
		for _, n := range r.notes {
			b.WriteString(n + "\r\n")
		}
		if r.extinf != "" {
			b.WriteString(r.extinf + "\r\n")
		}
		out := r.rewrite
		if out != r.entry {
			switch {
			case r.reloc:
				nReloc++
			case r.absIn:
				nAbs++
			case r.bslash:
				nBS++
			}
		} else if !r.missing && strings.Contains(out, `\`) && !r.web {
			out = strings.ReplaceAll(out, `\`, "/")
			nBS++
		}
		b.WriteString(out + "\r\n")
		kept++
	}
	for _, n := range d.trailing {
		b.WriteString(n + "\r\n")
	}
	note(nReloc, "found %d moved file(s) again")
	note(nBS, "changed %d path(s) from backslashes to forward slashes")
	note(nAbs, "made %d full path(s) short")
	note(nMiss, "removed %d missing file(s)")
	note(nDup, "removed %d repeated track(s)")
	if len(changes) == 0 {
		return nil, errors.New("nothing to fix")
	}
	dir, name := filepath.Split(mustReal(p))
	stem, ext := splitExt(name)
	if ext == "" {
		ext = "m3u"
	}
	for n := 1; n < 1000; n++ {
		suffix := " (fixed)"
		if n > 1 {
			suffix = fmt.Sprintf(" (fixed %d)", n)
		}
		out := filepath.Join(dir, stem+suffix+"."+ext)
		f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		_, werr := f.WriteString(b.String())
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			os.Remove(out)
			return nil, werr
		}
		return &m3uFixResult{Created: out, Tracks: kept, Changes: changes}, nil
	}
	return nil, errors.New("could not find a free name for the repaired copy")
}

func mustReal(p string) string {
	if r, err := realFile(p); err == nil {
		return r
	}
	return p
}
