package platform

import (
	"slices"
	"strings"
)

// depPkgs says which package brings a program, per manager. "*" is the name on
// every Unix manager not listed (default: the program's own name), "" means
// the manager has no package for it. Windows managers only know their own
// entries: there package names rarely match program names.
var depPkgs = map[string]map[string]string{
	"git":     {"emerge": "dev-vcs/git", "winget": "Git.Git", "scoop": "git", "choco": "git"},
	"bash":    {"emerge": "app-shells/bash", "winget": "Git.Git", "scoop": "git", "choco": "git"}, // Windows: Git Bash
	"go":      {"apt": "golang-go", "dnf": "golang", "yum": "golang", "emerge": "dev-lang/go", "pkg": golangPkg(), "winget": "GoLang.Go", "scoop": "go", "choco": "golang"},
	"cc":      {"*": "gcc", "apk": "build-base", "pkg": "clang", "emerge": "sys-devel/gcc", "scoop": "gcc", "choco": "mingw"},
	"make":    {"emerge": "dev-build/make", "nix": "gnumake", "winget": "ezwinports.make", "scoop": "make", "choco": "make"},
	"gpg":     {"*": "gnupg", "dnf": "gnupg2", "yum": "gnupg2", "zypper": "gpg2", "emerge": "app-crypt/gnupg", "winget": "GnuPG.GnuPG", "scoop": "gpg", "choco": "gnupg"},
	"node":    {"*": "nodejs", "brew": "node", "pkg": nodePkg(), "emerge": "net-libs/nodejs", "winget": "OpenJS.NodeJS.LTS", "scoop": "nodejs-lts", "choco": "nodejs-lts"},
	"pnpm":    {"*": "", "pacman": "pnpm", "apk": "pnpm", "brew": "pnpm", "nix": "pnpm", "winget": "pnpm.pnpm", "scoop": "pnpm", "choco": "pnpm"},
	"curl":    {"emerge": "net-misc/curl", "winget": "cURL.cURL", "scoop": "curl", "choco": "curl"},
	"wget":    {"emerge": "net-misc/wget", "winget": "JernejSimoncic.Wget", "scoop": "wget", "choco": "wget"},
	"jq":      {"emerge": "app-misc/jq", "winget": "jqlang.jq", "scoop": "jq", "choco": "jq"},
	"ffmpeg":  {"emerge": "media-video/ffmpeg", "winget": "Gyan.FFmpeg", "scoop": "ffmpeg", "choco": "ffmpeg"},
	"gh":      {"pacman": "github-cli", "apk": "github-cli", "xbps": "github-cli", "emerge": "dev-util/github-cli", "winget": "GitHub.cli", "scoop": "gh", "choco": "gh"},
	"pwsh":    {"*": "", "brew": "powershell", "nix": "powershell", "winget": "Microsoft.PowerShell", "scoop": "pwsh", "choco": "powershell-core"},
	"dialog":  {"emerge": "dev-util/dialog"},
	"pv":      {"emerge": "sys-apps/pv"},
	"pw-dump": {"*": "pipewire", "apt": "pipewire-bin", "dnf": "pipewire-utils", "zypper": "pipewire-tools", "apk": "pipewire-tools", "emerge": "media-video/pipewire", "brew": ""},
	"wpctl":   {"*": "wireplumber", "emerge": "media-video/wireplumber", "brew": ""},
	"pacman":  {"*": ""}, // only Arch has it
}

// depScripts are the projects' own installers, for programs no package manager
// here has: a shell script fetched with curl or wget, a PowerShell one on
// Windows. They install for the user, without root.
var depScripts = map[string][2]string{
	"pnpm": {"https://get.pnpm.io/install.sh", "https://get.pnpm.io/install.ps1"},
}

// depSkip are managers not used for programs: AUR helpers build from source
// on top of pacman, flatpak and snap ship desktop apps.
var depSkip = []string{"yay", "paru", "flatpak", "snap"}

var winMgrs = []string{"winget", "scoop", "choco"}

// wingetPortable are winget packages without an installer (type "portable").
// winget puts them in the user's profile unless told otherwise, and refuses to
// do that as Administrator (0x8a15007d), so they need --scope machine. Not for
// every package: GnuPG.GnuPG declares no scope and has no match with it.
var wingetPortable = []string{"pnpm.pnpm", "jqlang.jq", "JernejSimoncic.Wget", "cURL.cURL", "ezwinports.make", "Gyan.FFmpeg"}

func nodePkg() string {
	if IsTermux() {
		return "nodejs"
	}
	return "node" // FreeBSD
}

// Provides says which of this manager's packages brings the program, if any.
func (m *Manager) Provides(tool string) (string, bool) {
	row := depPkgs[tool]
	p, ok := row[m.Name]
	if !ok {
		if slices.Contains(winMgrs, m.Name) {
			return "", false
		}
		if p, ok = row["*"]; !ok {
			p = tool
		}
	}
	if p == "" {
		return "", false
	}
	if m.Name == "nix" && !strings.HasPrefix(p, "nixpkgs#") {
		p = "nixpkgs#" + p
	}
	return p, true
}

// PackageFor translates a tool name to this manager's package name.
func (m *Manager) PackageFor(tool string) string {
	if p, ok := m.Provides(tool); ok {
		return p
	}
	return tool
}

// DepStep is one command that installs missing programs.
type DepStep struct {
	Argv  []string
	Tools []string // the programs it brings
}

// DepPlan is how this system gets a list of missing programs.
type DepPlan struct {
	Steps   []DepStep
	Via     map[string]string // program -> where it comes from, e.g. "winget Git.Git"
	Unknown []string          // programs with no known way to get them here
}

// PlanDeps says how to install missing programs, the best way for each: the
// system's own package manager, then any other one found (on Windows winget,
// then scoop, then choco), then the program's own installer script. Every
// command answers yes by itself: the whole plan is confirmed once. Package
// installs need root or Administrator, scoop and the scripts do not. has tells
// which programs exist (curl or wget for the scripts).
func (i *Info) PlanDeps(tools []string, has func(string) bool) DepPlan {
	plan := DepPlan{Via: map[string]string{}}
	type group struct {
		m     *Manager
		pkgs  []string
		tools map[string][]string // package -> programs
	}
	var groups []*group
	var scripts []DepStep
	for _, t := range tools {
		if _, done := plan.Via[t]; done || slices.Contains(plan.Unknown, t) {
			continue
		}
		if m, pkg := i.depManager(t); m != nil {
			n := slices.IndexFunc(groups, func(g *group) bool { return g.m == m })
			if n < 0 {
				n, groups = len(groups), append(groups, &group{m: m, tools: map[string][]string{}})
			}
			g := groups[n]
			if !slices.Contains(g.pkgs, pkg) {
				g.pkgs = append(g.pkgs, pkg)
			}
			g.tools[pkg] = append(g.tools[pkg], t)
			plan.Via[t] = m.Name + " " + pkg
			continue
		}
		if argv := i.depScript(t, has); argv != nil {
			scripts = append(scripts, DepStep{Argv: argv, Tools: []string{t}})
			plan.Via[t] = "its installer " + depScripts[t][0]
			if i.OS == "windows" {
				plan.Via[t] = "its installer " + depScripts[t][1]
			}
			continue
		}
		plan.Unknown = append(plan.Unknown, t)
	}
	for _, g := range groups {
		if g.m.Name == "winget" { // one package per run: its exit code then says which one failed
			for _, pkg := range g.pkgs {
				argv := []string{g.m.spec.bin, "install", "--exact", "--id", pkg, "--accept-package-agreements", "--accept-source-agreements"}
				if slices.Contains(wingetPortable, pkg) {
					argv = append(argv, "--scope", "machine")
				}
				if !i.Root {
					argv = append([]string{WinElevate}, argv...)
				}
				plan.Steps = append(plan.Steps, DepStep{Argv: argv, Tools: g.tools[pkg]})
			}
			continue
		}
		var got []string
		for _, pkg := range g.pkgs {
			got = append(got, g.tools[pkg]...)
		}
		argv := i.Command(g.m, Install, true, g.pkgs...)
		if argv == nil {
			plan.Unknown = append(plan.Unknown, got...)
			for _, t := range got {
				delete(plan.Via, t)
			}
			continue
		}
		plan.Steps = append(plan.Steps, DepStep{Argv: argv, Tools: got})
	}
	plan.Steps = append(plan.Steps, scripts...)
	return plan
}

// depManager is the first manager, best first, that has a package for the
// program, with that package's name.
func (i *Info) depManager(t string) (*Manager, string) {
	for n := range i.Managers {
		m := &i.Managers[n]
		if slices.Contains(depSkip, m.Name) || (i.OS == "windows") != slices.Contains(winMgrs, m.Name) {
			continue
		}
		if pkg, ok := m.Provides(t); ok {
			return m, pkg
		}
	}
	return nil, ""
}

// depScript is the command that runs the program's own installer, or nil.
func (i *Info) depScript(t string, has func(string) bool) []string {
	urls, ok := depScripts[t]
	switch {
	case !ok:
		return nil
	case i.OS == "windows":
		return []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", "Invoke-RestMethod " + urls[1] + " | Invoke-Expression"}
	case has("curl"):
		return []string{"sh", "-c", "curl -fsSL " + urls[0] + " | sh -"}
	case has("wget"):
		return []string{"sh", "-c", "wget -qO- " + urls[0] + " | sh -"}
	}
	return nil
}

// Synthetic is the Info of a made-up system with these package managers, the
// first one native: for tests and previews of plans.
func Synthetic(goos string, root bool, managers ...string) *Info {
	i := &Info{OS: goos, Root: root}
	if !root {
		i.Elevate = "sudo"
		if goos == "windows" {
			i.Elevate = WinElevate
		}
	}
	for _, name := range managers {
		for n := range managerTable {
			if s := &managerTable[n]; s.name == name {
				i.Managers = append(i.Managers, Manager{Name: name, Path: s.bin, Primary: len(i.Managers) == 0, spec: s})
			}
		}
	}
	if len(i.Managers) > 0 {
		i.PrimaryMgr = i.Managers[0].Name
	}
	return i
}
