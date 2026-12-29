package catalog

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

func TestCompare(t *testing.T) {
	vs := []string{"0.1.1", "17.04.0", "1.0", "1.0.1", "1.0a", "1.0-1", "1.0-2", "1:0.1", "r83.7b42cf2-1", "r84.0000000-1",
		"0.1.0.r34.e0873fb-1", "0.1.0.r40.a0873fb-1", "0.1.0", "1.0..1", "1.0.", "1.0.a", "1.05", "1.5", "Linux.r8.g5e4d9e1-1"}
	_, err := exec.LookPath("vercmp")
	for _, a := range vs {
		for _, b := range vs {
			got := sign(Compare(a, b))
			if got != -sign(Compare(b, a)) {
				t.Errorf("Compare(%q, %q) is not antisymmetric", a, b)
			}
			if err != nil {
				continue
			}
			out, _ := exec.Command("vercmp", a, b).Output()
			want := map[string]int{"-1": -1, "0": 0, "1": 1}[strings.TrimSpace(string(out))]
			if got != want {
				t.Errorf("Compare(%q, %q) = %d, vercmp says %d", a, b, got, want)
			}
		}
	}
	if Compare("0.1.1", "17.04.0") >= 0 || Compare("v0.1.1", "0.1.1") != 0 {
		t.Error("basic ordering is wrong")
	}
}

func TestPublishedCatalogIsCurrent(t *testing.T) {
	b, err := os.ReadFile("../../docs/catalog.json")
	if err != nil || !bytes.Equal(b, embedded) {
		t.Fatal("docs/catalog.json differs from internal/catalog/catalog.json: run make docs")
	}
	c, err := parse(embedded)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range c.Apps {
		for _, p := range a.TUI {
			if !slices.Contains(a.Programs(), p) {
				t.Errorf("%s: tui names %q, which is not one of its programs", a.Name, p)
			}
		}
	}
}

// Without arguments wrapi is the server; its launcher opens the chat, which
// starts the service when it is not running.
func TestWrapiLauncherOpensTheChat(t *testing.T) {
	c, err := parse(embedded)
	if err != nil {
		t.Fatal(err)
	}
	a := c.Find("wrapi")
	if a == nil || a.Title != "WrAPI" || a.Icon == "" || !slices.Equal(a.Args["wrapi"], []string{"chat"}) {
		t.Errorf("wrapi: %+v", a)
	}
}

// Without arguments ultui prints its usage and fails; its launcher opens the tour.
func TestUltuiLauncherOpensTheDemo(t *testing.T) {
	c, err := parse(embedded)
	if err != nil {
		t.Fatal(err)
	}
	a := c.Find("ultui")
	if a == nil || a.Icon == "" || a.Module != "github.com/Szmelc-INC/ultimate-tui" || !slices.Equal(a.Args["ultui"], []string{"demo"}) {
		t.Errorf("ultui: %+v", a)
	}
	if a := c.Find("interlace"); a == nil || a.Icon == "" || !slices.Contains(a.TUI, "interlace") {
		t.Errorf("interlace: %+v", a)
	}
}

// The app keeps the name of its package, agentic-101; its repository and Go
// module are called Agentic. centrala has an interface of its own.
func TestAgenticHasCentrala(t *testing.T) {
	c, err := parse(embedded)
	if err != nil {
		t.Fatal(err)
	}
	a := c.Find("centrala")
	if a == nil || a.Name != "agentic-101" || a.Title != "Agentic" || a.Repo != "Szmelc-INC/Agentic" || a.Module != "github.com/Szmelc-INC/Agentic" ||
		a.Build.Out["centrala"] != "./cmd/centrala" || !slices.Contains(a.TUI, "centrala") {
		t.Errorf("centrala: %+v", a)
	}
}

func TestCheckRefusesEscapes(t *testing.T) {
	for _, a := range []App{
		{Name: "../x", Repo: "a/b"}, {Name: "x", Repo: "a/b/c"}, {Name: "-x", Repo: "a/b"}, {Name: "x", Repo: "a"},
		{Name: "x", Repo: "a/b", Build: &Build{Type: "copy", Out: map[string]string{"x": "../../etc/passwd"}}},
		{Name: "x", Repo: "a/b", Build: &Build{Type: "copy", Out: map[string]string{"../x": "x"}}},
		{Name: "x", Repo: "a/b", Title: "a\nExec=sh"}, {Name: "x", Repo: "a/b", Title: ".. "},
		{Name: "x", Repo: "a/b", Icon: "../../c/d/HEAD/i.png"}, {Name: "x", Repo: "a/b", Icon: "/i.png"},
		{Name: "x", Repo: "a/b", Icon: "i.svg"}, {Name: "x", Repo: "a/b", Icon: "i.png?x=.png"},
		{Name: "x", Repo: "a/b", Build: &Build{Type: "go", Out: map[string]string{"x": "-toolexec=sh"}}},
		{Name: "x", Repo: "a/b", Args: map[string][]string{"y": {"tui"}}}, {Name: "x", Repo: "a/b", Args: map[string][]string{"x": {}}},
		{Name: "x", Repo: "a/b", Args: map[string][]string{"x": {"a b"}}}, {Name: "x", Repo: "a/b", Args: map[string][]string{"x": {"$(id)"}}},
		{Name: "x", Repo: "a/b", Args: map[string][]string{"x": {"%f"}}}, {Name: "x", Repo: "a/b", Args: map[string][]string{"x": {"a'b"}}},
	} {
		if a.check() == nil {
			t.Errorf("accepted %+v", a)
		}
	}
}

func TestCheckAccepts(t *testing.T) {
	a := App{Name: "cr0", Repo: "Szmelc-INC/CR0N0S", Title: "CR0N0S · zażółć", Icon: "packaging/icon.png",
		Build: &Build{Type: "go", Out: map[string]string{"cr0": "./cmd/cr0"}}, Args: map[string][]string{"cr0": {"ui", "--view=jobs"}}}
	if err := a.check(); err != nil {
		t.Error(err)
	}
	if got := a.IconURL(); got != RawURL+"/Szmelc-INC/CR0N0S/HEAD/packaging/icon.png" {
		t.Errorf("IconURL = %s", got)
	}
}

func TestLoad(t *testing.T) {
	up := true
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		if r.URL.Path == "/p" {
			w.Write([]byte(`[{"name":"foo-git","version":"r2.abc-1","channel":"stable","url":"https://github.com/o/foo"},
				{"name":"new","version":"1-1","channel":"stable","url":"https://github.com/o/new"},
				{"name":"foo-git-ex","version":"r9-1","channel":"experimental","url":"https://github.com/o/foo"}]`))
			return
		}
		w.Write([]byte(`{"apps":[{"name":"foo","repo":"o/foo","build":{"type":"go","out":{"foocmd":"."}}}]}`))
	}))
	defer s.Close()
	oa, op := AppsURL, SaurURL
	AppsURL, SaurURL = s.URL+"/a", s.URL+"/p"
	defer func() { AppsURL, SaurURL = oa, op }()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	c, err := Load(context.Background(), false)
	if err != nil || c.Source != "online" || len(c.Apps) != 2 {
		t.Fatalf("%+v %v", c, err)
	}
	for _, n := range []string{"foo", "foo-git", "foocmd", "saur/foo"} {
		if a := c.Find(n); a == nil || a.Pkg == nil || a.Pkg.Version != "r2.abc-1" {
			t.Errorf("Find(%q) = %+v", n, a)
		}
	}
	up = false
	if c, err = Load(context.Background(), true); err == nil || c.Source != "cache" || len(c.Apps) != 2 {
		t.Errorf("offline with cache: %+v %v", c, err)
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	if c, err = Load(context.Background(), false); err == nil || c.Source != "built-in" || len(c.Apps) < 20 {
		t.Errorf("offline without cache: %+v %v", c, err)
	}
}
