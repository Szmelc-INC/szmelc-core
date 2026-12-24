//go:build !windows

package apps

// UserPathHas reports whether dir is in the user's saved PATH. Only Windows has
// one; elsewhere PATH comes from the shell's startup file (szmelc on shell).
func UserPathHas(string) bool { return false }

// AddUserPath does nothing outside Windows.
func AddUserPath(string) (bool, error) { return false, nil }

// RemoveUserPath does nothing outside Windows.
func RemoveUserPath(string) (bool, error) { return false, nil }
