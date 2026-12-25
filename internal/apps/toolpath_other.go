//go:build !windows

package apps

// FixToolPath does nothing outside Windows: there tools come from the package
// manager and PATH from the shell's startup file.
func FixToolPath() []string { return nil }
