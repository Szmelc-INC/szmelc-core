//go:build !windows

package apps

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// runShortcuts writes .lnk files, which only Windows can.
var runShortcuts = func([]shortcut) error { return errors.New("Windows shortcuts can only be made on Windows") }

func launchDirs() (dirs, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return dirs{}, err
	}
	wrap := filepath.Join(DataDir(), "launchers")
	if runtime.GOOS == "darwin" {
		return dirs{Menu: filepath.Join(h, "Applications", "Szmelc"), Desktop: filepath.Join(h, "Desktop"), Wrap: wrap, Home: h}, nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(h, ".local", "share")
	}
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(h, ".config")
	}
	return dirs{
		Menu:    filepath.Join(data, "applications"),
		Desktop: userDesktop(h, cfg),
		Icons:   filepath.Join(data, "icons", "hicolor", "256x256", "apps"),
		Wrap:    wrap,
		Data:    data,
		Config:  cfg,
		Home:    h,
	}, nil
}
