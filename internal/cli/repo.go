package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/platform"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

const (
	saurSite = "https://szmelc-inc.github.io/SAUR/"
	// saurKey signs everything SAUR publishes. It is fixed here so that the site
	// alone cannot vouch for itself.
	saurKey = "C69631CC012E144162746C4833AC2BAB31E9EB45"
)

// repoScripts maps a repository to the signed script that sets it up.
var repoScripts = map[string]string{"saur": "add", "saur-ex": "add-ex"}

func (a *App) repoCmd() *cobra.Command {
	c := &cobra.Command{Use: "repo", Aliases: []string{"remote"}, Short: "Szmelc repositories: show, add, remove",
		Example: "szmelc repo\nszmelc repo add saur", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return a.repoList() }}
	names := cobra.FixedCompletions([]cobra.Completion{"saur", "saur-ex"}, cobra.ShellCompDirectiveNoFileComp)
	c.AddCommand(
		&cobra.Command{Use: "list", Short: "Show Szmelc repositories", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return a.repoList() }},
		&cobra.Command{Use: "add <saur|saur-ex>", Short: "Add a signed SAUR repository to pacman", Args: cobra.ExactArgs(1), ValidArgsFunction: names,
			RunE: func(_ *cobra.Command, args []string) error { return a.repoAdd(args[0]) }},
		&cobra.Command{Use: "remove <saur|saur-ex>", Aliases: []string{"rm"}, Short: "Remove a SAUR repository from pacman", Args: cobra.ExactArgs(1), ValidArgsFunction: names,
			RunE: func(_ *cobra.Command, args []string) error { return a.repoRemove(args[0]) }},
	)
	return c
}

func (a *App) repoList() error {
	p := a.platform()
	type repo struct {
		Name  string `json:"name"`
		State string `json:"state"`
		URL   string `json:"url"`
		Desc  string `json:"description"`
	}
	list := []repo{
		{"saur", "", saurSite, "signed Arch packages"},
		{"saur-ex", "", saurSite + "#experimental", "experimental Arch packages"},
		{"github", "built in", "https://github.com/Szmelc-INC", "sources, for building on any system"},
	}
	for i := range list[:2] {
		switch {
		case p.PrimaryMgr != "pacman":
			list[i].State = "needs pacman"
		case p.HasRepo(list[i].Name):
			list[i].State = "added"
		default:
			list[i].State = "not added"
		}
	}
	if !platform.Has("git") {
		list[2].State = "needs git"
	}
	if a.JSON {
		return a.printJSON(list)
	}
	rows := [][]string{}
	for _, r := range list {
		st := ui.Muted.Render(r.State)
		if r.State == "added" || r.State == "built in" {
			st = ui.Accent.Render(r.State)
		}
		rows = append(rows, []string{ui.Bold.Render(r.Name), st, r.Desc, ui.Muted.Render(r.URL)})
	}
	a.title("Szmelc repositories")
	ui.Table(a.Out, rows)
	return nil
}

func (a *App) repoCheck(name string) error {
	if repoScripts[name] == "" {
		return fmt.Errorf("unknown repository %q: use saur or saur-ex", name)
	}
	if m := a.platform().PrimaryMgr; m != "pacman" {
		return fmt.Errorf("%s is a pacman repository and this system uses %s; szmelc install builds apps from source here", name, orDash(m))
	}
	return nil
}

func (a *App) repoAdd(name string) error {
	if err := a.repoCheck(name); err != nil {
		return err
	}
	p := a.platform()
	if p.HasRepo(name) {
		a.ok("%s is already added", name)
		return nil
	}
	if !platform.Has("gpg") {
		return errors.New("gpg is needed to check the signature of the setup script")
	}
	dir, err := os.MkdirTemp("", "szmelc-repo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := repoScripts[name]
	for _, f := range []string{"key.asc", file, file + ".asc"} {
		b, err := catalog.Get(a.ctx, saurSite+f)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, f), b, 0o600)
		}
		if err != nil {
			return err
		}
	}
	if err := verify(dir, file); err != nil {
		return err
	}
	a.ok("setup script is signed by the SAUR key %s", saurKey)
	err = a.perform("Add "+name, []step{{argv: p.AsRoot("bash", filepath.Join(dir, file))}})
	if err == nil && !a.DryRun {
		a.info = nil
	}
	return err
}

// verify checks file against file.asc with a throwaway keyring and accepts
// only the known key.
func verify(dir, file string) error {
	home := filepath.Join(dir, "gnupg")
	if err := os.Mkdir(home, 0o700); err != nil {
		return err
	}
	gpg := func(args ...string) ([]byte, error) {
		return exec.Command("gpg", append([]string{"--homedir", home, "--batch", "--no-autostart", "--status-fd", "1"}, args...)...).Output()
	}
	if _, err := gpg("--import", filepath.Join(dir, "key.asc")); err != nil {
		return fmt.Errorf("cannot import the SAUR key: %w", err)
	}
	out, err := gpg("--verify", filepath.Join(dir, file+".asc"), filepath.Join(dir, file))
	if err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			// VALIDSIG <signing key> ... <primary key>
			if f := strings.Fields(l); len(f) > 2 && f[1] == "VALIDSIG" && (f[2] == saurKey || f[len(f)-1] == saurKey) {
				return nil
			}
		}
	}
	return errors.New("the setup script is not signed by the SAUR key; nothing was changed")
}

const pacmanConf = "/etc/pacman.conf"

func (a *App) repoRemove(name string) error {
	if err := a.repoCheck(name); err != nil {
		return err
	}
	b, err := os.ReadFile(pacmanConf)
	if err != nil {
		return err
	}
	out, ok := dropSection(string(b), name)
	if !ok {
		return fmt.Errorf("%s is not in %s", name, pacmanConf)
	}
	t, err := os.CreateTemp("", "pacman-*.conf")
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	_, err = t.WriteString(out)
	if err = errors.Join(err, t.Close()); err != nil {
		return err
	}
	p := a.platform()
	return a.perform("Remove "+name, []step{
		{argv: p.AsRoot("cp", "-f", pacmanConf, pacmanConf+".szmelc-bak")},
		{argv: p.AsRoot("install", "-m644", t.Name(), pacmanConf)},
	})
}

// dropSection removes [name] up to the next section. Comments and blank lines
// right before the next section belong to that one and stay.
func dropSection(conf, name string) (string, bool) {
	ls := strings.SplitAfter(conf, "\n")
	start := -1
	for i, l := range ls {
		if strings.TrimSpace(l) == "["+name+"]" {
			start = i
			break
		}
	}
	if start < 0 {
		return conf, false
	}
	end := start + 1
	for i := start + 1; i < len(ls); i++ {
		l := strings.TrimSpace(ls[i])
		if strings.HasPrefix(l, "[") {
			break
		}
		if l != "" && l[0] != '#' {
			end = i + 1
		}
	}
	return strings.Join(ls[:start], "") + strings.Join(ls[end:], ""), true
}
