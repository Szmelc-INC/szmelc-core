package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/platform"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// Finding is one thing szmelc fix looked at.
type Finding struct {
	Area    string `json:"area"` // core, path, shell, app, package, deps, launchers, files
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail,omitempty"`  // what was found
	Fix     string `json:"fix,omitempty"`     // what szmelc fix does about it
	Hint    string `json:"hint,omitempty"`    // what to do by hand, when fix cannot
	Program string `json:"program,omitempty"` // deps: the missing program

	steps []step
	users []string // deps: the apps that need the program
	build bool     // deps: a rebuild needs it
}

// Fixable reports whether szmelc fix can repair it.
func (f Finding) Fixable() bool { return !f.OK && (len(f.steps) > 0 || f.Program != "") }

// needs gathers the programs apps lack, for depSteps.
type needs struct {
	list  []string
	users map[string][]string
	build map[string]bool
}

func newNeeds() *needs { return &needs{users: map[string][]string{}, build: map[string]bool{}} }

// add records what app lacks here; built says it is built on this system, so
// its build tools count too.
func (n *needs) add(app *catalog.App, built bool, has func(string) bool) {
	if built {
		for _, t := range apps.BuildTools(app) {
			n.build[t] = true
		}
	}
	for _, t := range apps.Requires(app, built) {
		if has(t) {
			continue
		}
		if !slices.Contains(n.list, t) {
			n.list = append(n.list, t)
		}
		if !slices.Contains(n.users[t], app.Name) {
			n.users[t] = append(n.users[t], app.Name)
		}
	}
}

// Diagnose checks what szmelc fix repairs: with names only those apps, else
// everything: Core itself, PATH, the shell extras, every installed app, the
// launchers and files left by crashed runs.
func (a *App) Diagnose(names []string) ([]Finding, error) {
	c, st, err := a.load()
	if err != nil {
		return nil, err
	}
	statuses := apps.Local(c, st)
	var pick []apps.Status
	for _, n := range names {
		app := c.Find(n)
		if app == nil {
			return nil, unknown(n)
		}
		i := slices.IndexFunc(statuses, func(s apps.Status) bool { return s.Name == app.Name })
		if !statuses[i].Installed() {
			return nil, fmt.Errorf("%s is not installed; to get it: szmelc install %s", app.Name, app.Name)
		}
		pick = append(pick, statuses[i])
	}
	global := len(names) == 0
	if global {
		for _, s := range statuses {
			if s.Via == apps.ViaCore || s.Via == apps.ViaPacman {
				pick = append(pick, s)
			}
		}
	}
	var out []Finding
	if global {
		out = append(out, a.coreFinding(), a.pathFinding(st))
		if f, ok := a.shellFinding(); ok {
			out = append(out, f)
		}
	}
	deps := newNeeds()
	for _, s := range pick {
		out = append(out, a.appFinding(st, s, deps))
	}
	for _, t := range deps.list {
		out = append(out, Finding{Area: "deps", Name: t, Program: t, users: deps.users[t], build: deps.build[t],
			Detail: "missing, needed by " + strings.Join(deps.users[t], ", "), Fix: "install " + t})
	}
	if f, ok := a.launcherFinding(names); ok {
		out = append(out, f)
	}
	if global {
		out = append(out, filesFindings(st)...)
	}
	return out, nil
}

func (a *App) coreFinding() Finding {
	f := Finding{Area: "core", Name: "szmelc", OK: true}
	core := apps.CorePath()
	if core == "" {
		f.OK, f.Detail, f.Hint = false, "only a temporary copy runs", "szmelc install --user"
		return f
	}
	f.Detail = tilde(core)
	if p, err := exec.LookPath(apps.CoreName); err == nil && !apps.IsCore(p) {
		f.OK, f.Detail = false, "PATH finds another program called szmelc first: "+p
		f.Hint = "rename or remove it, or install szmelc under another name: szmelc install --name NAME"
	}
	return f
}

func (a *App) pathFinding(st *apps.State) Finding {
	dir := apps.BinDir()
	f := Finding{Area: "path", Name: "PATH", OK: true, Detail: tilde(dir) + " is in PATH"}
	if runtime.GOOS == "windows" {
		if !apps.UserPathHas(dir) {
			f.OK, f.Detail, f.Fix = false, dir+" is not in your PATH", "add "+dir+" to your PATH"
			f.steps = []step{{text: f.Fix, run: func() error { _, err := apps.AddUserPath(dir); return err }}}
		}
		return f
	}
	core := apps.CorePath()
	if slices.Contains(filepath.SplitList(os.Getenv("PATH")), dir) {
		return f
	}
	if len(st.Apps) == 0 && filepath.Dir(core) != dir {
		f.Detail = tilde(dir) + " is not in PATH, nothing needs it"
		return f
	}
	f.OK, f.Detail = false, tilde(dir)+" is not in PATH"
	switch _, on := shellHook(); {
	case on: // done already, this shell started before
		f.OK, f.Detail, f.Hint = true, tilde(dir)+" is not in this shell's PATH yet", "open a new terminal: the shell extras add it"
	case core == "" || !apps.InstalledSelf(selfPath()):
		f.Hint = "szmelc install --user, then: szmelc on shell"
	default:
		f.Fix = "turn on the shell extras, they add it: the szmelc block in " + hookPlaces()
		f.steps = []step{{text: f.Fix, run: func() error { return setShellHook(true) }}}
	}
	return f
}

func selfPath() string {
	p, _ := apps.Self()
	return p
}

// shellFinding checks the block of the shell extras, when it is on.
func (a *App) shellFinding() (Finding, bool) {
	if _, on := shellHook(); !on {
		return Finding{}, false
	}
	f := Finding{Area: "shell", Name: "shell extras", OK: true, Detail: "on in " + hookPlaces()}
	self := selfPath()
	if !apps.InstalledSelf(self) {
		return f, true // a temporary copy cannot tell what the installed one would write
	}
	if stale := staleHooks(self); len(stale) > 0 {
		var fs []string
		for _, s := range stale {
			fs = append(fs, tilde(s))
		}
		f.OK, f.Detail = false, "the szmelc block in "+strings.Join(fs, ", ")+" starts another szmelc"
		f.Fix = "write the block again for " + tilde(self)
		f.steps = []step{{text: f.Fix, run: func() error { return setShellHook(true) }}}
	}
	return f, true
}

// appFinding checks one installed app and adds what it lacks to deps.
func (a *App) appFinding(st *apps.State, s apps.Status, deps *needs) Finding {
	f := Finding{Area: "app", Name: s.Name, OK: true, Detail: s.Via + " " + s.Local}
	if s.Off {
		f.Detail += ", off"
	}
	switch s.Via {
	case apps.ViaCore:
		issues := apps.CheckLinks(s.Name, st.Apps[s.Name])
		rebuild := slices.ContainsFunc(issues, func(i apps.LinkIssue) bool { return i.Kind == apps.NotBuilt })
		deps.add(s.App, rebuild && a.release(s.App) == nil, apps.HasTool)
		var relink, foreign []string
		for _, i := range issues {
			switch i.Kind {
			case apps.LinkMissing, apps.LinkStale:
				relink = append(relink, i.Program)
			case apps.LinkForeign:
				foreign = append(foreign, tilde(i.Path))
			}
		}
		switch {
		case rebuild:
			f.OK, f.Detail, f.Fix = false, "its build is incomplete", "reinstall "+s.Name
			f.steps = []step{a.buildStep(st, s.App)}
		case len(foreign) > 0:
			f.OK, f.Detail = false, "another program took "+strings.Join(foreign, ", ")
			f.Hint = "move it away, then: szmelc fix " + s.Name
		case len(relink) > 0:
			f.OK, f.Detail, f.Fix = false, "commands missing or stale: "+strings.Join(relink, ", "), "put back the commands of "+s.Name
			f.steps = []step{{text: f.Fix, run: func() error {
				err := apps.Relink(st, s.Name)
				if err == nil {
					a.ok("%s: %s", s.Name, strings.Join(relink, ", "))
				}
				return err
			}}}
		}
	case apps.ViaPacman:
		f.Detail = "package " + s.Package + " " + s.Local
		if !platform.Has("pacman") {
			break
		}
		if miss := apps.MissingFiles(s.Package); len(miss) > 0 {
			f.OK, f.Detail = false, fmt.Sprintf("package %s lacks %d files, e.g. %s", s.Package, len(miss), miss[0])
			f.Fix = "reinstall the package " + s.Package
			f.steps = []step{ // soft: a refused password must not stop the other repairs
				{argv: pacmanReinstall(a.platform(), []string{s.Package}, a.Yes), soft: true},
				{text: "check the package " + s.Package, run: func() error {
					if miss := apps.MissingFiles(s.Package); len(miss) > 0 {
						return fmt.Errorf("package %s still lacks %d files", s.Package, len(miss))
					}
					return nil
				}},
			}
		}
	default:
		f.Detail = s.Via + ", installed by other means at " + s.Path
	}
	return f
}

// launcherFinding compares the launchers with what is installed. With the
// setting launchers=off only stale ones are removed.
func (a *App) launcherFinding(names []string) (Finding, bool) {
	create, remove, err := a.fixLaunchers(names)
	if err != nil {
		return Finding{Area: "launchers", Name: "launchers", Detail: err.Error()}, true
	}
	have, _ := apps.LoadLaunchers()
	if len(have)+len(create)+len(remove) == 0 {
		return Finding{}, false
	}
	f := Finding{Area: "launchers", Name: "launchers", OK: true, Detail: fmt.Sprintf("%d in order", len(have)-len(remove))}
	var parts []string
	if len(create) > 0 {
		parts = append(parts, fmt.Sprintf("%d missing or broken: %s", len(create), short(launcherNames(create))))
	}
	if len(remove) > 0 {
		parts = append(parts, fmt.Sprintf("%d stale: %s", len(remove), short(launcherNames(remove))))
	}
	if len(parts) == 0 {
		return f, true
	}
	f.OK, f.Detail, f.Fix = false, strings.Join(parts, "; "), "make the launchers match the installed apps"
	f.steps = []step{a.launcherSync(names, f.Fix+": "+strings.Join(parts, "; "))}
	return f, true
}

// launcherSync makes the launchers match, planned again when it runs: the
// steps before it may move the commands launchers start.
func (a *App) launcherSync(names []string, text string) step {
	return step{text: text, run: func() error {
		create, remove, err := a.fixLaunchers(names)
		if err != nil {
			return err
		}
		var errs []error
		if len(remove) > 0 {
			errs = append(errs, removeStep(remove, a, false).run())
		}
		if len(create) > 0 {
			errs = append(errs, a.createStep(create).run())
		}
		return errors.Join(errs...)
	}}
}

// fixLaunchers is the launcher plan of szmelc fix, for the named apps or all.
func (a *App) fixLaunchers(names []string) (create, remove []apps.Launcher, err error) {
	create, remove, err = a.launcherPlan()
	if err != nil {
		return nil, nil, err
	}
	if a.cfg.Launchers == "off" {
		create = nil
	}
	if len(names) > 0 {
		c, _, err := a.load()
		if err != nil {
			return nil, nil, err
		}
		var full []string
		for _, n := range names {
			if app := c.Find(n); app != nil {
				full = append(full, app.Name)
			}
		}
		in := apps.OfApps(full...)
		out := func(l apps.Launcher) bool { return !in(l) }
		create, remove = slices.DeleteFunc(create, out), slices.DeleteFunc(remove, out)
	}
	return create, remove, nil
}

// filesFindings are commands that lead nowhere and builds that crashed.
func filesFindings(st *apps.State) []Finding {
	var out []Finding
	if d := apps.Dangling(st); len(d) > 0 {
		var ns []string
		for _, p := range d {
			ns = append(ns, filepath.Base(p))
		}
		f := Finding{Area: "files", Name: "commands", Detail: "lead nowhere: " + strings.Join(ns, ", "),
			Fix: "remove dead commands from " + tilde(apps.BinDir()) + ": " + strings.Join(ns, ", ")}
		f.steps = []step{{text: f.Fix, run: func() error {
			var errs []error
			now := apps.Dangling(st) // the steps before this one may have put some back
			for _, p := range d {
				if slices.Contains(now, p) {
					errs = append(errs, apps.RemoveCommand(p))
				}
			}
			return errors.Join(errs...)
		}}}
		out = append(out, f)
	}
	if l := apps.Leftovers(); len(l) > 0 {
		f := Finding{Area: "files", Name: "builds", Detail: fmt.Sprintf("%d left by crashed runs in %s", len(l), tilde(filepath.Dir(l[0]))),
			Fix: fmt.Sprintf("remove %d crashed builds", len(l))}
		f.steps = []step{{text: f.Fix, run: func() error {
			var errs []error
			for _, d := range l {
				errs = append(errs, apps.RemoveLeftover(d))
			}
			return errors.Join(errs...)
		}}}
		out = append(out, f)
	}
	return out
}

// fixSteps turns findings into the plan szmelc fix runs: missing programs
// first, then the rest in order.
func (a *App) fixSteps(names []string, fs []Finding) []step {
	n := newNeeds()
	var steps []step
	rebuilt, sync := false, false
	for _, f := range fs {
		if f.OK {
			continue
		}
		if f.Program != "" {
			n.list = append(n.list, f.Program)
			n.users[f.Program], n.build[f.Program] = f.users, f.build
			continue
		}
		steps = append(steps, f.steps...)
		rebuilt = rebuilt || f.Area == "app" && len(f.steps) > 0
		sync = sync || f.Area == "launchers"
	}
	if rebuilt && !sync && a.cfg.Launchers != "off" {
		steps = append(steps, a.launcherSync(names, "check the launchers again"))
	}
	pre, err := a.depSteps(a.platform(), n.list, n.users, n.build, apps.HasTool)
	if err != nil { // the other repairs do not need the program; the exit code still tells
		steps = append(steps, step{text: "report what has to be installed by hand", run: func() error { return err }})
	}
	return append(pre, steps...)
}

// Fix checks and repairs, as szmelc fix does; the wizard calls it too.
func (a *App) Fix(names []string) error {
	fs, err := a.Diagnose(names)
	if err != nil {
		return err
	}
	if a.JSON {
		return a.printJSON(fs)
	}
	a.showFindings(fs)
	steps := a.fixSteps(names, fs)
	if len(steps) == 0 {
		if slices.ContainsFunc(fs, func(f Finding) bool { return !f.OK }) {
			return errors.New("the rest needs you: see the hints above")
		}
		a.ok("everything is in order")
		return nil
	}
	return a.perform("Fix", steps)
}

func (a *App) showFindings(fs []Finding) {
	a.title("Check")
	w := 0
	for _, f := range fs {
		w = max(w, len(f.Name))
	}
	for _, f := range fs {
		mark, detail := ui.Accent.Render("✓"), ui.Muted.Render(f.Detail)
		if !f.OK {
			mark, detail = ui.Danger.Render("✗"), f.Detail
		}
		line := fmt.Sprintf("%s %-*s  %s", mark, w, f.Name, detail)
		if f.Hint != "" {
			line += ui.Muted.Render(" → " + f.Hint)
		}
		a.say("%s", line)
	}
	fmt.Fprintln(a.Out)
}

func (a *App) fixCmd() *cobra.Command {
	return &cobra.Command{
		Use: "fix [name...]", Aliases: []string{"doctor", "repair"},
		Short: "Check and repair: dependencies, PATH, commands, launchers, shell extras",
		Long: "Check what Szmelc set up on this system and repair what is broken, after one confirmation:\n" +
			"  - programs the installed apps need and you lack (one ENTER installs them, as for install)\n" +
			"  - " + tilde(apps.BinDir()) + " in PATH, and the szmelc block of the shell extras (aliases)\n" +
			"  - the commands of apps built by Core: missing, stale or dead ones; incomplete builds are\n" +
			"    built again; Arch packages that lack files are reinstalled\n" +
			"  - menu and desktop launchers (as szmelc launcher fix), and builds left by crashed runs\n\n" +
			"With names only those apps are checked. --dry-run shows the plan, --json only reports.",
		Example:           "szmelc fix\nszmelc fix termo\nszmelc fix --dry-run\nszmelc fix --json",
		ValidArgsFunction: a.completeApps(true),
		RunE:              func(_ *cobra.Command, args []string) error { return a.Fix(args) },
	}
}

// pacmanReinstall installs packages again: pacman keeps config files that
// were changed and saves the new ones as .pacnew.
func pacmanReinstall(p *platform.Info, pkgs []string, yes bool) []string {
	argv := []string{"pacman", "-S"}
	if yes {
		argv = append(argv, "--noconfirm")
	}
	return p.AsRoot(append(argv, pkgs...)...)
}

func (a *App) reinstallCmd() *cobra.Command {
	return &cobra.Command{
		Use: "reinstall <name...>", Short: "Install apps again from scratch, keeping their settings",
		Long: "Install apps again the way they were installed. Apps built by Core are downloaded or built\n" +
			"anew into a fresh directory that replaces the old one whole, then get their commands and\n" +
			"launchers again; a switched-off app stays off. Arch packages are installed again with\n" +
			"pacman -S, which keeps changed config files. \"szmelc\" is this program: the newest release\n" +
			"replaces it.\n\n" +
			"Settings and data are never touched: they live outside the install, in your home directory\n" +
			"(~/.config and the like). To start over without them: szmelc uninstall, remove them, install.",
		Example:           "szmelc reinstall termo\nszmelc reinstall pipefire termo --dry-run\nszmelc reinstall szmelc",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: a.completeApps(true),
		RunE: func(_ *cobra.Command, args []string) error {
			c, st, err := a.load()
			if err != nil {
				return err
			}
			p := a.platform()
			statuses := apps.Local(c, st)
			deps := newNeeds()
			var steps []step
			var pac []string
			for _, n := range args {
				if n == "szmelc" {
					s, pkg, err := a.reinstallSelf(c)
					switch {
					case err != nil:
						return err
					case pkg:
						pac = append(pac, "szmelc")
					default:
						steps = append(steps, s)
					}
					continue
				}
				app := c.Find(n)
				if app == nil {
					return unknown(n)
				}
				s := statuses[slices.IndexFunc(statuses, func(s apps.Status) bool { return s.Name == app.Name })]
				switch s.Via {
				case apps.ViaCore:
					if apps.NeedsRelease(app) && a.release(app) == nil {
						return fmt.Errorf("%s has no release for %s/%s now", app.Name, runtime.GOOS, runtime.GOARCH)
					}
					if why := apps.CanBuild(app); why != "" && a.release(app) == nil {
						return fmt.Errorf("%s %s", app.Name, why)
					}
					deps.add(app, a.release(app) == nil, apps.HasTool)
					steps = append(steps, a.buildStep(st, app))
				case apps.ViaPacman:
					pac = append(pac, s.Package)
				case apps.ViaPath, apps.ViaClone:
					return fmt.Errorf("%s at %s was installed by other means; reinstall it the same way", app.Name, s.Path)
				default:
					return fmt.Errorf("%s is not installed; to get it: szmelc install %s", app.Name, app.Name)
				}
			}
			pre, err := a.depSteps(p, deps.list, deps.users, deps.build, apps.HasTool)
			if err != nil {
				return err
			}
			if len(pac) > 0 {
				pre = append(pre, step{argv: pacmanReinstall(p, pac, a.Yes)})
			}
			return a.perform("Reinstall", append(pre, steps...))
		},
	}
}

// reinstallSelf is the step that puts this program in place again: the
// newest release over the installed copy; pkg says pacman has to do it.
func (a *App) reinstallSelf(c *catalog.Catalog) (s step, pkg bool, err error) {
	self, err := apps.Self()
	if err != nil {
		return step{}, false, err
	}
	if apps.OwnedByPacman(self) {
		return step{}, true, nil
	}
	if !apps.InstalledSelf(self) {
		return step{}, false, errors.New("szmelc is not installed, this copy is temporary: szmelc install --user")
	}
	st := a.selfStatus(c)
	if st.Remote == "" {
		return step{}, false, errors.New("cannot find the newest szmelc release: are you online?")
	}
	return a.updateSelfStep(st), false, nil
}

// short keeps a list readable on one line; the plan names everything.
func short(s string) string {
	if len(s) <= 60 {
		return s
	}
	if i := strings.LastIndex(s[:60], ", "); i > 0 {
		return s[:i] + ", …"
	}
	return s[:60] + "…"
}
