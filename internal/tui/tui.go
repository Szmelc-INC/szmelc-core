// Package tui is the interactive view: sections of tabs (Szmelc software,
// daemons, processes, the system dashboard, tools) inside one shell with a
// clickable tab bar, F1 help, F2 settings and a ':' command palette. Every
// action runs the matching szmelc command in the same terminal, so the TUI
// can do nothing the CLI does not show and confirm.
package tui

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/sysinfo"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// chrome is the number of lines the shell uses around the content: the
// header with the sections, the tab bar, a rule, the status line and hints.
const chrome = 5

// contentTop is the first line of the content area.
const contentTop = 3

// overlayView is a window drawn over the tabs: help, settings, palette.
type overlayView interface {
	// update handles a message; done closes the overlay.
	update(m *model, msg tea.Msg) (done bool, cmd tea.Cmd)
	// view draws the window for a screen of w x h and registers its
	// clickable areas relative to its own top left corner.
	view(m *model, w, h int, z *zones) string
}

// The views, one per function key (F9 to F12), each with its own tabs.
const (
	vSzmelc   = iota // F9: Szmelc software, daemons, processes
	vTools           // F10: package managers, repositories, tools
	vMonitors        // F11: ULTIMATE TUI layouts
	vOS              // F12: the dashboard of the operating system
)

// viewKeys are the keys of the views, in order.
var viewKeys = []string{"f9", "f10", "f11", "f12"}

// view is the tab carousel of one view.
type view struct {
	sections []Section
	sec      int
	tab      []int
}

type model struct {
	env      *Env
	sections []Section // of the current view
	sec      int
	tab      []int   // selected tab per section
	mode     int     // the current view
	views    []view  // every view; the current one is stale while shown
	ex       *expert // F2 F2: debug helpers and jokes, shared by the copies
	os       sysinfo.OS
	w, h     int
	over     overlayView
	flash    string
	danger   bool
	mouse    bool
	bg       bool   // paint the theme background
	z        *zones // clickable areas of the last frame
	host     string
	in       bool // the focus is inside the current Deep tab, not on the tab bar
}

// Run opens the TUI.
func Run(a *cli.App) error {
	if a.View == "wizard" {
		return runWizard(a)
	}
	m := newModel(&Env{App: a})
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if m.mouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	final, err := tea.NewProgram(m, opts...).Run()
	if fm, ok := final.(model); ok {
		if a.Option("start-view") == "last" && a.Option("last-view") != viewNames[fm.mode] {
			_ = a.SetOption("last-view", viewNames[fm.mode])
		}
		for _, t := range fm.all() {
			if c, ok := t.(interface{ Close() }); ok {
				c.Close()
			}
		}
	}
	return err
}

func newModel(env *Env) model {
	host, _ := os.Hostname()
	user := os.Getenv("USER")
	if user == "" {
		user = os.Getenv("USERNAME")
	}
	if user != "" {
		host = user + "@" + host
	}
	m := model{env: env, w: 80, h: 24, z: &zones{}, host: host, mouse: env.App.Option("mouse") != "off",
		bg: env.App.Option("background") != "off", ex: &expert{since: time.Now()}}
	m.os = sysinfo.Identify()
	sys := newSystemTabs(env)
	one := func(id, title string, tabs ...Tab) view {
		return view{sections: []Section{{ID: id, Title: title, Tabs: tabs}}, tab: []int{0}}
	}
	m.views = []view{
		one("szmelc", "Szmelc", newAppsTab(env), newDaemonsTab(env), newProcsTab(env)),
		one("tools", "Tools", newToolsTab(env)),
		one("monitors", "Monitors", newMonitorTabs(sys[0])...),
		one("system", "OS", sys...),
	}
	m.sections, m.sec, m.tab = m.views[0].sections, 0, m.views[0].tab
	start := env.App.Option("start-view")
	if env.App.View != "" {
		start = env.App.View
	} else if start == "last" {
		start = env.App.Option("last-view")
	}
	if i := slices.Index(viewNames, start); i > 0 {
		m.show(i)
	}
	return m
}

// viewNames are the views as the start-view option names them.
var viewNames = []string{"szmelc", "tools", "monitors", "os"}

// switchView shows view i (F9 to F12) with the tab it had last, in its colours.
func (m *model) switchView(i int) tea.Cmd {
	i = (i%len(m.views) + len(m.views)) % len(m.views)
	if i == m.mode {
		return nil
	}
	off := m.cur().SetActive(false)
	m.show(i)
	m.in = false
	return tea.Batch(off, m.cur().SetActive(true))
}

// show makes view i current without (de)activating tabs: newModel uses it
// before Init, which activates the first tab and runs what that returns.
func (m *model) show(i int) {
	m.views[m.mode] = view{m.sections, m.sec, m.tab}
	m.mode = i
	m.sections, m.sec, m.tab = m.views[i].sections, m.views[i].sec, m.views[i].tab
	m.applyTheme()
}

// applyTheme sets the colours of the current mode: the theme in the Szmelc
// view; in the OS view dash-theme, by default the system's official colour.
func (m *model) applyTheme() {
	a := m.env.App
	if m.ex != nil && m.ex.faraon {
		ui.Use(ui.Brand("#d4af37"))
		return
	}
	if m.mode == vOS {
		switch t := a.Option("dash-theme"); {
		case t != "" && t != "os":
			ui.Apply(t, ui.Palette{})
			return
		case m.os.Color != "":
			ui.Use(ui.Brand(m.os.Color))
			return
		}
	}
	ui.Apply(a.Option("theme"), a.Palette())
}

// everySection lists the sections of every view, the current one first.
func (m model) everySection() []Section {
	all := slices.Clone(m.sections)
	for i, v := range m.views {
		if i != m.mode {
			all = append(all, v.sections...)
		}
	}
	return all
}

func (m model) cur() Tab { return m.sections[m.sec].Tabs[m.tab[m.sec]] }

// all is every tab of every view: they all get the messages, so collections
// that finish while their mode is hidden are not lost.
func (m model) all() []Tab {
	var t []Tab
	for _, s := range m.everySection() {
		t = append(t, s.Tabs...)
	}
	return t
}

func (m model) contentH() int { return max(1, m.h-chrome) }

func (m model) Init() tea.Cmd {
	var cmds []tea.Cmd
	for _, t := range m.all() {
		cmds = append(cmds, t.Init())
	}
	return tea.Batch(append(cmds, m.cur().SetActive(true))...)
}

// switchTo makes section s, tab t the visible one, with the focus on the tab
// bar.
func (m *model) switchTo(s, t int) tea.Cmd {
	m.in = false
	s = (s%len(m.sections) + len(m.sections)) % len(m.sections)
	n := len(m.sections[s].Tabs)
	t = (t%n + n) % n
	if s == m.sec && t == m.tab[m.sec] {
		return nil
	}
	off := m.cur().SetActive(false)
	m.sec, m.tab[s] = s, t
	return tea.Batch(off, m.cur().SetActive(true))
}

// step moves through all tabs in order, through the pages of a Paged tab
// and across sections, wrapping around at both ends.
func (m *model) step(d int) tea.Cmd {
	if p, ok := m.cur().(Paged); ok {
		if c := p.Pages(); c.Cur+d >= 0 && c.Cur+d < c.N {
			m.in = false
			p.SetPage(c.Cur + d)
			return nil
		}
	}
	s, t := m.sec, m.tab[m.sec]+d
	if t >= len(m.sections[s].Tabs) {
		s, t = (s+1)%len(m.sections), 0
	} else if t < 0 {
		s = (s - 1 + len(m.sections)) % len(m.sections)
		t = len(m.sections[s].Tabs) - 1
	}
	cmd := m.switchTo(s, t)
	if p, ok := m.cur().(Paged); ok && p.Pages().N > 0 {
		p.SetPage(map[bool]int{true: 0, false: p.Pages().N - 1}[d > 0])
	}
	return cmd
}

// pick selects a page by digit: a tab of the bar, or a page of the only tab
// when that tab is Paged.
func (m *model) pick(k string) (tea.Cmd, bool) {
	bar := Carousel{m.tab[m.sec], len(m.sections[m.sec].Tabs)}
	if p, ok := m.cur().(Paged); ok && bar.N == 1 {
		i, ok := p.Pages().Pick(k)
		if ok {
			m.in = false
			p.SetPage(i)
		}
		return nil, ok
	}
	i, ok := bar.Pick(k)
	if !ok {
		return nil, false
	}
	return m.switchTo(m.sec, i), true
}

// deep returns the current tab when it is a Deep tab with levels now.
func (m model) deep() (Deep, bool) {
	d, ok := m.cur().(Deep)
	return d, ok && d.Deep()
}

// atBar reports whether the focus is on the tab bar of a Deep tab.
func (m model) atBar() bool {
	_, ok := m.deep()
	return ok && !m.in
}

// goTab switches to the section or tab with that id, in either mode.
func (m *model) goTab(id string) tea.Cmd {
	if !m.has(id) {
		for i, v := range m.views {
			for _, sec := range v.sections {
				if i != m.mode && (sec.ID == id || slices.ContainsFunc(sec.Tabs, func(t Tab) bool { return t.ID() == id })) {
					return tea.Batch(m.switchView(i), m.goTab(id))
				}
			}
		}
		return nil
	}
	for s, sec := range m.sections {
		if sec.ID == id {
			return m.switchTo(s, m.tab[s])
		}
		for t, tab := range sec.Tabs {
			if tab.ID() == id {
				return m.switchTo(s, t)
			}
		}
	}
	return nil
}

// has reports whether a section or tab of the current mode has that id.
func (m model) has(id string) bool {
	for _, sec := range m.sections {
		if sec.ID == id || slices.ContainsFunc(sec.Tabs, func(t Tab) bool { return t.ID() == id }) {
			return true
		}
	}
	return false
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.ex.note(msg)
	switch msg := msg.(type) {
	case expertTick:
		m.ex.hue, m.ex.walkX = m.ex.hue+12, m.ex.walkX+1
		if m.ex.animated() {
			return m, expertTickCmd()
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case flashMsg:
		m.flash, m.danger = msg.text, msg.danger
		return m, nil
	case FinishedMsg:
		m.flash, m.danger = "", false
		if msg.Err != nil {
			m.flash, m.danger = "the last command did not succeed", true
		}
	case tea.KeyMsg:
		return m.key(msg)
	case tea.MouseMsg:
		return m.click(msg)
	}
	return m, m.broadcast(msg)
}

func (m model) broadcast(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for _, t := range m.all() {
		cmds = append(cmds, t.Update(msg))
	}
	return tea.Batch(cmds...)
}

func (m model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	if m.ex.key(s) {
		m.ex.faraon = !m.ex.faraon
		if m.ex.faraon {
			ui.Use(ui.Brand("#d4af37"))
			return m, Flash("Faraon Sernik znowu rozpierdala szmelc "+cli.Version+", nowość: tryb Faraona! (↑↑↓↓←→←→ b a again to leave)", false)
		}
		m.applyTheme()
		return m, Flash("Faraon wraca do piramidy.", false)
	}
	if i := slices.Index(viewKeys, s); i >= 0 {
		m.over = nil
		return m, m.switchView(i)
	}
	if d, ok := m.deep(); ok && m.over == nil {
		// ctrl+left/right and alt+1-9 move between the tabs from both levels
		// and keep the level; the other keys depend on where the focus is.
		in, moved, cmd := m.in, true, tea.Cmd(nil)
		switch digit, alt := strings.CutPrefix(s, "alt+"); {
		case s == "ctrl+left":
			cmd = m.step(-1)
		case s == "ctrl+right":
			cmd = m.step(1)
		case alt && len(digit) == 1:
			cmd, moved = m.pick(digit)
		default:
			moved = false
		}
		if moved {
			m.in = in
			return m, cmd
		}
		if m.in {
			if s == "esc" && d.Top() { // nothing left to leave inside: back to the tab bar
				m.in = false
				return m, nil
			}
			return m, m.cur().Update(k)
		}
		switch s {
		case "enter": // one level down: into the tab
			m.in = true
			return m, nil
		case "esc": // already at the top
			return m, nil
		}
	}
	if s == "ctrl+c" {
		return m, tea.Quit
	}
	if m.over != nil {
		done, cmd := m.over.update(&m, k)
		if done {
			m.over = nil
		}
		return m, cmd
	}
	t := m.cur()
	if t.Capturing() {
		return m, t.Update(k)
	}
	m.flash = ""
	switch s {
	case "q":
		return m, tea.Quit
	case "f1", "?":
		m.over = newHelp(&m)
		return m, nil
	case "f2", ",":
		m.over = newSettings()
		return m, nil
	case ":", "ctrl+p", "ctrl+k":
		m.over = newPalette(&m)
		return m, nil
	case "tab":
		return m, m.step(1)
	case "shift+tab":
		return m, m.step(-1)
	case "]", "ctrl+right", "f3":
		return m, m.switchView(m.mode + 1)
	case "[", "ctrl+left":
		return m, m.switchView(m.mode - 1)
	case "f5":
		return m, t.Update(keyMsg("r"))
	}
	if cmd, ok := m.pick(s); ok {
		return m, cmd
	}
	if m.atBar() { // a key the shell does not use goes into the tab
		m.in = true
	}
	return m, t.Update(k)
}

func (m model) click(ev tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.over != nil {
		done, cmd := m.over.update(&m, ev)
		if done {
			m.over = nil
		}
		return m, cmd
	}
	if ev.Button == tea.MouseButtonLeft && ev.Action == tea.MouseActionPress {
		if id := m.z.at(ev.X, ev.Y); id != "" {
			return m.zone(id)
		}
	}
	if ev.Y >= contentTop && ev.Y < contentTop+m.contentH() {
		if m.atBar() && ev.Action == tea.MouseActionPress && ev.Button != tea.MouseButtonWheelUp && ev.Button != tea.MouseButtonWheelDown {
			m.in = true // a click into a Deep tab goes into it
		}
		ev.Y -= contentTop
		return m, m.cur().Update(ev)
	}
	return m, nil
}

// zone runs what a click on a registered area means.
func (m model) zone(id string) (tea.Model, tea.Cmd) {
	kind, arg, _ := strings.Cut(id, ":")
	switch kind {
	case "sec":
		n, _ := strconv.Atoi(arg)
		return m, m.switchTo(n, m.tab[n])
	case "tab":
		n, _ := strconv.Atoi(arg)
		return m, m.switchTo(m.sec, n)
	case "key":
		return m.key(keyMsg(arg))
	case "hint": // as if typed: shell keys (F9, ctrl+left, ...) reach the shell
		return m.key(keyMsg(arg))
	}
	return m, nil
}

// globalKeys are the keycaps on the right of the header.
func (m model) globalKeys() [][2]string {
	return [][2]string{{"f1", "F1 help"}, {"f2", "F2 settings"}, {":", ": commands"}}
}

func (m model) View() string {
	start := time.Now()
	defer func() { m.ex.frame = time.Since(start) }()
	m.z.list = m.z.list[:0]
	w := m.w
	var b strings.Builder

	// Line 0: logo, sections, global keys.
	name, ver := "SZMELC CORE", ui.Muted.Render(cli.Version)
	if m.mode == vOS {
		name, ver = strings.ToUpper(or(m.os.Name, "System")), ui.Muted.Render("dashboard")
	}
	name = m.ex.decorate(name)
	from, to := m.ex.logoColours()
	logo := " " + ui.Gradient("▓▒░ "+name, from, to) + " " + ver + " "
	if ui.G.Name == "ascii" {
		logo = " " + ui.Bold.Inherit(ui.Accent).Render(name) + " " + ver + " "
	}
	x, line := lipgloss.Width(logo), logo
	for i, v := range m.views {
		st, sec := ui.TabOff, v.sections[0]
		if i == m.mode {
			st = ui.TabOn
		}
		seg := st.Render(strings.ToUpper(viewKeys[i]) + " " + ui.Icon(sec.ID) + strings.ToUpper(sec.Title))
		x = m.z.add(x, 0, seg, "key:"+viewKeys[i]) + 1
		line += seg + " "
	}
	right, keys := "", m.globalKeys()
	for _, k := range keys {
		right += ui.Key.Render(k[1]) + " "
	}
	if gap := w - lipgloss.Width(line) - lipgloss.Width(right); gap >= 1 {
		rx := lipgloss.Width(line) + gap
		for _, k := range keys {
			rx = m.z.add(rx, 0, ui.Key.Render(k[1]), "key:"+k[0]) + 1
		}
		fill := strings.Repeat(" ", gap)
		if m.ex.walk && gap > 6 {
			p := m.ex.walkX % (gap - 4)
			fill = strings.Repeat(" ", p) + ui.Accent.Render(walker[m.ex.walkX%2]) + strings.Repeat(" ", gap-p-3)
		}
		line += fill + right
	}
	b.WriteString(line + "\n")

	// Line 1: the numbered tabs of the section, user@host on the right.
	x, line = 1, " "
	for i, t := range m.sections[m.sec].Tabs {
		name := ui.Silver.Render(ui.Icon(t.ID()) + t.Title())
		if i == m.tab[m.sec] {
			st := ui.Bold.Inherit(ui.Accent)
			if m.atBar() { // the focus is on the bar, not in the tab
				st = st.Underline(true)
			}
			name = st.Render(ui.Icon(t.ID()) + t.Title())
		}
		seg := " " + ui.Muted.Render(strconv.Itoa(i+1)) + " " + name + " "
		x = m.z.add(x, 1, seg, "tab:"+strconv.Itoa(i)) + 1
		line += seg + ui.Line.Render(ui.G.Sep)
	}
	host := ui.Muted.Render(m.host) + " "
	if gap := w - lipgloss.Width(line) - lipgloss.Width(host); gap >= 1 {
		line += strings.Repeat(" ", gap) + host
	}
	b.WriteString(line + "\n")

	// Line 2: a rule, brighter under the selected tab.
	b.WriteString(m.rule(w) + "\n")

	// Content.
	ch := m.contentH()
	bl := strings.Split(m.cur().View(w, ch), "\n")
	for i := range ch {
		if i < len(bl) {
			b.WriteString(bl[i])
		}
		b.WriteString("\n")
	}

	// Status line and hints.
	status, st := m.cur().Status(), ui.Silver
	hints := m.cur().Keys()
	if m.atBar() {
		status = m.cur().Title() + ": tab, shift+tab, 1-9 pick a tab · enter, an arrow or a click goes in · esc inside goes back up"
		hints = []Hint{{"enter", "go in"}, {"tab", "next tab"}, {"shift+tab", "previous"}, {"f1", "help"}, {"q", "quit"}}
	}
	if m.flash != "" {
		status, st = m.flash, ui.Accent
		if m.danger {
			st = ui.Danger
		}
	}
	if extra := m.ex.status(); extra != "" {
		status += "  ·  " + extra
	}
	b.WriteString(ui.Panel.Render(pad(" "+st.Render(ansi.Strip(status)), w)) + "\n")
	x, line = 1, " "
	for _, h := range hints {
		seg := ui.Key.Render(keyName(h.Key)) + ui.Muted.Render(" "+h.Label)
		if lipgloss.Width(line)+lipgloss.Width(seg)+2 > w {
			break
		}
		x = m.z.add(x, m.h-1, seg, "hint:"+h.Key) + 2
		line += seg + "  "
	}
	b.WriteString(line)

	out := clip(b.String(), w, m.h)
	if m.over != nil {
		oz := &zones{}
		fg := clip(m.over.view(&m, w, m.h, oz), w, m.h)
		var ox, oy int
		out, ox, oy = overlay(out, fg, w, m.h)
		m.z.list = m.z.list[:0] // the tabs below are not clickable now
		for _, c := range oz.list {
			m.z.list = append(m.z.list, zone{c.x0 + ox, c.x1 + ox, c.y + oy, c.id})
		}
	}
	if m.bg {
		out = ui.Paint(out, w)
	}
	return out
}

// rule is the line under the tab bar, brighter under the selected tab.
func (m model) rule(w int) string {
	start, end, x := 1, 1, 1
	for i, t := range m.sections[m.sec].Tabs {
		seg := lipgloss.Width(" "+strconv.Itoa(i+1)+" "+ui.Icon(t.ID())+t.Title()+" ") + 1
		if i == m.tab[m.sec] {
			start, end = x, x+seg-1
		}
		x += seg
	}
	thin, thick := "─", "━"
	if ui.G.Name == "ascii" {
		thin, thick = "-", "="
	}
	return ui.Line.Render(strings.Repeat(thin, start)) + ui.Accent.Render(strings.Repeat(thick, max(0, end-start))) +
		ui.Line.Render(strings.Repeat(thin, max(0, w-end)))
}

// keyName is how a key is written on a keycap.
func keyName(k string) string {
	switch k {
	case " ":
		return "space"
	case "enter":
		return "enter"
	}
	return k
}

type action struct{ *exec.Cmd }

func (a *action) SetStdin(r io.Reader)  { a.Stdin = r }
func (a *action) SetStdout(w io.Writer) { a.Stdout = w }
func (a *action) SetStderr(w io.Writer) { a.Stderr = w }
func (a *action) Run() error {
	fmt.Fprint(a.Stdout, "\033[H\033[2J") // the normal screen still shows the previous action
	err := a.Cmd.Run()
	fmt.Fprint(a.Stdout, "\n"+ui.Muted.Render("  Press Enter to return"))
	b := make([]byte, 1)
	for {
		if n, rerr := a.Stdin.Read(b); rerr != nil || n > 0 && (b[0] == '\n' || b[0] == '\r') {
			return err
		}
	}
}

// clip keeps every line inside the window, so a narrow terminal cuts instead of
// wrapping and scrolling.
func clip(s string, w, h int) string {
	ls := strings.Split(s, "\n")
	ls = ls[:min(len(ls), max(1, h))]
	for i := range ls {
		if lipgloss.Width(ls[i]) > w {
			ls[i] = ansi.Truncate(ls[i], max(1, w), "")
		}
	}
	return strings.Join(ls, "\n")
}
