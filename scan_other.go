//go:build !windows

package main

import (
	"io/fs"
	"syscall"
)

func scanOS(dir string) (*dirNode, error) { return scanGeneric(dir) }

// idOf returns (device, inode) for files with more than one link; single-link files get ID 0.
func idOf(fi fs.FileInfo) (vol, id uint64) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0
	}
	vol = uint64(st.Dev)
	if uint64(st.Nlink) > 1 {
		id = uint64(st.Ino)
	}
	return vol, id
}
