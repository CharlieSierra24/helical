package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// launchWindow opens url in a Chromium-based browser's "app mode": a standalone window with no
// tabs or address bar. It uses a throw-away profile so it never touches the user's own browser
// session and always starts its own process (which lets us notice when the window is closed).
// The returned cleanup removes the profile. If no suitable browser is installed it returns an error.
func launchWindow(url string, win *winState) (*exec.Cmd, func(), error) {
	bin := ""
	for _, c := range appBrowserCandidates() {
		if p, err := exec.LookPath(c); err == nil {
			bin = p
			break
		}
	}
	if bin == "" {
		return nil, nil, errors.New("no Chromium-based browser (Chrome, Edge, Chromium, Brave) found")
	}
	prof, err := os.MkdirTemp("", "helical-profile-*")
	if err != nil {
		return nil, nil, err
	}
	args := []string{"--app=" + url, "--user-data-dir=" + prof, "--no-first-run", "--no-default-browser-check"}
	if win != nil && win.valid() {
		// restore where the window was last time (on Wayland the position may be ignored by the compositor)
		args = append(args, fmt.Sprintf("--window-position=%d,%d", win.X, win.Y), fmt.Sprintf("--window-size=%d,%d", win.W, win.H))
		if win.Max {
			args = append(args, "--start-maximized")
		}
	} else {
		args = append(args, "--window-size=1280,820")
	}
	cmd := exec.Command(bin, args...)
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(prof)
		return nil, nil, err
	}
	return cmd, func() { _ = os.RemoveAll(prof) }, nil
}
