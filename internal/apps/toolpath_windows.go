package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

// Tools Core may need, found even when the installer did not put them in PATH
// (or the terminal was opened before it did).
var neededTools = []string{"git", "bash", "go", "gh", "node", "pnpm", "pwsh"}

// toolDirs are the usual places of those tools on Windows: Git for Windows,
// Go, Node, scoop shims, Chocolatey and winget links.
func toolDirs() []string {
	env := func(k string) string { return os.Getenv(k) }
	var out []string
	for _, pf := range []string{env("ProgramFiles"), env("ProgramW6432"), env("ProgramFiles(x86)"), filepath.Join(env("LOCALAPPDATA"), "Programs")} {
		if pf == "" {
			continue
		}
		out = append(out, filepath.Join(pf, "Git", "cmd"), filepath.Join(pf, "Git", "bin"), filepath.Join(pf, "Go", "bin"),
			filepath.Join(pf, "nodejs"), filepath.Join(pf, "GitHub CLI"), filepath.Join(pf, "PowerShell", "7"))
	}
	scoop := env("SCOOP")
	if scoop == "" {
		scoop = filepath.Join(env("USERPROFILE"), "scoop")
	}
	out = append(out, filepath.Join(scoop, "shims"), filepath.Join(env("SCOOP_GLOBAL"), "shims"), filepath.Join(env("ProgramData"), "scoop", "shims"))
	choco := env("ChocolateyInstall")
	if choco == "" {
		choco = filepath.Join(env("ProgramData"), "chocolatey")
	}
	out = append(out, filepath.Join(choco, "bin"),
		filepath.Join(env("LOCALAPPDATA"), "Microsoft", "WinGet", "Links"), filepath.Join(env("ProgramFiles"), "WinGet", "Links"),
		filepath.Join(env("USERPROFILE"), "go", "bin"), filepath.Join(env("APPDATA"), "npm"), filepath.Join(env("LOCALAPPDATA"), "pnpm"))
	return out
}

// FixToolPath finds the tools Core needs, and any extra ones, that are
// installed but not in PATH, adds their directory to this process's PATH, and
// saves it: in the machine PATH when running as Administrator, else in the
// user's. It returns the directories added.
func FixToolPath(extra ...string) []string {
	var added []string
	for _, t := range append(slices.Clone(neededTools), extra...) {
		if _, err := exec.LookPath(t); err == nil {
			continue
		}
		dir := ""
	find:
		for _, d := range toolDirs() {
			if d == "" || !filepath.IsAbs(d) {
				continue
			}
			for _, ext := range []string{".exe", ".cmd"} {
				if _, err := os.Stat(filepath.Join(d, t+ext)); err == nil {
					dir = d
					break find
				}
			}
		}
		if dir == "" {
			continue
		}
		os.Setenv("PATH", strings.TrimRight(os.Getenv("PATH"), ";")+";"+dir)
		add := func(v string) (string, bool) { return pathWith(v, dir, expandEnv) }
		if platform.IsAdmin() {
			_, _ = editPath(registry.LOCAL_MACHINE, machineEnvKey, add)
		} else {
			_, _ = editUserPath(add)
		}
		added = append(added, dir)
	}
	return added
}

// RefreshPath brings this process's PATH up to date after installers ran: it
// adds the directories they saved in the machine and the user PATH, then finds
// tools installed outside PATH (FixToolPath). It returns the directories added.
func RefreshPath(tools ...string) []string {
	var added []string
	for _, saved := range []struct {
		root registry.Key
		key  string
	}{{registry.LOCAL_MACHINE, machineEnvKey}, {registry.CURRENT_USER, envKey}} {
		k, err := registry.OpenKey(saved.root, saved.key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("Path")
		k.Close()
		if err != nil {
			continue
		}
		for _, d := range strings.Split(v, ";") {
			if d = strings.TrimSpace(expandEnv(d)); d == "" {
				continue
			}
			if p, add := pathWith(os.Getenv("PATH"), d, expandEnv); add {
				os.Setenv("PATH", p)
				added = append(added, d)
			}
		}
	}
	return append(added, FixToolPath(tools...)...)
}
