package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// Manager is a package manager found on this system.
type Manager struct {
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Primary bool     `json:"primary"`
	Repos   []string `json:"repos,omitempty"`
	spec    *mgrSpec
}

type mgrSpec struct {
	name    string
	bin     string
	install []string
	remove  []string
	upgrade []string
	yes     string   // flag that answers yes
	root    bool     // needs root to change anything
	ids     []string // systems on which this is the native manager
	repos   func() []string
}

// managerTable is the whole knowledge about package managers: supporting
// another one means adding a row.
var managerTable = []mgrSpec{
	{"pacman", "pacman", f("-S --needed"), f("-Rs"), f("-Syyu"), "--noconfirm", true, f("arch"), pacmanRepos},
	{"apt", "apt-get", f("install"), f("remove"), f("upgrade"), "-y", true, f("debian ubuntu"), aptRepos},
	{"dnf", "dnf", f("install"), f("remove"), f("upgrade"), "-y", true, f("fedora rhel centos"), iniRepos("/etc/yum.repos.d/*.repo")},
	{"yum", "yum", f("install"), f("remove"), f("update"), "-y", true, nil, iniRepos("/etc/yum.repos.d/*.repo")},
	{"zypper", "zypper", f("install"), f("remove"), f("update"), "-y", true, f("suse opensuse"), iniRepos("/etc/zypp/repos.d/*.repo")},
	{"apk", "apk", f("add"), f("del"), f("upgrade"), "", true, f("alpine"), lineRepos("/etc/apk/repositories", "")},
	{"xbps", "xbps-install", f("-S"), nil, f("-Su"), "-y", true, f("void"), xbpsRepos},
	{"emerge", "emerge", f("--ask=n"), f("--depclean"), f("-uDN @world"), "", true, f("gentoo"), iniRepos("/etc/portage/repos.conf/*.conf")},
	{"eopkg", "eopkg", f("install"), f("remove"), f("upgrade"), "-y", true, f("solus"), nil},
	{"opkg", "opkg", f("install"), f("remove"), nil, "", true, f("openwrt"), lineRepos("/etc/opkg/distfeeds.conf", "src/gz ")},
	{"pkg", "pkg", f("install"), f("remove"), f("upgrade"), "-y", runtime.GOOS == "freebsd", f("termux freebsd"), nil},
	{"pkg_add", "pkg_add", nil, nil, f("-u"), "", true, f("openbsd netbsd"), nil},
	{"brew", "brew", f("install"), f("uninstall"), f("upgrade"), "", false, f("macos"), cmdRepos("brew", "tap")},
	{"port", "port", f("install"), f("uninstall"), f("upgrade outdated"), "", true, nil, nil},
	{"winget", "winget", f("install"), f("uninstall"), f("upgrade --all"), "", false, f("windows"), nil},
	{"scoop", "scoop", f("install"), f("uninstall"), f("update *"), "", false, nil, nil},
	{"choco", "choco", f("install"), f("uninstall"), f("upgrade all"), "-y", true, nil, nil},
	{"nix", "nix", f("profile install"), f("profile remove"), f("profile upgrade --all"), "", false, f("nixos"), nil},
	{"yay", "yay", f("-S --needed"), f("-Rs"), f("-Syu"), "--noconfirm", false, nil, nil},
	{"paru", "paru", f("-S --needed"), f("-Rs"), f("-Syu"), "--noconfirm", false, nil, nil},
	{"flatpak", "flatpak", f("install"), f("uninstall"), f("update"), "-y", false, nil, cmdRepos("flatpak", "remotes", "--columns=name")},
	{"snap", "snap", f("install"), f("remove"), f("refresh"), "", true, nil, nil},
}

func f(s string) []string { return strings.Fields(s) }

func (i *Info) detectManagers() {
	first := -1
	for n := range managerTable {
		s := &managerTable[n]
		p, err := exec.LookPath(s.bin)
		if err != nil {
			continue
		}
		m := Manager{Name: s.name, Path: p, spec: s}
		if s.repos != nil {
			m.Repos = s.repos()
		}
		native := false
		for _, id := range s.ids {
			native = native || i.Is(id) || strings.HasPrefix(i.ID, id+"-")
		}
		if native && i.PrimaryMgr == "" {
			m.Primary, i.PrimaryMgr = true, s.name
		}
		if first < 0 {
			first = len(i.Managers)
		}
		i.Managers = append(i.Managers, m)
	}
	// Unknown distribution: the first system-level manager found is the best guess.
	if i.PrimaryMgr == "" && first >= 0 {
		i.Managers[first].Primary, i.PrimaryMgr = true, i.Managers[first].Name
	}
	sort.SliceStable(i.Managers, func(a, b int) bool { return i.Managers[a].Primary && !i.Managers[b].Primary })
}

// Primary returns the system's own package manager, or nil.
func (i *Info) Primary() *Manager {
	for n := range i.Managers {
		if i.Managers[n].Primary {
			return &i.Managers[n]
		}
	}
	return nil
}

// HasRepo reports whether the primary manager has a repository with this name.
func (i *Info) HasRepo(name string) bool {
	if m := i.Primary(); m != nil {
		for _, r := range m.Repos {
			if r == name {
				return true
			}
		}
	}
	return false
}

// Op is something a package manager can be asked to do.
type Op int

const (
	Install Op = iota
	Remove
	Upgrade
)

// Command builds the argv for op, with elevation in front when it is needed.
// It returns nil when the manager has no such operation.
func (i *Info) Command(m *Manager, op Op, yes bool, pkgs ...string) []string {
	s := m.spec
	bin, args := s.bin, s.install
	switch op {
	case Remove:
		args = s.remove
		if s.name == "xbps" {
			bin, args = "xbps-remove", []string{"-R"}
		}
		if s.name == "pkg_add" {
			bin, args = "pkg_delete", []string{}
		}
	case Upgrade:
		args = s.upgrade
	}
	if args == nil && !(op == Install && s.name == "pkg_add") {
		return nil
	}
	argv := append([]string{bin}, args...)
	if yes && s.yes != "" {
		argv = append(argv, s.yes)
	}
	argv = append(argv, pkgs...)
	if s.root {
		argv = i.AsRoot(argv...)
	}
	return argv
}

// AsRoot prefixes argv with the elevation command when not already root.
func (i *Info) AsRoot(argv ...string) []string {
	if i.Root || i.Elevate == "" {
		return argv
	}
	return append(strings.Fields(i.Elevate), argv...)
}

// PackageFor translates a tool name to this manager's package name.
func (m *Manager) PackageFor(tool string) string {
	if p, ok := pkgNames[m.Name][tool]; ok {
		return p
	}
	return tool
}

var pkgNames = map[string]map[string]string{
	"apt":    {"go": "golang-go", "cc": "gcc", "gpg": "gnupg"},
	"dnf":    {"go": "golang", "cc": "gcc", "gpg": "gnupg2"},
	"yum":    {"go": "golang", "cc": "gcc", "gpg": "gnupg2"},
	"apk":    {"cc": "build-base", "gpg": "gnupg"},
	"pacman": {"cc": "gcc", "gpg": "gnupg"},
	"zypper": {"cc": "gcc", "gpg": "gpg2"},
	"xbps":   {"cc": "gcc", "gpg": "gnupg"},
	"emerge": {"go": "dev-lang/go", "git": "dev-vcs/git", "cc": "sys-devel/gcc", "gpg": "app-crypt/gnupg"},
	"pkg":    {"go": golangPkg(), "cc": "clang", "gpg": "gnupg"},
	"brew":   {"cc": "gcc", "gpg": "gnupg"},
	"winget": {"go": "GoLang.Go", "git": "Git.Git"},
	"nix":    {"go": "nixpkgs#go", "git": "nixpkgs#git", "cc": "nixpkgs#gcc", "gpg": "nixpkgs#gnupg"},
}

func golangPkg() string {
	if IsTermux() {
		return "golang"
	}
	return "go"
}

// --- repositories -----------------------------------------------------------

func uniq(in []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func lines(p string) []string {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return strings.Split(string(b), "\n")
}

func globLines(patterns ...string) []string {
	var out []string
	for _, g := range patterns {
		m, _ := filepath.Glob(sys(g))
		for _, p := range m {
			out = append(out, lines(p)...)
		}
	}
	return out
}

var section = regexp.MustCompile(`^\s*\[([^\]]+)\]`)

func pacmanRepos() []string {
	if Root == "" {
		if o := output("pacman-conf", "--repo-list"); o != "" {
			return strings.Fields(o)
		}
	}
	var out []string
	for _, l := range globLines("/etc/pacman.conf") {
		if m := section.FindStringSubmatch(l); m != nil && m[1] != "options" {
			out = append(out, m[1])
		}
	}
	return uniq(out)
}

// iniRepos reads enabled sections of .repo style files.
func iniRepos(glob string) func() []string {
	return func() []string {
		var out []string
		cur, on := "", true
		flush := func() {
			if cur != "" && cur != "DEFAULT" && on {
				out = append(out, cur)
			}
		}
		for _, l := range globLines(glob) {
			if m := section.FindStringSubmatch(l); m != nil {
				flush()
				cur, on = m[1], true
				continue
			}
			k, v, _ := strings.Cut(strings.ReplaceAll(l, " ", ""), "=")
			if k == "enabled" && (v == "0" || strings.EqualFold(v, "false")) {
				on = false
			}
		}
		flush()
		return uniq(out)
	}
}

func lineRepos(file, prefix string) func() []string {
	return func() []string {
		var out []string
		for _, l := range lines(sys(file)) {
			l = strings.TrimSpace(l)
			if l != "" && l[0] != '#' {
				out = append(out, strings.TrimPrefix(l, prefix))
			}
		}
		return uniq(out)
	}
}

func cmdRepos(name string, args ...string) func() []string {
	return func() []string { return uniq(strings.Split(output(name, args...), "\n")) }
}

func xbpsRepos() []string {
	var out []string
	for _, l := range globLines("/usr/share/xbps.d/*.conf", "/etc/xbps.d/*.conf") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "repository="); ok {
			out = append(out, v)
		}
	}
	return uniq(out)
}

// aptRepos reads both the one-line and the deb822 format.
func aptRepos() []string {
	var out []string
	for _, l := range globLines("/etc/apt/sources.list", "/etc/apt/sources.list.d/*.list") {
		fs := strings.Fields(l)
		if len(fs) < 3 || fs[0] != "deb" {
			continue
		}
		n := 1
		if strings.HasPrefix(fs[1], "[") {
			for n < len(fs) && !strings.HasSuffix(fs[n], "]") {
				n++
			}
			n++
		}
		if n+1 < len(fs) {
			out = append(out, fs[n]+" "+fs[n+1])
		}
	}
	var uris, suites []string
	on := true
	flush := func() {
		for _, u := range uris {
			for _, s := range suites {
				if on {
					out = append(out, u+" "+s)
				}
			}
		}
		uris, suites, on = nil, nil, true
	}
	for _, l := range globLines("/etc/apt/sources.list.d/*.sources") {
		k, v, _ := strings.Cut(l, ":")
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "":
			flush()
		case "uris":
			uris = strings.Fields(v)
		case "suites":
			suites = strings.Fields(v)
		case "enabled":
			on = strings.TrimSpace(v) != "no"
		}
	}
	flush()
	return uniq(out)
}
