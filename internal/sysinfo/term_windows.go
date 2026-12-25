package sysinfo

import (
	"os"

	"golang.org/x/sys/windows"
)

// Width is the column count of the console f, or 0.
func Width(f *os.File) int {
	var info windows.ConsoleScreenBufferInfo
	if windows.GetConsoleScreenBufferInfo(windows.Handle(f.Fd()), &info) != nil {
		return 0
	}
	return int(info.Window.Right - info.Window.Left + 1)
}
