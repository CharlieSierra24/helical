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

// shellOpen opens a file, folder or URL with the OS default handler.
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

// appBrowserCandidates lists Chromium-based browsers that support --app mode.
func appBrowserCandidates() []string {
	if runtime.GOOS == "darwin" {
		var out []string
		for _, dir := range []string{"/Applications", filepath.Join(os.Getenv("HOME"), "Applications")} {
			for _, a := range [][2]string{{"Google Chrome", "Google Chrome"}, {"Microsoft Edge", "Microsoft Edge"},
				{"Brave Browser", "Brave Browser"}, {"Chromium", "Chromium"}, {"Vivaldi", "Vivaldi"}} {
				out = append(out, filepath.Join(dir, a[0]+".app", "Contents", "MacOS", a[1]))
			}
		}
		return out
	}
	return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge",
		"microsoft-edge-stable", "brave-browser", "vivaldi"}
}

// detachConsoleIfOwned is only needed on Windows.
func detachConsoleIfOwned() {}

// listDrives is only meaningful on Windows.
func listDrives() []string { return nil }
