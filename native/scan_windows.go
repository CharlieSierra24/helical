//go:build windows

package main

import (
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var procGetFileInfoByHandleEx = kernel32.NewProc("GetFileInformationByHandleEx")

const (
	fileListDirectory       = 0x1
	fileReadAttributes      = 0x80
	fileFlagBackupSemantics = 0x02000000
	fileIdBothDirectoryInfo = 10

	attrDirectory = 0x10
	attrReparse   = 0x400

	tagSymlink    = 0xA000000C
	tagMountPoint = 0xA0000003

	errInvalidFunction  syscall.Errno = 1
	errNotSupported     syscall.Errno = 50
	errInvalidParameter syscall.Errno = 87
	errInvalidLevel     syscall.Errno = 124
	errNoMoreFiles      syscall.Errno = 18

	bufSize = 64 * 1024
)

// idOf: the generic scanner has no cheap file IDs on Windows; the fast scanner provides them.
func idOf(fs.FileInfo) (uint64, uint64) { return 0, 0 }

// extPath adds the \\?\ prefix for long paths.
func extPath(p string) string {
	if len(p) < 248 || strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}

func scanOS(dir string) (*dirNode, error) {
	n, err, fallback := scanFast(dir)
	if fallback {
		return scanGeneric(dir)
	}
	return n, err
}

// scanFast lists a folder with GetFileInformationByHandleEx(FileIdBothDirectoryInfo).
// fallback is true when the file system does not support that call.
func scanFast(dir string) (n *dirNode, err error, fallback bool) {
	n = &dirNode{}
	name, err := syscall.UTF16PtrFromString(extPath(dir))
	if err != nil {
		return n, err, false
	}
	h, err := syscall.CreateFile(name, fileListDirectory|fileReadAttributes,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, fileFlagBackupSemantics, 0)
	if err != nil {
		return n, err, false
	}
	defer syscall.CloseHandle(h)
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err == nil {
		n.vol = uint64(info.VolumeSerialNumber)
	}
	words := make([]uint64, bufSize/8) // 8-byte aligned
	buf := unsafe.Pointer(&words[0])
	first := true
	for {
		r, _, e := procGetFileInfoByHandleEx.Call(uintptr(h), fileIdBothDirectoryInfo, uintptr(buf), bufSize)
		if r == 0 {
			errno, _ := e.(syscall.Errno)
			if errno == errNoMoreFiles {
				return n, nil, false
			}
			if first && (errno == errInvalidParameter || errno == errInvalidFunction ||
				errno == errNotSupported || errno == errInvalidLevel) {
				return nil, nil, true
			}
			return n, e, false
		}
		first = false
		off := uintptr(0)
		for {
			p := unsafe.Add(buf, off)
			next := *(*uint32)(p)
			lastWrite := *(*int64)(unsafe.Add(p, 24))
			size := *(*int64)(unsafe.Add(p, 40))
			attrs := *(*uint32)(unsafe.Add(p, 56))
			nameLen := *(*uint32)(unsafe.Add(p, 60))
			tag := *(*uint32)(unsafe.Add(p, 64)) // EaSize holds the reparse tag for reparse points
			fileID := *(*uint64)(unsafe.Add(p, 96))
			nm := utf16.Decode(unsafe.Slice((*uint16)(unsafe.Add(p, 104)), nameLen/2))
			fname := string(nm)
			skip := fname == "." || fname == ".."
			// Only symlinks and mount points are skipped; OneDrive placeholders and dedup files count.
			if attrs&attrReparse != 0 && (tag == tagSymlink || tag == tagMountPoint) {
				skip = true
			}
			if !skip {
				if attrs&attrDirectory != 0 {
					n.subdirs = append(n.subdirs, filepath.Join(dir, fname))
				} else {
					id := fileID
					if id == ^uint64(0) {
						id = 0
					}
					n.files = append(n.files, fileRec{idx: id, size: size, mod: (lastWrite - 116444736000000000) / 10000})
				}
			}
			if next == 0 {
				break
			}
			off += uintptr(next)
		}
	}
}
