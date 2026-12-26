package platform

import (
	"strings"
	"testing"
)

func argvs(p DepPlan) []string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, strings.Join(s.Argv, " ")+" <- "+strings.Join(s.Tools, ","))
	}
	return out
}

func none(string) bool { return false }

func TestPlanDepsWindows(t *testing.T) {
	// sernicord on a fresh Windows: Git Bash comes with Git, so one package for both.
	p := Synthetic("windows", false, "winget", "scoop").PlanDeps([]string{"bash", "git", "node", "pnpm", "pacman"}, none)
	want := []string{
		"runas winget install --exact --id Git.Git --accept-package-agreements --accept-source-agreements <- bash,git",
		"runas winget install --exact --id OpenJS.NodeJS.LTS --accept-package-agreements --accept-source-agreements <- node",
		"runas winget install --exact --id pnpm.pnpm --accept-package-agreements --accept-source-agreements --scope machine <- pnpm",
	}
	if got := argvs(p); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("steps:\n%s", strings.Join(got, "\n"))
	}
	if len(p.Unknown) != 1 || p.Unknown[0] != "pacman" || p.Via["node"] != "winget OpenJS.NodeJS.LTS" {
		t.Errorf("unknown %v, via %v", p.Unknown, p.Via)
	}
	// Administrator already: no relaunch marker.
	if got := Synthetic("windows", true, "winget").PlanDeps([]string{"go"}, none).Steps[0].Argv[0]; got != "winget" {
		t.Errorf("as Administrator: %s", got)
	}
}

func TestPlanDepsWindowsFallbacks(t *testing.T) {
	// scoop runs as the user, choco needs Administrator.
	got := argvs(Synthetic("windows", false, "scoop", "choco").PlanDeps([]string{"node", "bash", "git"}, none))
	if len(got) != 1 || got[0] != "scoop install nodejs-lts git <- node,bash,git" {
		t.Errorf("scoop: %v", got)
	}
	got = argvs(Synthetic("windows", false, "choco").PlanDeps([]string{"go", "jq"}, none))
	if len(got) != 1 || got[0] != "runas choco install -y golang jq <- go,jq" {
		t.Errorf("choco: %v", got)
	}
	// No manager at all: pnpm still has its own installer.
	p := Synthetic("windows", false).PlanDeps([]string{"pnpm", "node"}, none)
	if len(p.Steps) != 1 || p.Steps[0].Argv[0] != "powershell" || len(p.Unknown) != 1 || p.Unknown[0] != "node" {
		t.Errorf("no manager: %v, unknown %v", argvs(p), p.Unknown)
	}
}

func TestPlanDepsLinux(t *testing.T) {
	has := func(s string) bool { return s == "curl" }
	p := Synthetic("linux", false, "apt").PlanDeps([]string{"go", "node", "pnpm", "cc", "pw-dump", "pacman", "node"}, has)
	want := []string{
		"sudo apt-get install -y golang-go nodejs gcc pipewire-bin <- go,node,cc,pw-dump",
		"sh -c curl -fsSL https://get.pnpm.io/install.sh | sh - <- pnpm",
	}
	if got := argvs(p); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("apt:\n%s", strings.Join(got, "\n"))
	}
	if len(p.Unknown) != 1 || p.Unknown[0] != "pacman" {
		t.Errorf("unknown: %v", p.Unknown)
	}
	got := argvs(Synthetic("linux", true, "pacman", "yay", "flatpak").PlanDeps([]string{"node", "pnpm", "gh", "wpctl"}, none))
	if len(got) != 1 || got[0] != "pacman -S --needed --noconfirm nodejs pnpm github-cli wireplumber <- node,pnpm,gh,wpctl" {
		t.Errorf("pacman: %v", got)
	}
	// Neither curl nor wget, and no manager has pnpm: nothing to do.
	if p := Synthetic("linux", false, "dnf").PlanDeps([]string{"pnpm"}, none); len(p.Steps) != 0 || len(p.Unknown) != 1 {
		t.Errorf("dnf without curl: %v %v", argvs(p), p.Unknown)
	}
	// The native manager first, others after.
	got = argvs(Synthetic("darwin", false, "brew", "nix").PlanDeps([]string{"node", "pw-dump"}, none))
	if strings.Join(got, "\n") != "brew install node <- node\nnix profile install nixpkgs#pipewire <- pw-dump" {
		t.Errorf("brew+nix:\n%s", strings.Join(got, "\n"))
	}
}

func TestPackageForKeepsOldNames(t *testing.T) {
	for _, c := range [][3]string{
		{"apt", "go", "golang-go"}, {"apk", "cc", "build-base"}, {"winget", "git", "Git.Git"}, {"nix", "gpg", "nixpkgs#gnupg"},
		{"pacman", "gpg", "gnupg"}, {"zypper", "gpg", "gpg2"}, {"winget", "unmapped", "unmapped"}, {"apt", "git", "git"},
	} {
		m := &Synthetic("linux", true, c[0]).Managers[0]
		if got := m.PackageFor(c[1]); got != c[2] {
			t.Errorf("%s %s: %s, want %s", c[0], c[1], got, c[2])
		}
	}
}
