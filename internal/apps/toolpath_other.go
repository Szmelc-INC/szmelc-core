//go:build !windows

package apps

import (
	"os"
	"path/filepath"
	"slices"
)

// FixToolPath does nothing outside Windows: there tools come from the package
// manager and PATH from the shell's startup file.
func FixToolPath(...string) []string { return nil }

// RefreshPath adds to this process's PATH the user directories that installer
// scripts put programs in (pnpm's own, ~/.local/bin), when they exist, so that
// programs installed a moment ago are found. It returns the directories added.
func RefreshPath(...string) []string {
	h, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(h, ".local", "share")
	}
	var added []string
	for _, d := range []string{os.Getenv("PNPM_HOME"), filepath.Join(data, "pnpm"), filepath.Join(h, "Library", "pnpm"), filepath.Join(h, ".local", "bin")} {
		path := filepath.SplitList(os.Getenv("PATH"))
		if d == "" || slices.Contains(path, d) {
			continue
		}
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			os.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+d)
			added = append(added, d)
		}
	}
	return added
}
