package apps

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

// Launchers: every installed program gets an entry in the system's menu (the
// Start Menu folder "Szmelc" on Windows, the "Szmelc" menu and app search on
// Linux, ~/Applications/Szmelc on macOS) and, if wanted, on the desktop, with
// its proper name, an icon, its description and the user's home as working
// directory. A launcher of a command-line tool opens a terminal and keeps it
// open after the program ends; otherwise a tool that prints its usage would
// flash and vanish. Programs the catalog lists under "tui" have an interface of
// their own, so their terminal closes with them, and so does Core's. So do
// programs the catalog gives launcher arguments under "args" (cr0 ui,
// szmelc-router tui): without them they would only print their usage.
//
// What was created is kept in launchers.json, so remove and fix touch only
// files that szmelc made. Apps whose launchers were removed by hand are kept
// there too, so that fix does not bring them back.

// CoreName is the app name of Szmelc Core's own launcher.
const CoreName = "szmelc"

// Launcher is one menu entry that starts one program.
type Launcher struct {
	App     string   `json:"app"`     // catalog name; CoreName is Core itself
	Program string   `json:"program"` // the command
	Name    string   `json:"name"`    // shown in menus
	Desc    string   `json:"desc,omitempty"`
	URL     string   `json:"url,omitempty"`  // project page
	Icon    string   `json:"icon,omitempty"` // where the app's own icon came from; empty: drawn
	Target  string   `json:"target"`         // absolute path of the program
	Args    []string `json:"args,omitempty"` // arguments the program is started with
	Hold    bool     `json:"hold"`           // keep the terminal open after the program ends
	Desktop bool     `json:"desktop"`        // also a shortcut on the desktop
	Files   []string `json:"files,omitempty"`

	art []byte // the icon downloaded from Icon
}

// Key identifies a launcher: one per program.
func (l *Launcher) Key() string { return l.App + "/" + l.Program }

// Problem says what is wrong with a created launcher, or "".
func (l *Launcher) Problem() string {
	if _, err := os.Stat(l.Target); err != nil {
		return "program missing: " + l.Target
	}
	for _, f := range l.Files {
		if _, err := os.Lstat(f); err != nil {
			return "file missing: " + f
		}
	}
	return ""
}

// AppTitle is how menus call an app: its title in the catalog, if it has one;
// the repository's name when it only spells the app's name differently
// (CommanDOS, BashArmor, Agentic-101); otherwise the name with capitals (Termo,
// Szmelc Router; CDVD and LFN have no vowels, so they are read as letters).
func AppTitle(a *catalog.App) string {
	if a.Title != "" {
		return a.Title
	}
	base := path.Base(a.Repo)
	flat := func(s string) string { return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(s)) }
	if a.Repo != "" && flat(base) == flat(a.Name) && base != strings.ToLower(base) {
		var b strings.Builder
		rs := []rune(base)
		for i, r := range rs {
			// Words, not dashes, except before a number: Modern Shell, Agentic-101.
			if r == '-' && i+1 < len(rs) && !unicode.IsDigit(rs[i+1]) {
				r = ' '
			}
			b.WriteRune(r)
		}
		return b.String()
	}
	return pretty(a.Name)
}

func pretty(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	for i, w := range words {
		if !strings.ContainsAny(strings.ToLower(w), "aeiouy") {
			words[i] = strings.ToUpper(w)
		} else {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// ForApp returns the launchers an installed app should have, one for each of
// its programs that can be found. An app that is switched off has none.
func ForApp(s Status) []Launcher {
	a := s.App
	if a == nil || !s.Installed() || s.Off || s.Via == ViaClone {
		return nil
	}
	progs := a.Programs()
	var out []Launcher
	for _, p := range progs {
		target := findProgram(s, p)
		if target == "" {
			continue
		}
		name := AppTitle(a)
		if len(progs) > 1 {
			name += " · " + p
		}
		out = append(out, Launcher{App: a.Name, Program: p, Name: name, Desc: a.Desc, URL: a.URL(), Icon: a.IconURL(),
			Target: target, Args: a.Args[p], Hold: !slices.Contains(a.TUI, p) && len(a.Args[p]) == 0})
	}
	return out
}

// findProgram is where an installed program is: Core's own bin directory for
// the apps it built, otherwise wherever PATH has it.
func findProgram(s Status, prog string) string {
	if s.Via == ViaCore {
		for _, n := range names(prog) {
			p := filepath.Join(BinDir(), n)
			if _, err := os.Stat(p); err == nil && !strings.HasSuffix(n, ".shim") {
				return p
			}
		}
	}
	if s.Via == ViaPath && filepath.Base(s.Path) == exe(prog) {
		return s.Path
	}
	if p, err := exec.LookPath(prog); err == nil {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
	}
	return ""
}

// CoreLauncher is the launcher of Szmelc Core itself, at path.
func CoreLauncher(path string) Launcher {
	return Launcher{App: CoreName, Program: CoreName, Name: "Szmelc Core", URL: "https://" + Module,
		Desc: "Find, install, update and switch Szmelc software", Target: path}
}

// CorePath is the installed Szmelc Core a launcher should start, or "" when
// only a temporary or development copy runs.
func CorePath() string {
	if self, err := Self(); err == nil && InstalledSelf(self) {
		return self
	}
	if p, err := exec.LookPath(CoreName); err == nil && IsCore(p) {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
	}
	// Installed, but its directory is not in PATH (yet).
	for _, d := range []string{BinDir(), SystemBin()} {
		if p := filepath.Join(d, exe(CoreName)); IsCore(p) {
			return p
		}
	}
	return ""
}

// Wanted are the launchers of every installed app, and of Core when core is
// its path.
func Wanted(statuses []Status, core string) []Launcher {
	var out []Launcher
	if core != "" {
		out = append(out, CoreLauncher(core))
	}
	for _, s := range statuses {
		out = append(out, ForApp(s)...)
	}
	return out
}

func manifestPath() string { return filepath.Join(DataDir(), "launchers.json") }

type manifest struct {
	Launchers []Launcher `json:"launchers"`
	Skip      []string   `json:"skip,omitempty"` // apps whose launchers were removed by hand
}

func loadManifest() (manifest, error) {
	var m manifest
	b, err := os.ReadFile(manifestPath())
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil {
		return m, fmt.Errorf("%s: %w", manifestPath(), err)
	}
	return m, nil
}

// LoadLaunchers lists the launchers szmelc created.
func LoadLaunchers() ([]Launcher, error) {
	m, err := loadManifest()
	return m.Launchers, err
}

// Skipped lists the apps whose launchers were removed by hand.
func Skipped() []string {
	m, _ := loadManifest()
	return m.Skip
}

// editManifest changes the manifest under the lock.
func editManifest(f func(*manifest)) error {
	unlock, err := lock(manifestPath())
	if err != nil {
		return err
	}
	defer unlock()
	m, err := loadManifest()
	if err != nil {
		return err
	}
	f(&m)
	if len(m.Launchers) == 0 && len(m.Skip) == 0 {
		if err := os.Remove(manifestPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	slices.SortFunc(m.Launchers, func(a, b Launcher) int { return strings.Compare(a.Key(), b.Key()) })
	slices.Sort(m.Skip)
	m.Skip = slices.Compact(m.Skip)
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return catalog.WriteFile(manifestPath(), append(b, '\n'), 0o644)
}

// CreateLaunchers writes the files of the launchers, replacing older ones of
// the same programs, and remembers them; their apps are no longer skipped. It
// returns the created launchers.
func CreateLaunchers(ls []Launcher) ([]Launcher, error) {
	if len(ls) == 0 {
		return nil, nil
	}
	d, err := launchDirs()
	if err != nil {
		return nil, err
	}
	old, err := LoadLaunchers()
	if err != nil {
		return nil, err
	}
	made, err := writeLaunchers(runtime.GOOS, d, withIcons(ls))
	for _, f := range leftovers(old, made) {
		_ = os.RemoveAll(f)
	}
	if e := editManifest(func(m *manifest) {
		m.Launchers = slices.DeleteFunc(m.Launchers, func(c Launcher) bool {
			return slices.ContainsFunc(made, func(l Launcher) bool { return l.Key() == c.Key() })
		})
		m.Launchers = append(m.Launchers, made...)
		m.Skip = slices.DeleteFunc(m.Skip, func(app string) bool { return slices.ContainsFunc(made, OfApps(app)) })
	}); e != nil {
		err = errors.Join(err, e)
	}
	finishMenu(runtime.GOOS, d)
	return made, err
}

// leftovers are the files that launchers made again had under an old name. The
// comparison ignores case, because Windows and macOS do: there "CDVD.lnk" is
// the file just written as "cDvD.lnk".
func leftovers(old, made []Launcher) []string {
	var out []string
	for _, o := range old {
		if !slices.ContainsFunc(made, func(m Launcher) bool { return m.Key() == o.Key() }) {
			continue
		}
		for _, f := range o.Files {
			if !slices.ContainsFunc(made, func(m Launcher) bool { return containsFold(m.Files, f) }) {
				out = append(out, f)
			}
		}
	}
	return out
}

// RemoveLaunchers deletes the files of the launchers that match and forgets
// them; skip remembers their apps as removed by hand. It returns the removed
// launchers.
func RemoveLaunchers(match func(Launcher) bool, skip bool) ([]Launcher, error) {
	ls, err := LoadLaunchers()
	if err != nil {
		return nil, err
	}
	var gone []Launcher
	var errs error
	for _, l := range ls {
		if !match(l) {
			continue
		}
		for _, f := range l.Files {
			if err := os.RemoveAll(f); err != nil {
				errs = errors.Join(errs, err)
			}
		}
		gone = append(gone, l)
	}
	if len(gone) == 0 {
		return nil, errs
	}
	if err := editManifest(func(m *manifest) {
		m.Launchers = slices.DeleteFunc(m.Launchers, func(c Launcher) bool {
			return slices.ContainsFunc(gone, func(g Launcher) bool { return g.Key() == c.Key() })
		})
		if skip {
			for _, g := range gone {
				m.Skip = append(m.Skip, g.App)
			}
		}
	}); err != nil {
		errs = errors.Join(errs, err)
	}
	if d, err := launchDirs(); err == nil {
		finishMenu(runtime.GOOS, d)
	}
	return gone, errs
}

// OfApps matches the launchers of the named apps (CoreName for Core).
func OfApps(names ...string) func(Launcher) bool {
	return func(l Launcher) bool { return slices.Contains(names, l.App) }
}

// Plan compares the wanted launchers with the created ones: which to create
// (new, changed or broken) and which to remove (their app is gone). Skipped
// apps get none; a launcher that had a desktop shortcut keeps it.
func Plan(want, have []Launcher, skip []string) (create, remove []Launcher) {
	want = slices.DeleteFunc(slices.Clone(want), OfApps(skip...))
	for _, w := range want {
		i := slices.IndexFunc(have, func(h Launcher) bool { return h.Key() == w.Key() })
		if i < 0 {
			create = append(create, w)
			continue
		}
		h := have[i]
		w.Desktop = w.Desktop || h.Desktop
		if h.Name != w.Name || h.Desc != w.Desc || h.Icon != w.Icon || h.Target != w.Target || !slices.Equal(h.Args, w.Args) || h.Hold != w.Hold || h.Desktop != w.Desktop || h.Problem() != "" {
			create = append(create, w)
		}
	}
	for _, h := range have {
		if !slices.ContainsFunc(want, func(w Launcher) bool { return w.Key() == h.Key() }) {
			remove = append(remove, h)
		}
	}
	return create, remove
}

// fileName makes a launcher name safe as a file name on every system.
func fileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '-'
		}
		return r
	}, s)
	return strings.TrimRight(s, ". ")
}
