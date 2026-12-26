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

func (a *App) installCmd() *cobra.Command {
	var user, system, source bool
	var name string
	c := &cobra.Command{
		Use:   "install [name...]",
		Short: "Install this program, Szmelc apps or any system package",
		Long: "Without a name: install Szmelc Core itself, for everyone or with --user just for you.\n" +
			"With names: install Szmelc apps the best way this system offers, as a signed package from\n" +
			"SAUR on Arch, otherwise built from source in your home directory. A name that is not\n" +
			"Szmelc goes to the system's own package manager.\n\n" +
			"Programs the apps need and you lack are listed first, with the way to get each, and one\n" +
			"ENTER installs them all as root or Administrator, then checks each one.",
		Example:           "szmelc install --user\nszmelc install pipefire termo\nszmelc install --system htop",
		ValidArgsFunction: a.completeApps(false),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return a.installSelf(user, name)
			}
			if name != "" {
				return errors.New("--name only applies to installing szmelc itself")
			}
			c, st, err := a.load()
			if err != nil {
				return err
			}
			p := a.platform()
			var steps []step
			var pkgs, native, need, packaged []string
			users := map[string][]string{} // missing program -> apps that need it
			build := map[string]bool{}     // programs a build here needs
			hint := false
			for _, n := range args {
				app := c.Find(n)
				if n == "szmelc" {
					return errors.New("to install szmelc itself run: szmelc install, or szmelc install --user")
				}
				if system || app == nil {
					native = append(native, n)
					continue
				}
				arch := p.PrimaryMgr == "pacman" && app.Pkg != nil
				if arch && !source && p.HasRepo("saur") {
					pkgs = append(pkgs, "saur/"+app.Pkg.Name) // pacman brings its dependencies itself
					packaged = append(packaged, app.Name)
					continue
				}
				if why := apps.CanBuild(app); why != "" {
					if arch && !source {
						return fmt.Errorf("%s %s; add the repository first: szmelc repo add saur", app.Name, why)
					}
					return fmt.Errorf("%s %s", app.Name, why)
				}
				if arch && !source {
					hint = true
				}
				if apps.NeedsRelease(app) && a.release(app) == nil {
					return fmt.Errorf("%s has no release for %s/%s yet", app.Name, runtime.GOOS, runtime.GOARCH)
				}
				built := a.release(app) == nil // ready programs need no build tools
				if built {
					for _, t := range apps.BuildTools(app) {
						build[t] = true
					}
				}
				for _, t := range apps.Requires(app, built) {
					if apps.HasTool(t) {
						continue
					}
					if !slices.Contains(need, t) {
						need = append(need, t)
					}
					users[t] = append(users[t], app.Name)
				}
				steps = append(steps, a.buildStep(st, app))
			}
			if hint {
				fmt.Fprintln(a.Err, "note: SAUR has this as a ready, signed package: szmelc repo add saur")
			}
			pre, err := a.depSteps(p, need, users, build, apps.HasTool)
			if err != nil {
				return err
			}
			m := p.Primary()
			if len(native) > 0 {
				if m == nil {
					return errors.New("no package manager found on this system")
				}
				argv := p.Command(m, platform.Install, a.Yes, native...)
				if argv == nil {
					return fmt.Errorf("%s cannot install packages", m.Name)
				}
				pre = append(pre, step{argv: argv})
			}
			if len(pkgs) > 0 {
				pre = append(pre, step{argv: p.Command(m, platform.Install, a.Yes, pkgs...)})
			}
			if len(packaged) > 0 && a.cfg.Launchers != "off" {
				steps = append(steps, step{text: "add launchers of " + strings.Join(packaged, ", ") + " to " + menuName(a.cfg.Launchers == "desktop"),
					run: func() error { a.autoLaunchers(packaged...); return nil }})
			}
			return a.perform("Install", append(pre, steps...))
		},
	}
	fl := c.Flags()
	fl.BoolVarP(&user, "user", "u", false, "install szmelc itself into "+tilde(apps.BinDir())+", without root")
	fl.BoolVar(&system, "system", false, "treat every name as a system package")
	fl.BoolVar(&source, "source", false, "build from source even where a package exists")
	fl.StringVar(&name, "name", "", "command name for szmelc itself (default \"szmelc\")")
	c.MarkFlagsMutuallyExclusive("system", "source")
	return c
}

func tilde(p string) string {
	if h, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, h+string(filepath.Separator)) {
		return "~" + p[len(h):]
	}
	return p
}

// depHints say where to get a program by hand when this system has no way.
var depHints = map[string]string{
	"git": "https://git-scm.com/downloads", "bash": "https://git-scm.com/downloads", "go": "https://go.dev/dl",
	"node": "https://nodejs.org", "pnpm": "https://pnpm.io/installation", "ffmpeg": "https://ffmpeg.org/download.html",
}

// depSteps shows the programs the apps miss and how this system gets them,
// and returns the steps that install them and then check each one. A missing
// build tool with no way to get it is an error: the build would fail anyway; a
// missing run-time program is only shown.
func (a *App) depSteps(p *platform.Info, need []string, users map[string][]string, build map[string]bool, has func(string) bool) ([]step, error) {
	if len(need) == 0 {
		return nil, nil
	}
	plan := p.PlanDeps(need, has)
	a.title("Missing dependencies")
	for _, t := range need {
		via := "via " + plan.Via[t]
		if _, ok := plan.Via[t]; !ok {
			via = ui.Danger.Render("no way to install it here")
			if h := depHints[t]; h != "" {
				via += ui.Muted.Render(", get it from " + h)
			}
		}
		a.say("%s %-8s %s %s", ui.Danger.Render("✗"), t, via, ui.Muted.Render("("+strings.Join(users[t], ", ")+")"))
	}
	var hard []string
	for _, t := range plan.Unknown {
		if build[t] {
			hard = append(hard, t)
		}
	}
	if len(hard) > 0 {
		return nil, fmt.Errorf("building needs %s, which this system has no way to install: install it by hand, then run again", strings.Join(hard, ", "))
	}
	var steps []step
	var got []string
	for _, s := range plan.Steps {
		steps = append(steps, step{argv: s.Argv, soft: true})
		got = append(got, s.Tools...)
	}
	if len(got) > 0 {
		steps = append(steps, a.checkStep(got, has))
	}
	return steps, nil
}

// checkStep looks for each installed program, with PATH refreshed first:
// installers change the saved PATH, not the one of this process.
func (a *App) checkStep(tools []string, has func(string) bool) step {
	return step{
		text: "check " + strings.Join(tools, ", "),
		run: func() error {
			added := apps.RefreshPath(tools...)
			var missing []string
			for _, t := range tools {
				if has(t) {
					a.ok("%s", t)
				} else {
					missing = append(missing, t)
				}
			}
			if len(added) > 0 {
				a.say("%s", ui.Muted.Render("added to PATH: "+strings.Join(added, ", ")))
			}
			if len(missing) > 0 {
				return fmt.Errorf("still missing after installing: %s (open a new terminal and run again, or install by hand)", strings.Join(missing, ", "))
			}
			return nil
		},
	}
}

// release is the release Core will install the app from instead of building
// it, or nil.
func (a *App) release(app *catalog.App) *apps.Release {
	if !apps.PreferRelease(app) {
		return nil
	}
	return apps.FindRelease(a.ctx, app)
}

func (a *App) buildStep(st *apps.State, app *catalog.App) step {
	text := fmt.Sprintf("build %s from %s into %s", app.Name, app.URL(), tilde(apps.BinDir()))
	if rel := a.release(app); rel != nil {
		text = fmt.Sprintf("download %s %s from %s into %s", app.Name, rel.Tag, app.URL(), tilde(apps.BinDir()))
	}
	text += a.launcherNote()
	return step{
		text: text,
		run: func() error {
			a.say("%s", ui.Muted.Render("installing "+app.Name+" ..."))
			r, err := apps.Install(a.ctx, st, app, a.Err)
			if err != nil {
				return fmt.Errorf("%s: %w", app.Name, err)
			}
			a.ok("%s %s: %s", app.Name, r.Version, strings.Join(r.Bins, ", "))
			a.pathHint(apps.BinDir())
			a.autoLaunchers(app.Name)
			return nil
		},
	}
}

func (a *App) pathHint(dir string) {
	if runtime.GOOS == "windows" { // Windows keeps the user's PATH in the registry, not in a startup file
		switch changed, err := apps.AddUserPath(dir); {
		case err != nil:
			fmt.Fprintf(a.Err, "note: could not add %s to your PATH: %v\n", dir, err)
		case changed:
			a.say("%s is now in your PATH: new windows and tabs find its commands", dir)
		}
		return
	}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if d == dir {
			return
		}
	}
	a.say("%s is not in PATH; run: szmelc on shell", tilde(dir))
}

func (a *App) installSelf(user bool, name string) error {
	if name == "" {
		name = "szmelc"
	}
	if strings.ContainsAny(name, "/\\ ") || strings.HasPrefix(name, "-") {
		return fmt.Errorf("bad command name %q", name)
	}
	self, err := apps.Self()
	if err != nil {
		return err
	}
	dir := apps.SystemBin()
	if user || runtime.GOOS == "windows" {
		dir = apps.BinDir()
	}
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	target := filepath.Join(dir, file)
	if t, err := filepath.EvalSymlinks(target); err == nil && t == self {
		a.ok("already running from %s", target)
		return nil
	}
	if err := apps.CheckTarget(target); err != nil {
		return err
	}
	// Another program with this name earlier in PATH would hide the new one.
	if p, err := exec.LookPath(name); err == nil && p != target && !apps.IsCore(p) {
		fmt.Fprintf(a.Err, "note: %s is a different program called %q; whichever comes first in PATH wins\n", p, name)
	}
	p := a.platform()
	s := step{text: "copy szmelc to " + target, run: func() error {
		b, err := os.ReadFile(self)
		if err != nil {
			return err
		}
		return apps.PutSelf(target, b)
	}}
	if !writable(dir) {
		if user || p.Elevate == "" && !p.Root {
			return fmt.Errorf("cannot write to %s; try: szmelc install --user", dir)
		}
		if runtime.GOOS == "windows" {
			s.admin = true
		} else {
			s = step{argv: p.AsRoot("install", "-Dm755", self, target)}
		}
	}
	steps := []step{s}
	if runtime.GOOS == "windows" && !apps.UserPathHas(dir) {
		steps = append(steps, step{text: "add " + dir + " to your PATH", run: func() error {
			_, err := apps.AddUserPath(dir)
			return err
		}})
	}
	if a.cfg.Launchers != "off" {
		ls := []apps.Launcher{apps.CoreLauncher(target)}
		a.withDesktop(ls)
		l := ls[0]
		steps = append(steps, step{text: "add the launcher " + l.Name + " to " + menuName(l.Desktop), run: func() error {
			if _, err := apps.CreateLaunchers([]apps.Launcher{l}); err != nil {
				fmt.Fprintf(a.Err, "note: launcher of szmelc: %v\n", err) // szmelc works without it
			}
			return nil
		}})
	}
	if err := a.perform("Install Szmelc Core", steps); err != nil || a.DryRun {
		return err
	}
	a.ok("%s is ready", target)
	a.pathHint(dir)
	if runtime.GOOS == "windows" {
		a.say("New windows and tabs know the command %s", ui.Accent.Render(name))
	}
	a.say("Next: %s, or just see what there is: %s", ui.Accent.Render(name+" wizard"), ui.Accent.Render(name+" list"))
	return nil
}

// writable checks the directory, or the nearest existing parent.
func writable(dir string) bool {
	for {
		st, err := os.Stat(dir)
		if err == nil && st.IsDir() {
			f, err := os.CreateTemp(dir, ".szmelc-*")
			if err != nil {
				return false
			}
			f.Close()
			return os.Remove(f.Name()) == nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
}

func (a *App) updateCmd() *cobra.Command {
	return &cobra.Command{
		Use: "update [name...]", Aliases: []string{"upgrade"}, Short: "Update everything Szmelc, or only the named apps",
		Long: "Update Szmelc software, including this program. Apps installed as Arch packages are updated\n" +
			"from SAUR alone: pacman -Syy saur/NAME... refreshes the databases and installs only those\n" +
			"packages, without upgrading the rest of the system.",
		Example: "szmelc update\nszmelc update --dry-run", ValidArgsFunction: a.completeApps(true),
		RunE: func(_ *cobra.Command, args []string) error {
			a.Refresh = true
			c, st, err := a.load()
			if err != nil {
				return err
			}
			all := append([]apps.Status{a.selfStatus(c)}, apps.Scan(a.ctx, c, st)...)
			want := map[string]bool{}
			for _, n := range args {
				if app := c.Find(n); app != nil {
					n = app.Name
				} else if n != "szmelc" {
					return unknown(n)
				}
				want[n] = true
			}
			p := a.platform()
			var steps []step
			var pac []string
			var need []string
			users := map[string][]string{}
			build := map[string]bool{}
			for _, s := range all {
				if !s.Update || len(want) > 0 && !want[s.Name] {
					continue
				}
				switch {
				case s.Via == apps.ViaPacman && !p.HasRepo("saur"):
					a.say("%s comes from SAUR, which is not set up here; run: szmelc repo add saur", s.Name)
				case s.Via == apps.ViaPacman:
					pac = append(pac, saurName(s))
				case s.Via == apps.ViaCore:
					built := a.release(s.App) == nil // ready programs need no build tools
					if built {
						for _, t := range apps.BuildTools(s.App) {
							build[t] = true
						}
					}
					for _, t := range apps.Requires(s.App, built) {
						if apps.HasTool(t) {
							continue
						}
						if !slices.Contains(need, t) {
							need = append(need, t)
						}
						users[t] = append(users[t], s.Name)
					}
					steps = append(steps, a.buildStep(st, s.App))
				case s.Name == "szmelc":
					steps = append(steps, a.updateSelfStep(s))
				default:
					a.say("%s at %s was installed by other means; update it the same way", s.Name, s.Path)
				}
			}
			pre, err := a.depSteps(p, need, users, build, apps.HasTool)
			if err != nil {
				return err
			}
			steps = append(pre, steps...)
			if len(pac) > 0 {
				steps = append([]step{{argv: pacmanUpdate(p, pac, a.Yes)}}, steps...)
			}
			if len(steps) == 0 {
				a.ok("nothing to update")
				return nil
			}
			return a.perform("Update", steps)
		},
	}
}

// saurName is the repo/package name an installed Arch package updates from:
// the SAUR package of the app (it may have been renamed), else the installed one.
func saurName(s apps.Status) string {
	n := s.Package
	if s.App != nil && s.App.Pkg != nil && s.App.Pkg.Name != "" {
		n = s.App.Pkg.Name
	}
	return "saur/" + n
}

// pacmanUpdate refreshes the databases and installs only the named packages.
func pacmanUpdate(p *platform.Info, pkgs []string, yes bool) []string {
	argv := []string{"pacman", "-Syy"}
	if yes {
		argv = append(argv, "--noconfirm")
	}
	return p.AsRoot(append(argv, pkgs...)...)
}

func (a *App) updateSelfStep(s apps.Status) step {
	return step{text: fmt.Sprintf("replace %s: %s with %s", s.Path, s.Local, s.Remote), run: func() error {
		b, err := apps.DownloadSelf(a.ctx, s.Remote)
		if err != nil {
			return err
		}
		if writable(filepath.Dir(s.Path)) {
			err = apps.PutSelf(s.Path, b)
		} else {
			var t *os.File
			if t, err = os.CreateTemp("", "szmelc-*"); err != nil {
				return err
			}
			defer os.Remove(t.Name())
			_, err = t.Write(b)
			if err = errors.Join(err, t.Close()); err != nil {
				return err
			}
			argv := a.platform().AsRoot("install", "-m755", t.Name(), s.Path)
			c := exec.CommandContext(a.ctx, argv[0], argv[1:]...)
			c.Stdin, c.Stdout, c.Stderr = a.In, a.Out, a.Err
			err = c.Run()
		}
		if err == nil {
			a.ok("szmelc %s", s.Remote)
		}
		return err
	}}
}

func (a *App) uninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use: "uninstall [name...]", Aliases: []string{"remove", "rm"}, Short: "Remove Szmelc apps, or this program when no name is given",
		Example: "szmelc uninstall termo\nszmelc uninstall", ValidArgsFunction: a.completeApps(true),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 || len(args) == 1 && args[0] == "szmelc" {
				return a.uninstallSelf()
			}
			c, st, err := a.load()
			if err != nil {
				return err
			}
			p := a.platform()
			var steps []step
			var pkgs, packaged []string
			for _, n := range args {
				app := c.Find(n)
				if app == nil {
					return unknown(n)
				}
				s := apps.Scan(a.ctx, &catalog.Catalog{Apps: []catalog.App{*app}}, st)[0]
				switch s.Via {
				case apps.ViaCore:
					text := "remove " + app.Name + " and its commands: " + strings.Join(app.Programs(), ", ")
					if hasLaunchers(app.Name) {
						text += ", and its launchers"
					}
					steps = append(steps, step{text: text,
						run: func() error {
							err := apps.Remove(st, app.Name)
							if err == nil {
								a.ok("%s removed", app.Name)
								a.dropLaunchers(app.Name)
							}
							return err
						}})
				case apps.ViaPacman:
					pkgs = append(pkgs, s.Package)
					packaged = append(packaged, app.Name)
				case apps.ViaPath:
					return fmt.Errorf("%s was not installed by szmelc; it is at %s", app.Name, s.Path)
				default:
					return fmt.Errorf("%s is not installed", app.Name)
				}
			}
			if len(pkgs) > 0 {
				steps = append([]step{{argv: p.Command(p.Primary(), platform.Remove, a.Yes, pkgs...)}}, steps...)
			}
			if hasLaunchers(packaged...) {
				steps = append(steps, step{text: "remove launchers of " + strings.Join(packaged, ", "),
					run: func() error { a.dropLaunchers(packaged...); return nil }})
			}
			return a.perform("Uninstall", steps)
		},
	}
}

func (a *App) uninstallSelf() error {
	self, err := apps.Self()
	if err != nil {
		return err
	}
	st, err := apps.LoadState()
	if err != nil {
		return err
	}
	p := a.platform()
	var steps []step
	switch {
	case apps.OwnedByPacman(self):
		steps = []step{{argv: p.Command(p.Primary(), platform.Remove, a.Yes, "szmelc")}}
	case !apps.InstalledSelf(self):
		return fmt.Errorf("szmelc is not installed, this copy runs from %s", self)
	case writable(filepath.Dir(self)):
		steps = []step{{text: "remove " + self, run: func() error {
			if runtime.GOOS == "windows" {
				return os.Rename(self, self+".old")
			}
			return os.Remove(self)
		}}}
	default:
		steps = []step{{argv: p.AsRoot("rm", "--", self)}}
	}
	if _, on := shellHook(); on {
		steps = append([]step{{text: "remove the szmelc block from " + hookPlaces(), run: func() error { return setShellHook(false) }}}, steps...)
	}
	// The PATH entry stays while apps built by Core still live in that directory.
	if bin := apps.BinDir(); len(st.Apps) == 0 && apps.UserPathHas(bin) {
		steps = append(steps, step{text: "remove " + bin + " from your PATH", run: func() error {
			_, err := apps.RemoveUserPath(bin)
			return err
		}})
	}
	if hasLaunchers(apps.CoreName) {
		steps = append(steps, step{text: "remove the launcher Szmelc Core", run: func() error { a.dropLaunchers(apps.CoreName); return nil }})
	}
	if err := a.perform("Uninstall Szmelc Core", steps); err != nil || a.DryRun {
		return err
	}
	a.ok("szmelc removed")
	if len(st.Apps) > 0 {
		a.say("Apps it built still work and stay in %s", tilde(apps.DataDir()))
	}
	return nil
}

func (a *App) switchCmd(verb string) *cobra.Command {
	short := map[string]string{
		"on":     "Switch on an app, or the shell extras (szmelc on shell)",
		"off":    "Switch off without uninstalling",
		"toggle": "Flip between on and off",
	}[verb]
	return &cobra.Command{
		Use: verb + " <name>", Short: short,
		Long: short + ".\n\nApps built by Core lose or regain their commands; the build stays in place. Packaged apps\n" +
			"have their systemd services enabled or disabled. \"shell\" is the block of aliases, functions\n" +
			"and PATH in your shell's startup file.",
		Example: "szmelc " + verb + " termo\nszmelc " + verb + " shell", Args: cobra.ExactArgs(1),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, s string) ([]cobra.Completion, cobra.ShellCompDirective) {
			out, d := a.completeApps(true)(cmd, args, s)
			return append(out, cobra.CompletionWithDesc("shell", "aliases, functions and PATH")), d
		},
		RunE: func(_ *cobra.Command, args []string) error {
			if args[0] == "shell" {
				_, on := shellHook()
				want := verb == "on" || verb == "toggle" && !on
				if on == want {
					a.ok("shell extras are already %s", onOff(on))
					return nil
				}
				text := "add the szmelc block to " + hookPlaces()
				if !want {
					text = "remove the szmelc block from " + hookPlaces()
				}
				steps := []step{{text: text, run: func() error { return setShellHook(want) }}}
				if want && shellKind() == "pwsh" { // a profile is a script: PowerShell must be allowed to run it
					for _, ps := range apps.PowerShellsWithoutScripts() {
						steps = append(steps, step{argv: []string{ps, "-NoLogo", "-NoProfile", "-Command", "Set-ExecutionPolicy -Scope CurrentUser RemoteSigned -Force"}})
					}
				}
				err := a.perform("Shell extras", steps)
				if err == nil && !a.DryRun {
					a.ok("shell extras are %s, from the next shell on", onOff(want))
				}
				return err
			}
			c, st, err := a.load()
			if err != nil {
				return err
			}
			app := c.Find(args[0])
			if app == nil {
				return unknown(args[0])
			}
			if r, ok := st.Apps[app.Name]; ok {
				want := verb == "on" || verb == "toggle" && r.Off
				if !r.Off == want {
					a.ok("%s is already %s", app.Name, onOff(want))
					return nil
				}
				if a.DryRun {
					a.say("would switch %s %s", app.Name, onOff(want))
					return nil
				}
				if err := apps.Switch(st, app.Name, want); err != nil {
					return err
				}
				a.ok("%s is %s", app.Name, onOff(want))
				if want {
					a.autoLaunchers(app.Name)
				} else {
					a.dropLaunchers(app.Name)
				}
				return nil
			}
			s := apps.Scan(a.ctx, &catalog.Catalog{Apps: []catalog.App{*app}}, st)[0]
			if s.Via == "" {
				return fmt.Errorf("%s is not installed", app.Name)
			}
			system, user := []string{}, []string{}
			if s.Via == apps.ViaPacman && platform.Has("systemctl") {
				system, user = apps.Units(s.Package)
			}
			var steps []step
			for _, g := range []struct {
				user  bool
				units []string
			}{{true, user}, {false, system}} {
				for _, u := range g.units {
					if strings.Contains(u, "@.") { // templates need an instance name
						continue
					}
					argv := []string{"systemctl"}
					if g.user {
						argv = append(argv, "--user")
					}
					enabled := exec.Command(argv[0], append(argv[1:len(argv):len(argv)], "--quiet", "is-enabled", u)...).Run() == nil
					if verb == "on" && enabled || verb == "off" && !enabled {
						continue
					}
					act := "enable"
					if enabled {
						act = "disable"
					}
					argv = append(argv, act, "--now", u)
					if !g.user {
						argv = a.platform().AsRoot(argv...)
					}
					steps = append(steps, step{argv: argv})
				}
			}
			if len(system)+len(user) == 0 {
				return fmt.Errorf("%s has nothing to switch: it is a %s install without services", app.Name, s.Via)
			}
			if len(steps) == 0 {
				a.ok("%s is already %s", app.Name, verb)
				return nil
			}
			return a.perform("Services of "+app.Name, steps)
		},
	}
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
