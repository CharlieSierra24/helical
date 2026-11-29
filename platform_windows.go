//go:build windows

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var (
	shell32            = syscall.NewLazyDLL("shell32.dll")
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procShellExecuteW  = shell32.NewProc("ShellExecuteW")
	procGetLogicalDrvs = kernel32.NewProc("GetLogicalDrives")
)

const swShowNormal = 1

// shellExecute calls ShellExecuteW directly (no cmd.exe, no shell parsing).
func shellExecute(verb, file, params string) error {
	v, err := syscall.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	f, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var p *uint16
	if params != "" {
		if p, err = syscall.UTF16PtrFromString(params); err != nil {
			return err
		}
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(p)), 0, swShowNormal)
	if r <= 32 { // values <= 32 are error codes
		return fmt.Errorf("ShellExecute failed (code %d)", r)
	}
	return nil
}

func shellOpen(target string) error { return shellExecute("open", target, "") }

func revealPath(p string) error {
	return shellExecute("open", "explorer.exe", `/select,"`+p+`"`)
}

const (
	attrHidden = 0x2
	attrSystem = 0x4
)

func isHidden(name string, fi os.FileInfo) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return d.FileAttributes&(attrHidden|attrSystem) != 0
	}
	return false
}

var (
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procFreeConsole           = kernel32.NewProc("FreeConsole")
)

// detachConsoleIfOwned hides the console window when the program was started by double-clicking
// (we are then the only process attached to it). Started from cmd/PowerShell, the console is kept.
func detachConsoleIfOwned() {
	var pids [2]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), 2)
	if n == 1 {
		procFreeConsole.Call()
	}
}

// appBrowserCandidates lists Chromium-based browsers that support --app mode (Edge ships with Windows).
func appBrowserCandidates() []string {
	var out []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		out = append(out,
			base+`\Microsoft\Edge\Application\msedge.exe`,
			base+`\Google\Chrome\Application\chrome.exe`,
			base+`\BraveSoftware\Brave-Browser\Application\brave.exe`)
	}
	return out
}

// listDrives reads the drive bitmask only; it never touches the drives themselves.
func listDrives() []string {
	mask, _, _ := procGetLogicalDrvs.Call()
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) != 0 {
			out = append(out, string(rune('A'+i))+`:\`)
		}
	}
	return out
}
