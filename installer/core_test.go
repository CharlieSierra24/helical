package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

type fake struct {
	d        dirs
	answers  []bool
	told     []string
	shortcut []string
	reg      []uninstallInfo
	unreg    []string
	launched string
	later    string
}

func (f *fake) Dirs() dirs { return f.d }
func (f *fake) Ask(t, x string) bool {
	if len(f.answers) == 0 {
		return false
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	return a
}
func (f *fake) Tell(t, x string) { f.told = append(f.told, x) }
func (f *fake) Shortcut(lnk, target, w, icon string) error {
	f.shortcut = append(f.shortcut, lnk)
	return os.WriteFile(lnk, []byte(target), 0o644)
}
func (f *fake) Register(u uninstallInfo) error { f.reg = append(f.reg, u); return nil }
func (f *fake) Unregister(id string) error     { f.unreg = append(f.unreg, id); return nil }
func (f *fake) Launch(exe string) error        { f.launched = exe; return nil }
func (f *fake) RemoveLater(dir string)         { f.later = dir }

func newFake(t *testing.T) *fake {
	r := t.TempDir()
	return &fake{d: dirs{Programs: filepath.Join(r, "Programs"), StartMenu: filepath.Join(r, "Start"), Desktop: filepath.Join(r, "Desktop")}}
}

// The test binary has no embedded program, so these tests exercise the flow around it. A payload is only present
// in a built installer (build-installers.sh); the tests that need one create it through the embed placeholder check.
func TestNoPayloadIsReportedNotInstalled(t *testing.T) {
	f := newFake(t)
	if _, err := payload.Open("payload/app.exe"); err == nil {
		t.Skip("payload present")
	}
	if rc := run(f, options{silent: true}, ""); rc != 1 || len(f.told) != 1 {
		t.Errorf("rc=%d told=%v", rc, f.told)
	}
}

func TestParseArgs(t *testing.T) {
	o := parseArgs([]string{"/S", "/desktop", `/D=C:\Apps\Helical Browser Desktop`, "/uninstall"})
	if !o.silent || !o.desktop || !o.uninstall || o.dir != `C:\Apps\Helical Browser Desktop` {
		t.Errorf("%+v", o)
	}
}

func TestUninstallRemovesOnlyOurFiles(t *testing.T) {
	f := newFake(t)
	target := filepath.Join(f.d.Programs, dirName)
	_ = os.MkdirAll(target, 0o755)
	_ = os.MkdirAll(f.d.StartMenu, 0o755)
	_ = os.MkdirAll(f.d.Desktop, 0o755)
	_ = os.WriteFile(filepath.Join(target, exeName), []byte("x"), 0o755)
	_ = os.WriteFile(filepath.Join(target, "icon.ico"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(target, "setup.exe"), []byte("x"), 0o755)
	_ = os.WriteFile(filepath.Join(target, "mine.txt"), []byte("keep"), 0o644)
	lnk := filepath.Join(f.d.StartMenu, appName+".lnk")
	_ = os.WriteFile(lnk, []byte("x"), 0o644)
	if rc := run(f, options{silent: true, uninstall: true}, ""); rc != 0 {
		t.Fatalf("rc=%d told=%v", rc, f.told)
	}
	if _, err := os.Stat(lnk); err == nil {
		t.Error("Start Menu shortcut should be gone")
	}
	if _, err := os.Stat(filepath.Join(target, exeName)); err == nil {
		t.Error("program should be gone")
	}
	if b, err := os.ReadFile(filepath.Join(target, "mine.txt")); err != nil || string(b) != "keep" {
		t.Error("a file we did not make must be left alone")
	}
	if len(f.unreg) != 1 || f.unreg[0] != appID {
		t.Errorf("unregister: %v", f.unreg)
	}
}

func TestUninstallFromInsideFolderSchedulesDelete(t *testing.T) {
	f := newFake(t)
	target := filepath.Join(f.d.Programs, dirName)
	_ = os.MkdirAll(target, 0o755)
	_ = os.WriteFile(filepath.Join(target, exeName), []byte("x"), 0o755)
	setup := filepath.Join(target, "setup.exe")
	_ = os.WriteFile(setup, []byte("x"), 0o755)
	if rc := run(f, options{silent: true, uninstall: true}, setup); rc != 0 || f.later != target {
		t.Errorf("rc=%d later=%q", rc, f.later)
	}
}

func TestUninstallNotInstalled(t *testing.T) {
	f := newFake(t)
	if rc := run(f, options{uninstall: true}, ""); rc != 1 || !strings.Contains(strings.Join(f.told, " "), "not installed") {
		t.Errorf("rc=%d told=%v", rc, f.told)
	}
}

func withPayload(t *testing.T) {
	old := payload
	payload = fstest.MapFS{"payload/app.exe": {Data: []byte("PROGRAM")}, "payload/icon.ico": {Data: []byte("ICON")}}
	t.Cleanup(func() { payload = old })
}

func TestInstallInteractiveAndUpdate(t *testing.T) {
	withPayload(t)
	f := newFake(t)
	self := filepath.Join(t.TempDir(), "Helical-setup.exe")
	_ = os.WriteFile(self, []byte("SETUP"), 0o755)
	f.answers = []bool{true, false, true} // install? desktop shortcut? start now?
	if rc := run(f, options{}, self); rc != 0 {
		t.Fatalf("rc=%d told=%v", rc, f.told)
	}
	target := filepath.Join(f.d.Programs, dirName)
	for name, want := range map[string]string{exeName: "PROGRAM", "icon.ico": "ICON", "setup.exe": "SETUP"} {
		if b, err := os.ReadFile(filepath.Join(target, name)); err != nil || string(b) != want {
			t.Errorf("%s: %q %v", name, b, err)
		}
	}
	if len(f.shortcut) != 1 || !strings.HasSuffix(f.shortcut[0], appName+".lnk") {
		t.Errorf("shortcuts: %v", f.shortcut)
	}
	if len(f.reg) != 1 || f.reg[0].Location != target || !strings.Contains(f.reg[0].Uninstall, "setup.exe") || !strings.Contains(f.reg[0].Uninstall, "/uninstall") {
		t.Errorf("register: %+v", f.reg)
	}
	if f.launched != filepath.Join(target, exeName) {
		t.Errorf("launched %q", f.launched)
	}
	// installing again over it is an update, and says so
	payload = fstest.MapFS{"payload/app.exe": {Data: []byte("PROGRAM2")}}
	f.answers = []bool{true, false, false}
	if rc := run(f, options{}, self); rc != 0 {
		t.Fatalf("update rc=%d", rc)
	}
	if b, _ := os.ReadFile(filepath.Join(target, exeName)); string(b) != "PROGRAM2" {
		t.Errorf("not updated: %q", b)
	}
}

func TestInstallDeclined(t *testing.T) {
	withPayload(t)
	f := newFake(t)
	if rc := run(f, options{}, ""); rc != 2 {
		t.Errorf("rc=%d", rc)
	}
	if _, err := os.Stat(filepath.Join(f.d.Programs, dirName)); err == nil {
		t.Error("nothing should be installed when declined")
	}
}

func TestSilentInstallWithDesktopAndCustomDir(t *testing.T) {
	withPayload(t)
	f := newFake(t)
	dir := filepath.Join(t.TempDir(), "Elsewhere", "Helical")
	_ = os.MkdirAll(f.d.Desktop, 0o755)
	if rc := run(f, options{silent: true, desktop: true, dir: dir}, ""); rc != 0 || len(f.told) != 0 {
		t.Fatalf("rc=%d told=%v", rc, f.told)
	}
	if _, err := os.Stat(filepath.Join(dir, exeName)); err != nil {
		t.Error("program missing from the chosen folder")
	}
	if len(f.shortcut) != 2 {
		t.Errorf("want Start Menu and Desktop shortcuts, got %v", f.shortcut)
	}
	if f.launched != "" {
		t.Error("a silent install must not start the program")
	}
}
