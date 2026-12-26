package apps

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

// Where an installed copy came from.
const (
	ViaPacman = "pacman" // system package
	ViaCore   = "core"   // built by szmelc install
	ViaPath   = "path"   // found in PATH, installed by other means
	ViaClone  = "clone"  // a git checkout
)

// Status compares what is installed with what is available.
type Status struct {
	App     *catalog.App `json:"-"`
	Name    string       `json:"name"`
	Via     string       `json:"via,omitempty"` // empty: not installed
	Package string       `json:"package,omitempty"`
	Path    string       `json:"path,omitempty"`
	Local   string       `json:"local,omitempty"`
	Remote  string       `json:"remote,omitempty"`
	Update  bool         `json:"update"`
	Differs bool         `json:"differs,omitempty"` // another commit, older or newer is unknown
	Off     bool         `json:"off"`
}

// Installed reports whether a copy was found.
func (s *Status) Installed() bool { return s.Via != "" }

func pacmanPackages() map[string]string {
	m := map[string]string{}
	out, err := exec.Command("pacman", "-Q").Output()
	if err != nil {
		return m
	}
	for _, l := range strings.Split(string(out), "\n") {
		if n, v, ok := strings.Cut(l, " "); ok {
			m[n] = v
		}
	}
	return m
}

// Scan reports the state of every app in the catalog.
func Scan(ctx context.Context, c *catalog.Catalog, st *State) []Status {
	out := Local(c, st)
	var wg sync.WaitGroup
	limit := make(chan struct{}, 8)
	for i := range out {
		s := &out[i]
		if s.Via != ViaCore {
			continue
		}
		a, r := s.App, st.Apps[s.Name]
		wg.Add(1)
		go func() {
			defer wg.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			if r.Tag != "" { // from a release: compare releases, no git needed
				s.Remote = ""
				if latest := LatestRelease(ctx, a.Repo); latest != "" {
					s.Update, s.Remote = latest != r.Tag, strings.TrimPrefix(latest, "v")
				}
				return
			}
			head := remoteHead(ctx, a)
			if head == "" {
				s.Remote = ""
				return
			}
			s.Update = head != r.Commit
			s.Remote = r.Version
			if s.Update {
				s.Remote = short(head)
				if a.Pkg != nil && strings.Contains(a.Pkg.Version, short(head)) {
					s.Remote = a.Pkg.Version
				}
			}
		}()
	}
	wg.Wait()
	return out
}

// Local is Scan without the network: where every app is installed, not
// whether a newer version exists (apps built by Core are never "outdated" here).
func Local(c *catalog.Catalog, st *State) []Status {
	pkgs := pacmanPackages()
	out := make([]Status, len(c.Apps))
	for i := range c.Apps {
		a := &c.Apps[i]
		s := &out[i]
		s.App, s.Name = a, a.Name
		if a.Pkg != nil {
			s.Remote = a.Pkg.Version
		}
		if r, ok := st.Apps[a.Name]; ok {
			s.Via, s.Local, s.Off, s.Path = ViaCore, r.Version, r.Off, appDir(a.Name)
			continue
		}
		for _, n := range a.PackageNames() {
			if v, ok := pkgs[n]; ok {
				s.Via, s.Package, s.Local = ViaPacman, n, v
				// A package that got a new name is an update whatever its version says.
				s.Update = a.Pkg != nil && (n != a.Pkg.Name || catalog.Compare(v, a.Pkg.Version) < 0)
				break
			}
		}
		if s.Via == "" {
			s.findInPath(a)
		}
	}
	return out
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func (s *Status) findInPath(a *catalog.App) {
	for _, b := range a.Programs() {
		p, err := exec.LookPath(b)
		if err != nil {
			continue
		}
		v, ok := identify(p, a)
		if !ok {
			continue
		}
		s.Via, s.Path, s.Local = ViaPath, p, v
		if a.Pkg != nil && v != "" && !strings.Contains(a.Pkg.Version, v) {
			// A bare commit has no order: saying "up to date" or "outdated" would be a guess.
			s.Differs = isHex(v)
			s.Update = !s.Differs && catalog.Compare(v, a.Pkg.Version) < 0
		}
		return
	}
}

func isHex(s string) bool { return len(s) == 7 && strings.Trim(s, "0123456789abcdef") == "" }

// identify decides whether a program with a matching name really is the app.
// It reads the file and never runs it: a name like "ocr" or "termo" may belong
// to something else. Go binaries carry their module path and commit; scripts
// have to mention Szmelc.
func identify(path string, a *catalog.App) (version string, ok bool) {
	if bi, err := buildinfo.ReadFile(path); err == nil {
		if a.Module == "" || !strings.EqualFold(bi.Main.Path, a.Module) {
			return "", false
		}
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" {
				return short(s.Value), true
			}
		}
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v"), true
		}
		return "", true
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	head, _ := io.ReadAll(io.LimitReader(f, 64<<10))
	return "", bytes.HasPrefix(head, []byte("#!")) && bytes.Contains(bytes.ToLower(head), []byte("szmelc"))
}

func remoteHead(ctx context.Context, a *catalog.App) string {
	out, err := git(ctx, "", "ls-remote", a.URL()+".git", "HEAD").Output()
	if err != nil {
		return ""
	}
	sha, _, _ := strings.Cut(string(out), "\t")
	return strings.TrimSpace(sha)
}

// git runs without prompts: a private or missing repository is an error, not a
// question in the middle of a listing.
func git(ctx context.Context, dir string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, "git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return c
}

var skipDirs = map[string]bool{"node_modules": true, "vendor": true, "Trash": true}

// Clones finds git checkouts of Szmelc repositories up to depth levels below
// root. Only .git/config is read.
func Clones(ctx context.Context, root string, depth int) []Status {
	var out []Status
	base := strings.Count(filepath.Clean(root), string(filepath.Separator))
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err != nil || !d.IsDir() {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p != root && (strings.HasPrefix(d.Name(), ".") || skipDirs[d.Name()]) ||
			strings.Count(p, string(filepath.Separator))-base > depth {
			return fs.SkipDir
		}
		b, err := os.ReadFile(filepath.Join(p, ".git", "config"))
		if err != nil {
			return nil
		}
		if i := strings.Index(strings.ToLower(string(b)), "github.com/szmelc-inc/"); i >= 0 {
			name := string(b)[i+len("github.com/szmelc-inc/"):]
			name, _, _ = strings.Cut(name, "\n")
			head, _ := git(ctx, p, "rev-parse", "--short=7", "HEAD").Output()
			out = append(out, Status{Name: strings.TrimSuffix(strings.TrimSpace(name), ".git"), Via: ViaClone, Path: p, Local: strings.TrimSpace(string(head))})
		}
		return fs.SkipDir
	})
	sort.Slice(out, func(a, b int) bool { return out[a].Path < out[b].Path })
	return out
}

// CanBuild says why an app cannot be built here, or nothing when it can.
func CanBuild(a *catalog.App) string {
	switch {
	case !a.RunsOn(runtime.GOOS):
		return "does not support " + runtime.GOOS
	case a.Build == nil:
		return "is only available as an Arch package"
	case runtime.GOOS == "windows" && !known(a.Build.Type):
		return "has no Windows build"
	}
	return ""
}

// Available says whether the app can be had on this system at all: lists show
// only those, plus whatever is already installed.
func Available(a *catalog.App) bool { return availableOn(a, runtime.GOOS) }

func availableOn(a *catalog.App, goos string) bool {
	if !a.RunsOn(goos) {
		return false
	}
	// Without a recipe an app exists only as an Arch package, whatever its os
	// list says, so only Linux can have it (the Pages site agrees). Windows
	// has only what Core can build or download: Go, scripts, and C apps that
	// say they run there (their programs come from a release).
	if a.Build == nil {
		return goos == "linux"
	}
	return goos != "windows" || known(a.Build.Type)
}

// known says whether this version of Core can handle a build type.
func known(t string) bool {
	switch t {
	case "go", "copy", "tree", "make", "cc":
		return true
	}
	return false
}
