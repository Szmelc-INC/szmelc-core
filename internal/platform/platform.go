// Package platform finds out what it is running on: system, package managers
// with their repositories, and the helper tools that are available. It only
// reads files and looks programs up in PATH; nothing here changes the system.
package platform

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Info is everything known about the current system.
type Info struct {
	OS         string    `json:"os"`
	ID         string    `json:"id"`
	Like       []string  `json:"like,omitempty"`
	Name       string    `json:"name"`
	Version    string    `json:"version,omitempty"`
	Arch       string    `json:"arch"`
	Kernel     string    `json:"kernel,omitempty"`
	Libc       string    `json:"libc,omitempty"`
	Init       string    `json:"init,omitempty"`
	Shell      string    `json:"shell,omitempty"`
	Env        []string  `json:"environment,omitempty"` // wsl, container, termux, immutable
	Root       bool      `json:"root"`
	Elevate    string    `json:"elevate,omitempty"`
	Sources    []string  `json:"sources"` // what the answer is based on
	Managers   []Manager `json:"managers"`
	Tools      []Tool    `json:"tools"`
	PrimaryMgr string    `json:"primary_manager,omitempty"`
}

// Tool is a helper program and where it was found.
type Tool struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Path string `json:"path,omitempty"`
}

var toolTable = []struct {
	kind  string
	names []string
}{
	{"download", []string{"curl", "wget", "aria2c", "fetch"}},
	{"vcs", []string{"git", "gh", "glab", "hg", "svn"}},
	{"build", []string{"make", "cmake", "ninja", "meson", "go", "gcc", "clang", "cargo", "rustc"}},
	{"runtime", []string{"python3", "node", "bun", "deno", "java"}},
	{"container", []string{"docker", "podman", "distrobox"}},
	{"shell", []string{"sh", "dash", "bash", "zsh", "fish", "pwsh"}},
	{"archive", []string{"tar", "gzip", "xz", "zstd", "unzip", "7z"}},
	{"verify", []string{"gpg", "sha256sum", "shasum", "openssl"}},
	{"extra", []string{"jq", "fzf", "tmux", "rg", "fd"}},
}

// Root is prefixed to absolute paths when reading system files, so tests can
// point detection at a fixture tree.
var Root = ""

func sys(p string) string { return Root + p }

func exists(p string) bool {
	_, err := os.Stat(sys(p))
	return err == nil
}

func firstLine(p string) string {
	b, err := os.ReadFile(sys(p))
	if err != nil {
		return ""
	}
	l, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
	return l
}

func output(name string, args ...string) string {
	b, err := exec.Command(name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ParseOSRelease reads KEY=value pairs in os-release syntax.
func ParseOSRelease(r io.Reader) map[string]string {
	m := map[string]string{}
	s := bufio.NewScanner(r)
	for s.Scan() {
		l := strings.TrimSpace(s.Text())
		k, v, ok := strings.Cut(l, "=")
		if !ok || strings.HasPrefix(l, "#") {
			continue
		}
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		m[k] = v
	}
	return m
}

// IsTermux reports whether this is Termux on Android.
func IsTermux() bool {
	return os.Getenv("TERMUX_VERSION") != "" || strings.HasPrefix(os.Getenv("PREFIX"), "/data/data/com.termux")
}

// Detect inspects the system.
func Detect() *Info {
	i := &Info{OS: runtime.GOOS, Arch: runtime.GOARCH, Root: IsAdmin()}
	i.Shell = filepath.Base(os.Getenv("SHELL"))
	if i.Shell == "." {
		i.Shell = ""
	}
	switch runtime.GOOS {
	case "darwin":
		i.ID, i.Name = "macos", "macOS"
		i.Version, i.Kernel, i.Init = output("sw_vers", "-productVersion"), output("uname", "-r"), "launchd"
		i.Sources = []string{"sw_vers", "uname"}
	case "windows":
		i.ID, i.Name, i.Init = "windows", "Windows", "scm"
		i.Version = output("cmd", "/c", "ver")
		i.Sources = []string{"ver"}
	default:
		i.detectUnix()
	}
	i.Elevate = elevate(i.Root)
	i.detectManagers()
	for _, g := range toolTable {
		for _, n := range g.names {
			p, _ := exec.LookPath(n)
			i.Tools = append(i.Tools, Tool{Name: n, Kind: g.kind, Path: p})
		}
	}
	return i
}

func (i *Info) detectUnix() {
	for _, p := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		f, err := os.Open(sys(p))
		if err != nil {
			continue
		}
		m := ParseOSRelease(f)
		f.Close()
		i.ID, i.Like = strings.ToLower(m["ID"]), strings.Fields(strings.ToLower(m["ID_LIKE"]))
		i.Name, i.Version = m["NAME"], m["VERSION_ID"]
		if i.Version == "" {
			i.Version = m["BUILD_ID"]
		}
		i.Sources = append(i.Sources, p)
		break
	}
	// Older or stripped systems: each distribution's own marker file.
	if i.ID == "" {
		for _, m := range [][2]string{
			{"/etc/arch-release", "arch"}, {"/etc/alpine-release", "alpine"}, {"/etc/debian_version", "debian"},
			{"/etc/fedora-release", "fedora"}, {"/etc/redhat-release", "rhel"}, {"/etc/gentoo-release", "gentoo"},
			{"/etc/slackware-version", "slackware"}, {"/etc/openwrt_release", "openwrt"},
		} {
			if exists(m[0]) {
				i.ID, i.Name, i.Version = m[1], m[1], firstLine(m[0])
				i.Sources = append(i.Sources, m[0])
				break
			}
		}
	}
	if k := firstLine("/proc/sys/kernel/osrelease"); k != "" {
		i.Kernel = k
		i.Sources = append(i.Sources, "/proc/sys/kernel/osrelease")
	} else if k := output("uname", "-r"); k != "" {
		i.Kernel = k
		i.Sources = append(i.Sources, "uname")
	}
	if IsTermux() {
		i.ID, i.Name, i.Version, i.Like = "termux", "Termux (Android)", os.Getenv("TERMUX_VERSION"), nil
		i.Env = append(i.Env, "termux")
		i.Sources = append(i.Sources, "$TERMUX_VERSION")
	}
	if i.ID == "" {
		i.ID, i.Name = runtime.GOOS, runtime.GOOS
	}
	if i.Name == "" {
		i.Name = i.ID
	}

	low := strings.ToLower(i.Kernel)
	if strings.Contains(low, "microsoft") || os.Getenv("WSL_DISTRO_NAME") != "" {
		i.Env = append(i.Env, "wsl")
	}
	if exists("/.dockerenv") || exists("/run/.containerenv") || os.Getenv("container") != "" {
		i.Env = append(i.Env, "container")
	}
	if exists("/run/ostree-booted") || i.ID == "nixos" || i.ID == "steamos" {
		i.Env = append(i.Env, "immutable")
	}

	if runtime.GOOS == "linux" {
		i.Libc = "glibc"
		if m, _ := filepath.Glob(sys("/lib/ld-musl-*")); len(m) > 0 {
			i.Libc = "musl"
		}
		if IsTermux() {
			i.Libc = "bionic"
		}
	}
	switch comm := firstLine("/proc/1/comm"); {
	case exists("/run/systemd/system"):
		i.Init = "systemd"
	case exists("/run/openrc"):
		i.Init = "openrc"
	case exists("/run/runit"):
		i.Init = "runit"
	case exists("/run/s6"):
		i.Init = "s6"
	default:
		i.Init = comm
	}
}

// Is reports whether the system is id or derives from it.
func (i *Info) Is(id string) bool {
	if i.ID == id {
		return true
	}
	for _, l := range i.Like {
		if l == id {
			return true
		}
	}
	return false
}

// Has reports whether a program is in PATH.
func Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// elevate picks the command that runs something as root. $SZMELC_ELEVATE wins.
// WinElevate marks, as the first word of a command, a command that needs
// Administrator on Windows. perform strips it and relaunches szmelc elevated.
const WinElevate = "runas"

func elevate(root bool) string {
	if root {
		return ""
	}
	if runtime.GOOS == "windows" {
		return WinElevate
	}
	if e := os.Getenv("SZMELC_ELEVATE"); e != "" {
		return e
	}
	for _, e := range []string{"sudo", "doas", "run0", "pkexec"} {
		if Has(e) {
			return e
		}
	}
	return ""
}
