package apps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// readShortcut reads a .lnk back through IShellLinkW.
func readShortcut(t *testing.T, path string) (s shortcut) {
	err := withShellLink(func(link, file *comObject) error {
		if err := file.setString(mPersistFileLoad, path, 0); err != nil {
			return err
		}
		get := func(m int, more ...uintptr) string {
			buf := make([]uint16, 1024)
			args := append([]uintptr{uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))}, more...)
			if err := link.call(m, args...); err != nil {
				t.Errorf("method %d: %v", m, err)
			}
			return windows.UTF16ToString(buf)
		}
		var index int32
		s = shortcut{Path: path, Target: get(mGetPath, 0, 0), Args: get(mGetArguments), Dir: get(mGetWorkingDir),
			Icon: get(mGetIconLocation, uintptr(unsafe.Pointer(&index))), Desc: get(mGetDescription)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// same compares shortcuts; Windows paths ignore case.
func same(a, b shortcut) bool {
	return strings.EqualFold(a.Path, b.Path) && strings.EqualFold(a.Target, b.Target) && strings.EqualFold(a.Dir, b.Dir) &&
		strings.EqualFold(a.Icon, b.Icon) && a.Args == b.Args && a.Desc == b.Desc
}

// TestShortcutsOnWindows makes real .lnk files, with Polish letters in every
// field, and reads them back. Everything goes into a temporary directory, not
// the Start Menu.
func TestShortcutsOnWindows(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir()) // long names: the shell expands C:\Users\RUNNER~1
	if err != nil {
		t.Fatal(err)
	}
	d := dirs{Menu: filepath.Join(tmp, "Programs", "Szmelc"), Desktop: filepath.Join(tmp, "Desktop"), Icons: filepath.Join(tmp, "icons"), Home: filepath.Join(tmp, "Michał")}
	target := filepath.Join(tmp, "Michał's bin", "termo.exe")
	ls := []Launcher{
		{App: "termo", Program: "termo", Name: "Termo · tęcza", Desc: `zażółć "gęślą"; jaźń`, Target: target, Hold: true, Desktop: true},
		CoreLauncher(filepath.Join(tmp, "szmelc.exe")),
	}
	made, err := writeLaunchers("windows", d, ls)
	if err != nil || len(made) != 2 || len(made[0].Files) != 3 {
		t.Fatalf("%v %v", made, err)
	}
	for _, l := range made {
		for _, f := range l.Files {
			if _, err := os.Stat(f); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i, want := range shortcuts(d, &ls[0], filepath.Join(d.Icons, "szmelc-termo.ico")) {
		if got := readShortcut(t, want.Path); !same(got, want) {
			t.Errorf("shortcut %d\n got %+v\nwant %+v", i, got, want)
		}
	}
	want := shortcuts(d, &ls[1], filepath.Join(d.Icons, "szmelc-core.ico"))[0]
	if got := readShortcut(t, filepath.Join(d.Menu, "Szmelc Core.lnk")); !same(got, want) {
		t.Errorf("Core\n got %+v\nwant %+v", got, want)
	}
}
