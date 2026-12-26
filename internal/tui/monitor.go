package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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

// configDir is szmelc-core's directory under the user's config home.
func configDir() string {
	d := os.Getenv("XDG_CONFIG_HOME")
	if d == "" {
		d, _ = os.UserConfigDir()
	}
	return filepath.Join(d, "szmelc-core")
}

// monitorPath is the user's layout for the Overview monitor.
func monitorPath() string { return filepath.Join(configDir(), "monitor.json") }

// fullPane is a layout of one shell pane running command.
func fullPane(title, command string) string {
	return `{"name": "szmelc-` + title + `", "layout": {"pane": {"type": "shell", "title": " ` + title + `", "command": ` +
		strconv.Quote(command) + `}}}`
}

// reloadMonitors reads the F11 layouts again (after `szmelc monitor new` or
// an edit): the old monitors stop, the view shows the first tab.
func (m *model) reloadMonitors() tea.Cmd {
	old := m.views[vMonitors].sections[0].Tabs
	if m.mode == vMonitors {
		old = m.sections[0].Tabs
		m.cur().SetActive(false)
	}
	for _, t := range old {
		if c, ok := t.(interface{ Close() }); ok {
			c.Close()
		}
	}
	tabs := newMonitorTabs(paneTabs["dashboard"])
	v := view{sections: []Section{{ID: "monitors", Title: "Monitors", Tabs: tabs}}, tab: []int{0}}
	var on tea.Cmd
	if m.mode == vMonitors {
		m.sections, m.sec, m.tab = v.sections, 0, v.tab
		on = m.cur().SetActive(true)
	}
	m.views[vMonitors] = v
	return tea.Batch(on, Flash(fmt.Sprintf("monitors reloaded: %d tabs", len(tabs)), false))
}

// newMonitorTabs are the tabs of the F11 view: the Overview (dashboard, htop,
// journal, shell), htop and the journal on the whole screen, and one tab per
// layout in monitors/*.json of the config directory.
func newMonitorTabs(dash Tab) []Tab {
	over := monitorLayout
	if runtime.GOOS == "windows" {
		over = monitorLayoutWindows
	}
	tabs := []Tab{&monitorTab{id: "monitor", title: "Overview", builtin: over, path: monitorPath(), live: dash}}
	if runtime.GOOS != "windows" {
		tabs = append(tabs,
			&monitorTab{id: "monitor-procs", title: "Processes", builtin: fullPane("processes", "for p in btop htop top; do command -v $p >/dev/null && exec $p; done")},
			&monitorTab{id: "monitor-logs", title: "Logs", builtin: fullPane("journal", "command -v journalctl >/dev/null && exec journalctl -f -n 200 -o short || exec dmesg -w")})
	}
	files, _ := filepath.Glob(filepath.Join(configDir(), "monitors", "*.json"))
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		tabs = append(tabs, &monitorTab{id: "monitor-" + name, title: name, path: f, live: dash})
	}
	return tabs
}

// monitorTab hosts an ULTIMATE TUI layout. It starts on first use and then
// takes every key but F9-F12 (the views) and ctrl+left/right (other
// tabs); a quit confirmed inside it ends the TUI.
type monitorTab struct {
	id, title string
	builtin   string // layout used when path does not exist
	path      string // the user's layout, "" for none
	live      Tab    // the dashboard, when the layout shows it: its meters run while shown
	m         *ultui.Model
	pal       ui.Palette // the colours last given to the layout
	err       error
	source    string
	active    bool
	w, h      int
}

func (t *monitorTab) ID() string    { return t.id }
func (t *monitorTab) Title() string { return t.title }
func (t *monitorTab) Init() tea.Cmd { return nil }

// Capturing is false: the shell's focus stack (Deep) decides when the
// layout gets the keys.
func (t *monitorTab) Capturing() bool { return false }

// Deep: once the layout runs, it has focus levels of its own (pane
// navigation, a locked pane, its windows) below the tab bar.
func (t *monitorTab) Deep() bool { return t.active && t.m != nil }

// Top is true when the layout has no lock, window or buffered Esc to undo,
// so the next Esc takes the focus back to the tab bar.
func (t *monitorTab) Top() bool { return t.m == nil || t.m.AtTop() }

func (t *monitorTab) SetActive(on bool) tea.Cmd {
	t.active = on
	var live tea.Cmd
	if t.live != nil {
		live = t.live.SetActive(on)
	}
	if !on || t.m != nil || t.err != nil {
		return live
	}
	layout, src := []byte(t.builtin), "built-in layout"
	if t.path != "" {
		if b, err := os.ReadFile(t.path); err == nil {
			layout, src = b, t.path
		} else if !errors.Is(err, os.ErrNotExist) || t.builtin == "" {
			t.err = err
			return live
		}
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
	if ui.Current != t.pal { // theme, view or Faraon mode changed
		t.pal = ui.Current
		p := t.pal
		t.m.Theme(ultui.Colors{Subtle: p.Muted, Accent: p.Text, Accent2: p.Silver, Warn: p.Danger, Success: p.Mark,
			Text: p.Silver, BarBg: p.Panel, ModeFg: "#ffffff", Surface: p.Line, OnSurface: p.Silver, Fill: p.Accent, OnFill: "#ffffff"})
	}
	if w != t.w || h != t.h {
		t.w, t.h = w, h
		t.m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	}
	return t.m.View()
}

func (t *monitorTab) Status() string {
	if t.m == nil {
		return t.title + ": ULTIMATE TUI panes"
	}
	return t.title + ": " + t.source + " · Enter locks a pane, Esc releases it, Esc again goes back to the tabs"
}

func (t *monitorTab) Keys() []Hint {
	return []Hint{{"enter", "lock pane"}, {"esc", "up / back to tabs"}, {"ctrl+left", "tabs"}, {"alt+1", "tab 1"}, {"f9", "szmelc"}}
}

func (t *monitorTab) Help() string {
	return `# Monitor

Panes of [ULTIMATE TUI](https://github.com/Szmelc-INC/Ultimate-Tui) inside the dashboard: the dashboard
itself, a process viewer (htop, btop or top), the journal's warnings and a shell.

The focus has three levels, and **Esc** always climbs one:

1. **The tab bar**, where a monitor opens: **Tab**, **Shift+Tab** and **1-9** pick a monitor
   like in every view, **Enter** (or an arrow, or a click into the panes) goes in.
2. **The panes**: arrows move between them, **Enter** locks one so it gets the keys, **F1** shows
   ULTIMATE TUI's own help. **Esc** goes back to the tab bar.
3. **A locked pane** gets every key; **Esc** releases it. In a shell or editor pane the first Esc
   waits for a second one, which the program gets (so vim keeps its Esc): release such a pane with
   Esc and another key, or use the keys below.

Inside, the panes get every key except **ctrl+left/right** or **alt+1-9** (the other monitors)
and **F9-F12** (the views). Ctrl+C in a locked pane stops its program; outside it asks to quit.

Your own layout: ` + "`" + `~/.config/szmelc-core/monitor.json` + "`" + `, the same JSON as ` + "`ultui run`" + `; the
pane types ` + "`szmelc-dashboard`, `szmelc-hardware`, `szmelc-firmware` and `szmelc-software`" + ` are the dashboard tabs.
`
}
