//go:build !unix && !windows

package sysinfo

import "os"

// Width is the column count of the terminal f, or 0.
func Width(*os.File) int { return 0 }
