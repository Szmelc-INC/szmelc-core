package tui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/ultimate-tui/ultui"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// monitorLayout is the default ULTIMATE TUI layout of the Monitor tab: a
// process viewer, the journal's warnings and a shell. monitor.json in the
// szmelc-core config directory replaces it (same format as `ultui run`).
const monitorLayout = `{
  "name": "szmelc-monitor",
  "layout": {"direction": "row", "children": [
    {"size": "55%", "pane": {"type": "shell", "title": " processes",
      "command": "for p in htop btop top; do command -v $p >/dev/null && exec $p; done"}},
    {"size": "*", "direction": "column", "children": [
      {"size": "55%", "pane": {"type": "shell", "title": " warnings",
        "command": "command -v journalctl >/dev/null && exec journalctl -f -n 40 -p warning -o short --no-hostname || exec dmesg -w"}},
      {"size": "*", "pane": {"type": "shell", "title": " shell", "command": "exec ${SHELL:-sh}"}}
    ]}
  ]}
}`

// monitorLayoutWindows has no journal and no top.
const monitorLayoutWindows = `{"name": "szmelc-monitor", "layout": {"pane": {"type": "shell", "title": " shell", "command": "powershell"}}}`

// monitorPath is the user's layout for the Monitor tab.
func monitorPath() string {
	d := os.Getenv("XDG_CONFIG_HOME")
	if d == "" {
		d, _ = os.UserConfigDir()
	}
	return filepath.Join(d, "szmelc-core", "monitor.json")
}

// monitorTab hosts an ULTIMATE TUI layout. It starts on first use and then
// takes every key but F12 (leave the dashboard) and ctrl+left/right (other
// tabs); a quit confirmed inside it ends the TUI.
type monitorTab struct {
	m      *ultui.Model
	err    error
	source string
	active bool
	w, h   int
}

func (t *monitorTab) ID() string    { return "monitor" }
func (t *monitorTab) Title() string { return "Monitor" }
func (t *monitorTab) Init() tea.Cmd { return nil }

// Capturing hands the keys to the layout once it runs.
func (t *monitorTab) Capturing() bool { return t.active && t.m != nil }

// Embedded marks a tab that owns tab, arrows and ctrl+c, so the shell keeps
// only F12 and ctrl+left/right for itself.
func (t *monitorTab) Embedded() bool { return t.Capturing() }

func (t *monitorTab) SetActive(on bool) tea.Cmd {
	t.active = on
	if !on || t.m != nil || t.err != nil {
		return nil
	}
	layout, src := []byte(monitorLayout), "built-in layout"
	if runtime.GOOS == "windows" {
		layout = []byte(monitorLayoutWindows)
	}
	if b, err := os.ReadFile(monitorPath()); err == nil {
		layout, src = b, monitorPath()
	} else if !errors.Is(err, os.ErrNotExist) {
		t.err = err
		return nil
	}
	t.source = src
	t.m, t.err = ultui.New(layout)
	if t.err != nil {
		return nil
	}
	return t.m.Init()
}

func (t *monitorTab) Update(msg tea.Msg) tea.Cmd {
	if t.m == nil {
		return nil
	}
	switch msg.(type) {
	case ultui.ExitMsg: // Run closes the panes on the way out
		return tea.Quit
	case tea.WindowSizeMsg: // the whole terminal; View passes the content area
		return nil
	case tea.KeyMsg, tea.MouseMsg:
		if !t.active {
			return nil
		}
	}
	return t.m.Update(msg)
}

// Close stops the processes of the panes; Run calls it when the TUI ends.
func (t *monitorTab) Close() {
	if t.m != nil {
		t.m.Close()
		t.m = nil
	}
}

func (t *monitorTab) View(w, h int) string {
	if t.err != nil {
		return "\n  " + ui.Danger.Render("Monitor: "+t.err.Error()) + "\n\n  " +
			ui.Muted.Render("Fix or delete "+monitorPath()+" (the layout format of `ultui run`).")
	}
	if t.m == nil {
		return ""
	}
	if w != t.w || h != t.h {
		t.w, t.h = w, h
		t.m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	}
	return t.m.View()
}

func (t *monitorTab) Status() string {
	if t.m == nil {
		return "Monitor: ULTIMATE TUI panes"
	}
	return "Monitor: " + t.source + " · Enter locks a pane, Esc releases, F1 its help"
}

func (t *monitorTab) Keys() []Hint {
	return []Hint{{"f12", "leave"}, {"ctrl+left", "tabs"}, {"enter", "lock pane"}, {"esc", "release"}}
}

func (t *monitorTab) Help() string {
	return `# Monitor

Panes of [ULTIMATE TUI](https://github.com/Szmelc-INC/Ultimate-Tui) inside the dashboard: a process viewer
(htop, btop or top), the journal's warnings and a shell.

While it is shown it gets every key except **F12** (back to the Szmelc view) and **ctrl+left/right**
(the other dashboard tabs). Arrows move between panes, **Enter** locks one so it gets the keys,
**Esc** releases it; **F1** inside shows ULTIMATE TUI's own help. Ctrl+C in a locked pane stops its
program; outside it asks to quit.

Your own layout: ` + "`" + `~/.config/szmelc-core/monitor.json` + "`" + `, the same JSON as ` + "`ultui run`" + `.
`
}
