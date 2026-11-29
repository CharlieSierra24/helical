//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func start(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// shellOpen opens a file or folder with the OS default handler.
func shellOpen(target string) error {
	if runtime.GOOS == "darwin" {
		return start(exec.Command("open", target))
	}
	return start(exec.Command("xdg-open", target))
}

// revealPath shows a file in the file manager (macOS selects it; Linux opens the parent folder).
func revealPath(p string) error {
	if runtime.GOOS == "darwin" {
		return start(exec.Command("open", "-R", p))
	}
	return start(exec.Command("xdg-open", filepath.Dir(p)))
}

func isHidden(name string, _ os.FileInfo) bool { return strings.HasPrefix(name, ".") }

func listDrives() []string { return nil }
