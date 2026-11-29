package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
)

type progKey struct{}

// withProgress lets a caller watch a flatten walk: the counter goes up by one for every file the walk looks at.
func withProgress(ctx context.Context, c *atomic.Int64) context.Context {
	return context.WithValue(ctx, progKey{}, c)
}

var errStopWalk = errors.New("stop")

// flatList lists every file below root, however deep, as one list (folders themselves are not listed). Symbolic links
// to folders are not followed, so loops cannot happen; archives are listed as plain files and are not opened. Each
// entry carries Rel, the folder it lives in relative to root. The walk stops after max entries and after ctx ends.
func flatList(ctx context.Context, root string, showHidden bool, max int) (es []entry, skipped int, trunc bool, err error) {
	es = []entry{}
	prog, _ := ctx.Value(progKey{}).(*atomic.Int64)
	// The folder itself may be a link (a Music folder pointing at another disk, say). WalkDir does not step through a link,
	// so walk the real folder and report every path under the name the person sees.
	shown := root
	if real, rerr := filepath.EvalSymlinks(root); rerr == nil && real != root {
		root = real
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if werr != nil {
			skipped++
			if d != nil && d.IsDir() && path != root {
				return fs.SkipDir
			}
			if path == root {
				return werr
			}
			return nil
		}
		if path == root {
			return nil
		}
		name := d.Name()
		li, ierr := d.Info()
		if d.IsDir() {
			if !showHidden && ierr == nil && isHidden(name, li) {
				return fs.SkipDir
			}
			return nil
		}
		if prog != nil {
			prog.Add(1)
		}
		if ierr != nil {
			skipped++
			return nil
		}
		hidden := isHidden(name, li)
		if !showHidden && hidden {
			return nil
		}
		e := entry{Name: name, Path: path, Hidden: hidden}
		if shown != root {
			if r, ok := strings.CutPrefix(path, root); ok {
				e.Path = filepath.Join(shown, r)
			}
		}
		info := li
		if li.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			e.Link = true
			if t, serr := os.Stat(path); serr == nil {
				info = t
			}
			if info.IsDir() {
				return nil // a link to a folder: not followed, not listed
			}
		}
		e.Size = info.Size()
		e.Ext = extOf(name)
		e.Mod = info.ModTime().UnixMilli()
		if rel, rerr := filepath.Rel(root, filepath.Dir(path)); rerr == nil && rel != "." {
			e.Rel = rel
		}
		es = append(es, e)
		if max > 0 && len(es) >= max {
			trunc = true
			return errStopWalk
		}
		return nil
	})
	if errors.Is(err, errStopWalk) {
		err = nil
	}
	sort.SliceStable(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if ra, rb := strings.ToLower(a.Rel), strings.ToLower(b.Rel); ra != rb {
			return ra < rb
		}
		if la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name); la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
	return es, skipped, trunc, err
}
