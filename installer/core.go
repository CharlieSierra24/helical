// Command installer is a small per-user installer for Helical Browser Desktop (no administrator rights needed).
// build-installers.sh embeds the program (payload/app.exe) and its icon (payload/icon.ico) and builds one installer
// per variant and CPU. Run with /S for a silent install, /uninstall to remove, /desktop to add a Desktop shortcut,
// /D=PATH to choose the folder.
package main

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed all:payload
var payloadFS embed.FS

// payload is the embedded program; tests substitute their own.
var payload fs.FS = payloadFS

// Set at build time with -ldflags -X.
var (
	appName    = "Helical Browser Desktop"
	appVersion = "dev"
	exeName    = "helical.exe"
	appID      = "HelicalBrowserDesktop" // registry key (Apps & features) and Start Menu entry id
	dirName    = "Helical Browser Desktop"
	publisher  = "csTechnologies"
)

type dirs struct{ Programs, StartMenu, Desktop string }

type uninstallInfo struct {
	ID, Name, Version, Publisher, Location, Icon, Uninstall, QuietUninstall string
	SizeKB                                                                  int
}

// platform is everything that touches Windows itself; tests replace it.
type platform interface {
	Dirs() dirs
	Ask(title, text string) bool
	Tell(title, text string)
	Shortcut(lnk, target, workdir, icon string) error
	Register(u uninstallInfo) error
	Unregister(id string) error
	Launch(exe string) error
	RemoveLater(dir string) // delete the folder after this process has exited
}

type options struct {
	silent, uninstall, desktop bool
	dir                        string
}

func parseArgs(args []string) options {
	var o options
	for _, a := range args {
		l := strings.ToLower(a)
		switch {
		case l == "/s" || l == "-s" || l == "--silent" || l == "/silent":
			o.silent = true
		case l == "/uninstall" || l == "--uninstall":
			o.uninstall = true
		case l == "/desktop" || l == "--desktop":
			o.desktop = true
		case strings.HasPrefix(l, "/d="), strings.HasPrefix(l, "--dir="):
			o.dir = strings.Trim(a[strings.Index(a, "=")+1:], `"`)
		}
	}
	return o
}

func copyFile(dst string, r io.Reader) error {
	tmp := dst + ".new"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func targetDir(p platform, o options) string {
	if o.dir != "" {
		return filepath.Clean(o.dir)
	}
	return filepath.Join(p.Dirs().Programs, dirName)
}

func run(p platform, o options, self string) int {
	title := appName + " " + appVersion
	d := p.Dirs()
	target := targetDir(p, o)
	if o.uninstall {
		return uninstall(p, o, self, d, target, title)
	}
	if !strings.EqualFold(filepath.Base(target), dirName) && o.dir == "" {
		p.Tell(title, "Unexpected install folder: "+target)
		return 1
	}
	exeIn, err := payload.Open("payload/app.exe")
	if err != nil {
		p.Tell(title, "This installer has no program inside it. Please download it again.")
		return 1
	}
	defer exeIn.Close()
	if !o.silent {
		msg := "Install " + appName + " " + appVersion + " for your account?\n\nFolder:\n" + target + "\n\nNo administrator rights are needed. Your settings are not touched."
		if _, err := os.Stat(filepath.Join(target, exeName)); err == nil {
			msg = "Update " + appName + " to " + appVersion + "?\n\nFolder:\n" + target
		}
		if !p.Ask(title, msg) {
			return 2
		}
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		p.Tell(title, "Could not create the folder:\n"+err.Error())
		return 1
	}
	exePath := filepath.Join(target, exeName)
	if err := copyFile(exePath, exeIn); err != nil {
		p.Tell(title, "Could not write "+exeName+".\nIf "+appName+" is running, close it and try again.\n\n"+err.Error())
		return 1
	}
	icon := ""
	if ic, err := payload.Open("payload/icon.ico"); err == nil {
		icon = filepath.Join(target, "icon.ico")
		if copyFile(icon, ic) != nil {
			icon = ""
		}
		ic.Close()
	}
	setup := filepath.Join(target, "setup.exe") // the uninstaller is this same program
	if self != "" && !strings.EqualFold(filepath.Clean(self), filepath.Clean(setup)) {
		if sf, err := os.Open(self); err == nil {
			_ = copyFile(setup, sf)
			sf.Close()
		}
	}
	iconRef := exePath
	if icon != "" {
		iconRef = icon
	}
	if err := os.MkdirAll(d.StartMenu, 0o755); err == nil {
		if err := p.Shortcut(filepath.Join(d.StartMenu, appName+".lnk"), exePath, target, iconRef); err != nil && !o.silent {
			p.Tell(title, "The program was installed, but the Start Menu shortcut could not be made:\n"+err.Error())
		}
	}
	wantDesktop := o.desktop
	if !o.silent && !wantDesktop {
		wantDesktop = p.Ask(title, "Also put a shortcut on the Desktop?")
	}
	if wantDesktop && d.Desktop != "" {
		_ = p.Shortcut(filepath.Join(d.Desktop, appName+".lnk"), exePath, target, iconRef)
	}
	var size int64
	if fi, err := os.Stat(exePath); err == nil {
		size = fi.Size()
	}
	quiet := fmt.Sprintf(`"%s" /uninstall /S`, setup)
	if err := p.Register(uninstallInfo{ID: appID, Name: appName, Version: appVersion, Publisher: publisher, Location: target,
		Icon: iconRef, Uninstall: fmt.Sprintf(`"%s" /uninstall`, setup), QuietUninstall: quiet, SizeKB: int(size / 1024)}); err != nil && !o.silent {
		p.Tell(title, "Installed, but it could not be listed in Apps & features:\n"+err.Error())
	}
	if !o.silent && p.Ask(title, appName+" is installed.\n\nStart it now?") {
		_ = p.Launch(exePath)
	}
	return 0
}

func uninstall(p platform, o options, self string, d dirs, target, title string) int {
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		if !o.silent {
			p.Tell(title, appName+" is not installed in:\n"+target)
		}
		return 1
	}
	if !o.silent && !p.Ask(title, "Remove "+appName+" from your account?\n\nYour settings and remembered folders are kept.") {
		return 2
	}
	_ = os.Remove(filepath.Join(d.StartMenu, appName+".lnk"))
	if d.Desktop != "" {
		_ = os.Remove(filepath.Join(d.Desktop, appName+".lnk"))
	}
	_ = p.Unregister(appID)
	if err := os.Remove(filepath.Join(target, exeName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		if !o.silent {
			p.Tell(title, "Could not remove "+exeName+".\nClose "+appName+" and try again.\n\n"+err.Error())
		}
		return 1
	}
	_ = os.Remove(filepath.Join(target, "icon.ico"))
	setup := filepath.Join(target, "setup.exe")
	if self != "" && strings.EqualFold(filepath.Clean(self), filepath.Clean(setup)) {
		p.RemoveLater(target) // this running program is inside the folder
	} else {
		_ = os.Remove(setup)
		_ = os.Remove(target) // only succeeds when the folder is empty: files we did not make are never touched
	}
	if !o.silent {
		p.Tell(title, appName+" was removed.")
	}
	return 0
}
