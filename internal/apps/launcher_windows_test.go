package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestShortcutsOnWindows makes real .lnk files with PowerShell and reads them
// back through WScript.Shell. Everything goes into a temporary directory, not
// the Start Menu.
func TestShortcutsOnWindows(t *testing.T) {
	tmp := t.TempDir()
	d := dirs{Menu: filepath.Join(tmp, "Programs", "Szmelc"), Desktop: filepath.Join(tmp, "Desktop"), Icons: filepath.Join(tmp, "icons"), Home: tmp}
	target := filepath.Join(tmp, "it's here", "termo.exe")
	ls := []Launcher{{App: "termo", Program: "termo", Name: "Termo · tęcza", Desc: `zażółć "gęślą"; jaźń`, Target: target, Hold: true, Desktop: true}}
	made, err := writeLaunchers("windows", d, ls)
	if err != nil || len(made) != 1 || len(made[0].Files) != 3 {
		t.Fatalf("%v %v", made, err)
	}
	for _, f := range made[0].Files {
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
	}
	lnk := filepath.Join(d.Menu, "Termo · tęcza (Szmelc).lnk")
	script := `[Console]::OutputEncoding = [Text.Encoding]::UTF8
$s = (New-Object -ComObject WScript.Shell).CreateShortcut($env:LNK)
$s.TargetPath; $s.Arguments; $s.WorkingDirectory; $s.IconLocation; $s.Description`
	c := exec.Command(powerShell(), "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodePS(script))
	c.Env = append(os.Environ(), "LNK="+lnk)
	out, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimRight(strings.ReplaceAll(string(out), "\r", ""), "\n"), "\n")
	want := []string{powerShell(), `-NoLogo -NoExit -Command "& '` + strings.ReplaceAll(target, "'", "''") + `'"`, tmp,
		filepath.Join(d.Icons, "szmelc-termo.ico") + ",0", `zażółć "gęślą"; jaźń`}
	if len(got) != len(want) {
		t.Fatalf("read back %q", got)
	}
	for i := range want {
		if !strings.EqualFold(got[i], want[i]) {
			t.Errorf("field %d: got %q, want %q", i, got[i], want[i])
		}
	}
}
