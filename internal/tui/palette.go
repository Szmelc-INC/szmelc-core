package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// command is one entry of the ':' palette.
type command struct {
	name, desc string
	run        func(m *model) tea.Cmd
}

// paletteView finds a command by typing a few letters of it. Text that
// matches nothing runs as a szmelc command line.
type paletteView struct {
	in   textinput.Model
	all  []command
	cur  int
	list []command
}

func newPalette(m *model) *paletteView {
	in := textinput.New()
	in.Prompt = ": "
	in.Placeholder = "command, tab or theme; or any szmelc command line"
	in.Focus()
	v := &paletteView{in: in}
	for _, s := range m.everySection() {
		for _, t := range s.Tabs {
			id := t.ID()
			v.all = append(v.all, command{"go " + id, "open the " + t.Title() + " tab (" + s.Title + ")", func(m *model) tea.Cmd { return m.goTab(id) }})
		}
	}
	run := func(args ...string) func(*model) tea.Cmd { return func(*model) tea.Cmd { return Do(args...) } }
	v.all = append(v.all,
		command{"update", "update everything Szmelc (szmelc update)", run("update")},
		command{"update dry-run", "show what an update would do", run("update", "--dry-run")},
		command{"refresh", "download the lists again (szmelc scan --refresh)", run("scan", "--refresh")},
		command{"detect", "system, package managers, repositories, tools", run("detect")},
		command{"fix", "check and repair dependencies, PATH, commands, launchers", run("fix")},
		command{"wizard", "set up this system step by step", run("wizard")},
		command{"repo add saur", "set up the SAUR repository", run("repo", "add", "saur")},
		command{"repo list", "repositories Szmelc knows", run("repo", "list")},
		command{"config", "all settings (szmelc config)", run("config")},
		command{"shell", "add szmelc programs to PATH", run("shell")},
		command{"version", "this program and the newest release", run("version")},
		command{"view szmelc", "F9: Szmelc apps, daemons, processes", func(m *model) tea.Cmd { return m.switchView(vSzmelc) }},
		command{"view tools", "F10: package managers, repositories, tools", func(m *model) tea.Cmd { return m.switchView(vTools) }},
		command{"view monitors", "F11: ULTIMATE TUI monitors", func(m *model) tea.Cmd { return m.switchView(vMonitors) }},
		command{"reload monitors", "read the F11 layouts again", func(m *model) tea.Cmd { return m.reloadMonitors() }},
		command{"view os", "F12: the OS dashboard", func(m *model) tea.Cmd { return m.switchView(vOS) }},
		command{"help", "F1: help for this tab", func(m *model) tea.Cmd { m.over = newHelp(m); return nil }},
		command{"settings", "F2: settings and control panel", func(m *model) tea.Cmd { m.over = newSettings(); return nil }},
		command{"quit", "leave the TUI", func(*model) tea.Cmd { return tea.Quit }},
	)
	for _, t := range ui.Themes {
		name := t.Name
		v.all = append(v.all, command{"theme " + name, t.Desc, func(m *model) tea.Cmd { return setOpt(m, "theme", name) }})
	}
	for _, g := range ui.GlyphSets {
		name := g.Name
		v.all = append(v.all, command{"glyphs " + name, "characters for marks and icons", func(m *model) tea.Cmd { return setOpt(m, "glyphs", name) }})
	}
	v.filter()
	return v
}

func setOpt(m *model, opt, val string) tea.Cmd {
	for _, it := range settingsItems {
		if it.opt == opt {
			return apply(m, it, val)
		}
	}
	return nil
}

// match reports whether all letters of q appear in s in order.
func match(s, q string) bool {
	s, q = strings.ToLower(s), strings.ToLower(q)
	for _, r := range q {
		i := strings.IndexRune(s, r)
		if i < 0 {
			return false
		}
		s = s[i+len(string(r)):]
	}
	return true
}

func (v *paletteView) filter() {
	q := strings.TrimSpace(v.in.Value())
	v.list = v.list[:0]
	for _, c := range v.all {
		if q == "" || strings.HasPrefix(c.name, q) {
			v.list = append(v.list, c)
		}
	}
	for _, c := range v.all {
		if q != "" && !strings.HasPrefix(c.name, q) && match(c.name+" "+c.desc, q) {
			v.list = append(v.list, c)
		}
	}
	v.cur = max(0, min(v.cur, len(v.list)-1))
}

func (v *paletteView) exec(m *model) (bool, tea.Cmd) {
	q := strings.TrimSpace(v.in.Value())
	if len(v.list) > 0 && !strings.HasPrefix(q, "szmelc ") {
		return true, v.list[v.cur].run(m)
	}
	q = strings.TrimSpace(strings.TrimPrefix(q, "szmelc"))
	if q == "" {
		return true, nil
	}
	return true, Do(strings.Fields(q)...)
}

func (v *paletteView) update(m *model, msg tea.Msg) (bool, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return true, nil
		case "enter":
			return v.exec(m)
		case "up", "ctrl+p", "shift+tab":
			v.cur = max(0, v.cur-1)
			return false, nil
		case "down", "ctrl+n", "tab":
			v.cur = min(len(v.list)-1, v.cur+1)
			return false, nil
		}
	case tea.MouseMsg:
		switch {
		case msg.Button == tea.MouseButtonWheelUp:
			v.cur = max(0, v.cur-1)
		case msg.Button == tea.MouseButtonWheelDown:
			v.cur = min(len(v.list)-1, v.cur+1)
		case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
			kind, arg, _ := strings.Cut(m.z.at(msg.X, msg.Y), ":")
			if i, err := strconv.Atoi(arg); kind == "cmd" && err == nil && i < len(v.list) {
				v.cur = i
				return v.exec(m)
			}
			if kind == "" {
				return true, nil // a click outside closes
			}
		}
		return false, nil
	}
	var cmd tea.Cmd
	v.in, cmd = v.in.Update(msg)
	v.filter()
	return false, cmd
}

func (v *paletteView) view(m *model, w, h int, z *zones) string {
	bw := min(w-4, 80)
	inner := bw - 4
	v.in.Width = inner - 3
	rows := max(3, min(14, h-8))
	lines := []string{v.in.View(), ui.Line.Render(strings.Repeat("─", inner))}
	top := 0
	if v.cur >= rows {
		top = v.cur - rows + 1
	}
	for i := top; i < min(len(v.list), top+rows); i++ {
		c := v.list[i]
		nw := 18
		line := " " + pad(c.name, nw) + " " + ui.Muted.Render(c.desc)
		if i == v.cur {
			line = ui.Selected.Render(pad(" "+pad(c.name, nw)+" "+c.desc, inner))
		}
		z.add(2, len(lines)+1, pad("", inner), "cmd:"+strconv.Itoa(i))
		lines = append(lines, fit(line, inner, false))
	}
	if len(v.list) == 0 {
		lines = append(lines, ui.Muted.Render(" enter runs: ")+ui.Accent.Render("szmelc "+strings.TrimPrefix(strings.TrimSpace(v.in.Value()), "szmelc ")))
	}
	lines = append(lines, "", ui.Key.Render("enter")+ui.Muted.Render(" run  ")+ui.Key.Render("↑↓")+ui.Muted.Render(" choose  ")+ui.Key.Render("esc")+ui.Muted.Render(" close"))
	// Clicks on the frame or empty lines must not close the palette.
	for y := 0; y < len(lines)+2; y++ {
		z.list = append([]zone{{0, bw, y, "frame"}}, z.list...)
	}
	return Box(": Commands", strings.Join(lines, "\n"), bw, true)
}
