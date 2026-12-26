// Package cli is the command line of Szmelc Core.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/platform"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// Version is set at build time.
var Version = "0.11.0-dev"

// App carries what commands share.
type App struct {
	Out, Err io.Writer
	In       io.Reader

	JSON, Yes, DryRun, Refresh, NoColor, Elevated bool

	cfg    config
	info   *platform.Info
	ctx    context.Context
	RunTUI func(*App) error
	View   string // the view `szmelc tui VIEW` opens with
	warned bool
}

// NewRoot builds the command tree.
func NewRoot(a *App) *cobra.Command {
	root := &cobra.Command{
		Use:   "szmelc",
		Short: "The base of all Szmelc software",
		Long: "Szmelc Core finds, installs, updates and switches Szmelc software on any system, using\n" +
			"whatever package manager and tools are already there. Run without arguments on a\n" +
			"terminal to open the TUI.",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			a.ctx = cmd.Context()
			cfg, err := loadConfig()
			a.cfg = cfg
			mode := cfg.Color
			if a.NoColor {
				mode = "never"
			}
			ui.Setup(mode, cfg.Truecolor, cfg.Theme, cfg.Palette, a.Out)
			ui.UseGlyphs(cfg.Glyphs)
			if cfg.Elevate != "" && os.Getenv("SZMELC_ELEVATE") == "" {
				os.Setenv("SZMELC_ELEVATE", cfg.Elevate)
			}
			return err
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if a.RunTUI != nil && ui.IsTerminal(a.Out) && ui.IsTerminal(a.In) && !a.JSON {
				return a.RunTUI(a)
			}
			return cmd.Help()
		},
	}
	root.SetOut(a.Out)
	root.SetErr(a.Err)
	root.SetVersionTemplate("szmelc {{.Version}}\n")
	pf := root.PersistentFlags()
	pf.BoolVar(&a.JSON, "json", false, "machine-readable JSON output")
	pf.BoolVar(&a.NoColor, "no-color", false, "disable colours (also honours NO_COLOR)")
	pf.BoolVarP(&a.Yes, "yes", "y", false, "do not ask for confirmation")
	pf.BoolVarP(&a.DryRun, "dry-run", "n", false, "show what would be done and stop")
	pf.BoolVar(&a.Refresh, "refresh", false, "download the lists again instead of using the cache")
	pf.BoolVar(&a.Elevated, "elevated", false, "set by the Administrator relaunch: wait for ENTER before closing")
	_ = pf.MarkHidden("elevated")

	groups := []struct {
		id, title string
		cmds      []*cobra.Command
	}{
		{"find", "Find", []*cobra.Command{a.listCmd(), a.scanCmd(), a.infoCmd(), a.detectCmd()}},
		{"manage", "Manage", []*cobra.Command{a.installCmd(), a.updateCmd(), a.reinstallCmd(), a.uninstallCmd(), a.switchCmd("on"), a.switchCmd("off"), a.switchCmd("toggle"), a.launcherCmd(), a.repoCmd(), a.fixCmd()}},
		{"system", "System", []*cobra.Command{a.fetchCmd(), a.toolsCmd(), a.daemonsCmd(), a.psCmd()}},
		{"agent", "Agent", []*cobra.Command{a.agentCmd()}},
		{"setup", "Setup", []*cobra.Command{a.wizardCmd(), a.shellCmd(), a.configCmd(), a.mcpCmd(), a.tuiCmd(), a.monitorCmd(), a.versionCmd()}},
	}
	for _, g := range groups {
		root.AddGroup(&cobra.Group{ID: g.id, Title: g.title})
		for _, c := range g.cmds {
			c.GroupID = g.id
			root.AddCommand(c)
		}
	}
	root.SetHelpCommandGroupID("setup")
	root.SetCompletionCommandGroupID("setup")
	installHelp(root)
	return root
}

// Main runs the program and returns its exit code.
func Main(ctx context.Context, tui func(*App) error) int {
	a := &App{Out: os.Stdout, Err: os.Stderr, In: os.Stdin, RunTUI: tui}
	apps.FixToolPath() // Windows: git and friends installed but missing from PATH
	err := NewRoot(a).ExecuteContext(ctx)
	if a.Elevated {
		// The elevated copy has its own console window: keep it readable.
		if err != nil {
			fmt.Fprintln(a.Err, ui.Danger.Render("szmelc:"), err)
		}
		fmt.Fprint(a.Out, "\n  Press ENTER to close ")
		_, _ = bufio.NewReader(a.In).ReadString('\n')
		if err != nil {
			return 1
		}
	}
	if err == nil {
		return 0
	}
	// A pass-through verb (szmelc agent …) reports itself: the child's own
	// output is the whole report, so its exit code passes on quietly.
	var quiet quietExit
	if errors.As(err, &quiet) {
		return quiet.code
	}
	var ee *exec.ExitError
	fmt.Fprintln(a.Err, ui.Danger.Render("szmelc:"), err)
	if errors.As(err, &ee) && ee.ExitCode() > 0 {
		return ee.ExitCode()
	}
	return 1
}

// Platform is what is known about this system, detected once.
func (a *App) Platform() *platform.Info { return a.platform() }

func (a *App) platform() *platform.Info {
	if a.info == nil {
		a.info = platform.Detect()
	}
	return a.info
}

// load returns the catalog and the state. Being offline is worth one line on
// stderr, not a failure.
func (a *App) load() (*catalog.Catalog, *apps.State, error) {
	st, err := apps.LoadState()
	if err != nil {
		return nil, nil, err
	}
	c, err := catalog.Load(a.ctx, a.Refresh)
	if c == nil {
		return nil, nil, err
	}
	if err != nil && !a.warned {
		a.warned = true
		fmt.Fprintln(a.Err, ui.Muted.Render("versions may be old, using the "+c.Source+" list: "+firstCause(err)))
	}
	return c, st, nil
}

// firstCause keeps the first line of an error: both lists usually fail alike.
func firstCause(err error) string {
	l, _, _ := strings.Cut(err.Error(), "\n")
	return l
}

func (a *App) printJSON(v any) error {
	e := json.NewEncoder(a.Out)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

func (a *App) title(s string)         { fmt.Fprintln(a.Out, ui.Title.Render(s)) }
func (a *App) say(f string, v ...any) { fmt.Fprintf(a.Out, "  "+f+"\n", v...) }
func (a *App) ok(f string, v ...any) {
	fmt.Fprintln(a.Out, "  "+ui.Accent.Render("✓")+" "+fmt.Sprintf(f, v...))
}

// step is one action of a plan: either a command or a function.
type step struct {
	text  string
	argv  []string
	run   func() error
	admin bool // needs Administrator on Windows (argv steps say so with platform.WinElevate)
	soft  bool // a failed command is a warning, the plan goes on: a later step checks the result
}

// perform shows the plan, asks once, then runs it. Every change to the system
// goes through here, so nothing happens that was not shown first.
func (a *App) perform(what string, steps []step) error {
	if len(steps) == 0 {
		return nil
	}
	a.title(what)
	admin := false
	for i, s := range steps {
		if len(s.argv) > 1 && s.argv[0] == platform.WinElevate {
			steps[i].argv, steps[i].admin = s.argv[1:], true
		}
		admin = admin || steps[i].admin
	}
	for _, s := range steps {
		if s.admin {
			a.say("%s %s %s", ui.Silver.Render("#"), s.text+quote(s.argv), ui.Muted.Render("(as Administrator)"))
		} else if s.argv != nil {
			a.say("%s %s", ui.Silver.Render("$"), quote(s.argv))
		} else {
			a.say("%s %s", ui.Silver.Render("·"), s.text)
		}
	}
	if a.DryRun {
		a.say("%s", ui.Muted.Render("dry run: nothing was changed"))
		return nil
	}
	verb := "run"
	if w := strings.ToLower(what); slices.Contains([]string{"install", "update", "reinstall", "uninstall", "fix"}, w) {
		verb = w
	}
	if admin && runtime.GOOS == "windows" && !platform.IsAdmin() {
		return a.relaunchAdmin(verb)
	}
	if !a.Yes {
		if !ui.IsTerminal(a.In) {
			return errors.New("confirmation needed: run again with --yes")
		}
		if as := a.elevatedAs(steps); as != "" {
			fmt.Fprintf(a.Out, "\n  Press ENTER to %s all as %s (n cancels) ", verb, as)
		} else {
			fmt.Fprint(a.Out, "\n  Continue? [Y/n] ")
		}
		l, err := bufio.NewReader(a.In).ReadString('\n')
		l = strings.ToLower(strings.TrimSpace(l))
		if err != nil || l != "" && l != "y" && l != "yes" && l != "t" && l != "tak" {
			return errors.New("cancelled, nothing was changed")
		}
	}
	// One app that fails to build must not stop the others; a failed command
	// does stop the plan, because later steps may depend on it.
	var failed error
	for _, s := range steps {
		if s.run != nil {
			if err := s.run(); err != nil {
				failed = errors.Join(failed, err)
			}
			continue
		}
		c := exec.CommandContext(a.ctx, s.argv[0], s.argv[1:]...)
		c.Stdin, c.Stdout, c.Stderr = a.In, a.Out, a.Err
		if err := c.Run(); err != nil {
			if s.soft { // the check after it says what is really missing
				fmt.Fprintf(a.Err, "%s %s: %v\n", ui.Muted.Render("warning:"), quote(s.argv), err)
				continue
			}
			return errors.Join(failed, fmt.Errorf("%s: %w", quote(s.argv), err))
		}
	}
	return failed
}

// elevatedAs says who the plan runs commands as, when that is not the user:
// "Administrator" on Windows, "root" elsewhere (sudo, doas and the like).
func (a *App) elevatedAs(steps []step) string {
	for _, s := range steps {
		if s.admin {
			return "Administrator"
		}
		if a.info != nil && len(s.argv) > 1 && a.info.Elevate != "" && s.argv[0] == strings.Fields(a.info.Elevate)[0] {
			return "root"
		}
	}
	return ""
}

// relaunchAdmin runs the same szmelc command again as Administrator (UAC), after
// ENTER, and waits for it. The plan was shown already: ENTER is the consent.
func (a *App) relaunchAdmin(verb string) error {
	if !a.Yes {
		if !ui.IsTerminal(a.In) {
			return errors.New("needs Administrator: run from an elevated terminal, or on a terminal to get the prompt")
		}
		fmt.Fprintf(a.Out, "\n  Press ENTER to %s all as Administrator (Ctrl+C cancels) ", verb)
		if _, err := bufio.NewReader(a.In).ReadString('\n'); err != nil {
			return errors.New("cancelled, nothing was changed")
		}
	}
	args := append(slices.Clone(os.Args[1:]), "--yes", "--elevated")
	code, err := platform.RunAsAdmin(args)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("the Administrator run failed (exit code %d)", code)
	}
	a.ok("done as Administrator")
	return nil
}

func quote(argv []string) string {
	out := make([]string, len(argv))
	for i, s := range argv {
		if s == "" || strings.ContainsAny(s, " \t\n'\"\\$`*?[](){}<>|&;#~") {
			s = "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
		}
		out[i] = s
	}
	return strings.Join(out, " ")
}

func (a *App) tuiCmd() *cobra.Command {
	views := []string{"szmelc", "tools", "monitors", "os"}
	return &cobra.Command{Use: "tui [szmelc|tools|monitors|os]", Short: "Open the interactive terminal UI, optionally in one view",
		Example: "szmelc tui\nszmelc tui os\nszmelc tui monitors", Args: cobra.MaximumNArgs(1), ValidArgs: views,
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 1 {
				if !slices.Contains(views, args[0]) {
					return fmt.Errorf("unknown view %q, one of: %s", args[0], strings.Join(views, ", "))
				}
				a.View = args[0]
			}
			if !ui.IsTerminal(a.Out) || !ui.IsTerminal(a.In) {
				return errors.New("the TUI needs a terminal")
			}
			return a.RunTUI(a)
		}}
}

func (a *App) versionCmd() *cobra.Command {
	return &cobra.Command{Use: "version", Short: "Print version information", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			p := a.platform()
			v := map[string]string{"version": Version, "os": p.OS, "arch": p.Arch}
			if bi, ok := debug.ReadBuildInfo(); ok {
				v["go"] = bi.GoVersion
			}
			if a.JSON {
				return a.printJSON(v)
			}
			fmt.Fprintf(a.Out, "szmelc %s %s/%s %s\n", v["version"], v["os"], v["arch"], v["go"])
			return nil
		}}
}
