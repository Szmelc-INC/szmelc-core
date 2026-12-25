package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/ultimate-tui/ultui"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// monitorLayout is the default ULTIMATE TUI layout of the Monitor tab: the
// Szmelc dashboard as a pane, a process viewer, the journal's warnings and a
// shell. monitor.json in the szmelc-core config directory replaces it (same
// format as `ultui run`; the pane types szmelc-dashboard, szmelc-hardware,
// szmelc-firmware and szmelc-software are the dashboard tabs).
const monitorLayout = `{
  "name": "szmelc-monitor",
  "layout": {"direction": "row", "children": [
    {"size": "45%", "pane": {"type": "szmelc-dashboard", "title": " dashboard"}},
    {"size": "*", "direction": "column", "children": [
      {"size": "50%", "pane": {"type": "shell", "title": " processes",
        "command": "for p in htop btop top; do command -v $p >/dev/null && exec $p; done"}},
      {"size": "25%", "pane": {"type": "shell", "title": " warnings",
        "command": "command -v journalctl >/dev/null && exec journalctl -f -n 40 -p warning -o short --no-hostname || exec dmesg -w"}},
      {"size": "*", "pane": {"type": "shell", "title": " shell", "command": "exec ${SHELL:-sh}"}}
    ]}
  ]}
}`

// monitorLayoutWindows has no journal and no top.
const monitorLayoutWindows = `{"name": "szmelc-monitor", "layout": {"direction": "row", "children": [
  {"size": "50%", "pane": {"type": "szmelc-dashboard", "title": " dashboard"}},
  {"size": "*", "pane": {"type": "shell", "title": " shell", "command": "powershell"}}]}}`

// paneTabs are the tabs the szmelc-* pane kinds draw: the system tabs of the
// newest model (there is one TUI per process).
var (
	paneTabs     = map[string]Tab{}
	registerOnce sync.Once
)

// registerPanes makes the dashboard tabs ULTIMATE TUI pane kinds.
func registerPanes() {
	registerOnce.Do(func() {
		for _, id := range []string{"dashboard", "hardware", "firmware", "software"} {
			ultui.Register("szmelc-"+id, func(ultui.Pane) (ultui.Widget, error) {
				t, ok := paneTabs[id]
				if !ok {
					return nil, fmt.Errorf("szmelc-%s: no such tab", id)
				}
				return &tabPane{t}, nil
			})
		}
	})
}

// tabPane draws a tab inside a pane. The tab keeps getting its data from
// the TUI's own messages; the pane only passes it keys and the mouse.
type tabPane struct{ t Tab }

func (p *tabPane) Init() tea.Cmd { return nil }

func (p *tabPane) Update(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case tea.KeyMsg, tea.MouseMsg:
		return p.t.Update(msg)
	}
	return nil
}

func (p *tabPane) View(w, h int) string { return p.t.View(w, h) }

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
	live   Tab // the dashboard: its meters run while the Monitor is shown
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
	var live tea.Cmd
	if t.live != nil {
		live = t.live.SetActive(on)
	}
	if !on || t.m != nil || t.err != nil {
		return live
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
		return live
	}
	return tea.Batch(live, t.m.Init())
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

Panes of [ULTIMATE TUI](https://github.com/Szmelc-INC/Ultimate-Tui) inside the dashboard: the dashboard
itself, a process viewer (htop, btop or top), the journal's warnings and a shell.

While it is shown it gets every key except **F12** (back to the Szmelc view) and **ctrl+left/right**
(the other dashboard tabs). Arrows move between panes, **Enter** locks one so it gets the keys,
**Esc** releases it; **F1** inside shows ULTIMATE TUI's own help. Ctrl+C in a locked pane stops its
program; outside it asks to quit.

Your own layout: ` + "`" + `~/.config/szmelc-core/monitor.json` + "`" + `, the same JSON as ` + "`ultui run`" + `; the
pane types ` + "`szmelc-dashboard`, `szmelc-hardware`, `szmelc-firmware` and `szmelc-software`" + ` are the dashboard tabs.
`
}
