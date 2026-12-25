package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

func (a *App) probeCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) toolsCmd() *cobra.Command {
	names := func(_ *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return platform.ManagerNames(), cobra.ShellCompDirectiveNoFileComp
	}
	c := &cobra.Command{
		Use:     "tools [manager]",
		Aliases: []string{"managers"},
		Short:   "Package managers, repositories and system tools",
		Long: `Every package manager found on this system (system, AUR, universal, Windows and
language ones) with its version, installed packages and repositories, plus the
helper tools that are available. With a name it shows that one manager in detail:
repositories and the commands szmelc would run for it. Nothing here changes the system.`,
		Example:           "szmelc tools\nszmelc tools repos\nszmelc tools list\nszmelc tools pacman\nszmelc tools --json",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: names,
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 1 {
				return a.toolsOne(args[0])
			}
			return a.toolsManagers()
		},
	}
	c.AddCommand(
		&cobra.Command{Use: "repos", Aliases: []string{"repo"}, Short: "Repositories of every package manager", Args: cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error { return a.toolsRepos() }},
		&cobra.Command{Use: "list", Aliases: []string{"tools"}, Short: "System tools by kind, with versions", Args: cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error { return a.toolsList() }},
	)
	return c
}

// Count renders a package count; -1 means it was not counted.
func Count(n int) string {
	if n < 0 {
		return "-"
	}
	return fmt.Sprint(n)
}

// enabledRepos counts the repositories that are in use; the AUR is not one.
func enabledRepos(rs []platform.Repo) int {
	n := 0
	for _, r := range rs {
		if r.State == "enabled" && r.Kind != "aur" {
			n++
		}
	}
	return n
}

func (a *App) toolsManagers() error {
	ms := platform.Probe(a.probeCtx(), a.platform())
	if a.JSON {
		return a.printJSON(ms)
	}
	a.title("Package managers")
	rows := [][]string{{ui.Muted.Render("KIND"), ui.Muted.Render("NAME"), ui.Muted.Render("VERSION"), ui.Muted.Render("PACKAGES"), ui.Muted.Render("REPOS"), ui.Muted.Render("PATH"), ""}}
	last := platform.Kind("")
	for _, m := range ms {
		kind := ""
		if m.Kind != last {
			kind, last = string(m.Kind), m.Kind
		}
		note := ""
		if m.Primary {
			note = ui.Mark.Render(" primary ")
		}
		repos := ""
		if len(m.Repos) > 0 {
			repos = fmt.Sprint(enabledRepos(m.Repos))
		}
		rows = append(rows, []string{ui.Muted.Render(kind), ui.Accent.Render(m.Name), m.Version, Count(m.Packages), repos, ui.Muted.Render(m.Path), note})
	}
	if len(ms) == 0 {
		rows = [][]string{{ui.Muted.Render("no package manager found")}}
	}
	ui.Table(a.Out, rows)
	if len(ms) > 0 {
		a.say("%s", ui.Muted.Render("szmelc tools NAME: details    szmelc tools repos    szmelc tools list"))
	}
	return nil
}

// repoMark is the state of a repository as one glyph.
func repoMark(state string) string {
	switch state {
	case "enabled":
		return ui.Accent.Render(ui.G.Installed)
	case "disabled":
		return ui.Muted.Render(ui.G.Off)
	}
	return ui.Muted.Render(ui.G.Available)
}

// RepoAction says how a repository that is not enabled can be added.
func RepoAction(r platform.Repo) string {
	switch {
	case len(r.Add) > 0:
		return "szmelc " + strings.Join(r.Add, " ")
	case r.URL != "" && r.State != "enabled":
		return r.URL
	}
	return ""
}

func (a *App) toolsRepos() error {
	type row struct {
		Manager string `json:"manager"`
		platform.Repo
	}
	var all []row
	for _, m := range platform.Probe(a.probeCtx(), a.platform()) {
		for _, r := range m.Repos {
			all = append(all, row{m.Name, r})
		}
	}
	if a.JSON {
		if all == nil {
			all = []row{}
		}
		return a.printJSON(all)
	}
	a.title("Repositories")
	if len(all) == 0 {
		a.say("%s", ui.Muted.Render("no repositories found"))
		return nil
	}
	rows := [][]string{{"", ui.Muted.Render("MANAGER"), ui.Muted.Render("REPOSITORY"), ui.Muted.Render("KIND"), ui.Muted.Render("STATE"), ui.Muted.Render("NOTE")}}
	for _, r := range all {
		name, note := ui.Bold.Render(r.Name), r.Note
		if r.State != "enabled" {
			name = ui.Muted.Render(r.Name)
		}
		if act := RepoAction(r.Repo); act != "" {
			note = act
		} else if note == "" {
			note = r.Source
		}
		rows = append(rows, []string{repoMark(r.State), ui.Muted.Render(r.Manager), name, ui.Muted.Render(r.Kind), ui.Muted.Render(r.State), ui.Muted.Render(note)})
	}
	ui.Table(a.Out, rows)
	return nil
}

func (a *App) toolsList() error {
	ts := platform.ProbeTools(a.probeCtx())
	if a.JSON {
		return a.printJSON(ts)
	}
	a.title("System tools")
	rows := [][]string{{ui.Muted.Render("KIND"), ui.Muted.Render("NAME"), ui.Muted.Render("VERSION"), ui.Muted.Render("PATH")}}
	last := ""
	for _, t := range ts {
		kind := ""
		if t.Kind != last {
			kind, last = t.Kind, t.Kind
		}
		if t.Path == "" {
			rows = append(rows, []string{ui.Muted.Render(kind), ui.Muted.Render(t.Name), "", ui.Muted.Render("not found")})
			continue
		}
		rows = append(rows, []string{ui.Muted.Render(kind), ui.Accent.Render(t.Name), t.Version, ui.Muted.Render(t.Path)})
	}
	ui.Table(a.Out, rows)
	return nil
}

func (a *App) toolsOne(name string) error {
	name = strings.ToLower(name)
	var found *platform.ManagerDetail
	ms := platform.Probe(a.probeCtx(), a.platform())
	for n := range ms {
		if ms[n].Name == name {
			found = &ms[n]
		}
	}
	if found == nil {
		if k, ok := platform.KindOf(name); ok {
			return fmt.Errorf("%s (%s package manager) is not installed on this system", name, k)
		}
		return fmt.Errorf("unknown package manager %q: szmelc tools lists the ones found here", name)
	}
	if a.JSON {
		return a.printJSON(found)
	}
	m := found
	a.title(m.Name)
	role := string(m.Kind)
	if m.Primary {
		role += "  " + ui.Mark.Render(" primary ")
	}
	kv := [][2]string{{"Kind", role}, {"Path", m.Path}, {"Version", m.Version}}
	if m.Packages >= 0 {
		kv = append(kv, [2]string{"Packages", fmt.Sprint(m.Packages)})
	}
	for _, r := range kv {
		if r[1] != "" {
			a.say("%s  %s", ui.Muted.Render(fmt.Sprintf("%-9s", r[0])), r[1])
		}
	}
	if len(m.Repos) > 0 {
		fmt.Fprintln(a.Out)
		a.title("Repositories")
		var rows [][]string
		for _, r := range m.Repos {
			note := r.Note
			if act := RepoAction(r); act != "" {
				note = act
			}
			if r.Servers > 0 {
				note = strings.TrimSpace(fmt.Sprintf("%d servers  %s", r.Servers, note))
			}
			rows = append(rows, []string{repoMark(r.State), ui.Bold.Render(r.Name), ui.Muted.Render(r.Kind), ui.Muted.Render(r.State), ui.Muted.Render(note)})
		}
		ui.Table(a.Out, rows)
	}
	if len(m.Commands) > 0 {
		fmt.Fprintln(a.Out)
		a.title("Commands")
		var rows [][]string
		for _, c := range m.Commands {
			rows = append(rows, []string{ui.Muted.Render(c.Op), quote(c.Argv)})
		}
		ui.Table(a.Out, rows)
	} else if m.Kind == platform.KindLanguage {
		a.say("%s", ui.Muted.Render("language manager: shown for information, szmelc does not install with it"))
	}
	return nil
}
