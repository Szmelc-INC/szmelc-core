package cli

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// Statuses returns the state of every app, Core first.
func (a *App) Statuses() ([]apps.Status, error) {
	c, st, err := a.load()
	if err != nil {
		return nil, err
	}
	self := make(chan apps.Status, 1)
	go func() { self <- a.selfStatus(c) }()
	all := apps.Scan(a.ctx, c, st)
	list := []apps.Status{<-self}
	for _, s := range all {
		if s.Installed() || apps.Available(s.App) {
			list = append(list, s)
		}
	}
	return list, nil
}

func (a *App) selfStatus(*catalog.Catalog) apps.Status {
	s := apps.Status{Name: "szmelc", Via: "session", Local: Version, Remote: apps.LatestSelf(a.ctx),
		App: &catalog.App{Name: "szmelc", Repo: "Szmelc-INC/szmelc-core", Desc: "Szmelc Core: this program"}}
	if p, err := apps.Self(); err == nil {
		s.Path = p
		if apps.OwnedByPacman(p) {
			s.Via, s.Package = apps.ViaPacman, "szmelc"
		} else if !apps.Temporary(p) {
			s.Via = apps.ViaPath
		}
	}
	s.Update = s.Remote != "" && catalog.Compare(s.Local, s.Remote) < 0
	return s
}

func orDash(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

// Versions renders "Local: [x] / Remote: [y]".
func Versions(s apps.Status) string {
	remote := ui.Silver.Render("[" + orDash(s.Remote) + "]")
	if s.Update {
		remote = ui.Accent.Render("[" + orDash(s.Remote) + "]")
	}
	return ui.Muted.Render("Local: ") + "[" + orDash(s.Local) + "]" + ui.Muted.Render(" / Remote: ") + remote
}

var revCount = regexp.MustCompile(`^(.*?)r([0-9]+)\.`)

// Gap says how far behind an installed version is, when that can be counted.
func Gap(s apps.Status) string {
	if !s.Update {
		return ""
	}
	if s.Package != "" && s.App != nil && s.App.Pkg != nil && s.Package != s.App.Pkg.Name {
		return "now called " + s.App.Pkg.Name
	}
	l, r := revCount.FindStringSubmatch(s.Local), revCount.FindStringSubmatch(s.Remote)
	if l != nil && r != nil && l[1] == r[1] {
		x, _ := strconv.Atoi(l[2])
		y, _ := strconv.Atoi(r[2])
		if y-x == 1 {
			return "1 commit behind"
		}
		if y > x {
			return strconv.Itoa(y-x) + " commits behind"
		}
	}
	return "update available"
}

// Note is the last column: what can be done about this app.
func Note(s apps.Status) string {
	switch {
	case s.Off && s.Update:
		return ui.Muted.Render("off, ") + ui.Accent.Render(Gap(s))
	case s.Off:
		return ui.Muted.Render("off")
	case s.Update:
		return ui.Accent.Render(Gap(s))
	case s.Differs:
		return ui.Silver.Render("different commit")
	case s.Via == "session":
		return ui.Muted.Render("this session only")
	case s.Remote == "" || s.Local == "":
		return ui.Muted.Render("cannot compare")
	}
	return ui.Muted.Render("up to date")
}

func (a *App) listCmd() *cobra.Command {
	return &cobra.Command{
		Use: "list [text]", Aliases: []string{"ls", "search"}, Short: "All Szmelc software, optionally filtered by text",
		Example: "szmelc list\nszmelc list audio", Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			list, err := a.Statuses()
			if err != nil {
				return err
			}
			type entry struct {
				apps.Status
				Desc string `json:"description"`
				URL  string `json:"url"`
			}
			out := []entry{}
			for _, s := range list {
				if len(args) == 0 || strings.Contains(strings.ToLower(s.Name+" "+s.App.Desc), strings.ToLower(args[0])) {
					out = append(out, entry{s, s.App.Desc, s.App.URL()})
				}
			}
			if a.JSON {
				return a.printJSON(out)
			}
			rows := [][]string{}
			n := 0
			for _, s := range out {
				mark, name := ui.Muted.Render("·"), s.Name
				if s.Installed() {
					mark, name = ui.Accent.Render("✓"), ui.Accent.Render(s.Name)
					n++
				}
				if s.Update {
					mark = ui.Accent.Render("↑")
				}
				rows = append(rows, []string{mark, name, ui.Cut(s.Desc, 64)})
			}
			a.title("Szmelc software")
			ui.Table(a.Out, rows)
			fmt.Fprintf(a.Out, "\n  %s\n", ui.Muted.Render(fmt.Sprintf("%d listed, %d installed.  ✓ installed  ↑ update available", len(out), n)))
			return nil
		},
	}
}

func (a *App) scanCmd() *cobra.Command {
	var deep bool
	c := &cobra.Command{
		Use: "scan", Aliases: []string{"status", "find"}, Short: "Find installed Szmelc software and compare versions",
		Long: "Find Szmelc software installed here by any means: system packages, builds made by Core and\n" +
			"programs in PATH. Files are only read, never run. Each version is compared with the newest one.",
		Example: "szmelc scan\nszmelc scan --deep", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			all, err := a.Statuses()
			if err != nil {
				return err
			}
			found := []apps.Status{}
			updates := 0
			for _, s := range all {
				if s.Installed() {
					found = append(found, s)
					if s.Update {
						updates++
					}
				}
			}
			var clones []apps.Status
			if deep {
				h, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				clones = apps.Clones(a.ctx, h, 4)
			}
			if a.JSON {
				return a.printJSON(append(found, clones...))
			}
			rows := [][]string{}
			for _, s := range found {
				rows = append(rows, []string{ui.Accent.Render(s.Name), Versions(s), Note(s), ui.Muted.Render(s.Via)})
			}
			a.title("Installed")
			ui.Table(a.Out, rows)
			if deep {
				rows = nil
				for _, s := range clones {
					rows = append(rows, []string{ui.Accent.Render(s.Name), orDash(s.Local), ui.Muted.Render(s.Path)})
				}
				fmt.Fprintln(a.Out)
				a.title("Git checkouts")
				ui.Table(a.Out, rows)
			}
			if updates > 0 {
				fmt.Fprintf(a.Out, "\n  Updates: %d. Run %s\n", updates, ui.Accent.Render("szmelc update"))
			}
			return nil
		},
	}
	c.Flags().BoolVar(&deep, "deep", false, "also look for git checkouts in the home directory")
	return c
}

func (a *App) infoCmd() *cobra.Command {
	return &cobra.Command{
		Use: "info <name>", Aliases: []string{"show"}, Short: "Details of one app", Args: cobra.ExactArgs(1),
		Example: "szmelc info pipefire", ValidArgsFunction: a.completeApps(false),
		RunE: func(_ *cobra.Command, args []string) error {
			c, st, err := a.load()
			if err != nil {
				return err
			}
			app := c.Find(args[0])
			if app == nil {
				return unknown(args[0])
			}
			s := apps.Scan(a.ctx, &catalog.Catalog{Apps: []catalog.App{*app}}, st)[0]
			if a.JSON {
				return a.printJSON(struct {
					*catalog.App
					Status apps.Status `json:"status"`
				}{app, s})
			}
			a.title(app.Name)
			a.say("%s\n", app.Desc)
			rows := [][]string{{"Page", app.URL()}, {"Commands", strings.Join(app.Programs(), ", ")}}
			if s.Installed() {
				rows = append(rows, []string{"Version", Versions(s) + "  " + Note(s)}, []string{"Installed", strings.TrimSpace(s.Via + " " + s.Package + " " + s.Path)})
			} else {
				rows = append(rows, []string{"Version", "not installed, newest is " + orDash(s.Remote)})
			}
			if len(app.Needs) > 0 {
				rows = append(rows, []string{"Uses", strings.Join(app.Needs, ", ")})
			}
			how := []string{}
			if app.Pkg != nil {
				how = append(how, "Arch package saur/"+app.Pkg.Name)
			}
			if why := apps.CanBuild(app); why == "" {
				how = append(how, "build from source ("+app.Build.Type+")")
			}
			if len(how) == 0 {
				how = append(how, "nothing for "+runtime.GOOS+" yet")
			}
			rows = append(rows, []string{"Install by", strings.Join(how, " or ")})
			for i := range rows {
				rows[i][0] = ui.Muted.Render(rows[i][0])
			}
			ui.Table(a.Out, rows)
			return nil
		},
	}
}

func unknown(name string) error {
	return fmt.Errorf("no Szmelc app is called %q, see: szmelc list", name)
}

func (a *App) detectCmd() *cobra.Command {
	return &cobra.Command{
		Use: "detect", Aliases: []string{"system"}, Short: "System, package managers, repositories and tools found here", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			p := a.platform()
			if a.JSON {
				return a.printJSON(p)
			}
			a.title("System")
			rows := [][]string{}
			add := func(k, v string) {
				if strings.TrimSpace(v) != "" {
					rows = append(rows, []string{ui.Muted.Render(k), v})
				}
			}
			id := p.ID
			if len(p.Like) > 0 {
				id += ", like " + strings.Join(p.Like, " ")
			}
			add("Name", p.Name+" "+p.Version+ui.Muted.Render("  "+id))
			add("Kernel", p.OS+" "+p.Kernel+" "+p.Arch)
			add("Libc", p.Libc)
			add("Init", p.Init)
			add("Shell", p.Shell)
			add("Environment", strings.Join(p.Env, ", "))
			if p.Root {
				add("Root", "yes")
			} else {
				add("Root by", orDash(p.Elevate))
			}
			add("Based on", ui.Muted.Render(strings.Join(p.Sources, ", ")))
			ui.Table(a.Out, rows)

			fmt.Fprintln(a.Out)
			a.title("Package managers")
			rows = nil
			for _, m := range p.Managers {
				name, kind := ui.Accent.Render(m.Name), ""
				if m.Primary {
					kind = "main"
				}
				rows = append(rows, []string{name, ui.Muted.Render(kind), strings.Join(firstN(m.Repos, 4), ", ")})
			}
			if len(rows) == 0 {
				rows = [][]string{{ui.Muted.Render("none found")}}
			}
			ui.Table(a.Out, rows)

			fmt.Fprintln(a.Out)
			a.title("Tools")
			rows = nil
			for _, t := range p.Tools {
				if len(rows) == 0 || rows[len(rows)-1][0] != ui.Muted.Render(t.Kind) {
					rows = append(rows, []string{ui.Muted.Render(t.Kind), ""})
				}
				n := ui.Accent.Render(t.Name)
				if t.Path == "" {
					n = ui.Muted.Render("-" + t.Name)
				}
				rows[len(rows)-1][1] += n + " "
			}
			ui.Table(a.Out, rows)
			a.say("%s", ui.Muted.Render("-name: not installed"))
			return nil
		},
	}
}

func firstN(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return append(append([]string{}, s[:n]...), fmt.Sprintf("+%d more", len(s)-n))
}

// completeApps completes app names; installed limits them to installed ones.
func (a *App) completeApps(installed bool) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		a.ctx = cmd.Context()
		c, st, err := a.load()
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		have := map[string]bool{}
		if installed {
			for _, s := range apps.Scan(a.ctx, c, &apps.State{}) {
				have[s.Name] = s.Installed()
			}
		}
		var out []cobra.Completion
		for _, app := range c.Apps {
			if _, mine := st.Apps[app.Name]; !installed || have[app.Name] || mine {
				out = append(out, cobra.CompletionWithDesc(app.Name, app.Desc))
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}
