package platform

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func tree(t *testing.T, files map[string]string) {
	Root = t.TempDir()
	t.Cleanup(func() { Root = "" })
	for p, s := range files {
		p = filepath.Join(Root, p)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func eq(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRepos(t *testing.T) {
	tree(t, map[string]string{
		"/etc/pacman.conf":                     "[options]\n#[testing]\n[core]\n[saur]\n",
		"/etc/apt/sources.list":                "# deb x y z\ndeb [arch=amd64 signed-by=/k] http://a stable main\ndeb-src http://a stable main\n",
		"/etc/apt/sources.list.d/d.sources":    "Types: deb\nURIs: http://d\nSuites: trixie trixie-updates\n\nEnabled: no\nURIs: http://off\nSuites: x\n",
		"/etc/yum.repos.d/f.repo":              "[fedora]\nenabled=1\n[debug]\nenabled=0\n[last]\nname=x\n",
		"/etc/apk/repositories":                "http://m/v3/main\n#http://m/edge\n",
		"/usr/share/xbps.d/00-repository.conf": "repository=http://v\n",
	})
	eq(t, pacmanRepos(), "core", "saur")
	eq(t, aptRepos(), "http://a stable", "http://d trixie", "http://d trixie-updates")
	eq(t, iniRepos("/etc/yum.repos.d/*.repo")(), "fedora", "last")
	eq(t, lineRepos("/etc/apk/repositories", "")(), "http://m/v3/main")
	eq(t, xbpsRepos(), "http://v")
}

func TestSystemNames(t *testing.T) {
	tree(t, map[string]string{"/etc/os-release": "NAME=\"Linux Mint\"\nID=linuxmint\nID_LIKE=\"ubuntu debian\"\nVERSION_ID='22'\n"})
	var i Info
	i.detectUnix()
	if i.Name != "Linux Mint" || i.Version != "22" || !i.Is("debian") {
		t.Errorf("%+v", i)
	}
	tree(t, map[string]string{"/etc/alpine-release": "3.20.1\n"})
	i = Info{}
	i.detectUnix()
	if i.ID != "alpine" || i.Version != "3.20.1" {
		t.Errorf("no os-release: %+v", i)
	}
}

func TestCommand(t *testing.T) {
	i := &Info{Elevate: "doas"}
	for n := range managerTable {
		s := &managerTable[n]
		m := &Manager{Name: s.name, spec: s}
		c := i.Command(m, Install, true, "foo")
		if len(c) < 2 || c[len(c)-1] != "foo" || (c[0] == "doas") != s.root {
			t.Errorf("%s: %q", s.name, c)
		}
	}
	apt := &managerTable[1]
	if c := i.Command(&Manager{spec: apt}, Remove, false, "a"); strings.Join(c, " ") != "doas apt-get remove a" {
		t.Error(c)
	}
}
