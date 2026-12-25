package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// PowerShellProfiles are the startup files of Windows PowerShell 5.1 and of
// PowerShell 7 for the current user. Documents may be moved, to OneDrive for
// one, so its real place is asked for.
func PowerShellProfiles() []string {
	docs, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		h, _ := os.UserHomeDir()
		docs = filepath.Join(h, "Documents")
	}
	const f = "Microsoft.PowerShell_profile.ps1"
	return []string{filepath.Join(docs, "WindowsPowerShell", f), filepath.Join(docs, "PowerShell", f)}
}

// PowerShellsWithoutScripts lists the installed PowerShells that would refuse
// to run a profile: their execution policy allows no local scripts.
func PowerShellsWithoutScripts() []string {
	var out []string
	for _, ps := range []string{"powershell.exe", "pwsh.exe"} {
		if _, err := exec.LookPath(ps); err != nil {
			continue
		}
		b, err := exec.Command(ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", "Get-ExecutionPolicy").Output()
		if err != nil {
			continue
		}
		switch strings.TrimSpace(string(b)) {
		case "RemoteSigned", "Unrestricted", "Bypass":
		default:
			out = append(out, ps)
		}
	}
	return out
}
