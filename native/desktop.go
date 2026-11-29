package main

import (
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Linux desktops show a window's taskbar/dock icon from a .desktop launcher file rather than from the
// program. -install-desktop writes the icon and that launcher for the current user (no root needed);
// -uninstall-desktop removes them again.

const desktopID = "helical-browser-desktop-native"

// The window's X11 class (Kubuntu 26.04 and other Wayland-only desktops run this program through XWayland, and
// match the window to its launcher by this class). Ebitengine's default class is shared by every Ebitengine
// program, so this one is our own and equals the launcher's file name.
const wmClass = desktopID

func runDesktopInstall(remove, quiet bool) int {
	say := func(a ...any) {
		if !quiet {
			fmt.Println(a...)
		}
	}
	if runtime.GOOS != "linux" {
		say("The launcher/icon install is only needed on Linux.")
		return 0
	}
	if quiet && !remove { // the automatic start-up refresh: a launcher installed system-wide (the .deb) is used as it is
		for _, d := range []string{"/usr/share/applications", "/usr/local/share/applications"} {
			if _, err := os.Stat(filepath.Join(d, desktopID+".desktop")); err == nil {
				return 0
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot find your home folder:", err)
		return 1
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	apps := filepath.Join(data, "applications")
	deskFile := filepath.Join(apps, desktopID+".desktop")
	sizes := []int{48, 64, 128, 256}
	iconFile := func(n int) string {
		return filepath.Join(data, "icons", "hicolor", fmt.Sprintf("%dx%d", n, n), "apps", desktopID+".png")
	}
	refresh := func() {
		if p, err := exec.LookPath("update-desktop-database"); err == nil {
			_ = exec.Command(p, apps).Run()
		}
		if p, err := exec.LookPath("gtk-update-icon-cache"); err == nil {
			_ = exec.Command(p, "-q", "-t", "-f", filepath.Join(data, "icons", "hicolor")).Run()
		}
		// KDE Plasma keeps its own cache of launchers and icons
		for _, k := range []string{"kbuildsycoca6", "kbuildsycoca5"} {
			if p, err := exec.LookPath(k); err == nil {
				_ = exec.Command(p).Run()
				break
			}
		}
	}
	if remove {
		os.Remove(deskFile)
		for _, n := range sizes {
			os.Remove(iconFile(n))
		}
		refresh()
		say("Removed the launcher and icon.")
		return 0
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot find this program:", err)
		return 1
	}
	if err := os.MkdirAll(apps, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	for _, n := range sizes {
		p := iconFile(n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		f, err := os.Create(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		err = png.Encode(f, makeIcon(n))
		f.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	// the Exec value is quoted; these four characters need a backslash inside quotes
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`).Replace(exe)
	entry := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=" + appName + "\n" +
		"GenericName=File browser\n" +
		"Comment=Browse the current folder as a 3D helix\n" +
		"Exec=\"" + q + "\"\n" +
		"Icon=" + desktopID + "\n" +
		"Terminal=false\n" +
		"Categories=Utility;FileTools;\n" +
		"StartupWMClass=" + wmClass + "\n"
	if old, err := os.ReadFile(deskFile); err == nil && string(old) == entry && quiet {
		return 0 // already installed and up to date
	}
	for _, n := range sizes {
		p := iconFile(n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return 1
		}
	}
	if err := os.WriteFile(deskFile, []byte(entry), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	refresh()
	if quiet {
		return 0
	}
	fmt.Printf("Installed:\n  launcher  %s\n  icon      %s (and 3 other sizes)\n  program   %s\n\n", deskFile, iconFile(256), exe)
	fmt.Println("Start it from your applications menu, or pin it to the dock. If the dock still shows a")
	fmt.Println("blank icon, log out and back in once. If you move the program, run -install-desktop again.")
	return 0
}
