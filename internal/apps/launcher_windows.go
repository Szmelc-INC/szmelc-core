package apps

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// launchDirs asks Windows for the folders: Desktop may be moved (OneDrive).
func launchDirs() (dirs, error) {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		return dirs{}, err
	}
	desktop, _ := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	h, _ := os.UserHomeDir()
	return dirs{Menu: filepath.Join(programs, "Szmelc"), Desktop: desktop, Icons: filepath.Join(DataDir(), "icons"), Home: h}, nil
}
