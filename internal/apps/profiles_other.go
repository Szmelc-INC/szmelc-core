//go:build !windows

package apps

// PowerShellProfiles are PowerShell's startup files; Core uses them only on
// Windows.
func PowerShellProfiles() []string { return nil }

// PowerShellsWithoutScripts matters only on Windows.
func PowerShellsWithoutScripts() []string { return nil }
