package tui

import (
	"os"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// setting is one line of the control panel: an option that cycles through
// its values, or a button that runs a szmelc command.
type setting struct {
	opt, label, desc string
	args             []string // button: the szmelc command
}

var settingsItems = []setting{
	{opt: "theme", label: "Theme", desc: "colours of the CLI and TUI"},
	{opt: "start-view", label: "Start view", desc: "the view the TUI opens with; last = where you left it"},
	{opt: "dash-theme", label: "OS theme", desc: "colours of the F12 OS dashboard; os = the system's official colour"},
	{opt: "glyphs", label: "Glyphs", desc: "unicode, plain ascii, or icons for Nerd Fonts"},
	{opt: "color", label: "Colour", desc: "auto follows the terminal and NO_COLOR"},
	{opt: "truecolor", label: "Truecolor", desc: "24-bit colour; off falls back to 256 colours, auto asks the terminal"},
	{opt: "background", label: "Background", desc: "paint the theme background; off keeps the terminal's own"},
	{opt: "mouse", label: "Mouse", desc: "clicks and wheel in the TUI"},
	{opt: "elevate", label: "Root by", desc: "command used to become root; auto picks the first found"},
	{opt: "launchers", label: "Launchers", desc: "install adds menu launchers; desktop adds desktop shortcuts too"},
	{label: "Update everything", args: []string{"update"}, desc: "szmelc update"},
	{label: "Refresh lists", args: []string{"scan", "--refresh"}, desc: "szmelc scan --refresh"},
	{label: "Detect system", args: []string{"detect"}, desc: "szmelc detect"},
	{label: "Fix everything", args: []string{"fix"}, desc: "szmelc fix"},
	{label: "Setup wizard", args: []string{"wizard"}, desc: "szmelc wizard"},
	{label: "Fix launchers", args: []string{"launcher", "fix"}, desc: "szmelc launcher fix"},
	{label: "Add SAUR", args: []string{"repo", "add", "saur"}, desc: "szmelc repo add saur"},
	{label: "All settings", args: []string{"config"}, desc: "szmelc config"},
}

// settingsView is the F2 control panel.
type settingsView struct{ cur int }

func newSettings() *settingsView { return &settingsView{} }

// values lists what an option can be; "" stands for the default.
func values(opt string) []string {
	v := cli.Choices(opt)
	if opt == "elevate" || opt == "color" || opt == "truecolor" {
		return append([]string{""}, slices.DeleteFunc(slices.Clone(v), func(s string) bool { return s == "auto" })...)
	}
	return v
}

func shown(opt, v string) string {
	if v != "" {
		return v
	}
	switch opt {
	case "theme":
		return ui.Themes[0].Name
	case "glyphs":
		return ui.GlyphSets[0].Name
	case "mouse", "background":
		return "on"
	case "dash-theme":
		return "os"
	case "start-view":
		return "szmelc"
	case "launchers":
		return "menu"
	}
	return "auto"
}

// cycle moves an option d values on, saves it and applies it at once.
func (v *settingsView) cycle(m *model, it setting, d int) tea.Cmd {
	a := m.env.App
	vals := values(it.opt)
	cur := a.Option(it.opt)
	i := slices.Index(vals, cur)
	if i < 0 {
		i = slices.Index(vals, shown(it.opt, cur))
	}
	return apply(m, it, vals[((i+d)%len(vals)+len(vals))%len(vals)])
}

// apply saves an option and makes it take effect at once.
func apply(m *model, it setting, next string) tea.Cmd {
	a := m.env.App
	if err := a.SetOption(it.opt, next); err != nil {
		return Flash(err.Error(), true)
	}
	var cmd tea.Cmd
	switch it.opt {
	case "theme", "color", "truecolor":
		ui.Setup(a.Option("color"), a.Option("truecolor"), a.Option("theme"), a.Palette(), os.Stdout)
		m.applyTheme()
	case "dash-theme":
		m.applyTheme()
	case "background":
		m.bg = next != "off"
	case "glyphs":
		ui.UseGlyphs(next)
	case "mouse":
		m.mouse = next != "off"
		cmd = tea.DisableMouse
		if m.mouse {
			cmd = tea.EnableMouseCellMotion
		}
	}
	return tea.Batch(cmd, Flash(it.label+": "+shown(it.opt, next)+" (saved)", false))
}

func (v *settingsView) press(m *model, d int) (bool, tea.Cmd) {
	it := settingsItems[v.cur]
	if it.opt != "" {
		return false, v.cycle(m, it, d)
	}
	return true, Do(it.args...)
}

func (v *settingsView) update(m *model, msg tea.Msg) (bool, tea.Cmd) {
	n := len(settingsItems)
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "f2": // twice: the expert panel
			m.over = &expertView{}
			return false, nil
		case "esc", "q", ",":
			return true, nil
		case "up", "k", "shift+tab":
			v.cur = (v.cur - 1 + n) % n
		case "down", "j", "tab":
			v.cur = (v.cur + 1) % n
		case "left", "h", "-":
			if settingsItems[v.cur].opt != "" {
				return v.press(m, -1)
			}
		case "right", "l", "+", "enter", " ":
			return v.press(m, 1)
		}
	case tea.MouseMsg:
		switch {
		case msg.Button == tea.MouseButtonWheelUp:
			v.cur = (v.cur - 1 + n) % n
		case msg.Button == tea.MouseButtonWheelDown:
			v.cur = (v.cur + 1) % n
		case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
			kind, arg, _ := strings.Cut(m.z.at(msg.X, msg.Y), ":")
			i, err := strconv.Atoi(arg)
			if kind == "close" {
				return true, nil
			}
			if err != nil || i < 0 || i >= n {
				return false, nil
			}
			v.cur = i
			switch kind {
			case "prev":
				return v.press(m, -1)
			case "next", "item":
				return v.press(m, 1)
			}
		}
	}
	return false, nil
}

func (v *settingsView) view(m *model, w, h int, z *zones) string {
	a := m.env.App
	bw := min(w-2, 96)
	inner := bw - 4
	var lines []string
	add := func(s string) { lines = append(lines, s) }

	add(ui.Bold.Inherit(ui.Silver).Render("Appearance and behaviour"))
	for i, it := range settingsItems {
		if it.opt == "" {
			continue
		}
		ptr := "  "
		if i == v.cur {
			ptr = ui.Accent.Render(ui.G.Pointer + " ")
		}
		val := shown(it.opt, a.Option(it.opt))
		extra := ""
		if it.opt == "theme" {
			extra = " " + ui.Swatch(ui.ThemeNamed(val).Palette) + " " + ui.Muted.Render(ui.ThemeNamed(val).Desc)
		} else {
			extra = " " + ui.Muted.Render(it.desc)
		}
		label := ptr + pad(it.label, 9)
		left, right := ui.Muted.Render("◂"), ui.Muted.Render("▸")
		if ui.G.Name == "ascii" {
			left, right = ui.Muted.Render("<"), ui.Muted.Render(">")
		}
		vs := ui.Bold.Inherit(ui.Accent).Render(pad(val, 8))
		if i == v.cur {
			vs = ui.Selected.Render(" " + pad(val, 8) + " ")
		} else {
			vs = " " + vs + " "
		}
		y := len(lines)
		x := 2 + lipgloss.Width(label) + 1
		z.add(2, y, label, "item:"+strconv.Itoa(i))
		x = z.add(x, y, left, "prev:"+strconv.Itoa(i))
		x = z.add(x, y, vs, "item:"+strconv.Itoa(i))
		z.add(x, y, right, "next:"+strconv.Itoa(i))
		add(ansiCut(label+" "+left+vs+right+extra, inner))
	}

	add("")
	add(ui.Bold.Inherit(ui.Silver).Render("Actions"))
	y, x, row := len(lines), 2, ""
	for i, it := range settingsItems {
		if it.opt != "" {
			continue
		}
		btn := ui.Key.Render(it.label)
		if i == v.cur {
			btn = ui.TabOn.Render(it.label)
		}
		if lipgloss.Width(row)+lipgloss.Width(btn)+1 > inner {
			add(row)
			y, x, row = len(lines), 2, ""
		}
		x = z.add(x, y, btn, "btn:"+strconv.Itoa(i)) + 1
		row += btn + " "
	}
	add(row)
	if it := settingsItems[v.cur]; it.opt == "" {
		add(ui.Muted.Render("  runs: ") + ui.Accent.Render(it.desc))
	} else {
		add("")
	}

	add("")
	p := a.Platform()
	root := p.Elevate
	if p.Root {
		root = "already root"
	}
	status := KV([][2]string{
		{"Version", cli.Version},
		{"System", strings.TrimSpace(p.Name + " " + p.Version + "  " + p.Arch)},
		{"Packages", p.PrimaryMgr},
		{"Root by", root},
		{"Config", cli.ConfigPath()},
	})
	keys := KV([][2]string{
		{"F1 ?", "help for this tab"},
		{"F2 ,", "this panel"},
		{": ^P", "command palette"},
		{"tab 1-9", "switch tabs"},
		{"F9-F12 [ ]", "Szmelc, Tools, Monitors, OS"},
		{"F2 F2", "expert mode"},
		{"q", "quit"},
	})
	sw := inner/2 - 1
	add(lipgloss.JoinHorizontal(lipgloss.Top, Box("Status", status, sw, false), "  ", Box("Shortcuts", keys, inner-sw-2, false)))
	add("")
	add(ui.Key.Render("↑↓") + ui.Muted.Render(" choose  ") + ui.Key.Render("←→") + ui.Muted.Render(" change  ") +
		ui.Key.Render("enter") + ui.Muted.Render(" press  ") + ui.Key.Render("esc") + ui.Muted.Render(" close   changes are saved at once"))
	closeY := len(lines) - 1

	body := strings.Join(lines, "\n")
	// The clickable areas above count from the first body line; the box adds
	// one line of border on top and two columns on the left.
	for i := range z.list {
		z.list[i].y++
	}
	z.add(2+lipgloss.Width(ui.Key.Render("↑↓")+" choose  "+ui.Key.Render("←→")+" change  "+ui.Key.Render("enter")+" press  "), closeY+1, ui.Key.Render("esc"), "close")
	return Box(ui.Icon("system")+"Settings · Szmelc control panel", body, bw, true)
}

// ansiCut keeps a styled line within n columns.
func ansiCut(s string, n int) string { return fit(s, n, false) }
