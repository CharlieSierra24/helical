//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

type winPlatform struct{}

func newPlatform() platform { return winPlatform{} }

var user32 = syscall.NewLazyDLL("user32.dll")
var procMessageBox = user32.NewProc("MessageBoxW")

func messageBox(title, text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	r, _, _ := procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags)
	return int(r)
}

func (winPlatform) Ask(title, text string) bool { return messageBox(title, text, 0x24) == 6 } // YESNO + question icon
func (winPlatform) Tell(title, text string)     { messageBox(title, text, 0x40) }             // OK + information icon

func hidden(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return c
}

func (winPlatform) Dirs() dirs {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		local = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
	}
	appdata := os.Getenv("APPDATA")
	if appdata == "" {
		appdata = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
	}
	d := dirs{
		Programs:  filepath.Join(local, "Programs"),
		StartMenu: filepath.Join(appdata, "Microsoft", "Windows", "Start Menu", "Programs"),
		Desktop:   filepath.Join(os.Getenv("USERPROFILE"), "Desktop"),
	}
	// folders can be redirected (OneDrive); ask Windows where the Desktop and Start Menu really are
	out, err := hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"[Environment]::GetFolderPath('Desktop'); [Environment]::GetFolderPath('Programs')")).Output()
	if err == nil {
		lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(string(out)), "\r", ""), "\n")
		if len(lines) >= 2 && filepath.IsAbs(lines[0]) && filepath.IsAbs(lines[1]) {
			d.Desktop, d.StartMenu = lines[0], lines[1]
		}
	}
	return d
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func (winPlatform) Shortcut(lnk, target, workdir, icon string) error {
	script := fmt.Sprintf("$s=(New-Object -ComObject WScript.Shell).CreateShortcut(%s);$s.TargetPath=%s;$s.WorkingDirectory=%s;$s.IconLocation=%s;$s.Save()",
		psQuote(lnk), psQuote(target), psQuote(workdir), psQuote(icon))
	out, err := hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func regAdd(key, name, typ, val string) error {
	out, err := hidden(exec.Command("reg.exe", "add", key, "/v", name, "/t", typ, "/d", val, "/f")).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (winPlatform) Register(u uninstallInfo) error {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\` + u.ID
	for _, kv := range [][3]string{
		{"DisplayName", "REG_SZ", u.Name}, {"DisplayVersion", "REG_SZ", u.Version}, {"Publisher", "REG_SZ", u.Publisher},
		{"InstallLocation", "REG_SZ", u.Location}, {"DisplayIcon", "REG_SZ", u.Icon},
		{"UninstallString", "REG_SZ", u.Uninstall}, {"QuietUninstallString", "REG_SZ", u.QuietUninstall},
		{"NoModify", "REG_DWORD", "1"}, {"NoRepair", "REG_DWORD", "1"}, {"EstimatedSize", "REG_DWORD", fmt.Sprint(u.SizeKB)},
	} {
		if err := regAdd(key, kv[0], kv[1], kv[2]); err != nil {
			return err
		}
	}
	return nil
}

func (winPlatform) Unregister(id string) error {
	return hidden(exec.Command("reg.exe", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\`+id, "/f")).Run()
}

func (winPlatform) Launch(exe string) error {
	return exec.Command("cmd.exe", "/c", "start", "", exe).Start()
}

// RemoveLater deletes the install folder once this process (which lives in it) has exited.
func (winPlatform) RemoveLater(dir string) {
	if !strings.EqualFold(filepath.Base(dir), dirName) && !strings.Contains(strings.ToLower(filepath.Base(dir)), "helical") {
		return // never delete a folder that is not clearly ours
	}
	_ = hidden(exec.Command("cmd.exe", "/c", "ping -n 3 127.0.0.1 >nul & rmdir /s /q \""+dir+"\"")).Start()
}

func main() {
	self, _ := os.Executable()
	os.Exit(run(newPlatform(), parseArgs(os.Args[1:]), self))
}
