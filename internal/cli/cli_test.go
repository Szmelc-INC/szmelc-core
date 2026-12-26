package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

func run(args ...string) (string, error) {
	var b bytes.Buffer
	r := NewRoot(&App{Out: &b, Err: &b, In: strings.NewReader("")})
	r.SetArgs(append([]string{"--no-color"}, args...))
	err := r.ExecuteContext(context.Background())
	return b.String(), err
}

func TestHelpIsComplete(t *testing.T) {
	out, err := run("help")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"Find", "Manage", "System", "Agent", "Setup", "install", "uninstall", "update", "toggle", "repo", "detect", "agent", "mcp", "--json", "--dry-run"} {
		if !strings.Contains(out, w) {
			t.Errorf("help lacks %q", w)
		}
	}
	for _, l := range strings.Split(out, "\n") {
		if len(l) > 100 {
			t.Errorf("too long: %q", l)
		}
	}
}

func TestDropSection(t *testing.T) {
	const conf = "[options]\nA=1\n\n# Szmelc\n[saur]\nSigLevel = Required\nServer = x\n\n# my repo\n[mine]\nServer = y\n"
	got, ok := dropSection(conf, "saur")
	want := "[options]\nA=1\n\n# Szmelc\n\n# my repo\n[mine]\nServer = y\n"
	if !ok || got != want {
		t.Errorf("got %q", got)
	}
	if got, ok := dropSection(conf, "nope"); ok || got != conf {
		t.Error("changed a file without the section")
	}
	if got, _ := dropSection(conf, "mine"); !strings.HasSuffix(got, "Server = x\n\n# my repo\n") {
		t.Errorf("last section: %q", got)
	}
}

func TestGap(t *testing.T) {
	for _, c := range [][3]string{
		{"r31.732296b-1", "r35.7732158-1", "4 commits behind"}, {"r1.a-1", "r2.b-1", "1 commit behind"},
		{"0.1.1", "17.04.0", "update available"}, {"1.0.r3.abc", "2.0.r5.abc", "update available"},
	} {
		if g := Gap(apps.Status{Local: c[0], Remote: c[1], Update: true}); g != c[2] {
			t.Errorf("%v: %q", c, g)
		}
	}
}

func TestGapOfARenamedPackage(t *testing.T) {
	app := &catalog.App{Pkg: &catalog.Package{Name: "termo"}}
	if g := Gap(apps.Status{App: app, Package: "termo-git", Local: "r32.1b8613a-1", Remote: "0.1.0-1", Update: true}); g != "now called termo" {
		t.Error(g)
	}
}

func TestShellHookKeepsTheRestAndLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the home directory comes from USERPROFILE there, and links need extra rights")
	}
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("ZDOTDIR", "")
	real := filepath.Join(h, "dotfiles-zshrc")
	const before = "alias a=b\n"
	const block = hookStart + "\nx\n" + hookEnd + "\n"
	if err := os.WriteFile(real, []byte(before+block+"# end\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(h, ".zshrc")); err != nil {
		t.Fatal(err)
	}
	if _, on := shellHook(); !on {
		t.Fatal("block not seen")
	}
	if err := setShellHook(false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(real)
	st, _ := os.Stat(real)
	if string(b) != before+"# end\n" || st.Mode().Perm() != 0o600 {
		t.Errorf("%q %v", b, st.Mode())
	}
	if l, _ := os.Readlink(filepath.Join(h, ".zshrc")); l != real {
		t.Error("the link was replaced by a file")
	}
}

func TestQuote(t *testing.T) {
	if g := quote([]string{"a", "b c", "it's", ""}); g != `a 'b c' 'it'\''s' ''` {
		t.Error(g)
	}
}

func TestPacmanUpdate(t *testing.T) {
	p := &platform.Info{Elevate: "sudo"}
	s := apps.Status{Name: "termo", Package: "termo-git", Via: apps.ViaPacman,
		App: &catalog.App{Name: "termo", Pkg: &catalog.Package{Name: "termo"}}}
	got := strings.Join(pacmanUpdate(p, []string{saurName(s), saurName(apps.Status{Package: "szmelc"})}, true), " ")
	if want := "sudo pacman -Syy --noconfirm saur/termo saur/szmelc"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMonitorNewList(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if out, err := run("monitor", "new", "rig"); err != nil || !strings.Contains(out, "rig.json") {
		t.Fatalf("monitor new: %v %s", err, out)
	}
	if _, err := run("monitor", "new", "rig"); err == nil {
		t.Error("monitor new overwrote an existing layout")
	}
	if _, err := run("monitor", "new", "../evil"); err == nil {
		t.Error("monitor new accepted a path as a name")
	}
	if out, _ := run("monitor", "list"); !strings.Contains(out, "rig") {
		t.Errorf("monitor list: %s", out)
	}
	if _, err := run("tui", "nope"); err == nil || !strings.Contains(err.Error(), "unknown view") {
		t.Errorf("tui with a bad view: %v", err)
	}
}
