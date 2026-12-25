//go:build unix

package sysinfo

import (
	"os"

	"golang.org/x/sys/unix"
)

// Width is the column count of the terminal f, or 0.
func Width(f *os.File) int {
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0
	}
	return int(ws.Col)
}
