// Package catalog knows what Szmelc software exists, how to build it and which
// version is the newest. The list itself is data (catalog.json): adding an app
// means adding a record there, not code.
package catalog

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

//go:embed catalog.json
var embedded []byte

// Where the data comes from. Both are static files: no API, no rate limit.
var (
	AppsURL = envOr("SZMELC_CATALOG_URL", "https://szmelc-inc.github.io/szmelc-core/catalog.json")
	SaurURL = envOr("SZMELC_SAUR_URL", "https://szmelc-inc.github.io/SAUR/packages.json")
	RawURL  = envOr("SZMELC_RAW_URL", "https://raw.githubusercontent.com") // files of repositories (icons)
)

const maxAge = time.Hour

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// Build says how to get programs out of a source checkout.
type Build struct {
	Type string            `json:"type"` // go, copy, make, cc, tree (the whole clone stays, out names scripts in it)
	Out  map[string]string `json:"out"`  // program -> Go package, script, make output, C file or script in the tree
}

// App is one piece of Szmelc software.
type App struct {
	Name   string              `json:"name"`
	Repo   string              `json:"repo"`
	Desc   string              `json:"desc"`
	Title  string              `json:"title,omitempty"`  // name in menus, when the automatic one is wrong
	Icon   string              `json:"icon,omitempty"`   // 256×256 PNG in the app's repository
	TUI    []string            `json:"tui,omitempty"`    // programs that open a full-screen or interactive interface without arguments
	Args   map[string][]string `json:"args,omitempty"`   // program -> arguments its launcher starts it with (its interface, e.g. ["tui"])
	Module string              `json:"module,omitempty"` // Go module path, identifies installed binaries
	Bins   []string            `json:"bins,omitempty"`   // programs, when there is no build recipe
	OS     []string            `json:"os,omitempty"`     // empty: any
	PinOS  bool                `json:"pin_os,omitempty"` // os is set by hand, scripts/osmatrix leaves it alone
	Needs  []string            `json:"needs,omitempty"`  // programs it uses at run time
	Build  *Build              `json:"build,omitempty"`  // absent: only as an Arch package
	Pkg    *Package            `json:"package,omitempty"`
}

// Package is the SAUR build of an app.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Channel string `json:"channel"`
	URL     string `json:"url"`
	Desc    string `json:"description"`
}

// Catalog is the list of apps joined with the newest package versions.
type Catalog struct {
	Apps   []App  `json:"apps"`
	Source string `json:"source"` // online, cache or built-in
}

// URL is the project page.
func (a *App) URL() string { return "https://github.com/" + a.Repo }

// IconURL is where the app's own icon can be downloaded, or "".
func (a *App) IconURL() string {
	if a.Icon == "" {
		return ""
	}
	return RawURL + "/" + a.Repo + "/HEAD/" + a.Icon
}

// Programs lists the commands the app provides.
func (a *App) Programs() []string {
	if a.Build == nil {
		return a.Bins
	}
	var out []string
	for b := range a.Build.Out {
		out = append(out, b)
	}
	sort.Strings(out)
	return out
}

// RunsOn reports whether the app supports an operating system.
func (a *App) RunsOn(goos string) bool {
	for _, o := range a.OS {
		if o == goos {
			return true
		}
	}
	return len(a.OS) == 0
}

// PackageNames are the names the app may have as an Arch package.
func (a *App) PackageNames() []string { return []string{a.Name, a.Name + "-git", a.Name + "-bin"} }

// Find returns the app with this name; package names (foo-git) and program
// names work too, as long as they are unambiguous.
func (c *Catalog) Find(name string) *App {
	name = strings.ToLower(strings.TrimPrefix(name, "saur/"))
	for i := range c.Apps {
		for _, p := range c.Apps[i].PackageNames() {
			if p == name {
				return &c.Apps[i]
			}
		}
	}
	for i := range c.Apps {
		for _, p := range c.Apps[i].Programs() {
			if p == name {
				return &c.Apps[i]
			}
		}
	}
	return nil
}

// CacheDir is where downloaded lists are kept.
func CacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "szmelc-core")
}

// Load returns the catalog. Fresh cached lists are used as they are; otherwise
// they are downloaded, and any failure falls back to the cached and then to the
// built-in list, so it always returns something usable.
func Load(ctx context.Context, refresh bool) (*Catalog, error) {
	var apps, pkgs []byte
	var srcA, srcP string
	var errA, errP error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); apps, srcA, errA = fetch(ctx, AppsURL, "catalog.json", refresh) }()
	go func() { defer wg.Done(); pkgs, srcP, errP = fetch(ctx, SaurURL, "packages.json", refresh) }()
	wg.Wait()

	c, err := parse(apps)
	if err != nil {
		if c, err = parse(embedded); err != nil {
			return nil, err
		}
		srcA = "built-in"
	}
	c.Source = srcA
	if srcP != "online" && srcA == "online" {
		c.Source = srcP
	}
	if c.Source == "" {
		c.Source = "built-in"
	}
	var list []Package
	if json.Unmarshal(pkgs, &list) == nil {
		c.join(list)
	}
	return c, errors.Join(errA, errP)
}

func parse(b []byte) (*Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if len(c.Apps) == 0 {
		return nil, errors.New("empty catalog")
	}
	for _, a := range c.Apps {
		if err := a.check(); err != nil {
			return nil, err
		}
	}
	return &c, nil
}

// iconPath: a PNG by a path that needs no escaping in a URL.
var iconPath = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*\.png$`)

// check refuses records that could reach outside their own directory or be
// taken for an option: the list comes from the network.
// launchArg is a launcher argument that needs no quoting anywhere.
var launchArg = regexp.MustCompile(`^-{0,2}[A-Za-z0-9_][A-Za-z0-9_.,=+-]*$`)

func (a *App) check() error {
	plain := func(s string) bool {
		return s != "" && s[0] != '-' && s[0] != '.' && !strings.ContainsAny(s, "/\\ \t\n:")
	}
	owner, repo, ok := strings.Cut(a.Repo, "/")
	if !plain(a.Name) || !ok || !plain(owner) || !plain(repo) {
		return fmt.Errorf("catalog: bad record %q", a.Name)
	}
	if a.Title != "" && (strings.Trim(a.Title, ". ") == "" || strings.ContainsFunc(a.Title, unicode.IsControl)) {
		return fmt.Errorf("catalog: %s: bad title %q", a.Name, a.Title)
	}
	if a.Icon != "" && (!iconPath.MatchString(a.Icon) || !filepath.IsLocal(filepath.FromSlash(a.Icon))) {
		return fmt.Errorf("catalog: %s: bad icon %q", a.Name, a.Icon)
	}
	for _, p := range a.Programs() {
		if !plain(p) {
			return fmt.Errorf("catalog: %s: bad program name %q", a.Name, p)
		}
	}
	for p, args := range a.Args {
		if !slices.Contains(a.Programs(), p) || len(args) == 0 {
			return fmt.Errorf("catalog: %s: args for %q, which is not one of its programs", a.Name, p)
		}
		for _, arg := range args {
			// Launchers put them in desktop entries, sh, Windows command lines
			// and PowerShell: plain words only.
			if !launchArg.MatchString(arg) {
				return fmt.Errorf("catalog: %s: bad launcher argument %q", a.Name, arg)
			}
		}
	}
	if a.Build != nil {
		for _, src := range a.Build.Out {
			if src == "" || src[0] == '-' || !filepath.IsLocal(filepath.FromSlash(src)) {
				return fmt.Errorf("catalog: %s: bad path %q", a.Name, src)
			}
		}
	}
	return nil
}

// join attaches stable packages to apps and adds packages the catalog has no
// record of yet, so a new SAUR package shows up without a release of Core.
func (c *Catalog) join(list []Package) {
	for i := range list {
		p := list[i]
		if p.Channel != "stable" {
			continue
		}
		hit := false
		for n := range c.Apps {
			for _, name := range c.Apps[n].PackageNames() {
				if name == p.Name {
					c.Apps[n].Pkg, hit = &p, true
				}
			}
		}
		repo := strings.TrimSuffix(strings.TrimPrefix(p.URL, "https://github.com/"), ".git")
		// Core manages itself (install, update and uninstall without a name).
		if hit || p.Name == "szmelc" || strings.Count(repo, "/") != 1 {
			continue
		}
		a := App{Name: strings.TrimSuffix(p.Name, "-git"), Repo: repo, Desc: p.Desc, OS: []string{"linux"}, Pkg: &p}
		if a.check() == nil {
			c.Apps = append(c.Apps, a)
		}
	}
	sort.Slice(c.Apps, func(a, b int) bool { return c.Apps[a].Name < c.Apps[b].Name })
}

func fetch(ctx context.Context, url, name string, refresh bool) ([]byte, string, error) {
	file := filepath.Join(CacheDir(), name)
	st, err := os.Stat(file)
	if err == nil && !refresh && time.Since(st.ModTime()) < maxAge {
		if b, err := os.ReadFile(file); err == nil {
			return b, "cache", nil
		}
	}
	b, err := Get(ctx, url)
	if err == nil && !json.Valid(b) {
		err = fmt.Errorf("%s: not JSON", url)
	}
	if err != nil {
		old, rerr := os.ReadFile(file)
		if rerr != nil {
			return nil, "", err
		}
		return old, "cache", err
	}
	if os.MkdirAll(CacheDir(), 0o755) == nil {
		_ = WriteFile(file, b, 0o644)
	}
	return b, "online", nil
}

// WriteFile replaces a file atomically.
func WriteFile(path string, b []byte, mode os.FileMode) error {
	t, err := os.CreateTemp(filepath.Dir(path), ".szmelc-*")
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	_, err = t.Write(b)
	if err = errors.Join(err, t.Chmod(mode), t.Close()); err != nil {
		return err
	}
	return os.Rename(t.Name(), path)
}

const maxBody = 64 << 20

// Get downloads a URL.
func Get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "szmelc-core")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if len(b) > maxBody {
		return nil, fmt.Errorf("%s: too large", url)
	}
	return b, err
}

// Android has no /etc/resolv.conf and keeps its certificates elsewhere, so a
// static binary needs to be told about both.
func init() {
	if !platform.IsTermux() {
		return
	}
	prefix := os.Getenv("PREFIX")
	if cert := prefix + "/etc/tls/cert.pem"; os.Getenv("SSL_CERT_FILE") == "" {
		if _, err := os.Stat(cert); err == nil {
			os.Setenv("SSL_CERT_FILE", cert)
		}
	}
	if _, err := os.Stat("/etc/resolv.conf"); err == nil {
		return
	}
	server := "1.1.1.1"
	if b, err := os.ReadFile(prefix + "/etc/resolv.conf"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[0] == "nameserver" {
				server = f[1]
				break
			}
		}
	}
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(server, "53"))
	}}
}
