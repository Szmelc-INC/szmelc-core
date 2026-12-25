package sysinfo

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Probes are what running programs tells: GPU names, versions, package
// counts. They are collected apart from Info and merged into it, so a UI can
// show the fast part first.
type Probes struct {
	GPUNames     map[string]string // PCI slot → name
	ShellVersion string
	Packages     []PkgSet
	Runtimes     []Runtime
}

// Part selects what Probe runs.
type Part int

const (
	ProbeHardware Part = 1 << iota
	ProbeSoftware
	ProbePackages
	All = ProbeHardware | ProbeSoftware | ProbePackages
)

// Timeout bounds every program Probe runs.
var Timeout = 2 * time.Second

// run returns what a program prints on stdout and stderr (java -version
// writes to stderr), or "" when it fails or is missing.
func run(ctx context.Context, name string, args ...string) string {
	return exe(ctx, true, name, args...)
}

// stdout is run without stderr, for output that is counted.
func stdout(ctx context.Context, name string, args ...string) string {
	return exe(ctx, false, name, args...)
}

func exe(ctx context.Context, both bool, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var b []byte
	var err error
	if both {
		b, err = cmd.CombinedOutput()
	} else {
		b, err = cmd.Output()
	}
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func have(name string) bool { _, err := exec.LookPath(name); return err == nil }

// managers count installed packages: command, arguments, header lines.
var managers = []struct {
	name, cmd string
	args      []string
	skip      int
}{
	{"pacman", "pacman", []string{"-Qq"}, 0},
	{"dpkg", "dpkg-query", []string{"-f", ".\n", "-W"}, 0},
	{"rpm", "rpm", []string{"-qa"}, 0},
	{"apk", "apk", []string{"info"}, 0},
	{"xbps", "xbps-query", []string{"-l"}, 0},
	{"emerge", "qlist", []string{"-I"}, 0},
	{"nix", "nix-store", []string{"-qR", "/run/current-system/sw"}, 0},
	{"flatpak", "flatpak", []string{"list"}, 0},
	{"snap", "snap", []string{"list"}, 1},
	{"brew", "brew", []string{"list", "-1"}, 0},
	{"pkg", "pkg", []string{"info", "-q"}, 0},
	{"winget", "winget", []string{"list", "--disable-interactivity"}, 2},
	{"scoop", "scoop", []string{"list"}, 2},
}

// runtimes are language toolchains: name, program, version arguments.
var runtimes = [][]string{
	{"Go", "go", "version"}, {"Python", "python3", "--version"}, {"Node.js", "node", "--version"}, {"Deno", "deno", "--version"},
	{"Bun", "bun", "--version"}, {"Rust", "rustc", "--version"}, {"Java", "java", "-version"}, {"GCC", "gcc", "--version"},
	{"Clang", "clang", "--version"}, {"Zig", "zig", "version"}, {"Ruby", "ruby", "--version"}, {"Perl", "perl", "-e", "print $^V"},
	{"PHP", "php", "--version"}, {"Lua", "lua", "-v"}, {".NET", "dotnet", "--version"},
}

// Probe runs the programs of the selected parts concurrently.
func Probe(ctx context.Context, i *Info, what Part) Probes {
	var p Probes
	var mu sync.Mutex
	var wg sync.WaitGroup
	do := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	if what&ProbeHardware != 0 && len(i.Hardware.GPUs) > 0 && have("lspci") {
		do(func() {
			names := map[string]string{}
			for slot, d := range parseLspci(run(ctx, "lspci", "-mm")) {
				names[slot] = d.Device
			}
			mu.Lock()
			p.GPUNames = names
			mu.Unlock()
		})
	}
	if what&ProbeSoftware != 0 {
		if sh := i.Software.Shell; sh != "" && have(sh) {
			do(func() {
				arg := "--version"
				if sh == "pwsh" {
					arg = "-Version"
				}
				v := ""
				if sh != "dash" && sh != "sh" {
					v = versionOf(run(ctx, sh, arg))
				}
				mu.Lock()
				p.ShellVersion = v
				mu.Unlock()
			})
		}
		for _, r := range runtimes {
			path, err := exec.LookPath(r[1])
			if err != nil {
				continue
			}
			do(func() {
				v := versionOf(strings.TrimPrefix(run(ctx, path, r[2:]...), "v"))
				mu.Lock()
				p.Runtimes = append(p.Runtimes, Runtime{Name: r[0], Version: v, Path: filepath.Dir(path)})
				mu.Unlock()
			})
		}
	}
	if what&ProbePackages != 0 {
		for _, m := range managers {
			if !have(m.cmd) {
				continue
			}
			do(func() {
				n := countLines(stdout(ctx, m.cmd, m.args...), m.skip)
				if n == 0 {
					return
				}
				mu.Lock()
				p.Packages = append(p.Packages, PkgSet{m.name, n})
				mu.Unlock()
			})
		}
	}
	wg.Wait()
	order := func(name string) int {
		for k, m := range managers {
			if m.name == name {
				return k
			}
		}
		for k, r := range runtimes {
			if r[0] == name {
				return k
			}
		}
		return 0
	}
	slices.SortFunc(p.Packages, func(a, b PkgSet) int { return order(a.Manager) - order(b.Manager) })
	slices.SortFunc(p.Runtimes, func(a, b Runtime) int { return order(a.Name) - order(b.Name) })
	return p
}

// Merge puts probe results into the info.
func (i *Info) Merge(p Probes) {
	for k := range i.Hardware.GPUs {
		g := &i.Hardware.GPUs[k]
		if n := p.GPUNames[g.Slot]; n != "" {
			g.Name = n
		}
	}
	if p.ShellVersion != "" {
		i.Software.ShellVersion = p.ShellVersion
	}
	if p.Packages != nil {
		i.Software.Packages = p.Packages
	}
	if p.Runtimes != nil {
		i.Software.Runtimes = p.Runtimes
	}
}

// Apply puts a live sample into the info.
func (i *Info) Apply(l Live) {
	if !l.Supported {
		return
	}
	i.Host.Uptime, i.Host.Load, i.Hardware.Memory = l.Uptime, l.Load, l.Memory
	if l.Batteries != nil {
		i.Hardware.Batteries = l.Batteries
	}
	if l.Root != nil {
		for k := range i.Hardware.Mounts {
			if m := &i.Hardware.Mounts[k]; m.Path == "/" {
				m.Size, m.Used, m.Free = l.Root.Size, l.Root.Used, l.Root.Free
			}
		}
	}
}
