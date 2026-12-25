package platform

import (
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Kind groups package managers by what they manage.
type Kind string

const (
	KindSystem    Kind = "system"    // the distribution's own
	KindAUR       Kind = "aur"       // helpers that build from the Arch User Repository
	KindUniversal Kind = "universal" // work next to any distribution
	KindWindows   Kind = "windows"
	KindLanguage  Kind = "language" // libraries and tools of one language
)

// Kinds lists the kinds in display order.
var Kinds = []Kind{KindSystem, KindAUR, KindUniversal, KindWindows, KindLanguage}

// probeTimeout bounds every program Probe starts.
const probeTimeout = 2 * time.Second

// CmdLine is a command a manager would run, elevated when it needs root.
type CmdLine struct {
	Op   string   `json:"op"` // install, remove, upgrade
	Argv []string `json:"argv"`
}

// Repo is one repository, remote or tap of a package manager.
type Repo struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind,omitempty"`   // official, testing, third-party, szmelc, custom, aur
	State   string   `json:"state"`            // enabled, disabled, available (known, not set up)
	Source  string   `json:"source,omitempty"` // file it comes from
	Servers int      `json:"servers,omitempty"`
	Note    string   `json:"note,omitempty"`
	URL     string   `json:"url,omitempty"`
	Add     []string `json:"add,omitempty"` // szmelc arguments that add it
}

// ManagerDetail is everything known about one package manager.
type ManagerDetail struct {
	Name     string    `json:"name"`
	Kind     Kind      `json:"kind"`
	Path     string    `json:"path"`
	Primary  bool      `json:"primary,omitempty"`
	Version  string    `json:"version,omitempty"`
	Packages int       `json:"packages"` // installed packages, -1 when not counted
	Repos    []Repo    `json:"repos,omitempty"`
	Commands []CmdLine `json:"commands,omitempty"`
}

// ToolDetail is a helper program with its version; Path is empty when missing.
type ToolDetail struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

// mgrDef describes how to look at one manager. It is display knowledge only:
// what szmelc installs with lives in managerTable.
type mgrDef struct {
	name  string
	kind  Kind
	bins  string                              // program names, first found wins
	ver   string                              // version arguments, "" = --version, "-" = none
	count func(context.Context) int           // installed packages or nil
	repos func(context.Context, *Info) []Repo // nil = none
}

var pacmanForeign = lineCount(0, "pacman", "-Qmq")

// mgrTable lists every manager worth showing. Language managers live here
// only: they never take part in installs, updates or the primary choice.
var mgrTable = []mgrDef{
	{"pacman", KindSystem, "pacman", "-V", lineCount(0, "pacman", "-Qq"), func(_ context.Context, i *Info) []Repo { return pacmanRepoList(aurHelpers(i)) }},
	{"apt", KindSystem, "apt-get", "", dpkgCount, func(context.Context, *Info) []Repo { return aptRepoList() }},
	{"dpkg", KindSystem, "dpkg", "", dpkgCount, nil},
	{"rpm", KindSystem, "rpm", "", lineCount(0, "rpm", "-qa"), nil},
	{"dnf", KindSystem, "dnf", "", lineCount(0, "rpm", "-qa"), iniList("/etc/yum.repos.d/*.repo")},
	{"yum", KindSystem, "yum", "", lineCount(0, "rpm", "-qa"), iniList("/etc/yum.repos.d/*.repo")},
	{"zypper", KindSystem, "zypper", "", lineCount(0, "rpm", "-qa"), iniList("/etc/zypp/repos.d/*.repo")},
	{"apk", KindSystem, "apk", "", lineCount(0, "apk", "info"), lineList("/etc/apk/repositories", "")},
	{"xbps", KindSystem, "xbps-install", "", lineCount(0, "xbps-query", "-l"), xbpsList},
	{"emerge", KindSystem, "emerge", "", nil, iniList("/etc/portage/repos.conf/*.conf")},
	{"eopkg", KindSystem, "eopkg", "", nil, nil},
	{"opkg", KindSystem, "opkg", "", lineCount(0, "opkg", "list-installed"), lineList("/etc/opkg/distfeeds.conf", "src/gz ")},
	{"pkg", KindSystem, "pkg", "", nil, nil},
	{"pkg_add", KindSystem, "pkg_add", "-", lineCount(0, "pkg_info", "-q"), nil},
	{"port", KindSystem, "port", "version", nil, nil},

	{"yay", KindAUR, "yay", "", pacmanForeign, nil},
	{"paru", KindAUR, "paru", "", pacmanForeign, nil},
	{"pikaur", KindAUR, "pikaur", "", pacmanForeign, nil},
	{"trizen", KindAUR, "trizen", "", pacmanForeign, nil},
	{"aura", KindAUR, "aura", "", pacmanForeign, nil},

	{"flatpak", KindUniversal, "flatpak", "", lineCount(0, "flatpak", "list", "--columns=application"), flatpakList},
	{"snap", KindUniversal, "snap", "", lineCount(1, "snap", "list"), nil},
	{"nix", KindUniversal, "nix", "", lineCount(0, "nix-env", "-q"), nixList},
	{"brew", KindUniversal, "brew", "", lineCount(0, "brew", "list", "--formula", "-1"), brewList},
	{"am", KindUniversal, "am", "", nil, nil},
	{"appman", KindUniversal, "appman", "", nil, nil},

	{"winget", KindWindows, "winget", "", nil, nil},
	{"scoop", KindWindows, "scoop", "", nil, nil},
	{"choco", KindWindows, "choco", "", lineCount(0, "choco", "list", "-l", "-r"), nil},

	{"pip", KindLanguage, "pip pip3", "", lineCount(0, "pip", "list", "--format=freeze", "--disable-pip-version-check"), nil},
	{"pipx", KindLanguage, "pipx", "", lineCount(0, "pipx", "list", "--short"), nil},
	{"uv", KindLanguage, "uv", "", lineCountIf(func(l string) bool { return !strings.HasPrefix(l, "-") }, "uv", "tool", "list"), nil},
	{"npm", KindLanguage, "npm", "", lineCount(1, "npm", "ls", "-g", "--depth=0", "--parseable"), nil},
	{"pnpm", KindLanguage, "pnpm", "", nil, nil},
	{"yarn", KindLanguage, "yarn", "", nil, nil},
	{"bun", KindLanguage, "bun", "", nil, nil},
	{"cargo", KindLanguage, "cargo", "", lineCountIf(func(l string) bool { return !strings.HasPrefix(l, " ") }, "cargo", "install", "--list"), nil},
	{"go", KindLanguage, "go", "version", nil, nil},
	{"gem", KindLanguage, "gem", "", lineCount(0, "gem", "list", "--no-versions"), nil},
	{"composer", KindLanguage, "composer", "", nil, nil},
	{"cabal", KindLanguage, "cabal", "", nil, nil},
	{"stack", KindLanguage, "stack", "", nil, nil},
	{"nimble", KindLanguage, "nimble", "", nil, nil},
	{"luarocks", KindLanguage, "luarocks", "", lineCount(0, "luarocks", "list", "--porcelain"), nil},
	{"conda", KindLanguage, "conda", "", lineCountIf(func(l string) bool { return !strings.HasPrefix(l, "#") }, "conda", "list", "-q"), nil},
	{"mamba", KindLanguage, "mamba", "", nil, nil},
}

// KindOf returns the kind of a package manager known by name.
func KindOf(name string) (Kind, bool) {
	for n := range mgrTable {
		if mgrTable[n].name == name {
			return mgrTable[n].kind, true
		}
	}
	return "", false
}

// ManagerNames lists every package manager Probe knows.
func ManagerNames() []string {
	out := make([]string, len(mgrTable))
	for n := range mgrTable {
		out[n] = mgrTable[n].name
	}
	return out
}

func (d *mgrDef) find() string {
	for _, b := range strings.Fields(d.bins) {
		if p, err := exec.LookPath(b); err == nil {
			return p
		}
	}
	return ""
}

// aurHelpers returns the AUR helpers found in PATH.
func aurHelpers(*Info) []string {
	var out []string
	for _, n := range []string{"yay", "paru", "pikaur", "trizen", "aura"} {
		if Has(n) {
			out = append(out, n)
		}
	}
	return out
}

// Probe looks at every known package manager that is installed: version,
// package count, repositories and the commands szmelc would run. Every program
// it starts is stopped after two seconds; the managers are probed in parallel.
func Probe(ctx context.Context, i *Info) []ManagerDetail {
	var out []ManagerDetail
	var defs []*mgrDef
	for n := range mgrTable {
		if p := mgrTable[n].find(); p != "" {
			defs = append(defs, &mgrTable[n])
			out = append(out, ManagerDetail{Name: mgrTable[n].name, Kind: mgrTable[n].kind, Path: p, Packages: -1})
		}
	}
	var wg sync.WaitGroup
	for n, d := range defs {
		m := &out[n]
		if i != nil {
			for k := range i.Managers {
				if i.Managers[k].Name == d.name {
					m.Primary = i.Managers[k].Primary
					m.Commands = commands(i, &i.Managers[k])
				}
			}
		}
		wg.Add(3)
		go func() { defer wg.Done(); m.Version = versionOf(ctx, m.Path, d.ver) }()
		go func() {
			defer wg.Done()
			if d.count != nil {
				m.Packages = d.count(ctx)
			}
		}()
		go func() {
			defer wg.Done()
			if d.repos != nil {
				m.Repos = d.repos(ctx, i)
			}
		}()
	}
	wg.Wait()
	rank := func(k Kind) int {
		for n, c := range Kinds {
			if c == k {
				return n
			}
		}
		return len(Kinds)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if ra, rb := rank(out[a].Kind), rank(out[b].Kind); ra != rb {
			return ra < rb
		}
		return out[a].Primary && !out[b].Primary
	})
	return out
}

// commands shows what an install, a removal and an upgrade would run.
func commands(i *Info, m *Manager) []CmdLine {
	var out []CmdLine
	for _, o := range []struct {
		name string
		op   Op
		pkg  []string
	}{{"install", Install, []string{"<pkg>"}}, {"remove", Remove, []string{"<pkg>"}}, {"upgrade", Upgrade, nil}} {
		if c := i.Command(m, o.op, false, o.pkg...); c != nil {
			out = append(out, CmdLine{o.name, c})
		}
	}
	return out
}

var versionRe = regexp.MustCompile(`\d+(?:\.\d+)+(?:[-+~][0-9A-Za-z.+~_-]*)?`)

// ParseVersion picks the first version number out of a program's output, or
// the first line when there is none.
func ParseVersion(out string) string {
	if v := versionRe.FindString(out); v != "" {
		return strings.TrimRight(v, ".,;:-")
	}
	l, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if r := []rune(l); len(r) > 40 {
		l = string(r[:40])
	}
	return l
}

// run starts a program with the probe timeout and returns what it printed.
func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.WaitDelay = 300 * time.Millisecond
	b, err := c.CombinedOutput()
	return string(b), err
}

func versionOf(ctx context.Context, path, arg string) string {
	if arg == "-" {
		return ""
	}
	if arg == "" {
		arg = "--version"
	}
	out, err := run(ctx, path, arg)
	if err != nil { // a failing program only counts when it still printed a version
		return versionRe.FindString(out)
	}
	return ParseVersion(out)
}

// lineCount counts the lines a command prints, minus skip header lines.
func lineCount(skip int, argv ...string) func(context.Context) int {
	f := lineCountIf(nil, argv...)
	return func(ctx context.Context) int {
		if n := f(ctx); n >= 0 {
			return max(0, n-skip)
		}
		return -1
	}
}

func lineCountIf(keep func(string) bool, argv ...string) func(context.Context) int {
	return func(ctx context.Context) int {
		out, err := run(ctx, argv[0], argv[1:]...)
		if err != nil {
			return -1
		}
		n := 0
		for _, l := range strings.Split(out, "\n") {
			if strings.TrimSpace(l) != "" && (keep == nil || keep(l)) {
				n++
			}
		}
		return n
	}
}

func dpkgCount(ctx context.Context) int {
	out, err := run(ctx, "dpkg-query", "-f", ".\n", "-W")
	if err != nil {
		return -1
	}
	return strings.Count(out, ".\n")
}

// --- tools ------------------------------------------------------------------

// versionArgs are the tools that do not answer --version.
var versionArgs = map[string]string{"unzip": "-v", "tmux": "-V", "openssl": "version", "go": "version", "java": "-version",
	"sh": "-", "dash": "-", "7z": "-", "fetch": "-", "shasum": "-", "pwsh": "--version"}

// ProbeTools finds every helper tool of the tool table and asks for its
// version. Missing tools are listed with an empty Path.
func ProbeTools(ctx context.Context) []ToolDetail {
	var out []ToolDetail
	for _, g := range toolTable {
		for _, n := range g.names {
			p, _ := exec.LookPath(n)
			out = append(out, ToolDetail{Name: n, Kind: g.kind, Path: p})
		}
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for n := range out {
		if out[n].Path == "" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			out[n].Version = versionOf(ctx, out[n].Path, versionArgs[out[n].Name])
		}()
	}
	wg.Wait()
	return out
}

// --- repositories -----------------------------------------------------------

func rel(p string) string { return strings.TrimPrefix(p, Root) }

var (
	pacKnown   = map[string]bool{"core": true, "extra": true, "multilib": true}
	pacTesting = map[string]bool{"core-testing": true, "extra-testing": true, "multilib-testing": true, "testing": true,
		"community-testing": true, "gnome-unstable": true, "kde-unstable": true}
	pacOff = regexp.MustCompile(`^#\s*\[([A-Za-z0-9_.+-]+)\]\s*$`)
)

func pacmanKind(name string) string {
	switch {
	case pacKnown[name] || name == "community":
		return "official"
	case pacTesting[name]:
		return "testing"
	case name == "chaotic-aur":
		return "third-party"
	case strings.HasPrefix(name, "saur"):
		return "szmelc"
	}
	return "custom"
}

// pacmanRepoList reads /etc/pacman.conf, follows every Include (mirror lists
// and config snippets alike) and adds the well-known repositories that are not
// enabled. aur lists the AUR helpers found; the AUR itself is not a pacman
// repository, so it is shown as reachable through them.
func pacmanRepoList(aur []string) []Repo {
	var out []*Repo
	byName := map[string]*Repo{}
	var walk func(path string, cur **Repo, depth int)
	walk = func(path string, cur **Repo, depth int) {
		for _, l := range lines(path) {
			l = strings.TrimSpace(l)
			if m := section.FindStringSubmatch(l); m != nil && !strings.HasPrefix(l, "#") {
				if m[1] == "options" {
					*cur = nil
					continue
				}
				r := byName[m[1]]
				if r == nil {
					r = &Repo{Name: m[1], Kind: pacmanKind(m[1]), Source: rel(path)}
					byName[m[1]], out = r, append(out, r)
				}
				r.State, r.Note = "enabled", ""
				*cur = r
				continue
			}
			if m := pacOff.FindStringSubmatch(l); m != nil && byName[m[1]] == nil && (pacmanKind(m[1]) == "official" || pacmanKind(m[1]) == "third-party" || pacmanKind(m[1]) == "szmelc") {
				r := &Repo{Name: m[1], Kind: pacmanKind(m[1]), State: "disabled", Source: rel(path)}
				byName[m[1]], out = r, append(out, r)
				continue
			}
			k, v, ok := strings.Cut(l, "=")
			if !ok || strings.HasPrefix(l, "#") {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "server":
				if *cur != nil {
					(*cur).Servers++
				}
			case "include":
				if depth < 6 {
					m, _ := filepath.Glob(sys(strings.TrimSpace(v)))
					for _, f := range m {
						walk(f, cur, depth+1)
					}
				}
			}
		}
	}
	var cur *Repo
	walk(sys("/etc/pacman.conf"), &cur, 0)
	if len(out) == 0 {
		return nil
	}
	hints := []Repo{
		{Name: "multilib", Note: "32-bit libraries: uncomment [multilib] and its Include in /etc/pacman.conf", URL: "https://wiki.archlinux.org/title/Official_repositories#multilib"},
		{Name: "chaotic-aur", Note: "prebuilt AUR packages, follow the upstream instructions", URL: "https://aur.chaotic.cx/"},
		{Name: "saur", Note: "signed Szmelc packages", Add: []string{"repo", "add", "saur"}},
		{Name: "saur-ex", Note: "experimental Szmelc packages", Add: []string{"repo", "add", "saur-ex"}},
	}
	for _, h := range hints {
		h.Kind = pacmanKind(h.Name)
		if r := byName[h.Name]; r != nil {
			if r.State == "disabled" {
				r.Note, r.URL, r.Add = h.Note, h.URL, h.Add
			}
			continue
		}
		h.State = "available"
		o := h
		out = append(out, &o)
	}
	res := make([]Repo, 0, len(out)+1)
	for _, r := range out {
		res = append(res, *r)
	}
	aurRepo := Repo{Name: "aur", Kind: "aur", State: "enabled", URL: "https://aur.archlinux.org",
		Note: "not a pacman repository, reachable via " + strings.Join(aur, ", ")}
	if len(aur) == 0 {
		aurRepo.State, aurRepo.Note = "available", "not a pacman repository, install an AUR helper such as yay or paru"
	}
	return append(res, aurRepo)
}

// aptRepoList reads sources.list, *.list and deb822 *.sources files.
func aptRepoList() []Repo {
	var out []Repo
	files := []string{"/etc/apt/sources.list"}
	m, _ := filepath.Glob(sys("/etc/apt/sources.list.d/*.list"))
	for _, f := range m {
		files = append(files, rel(f))
	}
	for _, f := range files {
		for _, l := range lines(sys(f)) {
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
				out = append(out, Repo{Name: fs[n] + " " + fs[n+1], State: "enabled", Source: f, Note: strings.Join(fs[min(n+2, len(fs)):], " ")})
			}
		}
	}
	m, _ = filepath.Glob(sys("/etc/apt/sources.list.d/*.sources"))
	for _, f := range m {
		var uris, suites, comps []string
		var types []string
		on := true
		flush := func() {
			deb := len(types) == 0
			for _, t := range types {
				deb = deb || t == "deb"
			}
			for _, u := range uris {
				for _, s := range suites {
					if deb {
						st := "enabled"
						if !on {
							st = "disabled"
						}
						out = append(out, Repo{Name: u + " " + s, State: st, Source: rel(f), Note: strings.Join(comps, " ")})
					}
				}
			}
			uris, suites, comps, types, on = nil, nil, nil, nil, true
		}
		for _, l := range lines(f) {
			k, v, _ := strings.Cut(l, ":")
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "":
				if strings.TrimSpace(l) == "" {
					flush()
				}
			case "types":
				types = strings.Fields(v)
			case "uris":
				uris = strings.Fields(v)
			case "suites":
				suites = strings.Fields(v)
			case "components":
				comps = strings.Fields(v)
			case "enabled":
				on = !strings.EqualFold(strings.TrimSpace(v), "no")
			}
		}
		flush()
	}
	return out
}

// iniList reads .repo style files with their enabled state.
func iniList(glob string) func(context.Context, *Info) []Repo {
	return func(context.Context, *Info) []Repo {
		var out []Repo
		files, _ := filepath.Glob(sys(glob))
		for _, f := range files {
			var cur *Repo
			flush := func() {
				if cur != nil && cur.Name != "DEFAULT" {
					out = append(out, *cur)
				}
			}
			for _, l := range lines(f) {
				l = strings.TrimSpace(l)
				if m := section.FindStringSubmatch(l); m != nil && !strings.HasPrefix(l, "#") {
					flush()
					cur = &Repo{Name: m[1], State: "enabled", Source: rel(f)}
					continue
				}
				k, v, ok := strings.Cut(l, "=")
				if !ok || cur == nil || strings.HasPrefix(l, "#") {
					continue
				}
				k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
				switch k {
				case "enabled":
					if v == "0" || strings.EqualFold(v, "false") {
						cur.State = "disabled"
					}
				case "baseurl", "metalink", "mirrorlist", "location":
					if cur.URL == "" {
						cur.URL, _, _ = strings.Cut(v, " ")
					}
				case "name":
					cur.Note = v
				}
			}
			flush()
		}
		return out
	}
}

// lineList reads files with one repository per line.
func lineList(file, prefix string) func(context.Context, *Info) []Repo {
	return func(context.Context, *Info) []Repo {
		var out []Repo
		for _, l := range lines(sys(file)) {
			l = strings.TrimSpace(l)
			if l == "" || l[0] == '#' {
				continue
			}
			l = strings.TrimPrefix(l, prefix)
			r := Repo{Name: l, State: "enabled", Source: file}
			if f := strings.Fields(l); prefix != "" && len(f) == 2 {
				r.Name, r.URL = f[0], f[1]
			}
			out = append(out, r)
		}
		return out
	}
}

func xbpsList(context.Context, *Info) []Repo {
	var out []Repo
	for _, l := range globLines("/usr/share/xbps.d/*.conf", "/etc/xbps.d/*.conf") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "repository="); ok {
			out = append(out, Repo{Name: v, State: "enabled", URL: v})
		}
	}
	return out
}

func flatpakList(ctx context.Context, _ *Info) []Repo {
	var out []Repo
	o, _ := run(ctx, "flatpak", "remotes", "--columns=name,options")
	for _, l := range strings.Split(o, "\n") {
		f := strings.Split(strings.TrimSpace(l), "\t")
		if f[0] == "" {
			continue
		}
		r := Repo{Name: f[0], Kind: "remote", State: "enabled"}
		if len(f) > 1 {
			r.Note = strings.TrimSpace(f[1])
			if strings.Contains(f[1], "disabled") {
				r.State = "disabled"
			}
		}
		out = append(out, r)
	}
	return out
}

func brewList(ctx context.Context, _ *Info) []Repo {
	var out []Repo
	o, _ := run(ctx, "brew", "tap")
	for _, l := range strings.Fields(o) {
		out = append(out, Repo{Name: l, Kind: "tap", State: "enabled"})
	}
	return out
}

func nixList(ctx context.Context, _ *Info) []Repo {
	var out []Repo
	o, _ := run(ctx, "nix-channel", "--list")
	for _, l := range strings.Split(o, "\n") {
		if f := strings.Fields(l); len(f) >= 2 {
			out = append(out, Repo{Name: f[0], Kind: "channel", State: "enabled", URL: f[1]})
		}
	}
	return out
}
