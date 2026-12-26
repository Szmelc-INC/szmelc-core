package apps

import (
	"runtime"
	"slices"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

// Requires lists the programs an app needs here: its build tools when it is
// built on this system (built is false when a ready release is downloaded),
// then the programs it uses at run time.
func Requires(a *catalog.App, built bool) []string {
	var out []string
	if built && a.Build != nil {
		out = append(out, BuildTools(a)...)
	}
	for _, n := range a.Needs {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// HasTool reports whether a program is installed. On Windows bash has to be
// the one of Git for Windows: the bash.exe in System32 starts WSL.
func HasTool(name string) bool {
	if runtime.GOOS == "windows" && name == "bash" {
		_, err := findBash()
		return err == nil
	}
	return platform.Has(name)
}
