package platform

import (
	"context"
	"strings"
	"testing"
)

func withRoot(t *testing.T, dir string) {
	t.Helper()
	old := Root
	Root = "testdata/" + dir
	t.Cleanup(func() { Root = old })
}

func byName(rs []Repo) map[string]Repo {
	m := map[string]Repo{}
	for _, r := range rs {
		m[r.Name] = r
	}
	return m
}

func TestPacmanConf(t *testing.T) {
	withRoot(t, "arch")
	rs := pacmanRepoList([]string{"yay"})
	m := byName(rs)
	for name, want := range map[string]string{"core": "enabled", "extra": "enabled", "chaotic-aur": "enabled", "saur": "enabled",
		"homebrew-local": "enabled", "multilib": "disabled", "saur-ex": "available", "aur": "enabled"} {
		if m[name].State != want {
			t.Errorf("%s: state %q, want %q", name, m[name].State, want)
		}
	}
	// Include'd mirror lists are followed; commented servers are not counted.
	if m["core"].Servers != 2 || m["chaotic-aur"].Servers != 1 || m["saur"].Servers != 1 {
		t.Errorf("servers: core %d chaotic %d saur %d", m["core"].Servers, m["chaotic-aur"].Servers, m["saur"].Servers)
	}
	if m["core"].Kind != "official" || m["chaotic-aur"].Kind != "third-party" || m["saur"].Kind != "szmelc" || m["homebrew-local"].Kind != "custom" {
		t.Errorf("kinds: %+v", m)
	}
	if _, ok := m["core-testing"]; ok {
		t.Error("disabled testing repositories are noise")
	}
	if _, ok := m["repo-name"]; ok {
		t.Error("an example from the stock file is not a repository")
	}
	if m["multilib"].URL == "" || m["saur-ex"].Add == nil || strings.Join(m["saur-ex"].Add, " ") != "repo add saur-ex" {
		t.Errorf("hints: %+v %+v", m["multilib"], m["saur-ex"])
	}
	if !strings.Contains(m["aur"].Note, "yay") || rs[len(rs)-1].Name != "aur" {
		t.Errorf("aur: %+v", m["aur"])
	}
	if a := byName(pacmanRepoList(nil))["aur"]; a.State != "available" {
		t.Errorf("aur without helper: %+v", a)
	}
}

func TestPacmanConfMissing(t *testing.T) {
	withRoot(t, "nothing-here")
	if rs := pacmanRepoList(nil); rs != nil {
		t.Errorf("no pacman.conf: %v", rs)
	}
}

func TestAptSources(t *testing.T) {
	withRoot(t, "debian")
	m := byName(aptRepoList())
	for name, want := range map[string]string{
		"http://deb.debian.org/debian bookworm":                        "enabled",
		"http://security.debian.org/debian-security bookworm-security": "enabled",
		"https://ppa.example/ubuntu jammy":                             "enabled",
		"https://download.docker.com/linux/debian bookworm":            "enabled",
		"https://old.example/debian stable":                            "disabled",
	} {
		if m[name].State != want {
			t.Errorf("%s: %q, want %q", name, m[name].State, want)
		}
	}
	if len(m) != 5 {
		t.Errorf("deb-src must not be listed: %v", m)
	}
	if m["https://download.docker.com/linux/debian bookworm"].Note != "stable" {
		t.Errorf("components: %+v", m)
	}
}

func TestIniRepos(t *testing.T) {
	withRoot(t, "fedora")
	m := byName(iniList("/etc/yum.repos.d/*.repo")(context.Background(), nil))
	if m["fedora"].State != "enabled" || m["fedora-debuginfo"].State != "disabled" || m["fedora-debuginfo"].URL != "https://dl.example/debug" {
		t.Errorf("%+v", m)
	}
}

func TestParseVersion(t *testing.T) {
	for in, want := range map[string]string{
		" .--.                  Pacman v7.0.0 - libalpm v15.0.0\n":         "7.0.0",
		"go version go1.23.4 linux/amd64":                                  "1.23.4",
		"Debian 'dpkg' package management program version 1.22.6 (amd64).": "1.22.6",
		"yay v12.3.5 - libalpm v14.0.0":                                    "12.3.5",
		"openjdk version \"21.0.1\" 2023-10-17":                            "21.0.1",
		"git version 2.47.0-rc1":                                           "2.47.0-rc1",
		"nothing numeric here":                                             "nothing numeric here",
	} {
		if got := ParseVersion(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Language and display-only managers must never take part in installs,
// updates or the choice of the primary manager.
func TestKinds(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range mgrTable {
		if seen[d.name] {
			t.Errorf("%s twice", d.name)
		}
		seen[d.name] = true
		if k, _ := KindOf(d.name); k == "" || d.bins == "" {
			t.Errorf("%s: no kind or program", d.name)
		}
	}
	for _, s := range managerTable {
		k, ok := KindOf(s.name)
		if !ok {
			t.Errorf("%s is in managerTable but not shown", s.name)
		}
		if k == KindLanguage {
			t.Errorf("%s: a language manager in managerTable", s.name)
		}
	}
	for _, want := range []string{"pacman", "apt", "dpkg", "rpm", "yay", "pikaur", "flatpak", "snap", "nix", "brew", "winget", "scoop",
		"choco", "pip", "pipx", "uv", "npm", "pnpm", "yarn", "bun", "cargo", "go", "gem", "composer", "cabal", "stack", "nimble", "luarocks", "conda", "mamba"} {
		if !seen[want] {
			t.Errorf("%s missing", want)
		}
	}
	// a full upgrade stays -Syu; szmelc update uses -Syy saur/NAME instead.
	if got := strings.Join(managerTable[0].upgrade, " "); got != "-Syu" {
		t.Errorf("pacman upgrade: %s", got)
	}
}

func TestToolTable(t *testing.T) {
	kinds := map[string]bool{}
	for _, g := range toolTable {
		kinds[g.kind] = true
	}
	for _, k := range []string{"download", "vcs", "build", "runtime", "container", "archive", "verify", "extra"} {
		if !kinds[k] {
			t.Errorf("tool kind %s missing", k)
		}
	}
}

func TestProbeSmoke(t *testing.T) {
	ctx := context.Background()
	for _, m := range Probe(ctx, &Info{Elevate: "sudo"}) {
		if m.Name == "" || m.Path == "" || m.Kind == "" {
			t.Errorf("incomplete: %+v", m)
		}
	}
	for _, d := range ProbeTools(ctx) {
		if d.Path == "" && d.Version != "" {
			t.Errorf("version of a missing tool: %+v", d)
		}
	}
}
