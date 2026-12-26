package cli

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

func (a *App) launcherCmd() *cobra.Command {
	var desktop bool
	c := &cobra.Command{
		Use: "launcher", Aliases: []string{"launchers", "shortcut", "shortcuts"},
		Short: "Menu and desktop launchers of installed apps: list, create, remove, fix",
		Long: "Every installed Szmelc program gets a launcher with its name, an icon and its description:\n" +
			"on Windows a shortcut in the Start Menu folder \"Szmelc\" (found by searching Szmelc), on\n" +
			"Linux a desktop entry in the Szmelc menu and app search, on macOS an app in\n" +
			"~/Applications/Szmelc; with --desktop also on the desktop. A launcher of a command-line\n" +
			"tool opens a terminal that stays open when the program ends; one with an interface of\n" +
			"its own (TUI) closes with it. Szmelc Core's own launcher opens the TUI.\n\n" +
			"install and uninstall add and remove launchers by themselves; the setting \"launchers\"\n" +
			"(menu, desktop, off) chooses how. Without a subcommand: list.",
		Example: "szmelc launcher\nszmelc launcher create --desktop\nszmelc launcher remove termo\nszmelc launcher fix",
		Args:    cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return a.launcherList() },
	}
	create := &cobra.Command{
		Use: "create [name...]", Aliases: []string{"add"}, Short: "Add launchers for installed apps (all without a name; szmelc = Core)",
		Example: "szmelc launcher create\nszmelc launcher create termo pipefire --desktop", ValidArgsFunction: a.completeLauncherApps(true),
		RunE: func(cmd *cobra.Command, args []string) error {
			want, err := a.wantedLaunchers(args)
			if err != nil {
				return err
			}
			a.withDesktop(want)
			if cmd.Flags().Changed("desktop") {
				for i := range want {
					want[i].Desktop = desktop
				}
			}
			return a.perform("Launchers", []step{a.createStep(want)})
		},
	}
	create.Flags().BoolVarP(&desktop, "desktop", "d", false, "also put shortcuts on the desktop (default: the setting launchers=desktop)")
	c.AddCommand(
		&cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: "Show launchers and installed programs without one", Args: cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error { return a.launcherList() }},
		create,
		&cobra.Command{
			Use: "remove [name...]", Aliases: []string{"rm"}, Short: "Remove launchers (all without a name); fix leaves them out until create",
			Example: "szmelc launcher remove termo\nszmelc launcher remove", ValidArgsFunction: a.completeLauncherApps(false),
			RunE: func(_ *cobra.Command, args []string) error {
				have, err := apps.LoadLaunchers()
				if err != nil {
					return err
				}
				match := func(apps.Launcher) bool { return true }
				if len(args) > 0 {
					names := slices.Clone(args)
					if c, _, err := a.load(); err == nil { // program and package names work too
						for i, n := range names {
							if app := c.Find(n); app != nil {
								names[i] = app.Name
							}
						}
					}
					match = apps.OfApps(names...)
				}
				gone := slices.DeleteFunc(have, func(l apps.Launcher) bool { return !match(l) })
				if len(gone) == 0 {
					a.ok("no launchers to remove")
					return nil
				}
				return a.perform("Launchers", []step{removeStep(gone, a, true)})
			},
		},
		&cobra.Command{
			Use: "fix", Short: "Make launchers match the installed apps: add missing, renew broken, drop stale", Args: cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error {
				create, remove, err := a.launcherPlan()
				if err != nil {
					return err
				}
				var steps []step
				if len(remove) > 0 {
					steps = append(steps, removeStep(remove, a, false))
				}
				if len(create) > 0 {
					steps = append(steps, a.createStep(create))
				}
				if len(steps) == 0 {
					a.ok("launchers are in order")
					return nil
				}
				return a.perform("Fix launchers", steps)
			},
		},
	)
	return c
}

// wantedLaunchers are the launchers of the named apps, or of everything
// installed when there are no names.
func (a *App) wantedLaunchers(names []string) ([]apps.Launcher, error) {
	c, st, err := a.load()
	if err != nil {
		return nil, err
	}
	statuses := apps.Local(c, st)
	if len(names) == 0 {
		want := apps.Wanted(statuses, apps.CorePath())
		if len(want) == 0 {
			return nil, errors.New("nothing installed to make launchers for; first: szmelc install NAME")
		}
		return want, nil
	}
	var want []apps.Launcher
	for _, n := range names {
		if n == apps.CoreName {
			p := apps.CorePath()
			if p == "" {
				return nil, errors.New("szmelc itself is not installed, this copy is temporary; first: szmelc install --user")
			}
			want = append(want, apps.CoreLauncher(p))
			continue
		}
		app := c.Find(n)
		if app == nil {
			return nil, unknown(n)
		}
		i := slices.IndexFunc(statuses, func(s apps.Status) bool { return s.Name == app.Name })
		ls := apps.ForApp(statuses[i])
		switch {
		case !statuses[i].Installed():
			return nil, fmt.Errorf("%s is not installed", app.Name)
		case statuses[i].Off:
			return nil, fmt.Errorf("%s is switched off: szmelc on %s", app.Name, app.Name)
		case len(ls) == 0:
			return nil, fmt.Errorf("%s has no program to launch", app.Name)
		}
		want = append(want, ls...)
	}
	return want, nil
}

// launcherPlan compares the launchers of what is installed with the ones
// that exist.
func (a *App) launcherPlan() (create, remove []apps.Launcher, err error) {
	have, err := apps.LoadLaunchers()
	if err != nil {
		return nil, nil, err
	}
	var want []apps.Launcher
	if c, st, err := a.load(); err == nil {
		want = apps.Wanted(apps.Local(c, st), apps.CorePath())
	} else if len(have) > 0 {
		return nil, nil, err // without the catalog every launcher would look stale
	}
	for i := range want {
		want[i].Desktop = a.cfg.Launchers == "desktop"
	}
	create, remove = apps.Plan(want, have, apps.Skipped())
	return create, remove, nil
}

// menuName says where launchers appear on this system.
func menuName(desktop bool) string {
	s := map[string]string{"windows": "the Start Menu folder Szmelc", "darwin": "~/Applications/Szmelc"}[runtime.GOOS]
	if s == "" {
		s = "the app menu (Szmelc)"
	}
	if desktop {
		s += " and the desktop"
	}
	return s
}

func launcherNames(ls []apps.Launcher) string {
	var n []string
	for _, l := range ls {
		n = append(n, l.Name)
	}
	return strings.Join(n, ", ")
}

func (a *App) createStep(ls []apps.Launcher) step {
	desktop := slices.ContainsFunc(ls, func(l apps.Launcher) bool { return l.Desktop })
	return step{
		text: fmt.Sprintf("add launchers to %s: %s", menuName(desktop), launcherNames(ls)),
		run: func() error {
			made, err := apps.CreateLaunchers(ls)
			for _, l := range made {
				a.ok("%s %s", l.Name, ui.Muted.Render(tilde(l.Target)))
			}
			return err
		},
	}
}

// removeStep removes launchers; byHand keeps their apps out of fix.
func removeStep(ls []apps.Launcher, a *App, byHand bool) step {
	return step{
		text: "remove launchers: " + launcherNames(ls),
		run: func() error {
			gone, err := apps.RemoveLaunchers(func(l apps.Launcher) bool {
				return slices.ContainsFunc(ls, func(x apps.Launcher) bool { return x.Key() == l.Key() })
			}, byHand)
			for _, l := range gone {
				a.ok("%s removed", l.Name)
			}
			return err
		},
	}
}

// launcherList shows the launchers that exist and the programs that should
// have one.
func (a *App) launcherList() error {
	have, err := apps.LoadLaunchers()
	if err != nil {
		return err
	}
	create, remove, err := a.launcherPlan()
	if err != nil {
		return err
	}
	type row struct {
		apps.Launcher
		State string `json:"state"` // ok, broken, stale (app gone), missing (no launcher yet)
		Why   string `json:"why,omitempty"`
	}
	var rows []row
	isIn := func(ls []apps.Launcher, l apps.Launcher) bool {
		return slices.ContainsFunc(ls, func(x apps.Launcher) bool { return x.Key() == l.Key() })
	}
	for _, l := range have {
		r := row{Launcher: l, State: "ok"}
		switch {
		case isIn(remove, l):
			r.State, r.Why = "stale", "app not installed or switched off"
		case l.Problem() != "":
			r.State, r.Why = "broken", l.Problem()
		}
		rows = append(rows, r)
	}
	for _, l := range create {
		if !isIn(have, l) {
			rows = append(rows, row{Launcher: l, State: "missing", Why: "no launcher yet"})
		}
	}
	slices.SortStableFunc(rows, func(x, y row) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	if a.JSON {
		if rows == nil {
			rows = []row{}
		}
		return a.printJSON(rows)
	}
	a.title("Launchers in " + menuName(false))
	if len(rows) == 0 {
		a.say("none, and nothing installed needs one")
	}
	var table [][]string
	fixable := false
	for _, r := range rows {
		st := ui.Accent.Render(r.State)
		if r.State != "ok" {
			st, fixable = ui.Muted.Render(r.State), true
		}
		where := ""
		if r.Desktop {
			where = "+ desktop"
		}
		table = append(table, []string{ui.Bold.Render(r.Name), st, ui.Muted.Render(tilde(r.Target)), where})
	}
	ui.Table(a.Out, table)
	if fixable {
		a.say("Repair: %s", ui.Accent.Render("szmelc launcher fix"))
	}
	if skip := apps.Skipped(); len(skip) > 0 {
		a.say("%s", ui.Muted.Render("removed by hand, fix leaves them out: "+strings.Join(skip, ", ")+" (back: szmelc launcher create NAME)"))
	}
	return nil
}

// completeLauncherApps offers installed apps (create) or apps that have
// launchers (remove), and szmelc for Core.
func (a *App) completeLauncherApps(installed bool) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, s string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if installed {
			out, d := a.completeApps(true)(cmd, args, s)
			return append(out, cobra.CompletionWithDesc(apps.CoreName, "Szmelc Core itself")), d
		}
		have, _ := apps.LoadLaunchers()
		var out []cobra.Completion
		for _, l := range have {
			if !slices.Contains(out, l.App) {
				out = append(out, l.App)
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

// autoLaunchers adds the launchers of freshly installed apps, as the setting
// "launchers" says. A launcher that fails is a note: the app works anyway.
func (a *App) autoLaunchers(names ...string) {
	if a.cfg.Launchers == "off" {
		return
	}
	c, st, err := a.load()
	if err == nil {
		sub := &catalog.Catalog{}
		for _, n := range names {
			if app := c.Find(n); app != nil {
				sub.Apps = append(sub.Apps, *app)
			}
		}
		var want []apps.Launcher
		for _, s := range apps.Local(sub, st) {
			want = append(want, apps.ForApp(s)...) // none for an app without programs
		}
		a.withDesktop(want)
		var made []apps.Launcher
		made, err = apps.CreateLaunchers(want)
		if len(made) > 0 {
			a.ok("launchers in %s: %s", menuName(want[0].Desktop), launcherNames(made))
		}
	}
	if err != nil {
		fmt.Fprintf(a.Err, "note: launchers of %s: %v\n", strings.Join(names, ", "), err)
	}
}

// withDesktop gives launchers a desktop shortcut when the setting says so or
// when they had one already.
func (a *App) withDesktop(ls []apps.Launcher) {
	have, _ := apps.LoadLaunchers()
	for i := range ls {
		ls[i].Desktop = a.cfg.Launchers == "desktop" || slices.ContainsFunc(have, func(h apps.Launcher) bool { return h.Key() == ls[i].Key() && h.Desktop })
	}
}

// dropLaunchers removes the launchers of apps that are gone.
func (a *App) dropLaunchers(names ...string) {
	gone, err := apps.RemoveLaunchers(apps.OfApps(names...), false)
	if len(gone) > 0 {
		a.ok("launchers removed: %s", launcherNames(gone))
	}
	if err != nil {
		fmt.Fprintf(a.Err, "note: launchers of %s: %v\n", strings.Join(names, ", "), err)
	}
}

// hasLaunchers reports whether any of the apps has a launcher.
func hasLaunchers(names ...string) bool {
	have, _ := apps.LoadLaunchers()
	return slices.ContainsFunc(have, apps.OfApps(names...))
}

// launcherNote is what install plans say about launchers.
func (a *App) launcherNote() string {
	if a.cfg.Launchers == "off" {
		return ""
	}
	return ", with a launcher in " + menuName(a.cfg.Launchers == "desktop")
}
