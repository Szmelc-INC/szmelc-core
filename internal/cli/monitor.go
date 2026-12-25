package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// monitorStarter is the layout `szmelc monitor new` writes: every pane kind
// Szmelc adds, plus a shell, ready to be edited.
const monitorStarter = `{
  "name": "%s",
  "layout": {"direction": "row", "children": [
    {"size": "50%%", "direction": "column", "children": [
      {"size": "60%%", "pane": {"type": "szmelc-dashboard", "title": " dashboard"}},
      {"size": "*", "pane": {"type": "szmelc-hardware", "title": " hardware"}}
    ]},
    {"size": "*", "direction": "column", "children": [
      {"size": "50%%", "pane": {"type": "szmelc-software", "title": " software"}},
      {"size": "*", "pane": {"type": "shell", "title": " shell", "command": "exec ${SHELL:-sh}"}}
    ]}
  ]}
}
`

// MonitorsDir holds the user's F11 monitor layouts, one tab each.
func MonitorsDir() string { return filepath.Join(filepath.Dir(configPath()), "monitors") }

var monitorName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func (a *App) monitorCmd() *cobra.Command {
	c := &cobra.Command{Use: "monitor", Short: "Manage the F11 monitors of the TUI (ULTIMATE TUI layouts)",
		Long: "Each file " + "monitors/NAME.json in the szmelc-core config directory is one tab of the TUI's F11 view: an\n" +
			"ULTIMATE TUI layout (the JSON of `ultui run`). Besides its own pane types (text, markdown, command,\n" +
			"shell, input, list, form) Szmelc adds szmelc-dashboard, szmelc-hardware, szmelc-firmware and\n" +
			"szmelc-software. monitor.json next to config.json replaces the built-in Overview."}
	c.AddCommand(&cobra.Command{Use: "list", Short: "List the monitor layouts", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			files, _ := filepath.Glob(filepath.Join(MonitorsDir(), "*.json"))
			if a.JSON {
				return a.printJSON(files)
			}
			if len(files) == 0 {
				fmt.Fprintln(a.Out, ui.Muted.Render("no monitors yet, try: szmelc monitor new NAME"))
				return nil
			}
			rows := [][]string{{"NAME", "FILE"}}
			for _, f := range files {
				rows = append(rows, []string{strings.TrimSuffix(filepath.Base(f), ".json"), f})
			}
			ui.Table(a.Out, rows)
			return nil
		}})
	c.AddCommand(&cobra.Command{Use: "new NAME", Short: "Write a starter monitor layout (never overwrites)",
		Example: "szmelc monitor new rig\nszmelc tui monitors", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			name := args[0]
			if !monitorName.MatchString(name) {
				return fmt.Errorf("monitor name %q: use letters, digits, '.', '_' and '-'", name)
			}
			if err := os.MkdirAll(MonitorsDir(), 0o755); err != nil {
				return err
			}
			p := filepath.Join(MonitorsDir(), name+".json")
			f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if errors.Is(err, fs.ErrExist) {
				return fmt.Errorf("%s already exists", p)
			}
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(f, monitorStarter, name); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			fmt.Fprintln(a.Out, "wrote "+p+"; in the TUI: F11, or \":reload monitors\" if it is open")
			return nil
		}})
	return c
}
