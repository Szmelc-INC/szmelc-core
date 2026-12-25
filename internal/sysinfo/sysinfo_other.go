//go:build !linux

package sysinfo

import "runtime"

func fast(i *Info) {
	i.Missing = "not available on " + runtime.GOOS
}

// ReadLive reads the fast-changing values; only Linux has them.
func ReadLive() Live { return Live{} }

func parents() []string { return nil }
