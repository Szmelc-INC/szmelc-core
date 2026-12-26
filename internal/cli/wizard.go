package cli

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/platform"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// The setup wizard is a TUI (in package tui) that only collects choices. What
// it picked runs afterwards as ordinary szmelc commands in child processes,
// with the terminal: each shows its plan, asks for root or Administrator its
// own way and can be run again by hand.

// WizardData is what the wizard shows, gathered before it opens: loading
// prints warnings, which must not land in the full-screen UI.
type WizardData struct {
	System    *platform.Info `json:"system"`
	Admin     bool           `json:"admin"`      // running as Administrator or root now
	Core      string         `json:"core"`       // the installed szmelc, "" when only a temporary copy runs
	ShellOn   bool           `json:"shell"`      // the shell extras are on
	Findings  []Finding      `json:"findings"`   // what szmelc fix looks at
	Apps      []WizardApp    `json:"apps"`       // what can be installed here
	NoSAUR    bool           `json:"lacks_saur"` // Arch without the SAUR repository
	Launchers string         `json:"launchers"`  // the setting: menu, desktop or off
	Tools     []string       `json:"tools"`      // helpers found: git, curl and the like
	Lacking   []string       `json:"lacking"`    // helpers not found
}

// WizardApp is a Szmelc app the wizard offers.
type WizardApp struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Desc      string `json:"desc"`
	Installed bool   `json:"installed"`
}

// WizardChoice is what the wizard picked.
type WizardChoice struct {
	InstallCore bool     // install szmelc for this user
	Shell       bool     // turn on the shell extras
	AddSAUR     bool     // add the SAUR repository
	Launchers   string   // new value of the setting, "" keeps it
	Fix         bool     // run szmelc fix
	Apps        []string // apps to install
}

// wizardTools are the helpers the system page reports.
var wizardTools = []string{"git", "curl", "wget", "go", "make", "cc", "bash"}

// WizardData gathers what the wizard shows.
func (a *App) WizardData() (*WizardData, error) {
	p := a.platform()
	d := &WizardData{System: p, Admin: p.Root || runtime.GOOS == "windows" && platform.IsAdmin(), Core: apps.CorePath(),
		Launchers: a.cfg.Launchers, Tools: []string{}, Lacking: []string{}}
	if d.Launchers == "" {
		d.Launchers = "menu"
	}
	_, d.ShellOn = shellHook()
	d.NoSAUR = p.PrimaryMgr == "pacman" && !p.HasRepo("saur")
	for _, t := range wizardTools {
		if apps.HasTool(t) {
			d.Tools = append(d.Tools, t)
		} else {
			d.Lacking = append(d.Lacking, t)
		}
	}
	fs, err := a.Diagnose(nil)
	if err != nil {
		return nil, err
	}
	d.Findings = fs
	c, st, err := a.load()
	if err != nil {
		return nil, err
	}
	for _, s := range apps.Local(c, st) {
		if !s.Installed() && !apps.Available(s.App) {
			continue
		}
		d.Apps = append(d.Apps, WizardApp{Name: s.Name, Title: apps.AppTitle(s.App), Desc: s.App.Desc, Installed: s.Installed()})
	}
	return d, nil
}

var (
	cmdCore  = []string{"install", "--user"}
	cmdShell = []string{"on", "shell"}
)

// WizardCommands are the szmelc commands that carry out a choice, in order:
// Core first (the rest needs it installed), then its settings, the
// repository, the apps and the repairs last, after everything changed.
func WizardCommands(c WizardChoice) [][]string {
	var out [][]string
	if c.InstallCore {
		out = append(out, cmdCore)
	}
	if c.Launchers != "" {
		out = append(out, []string{"config", "launchers", c.Launchers})
	}
	if c.Shell {
		out = append(out, cmdShell)
	}
	if c.AddSAUR {
		out = append(out, []string{"repo", "add", "saur"})
	}
	if len(c.Apps) > 0 {
		out = append(out, append([]string{"install"}, c.Apps...))
	}
	if c.Fix {
		out = append(out, []string{"fix"})
	}
	return out
}

// RunWizard carries out the commands the wizard picked, each as a child
// szmelc with the terminal. The wizard's summary was the confirmation, so
// they get --yes. This copy runs them, as an older installed one may lack a
// command; the shell extras need the installed one, and after szmelc
// installed itself that one runs the rest.
func (a *App) RunWizard(cmds [][]string) error {
	if len(cmds) == 0 {
		a.ok("nothing to do")
		return nil
	}
	this, err := apps.Self()
	if err != nil {
		return err
	}
	var failed []string
	installed := false
	for _, args := range cmds {
		self := this
		if core := apps.CorePath(); core != "" && (installed || slices.Equal(args, cmdShell)) {
			self = core
		}
		argv := append(slices.Clone(args), "--yes")
		if a.DryRun {
			argv = append(argv, "--dry-run")
		}
		if a.NoColor {
			argv = append(argv, "--no-color")
		}
		fmt.Fprintln(a.Out)
		a.say("%s %s", ui.Silver.Render("$"), "szmelc "+quote(args))
		c := exec.CommandContext(a.ctx, self, argv...)
		c.Stdin, c.Stdout, c.Stderr = a.In, a.Out, a.Err
		if err := c.Run(); err != nil {
			failed = append(failed, "szmelc "+quote(args))
			if slices.Equal(args, cmdCore) {
				break // the rest needs it
			}
		} else if slices.Equal(args, cmdCore) {
			installed = true
		}
	}
	fmt.Fprintln(a.Out)
	if len(failed) > 0 {
		return fmt.Errorf("these did not finish: %s; run them again to see why", strings.Join(failed, "; "))
	}
	if a.DryRun {
		a.say("%s", ui.Muted.Render("dry run: nothing was changed"))
		return nil
	}
	a.ok("setup done; check any time: szmelc fix")
	return nil
}

func (a *App) wizardCmd() *cobra.Command {
	return &cobra.Command{
		Use: "wizard", Aliases: []string{"setup"}, Short: "Set up this system step by step in the TUI: checks, fixes, apps",
		Long: "A full-screen guide for the first run, and any time later. It shows what this system is (OS,\n" +
			"Administrator or root, package managers, tools), what szmelc fix would repair, and offers:\n" +
			"installing szmelc for you, the shell extras, the SAUR repository on Arch, the launchers\n" +
			"setting, and Szmelc apps to install. Nothing changes until the last page: ENTER there runs\n" +
			"the picks as ordinary szmelc commands, shown as they run.\n\n" +
			"Without a terminal use the same commands directly: szmelc detect, szmelc fix,\n" +
			"szmelc install --user, szmelc on shell, szmelc install NAME.",
		Example: "szmelc wizard\nszmelc wizard --dry-run", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if a.JSON {
				d, err := a.WizardData()
				if err != nil {
					return err
				}
				return a.printJSON(d)
			}
			if !ui.IsTerminal(a.Out) || !ui.IsTerminal(a.In) || a.RunTUI == nil {
				return errors.New("the wizard needs a terminal; without one: szmelc detect, szmelc fix, szmelc install --user, szmelc on shell, szmelc install NAME")
			}
			a.View = "wizard"
			return a.RunTUI(a)
		},
	}
}
