//go:build !windows

package platform

import (
	"errors"
	"os"
)

// IsAdmin reports whether this process runs as root.
func IsAdmin() bool { return os.Geteuid() == 0 }

// RunAsAdmin is for Windows; elsewhere commands get the elevate prefix (sudo,
// doas, run0, pkexec) instead.
func RunAsAdmin([]string) (int, error) {
	return 1, errors.New("relaunching elevated is only done on Windows; use sudo")
}
