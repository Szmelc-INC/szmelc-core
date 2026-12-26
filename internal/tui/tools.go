package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/platform"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

type toolsMgrMsg struct {
	gen  int
	list []platform.ManagerDetail
}

type toolsToolMsg struct {
	gen  int
	list []platform.ToolDetail
}

// repoRow is a repository with the manager it belongs to.
type repoRow struct {
	mgr string
	platform.Repo
}

// The three views of the left list.
const (
	viewManagers = iota
	viewRepos
	viewTools
)

var toolsViews = []string{"Managers", "Repositories", "Tools"}

// toolsTab shows package managers, their repositories and the system tools.
type toolsTab struct {
	env    *Env
	view   int
	lists  [3]List
	mgrs   []platform.ManagerDetail
	repos  []repoRow
	tools  []platform.ToolDetail
	gen    int // probe generation: results of an older probe are dropped
	loaded bool
	busyM  bool
	busyT  bool
	filter string
	typing bool

	// layout of the last View, for the mouse
	lw, listH int
	tabX      [3][2]int
}

func newToolsTab(env *Env) Tab { return &toolsTab{env: env} }

func (t *toolsTab) ID() string      { return "tools" }
func (t *toolsTab) Title() string   { return "Tools" }
func (t *toolsTab) Init() tea.Cmd   { return nil }
func (t *toolsTab) Capturing() bool { return t.typing }
func (t *toolsTab) busy() bool      { return t.busyM || t.busyT }
func (t *toolsTab) rows() int       { return max(1, t.listH-1) }
func (t *toolsTab) SetActive(on bool) tea.Cmd {
	if on && !t.loaded {
		return t.probe()
	}
	return nil
}

// probe looks at the system again; slow programs run in the background.
func (t *toolsTab) probe() tea.Cmd {
	t.loaded, t.busyM, t.busyT = true, true, true
	t.gen++
	gen, app := t.gen, t.env.App
	return tea.Batch(
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return toolsMgrMsg{gen, platform.Probe(ctx, app.Platform())}
		},
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return toolsToolMsg{gen, platform.ProbeTools(ctx)}
		})
}

func (t *toolsTab) match(parts ...string) bool {
	return t.filter == "" || strings.Contains(strings.ToLower(strings.Join(parts, " ")), strings.ToLower(t.filter))
}

func (t *toolsTab) shownMgrs() []platform.ManagerDetail {
	var out []platform.ManagerDetail
	for _, m := range t.mgrs {
		if t.match(m.Name, string(m.Kind), m.Path) {
			out = append(out, m)
		}
	}
	return out
}

func (t *toolsTab) shownRepos() []repoRow {
	var out []repoRow
	for _, r := range t.repos {
		if t.match(r.mgr, r.Name, r.Kind, r.State, r.Note) {
			out = append(out, r)
		}
	}
	return out
}

func (t *toolsTab) shownTools() []platform.ToolDetail {
	var out []platform.ToolDetail
	for _, d := range t.tools {
		if t.match(d.Name, d.Kind, d.Path) {
			out = append(out, d)
		}
	}
	return out
}

func (t *toolsTab) count() int {
	switch t.view {
	case viewRepos:
		return len(t.shownRepos())
	case viewTools:
		return len(t.shownTools())
	}
	return len(t.shownMgrs())
}

func (t *toolsTab) setView(v int) {
	t.view, t.filter, t.typing = v, "", false
}

// Pages makes the three lists a tab set: Tab, Shift+Tab and 1-3 move through
// them (Paged).
func (t *toolsTab) Pages() Carousel { return Carousel{t.view, len(toolsViews)} }
func (t *toolsTab) SetPage(i int)   { t.setView(i) }

func (t *toolsTab) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case toolsMgrMsg:
		if msg.gen != t.gen {
			return nil
		}
		t.busyM, t.mgrs, t.repos = false, msg.list, nil
		for _, m := range msg.list {
			for _, r := range m.Repos {
				t.repos = append(t.repos, repoRow{m.Name, r})
			}
		}
	case toolsToolMsg:
		if msg.gen == t.gen {
			t.busyT, t.tools = false, msg.list
		}
	case FinishedMsg:
		return t.probe()
	case tea.MouseMsg:
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && msg.Y == 0 {
			for v, x := range t.tabX {
				if msg.X >= x[0] && msg.X < x[1] {
					t.setView(v)
				}
			}
			return nil
		}
		if msg.Button == tea.MouseButtonLeft && t.lw > 0 && msg.X >= t.lw {
			return nil // the detail box
		}
		l := &t.lists[t.view]
		l.N = t.count()
		if l.Mouse(msg, 2, t.rows()) {
			return t.key(keyMsg("enter"))
		}
	case tea.KeyMsg:
		return t.key(msg)
	}
	return nil
}

func (t *toolsTab) key(k tea.KeyMsg) tea.Cmd {
	l := &t.lists[t.view]
	if t.typing {
		switch k.Type {
		case tea.KeyEnter:
			t.typing = false
		case tea.KeyEsc:
			t.typing, t.filter = false, ""
		case tea.KeyBackspace:
			if r := []rune(t.filter); len(r) > 0 {
				t.filter = string(r[:len(r)-1])
			}
		case tea.KeyRunes, tea.KeySpace:
			t.filter += string(k.Runes)
		}
		l.Cur, l.Top = 0, 0
		return nil
	}
	l.N = t.count()
	if l.Keys(k.String(), t.rows()) {
		return nil
	}
	switch k.String() {
	case "esc":
		t.filter = ""
	case "/":
		t.typing = true
	case "v":
		t.setView((t.view + 1) % 3)
	case "r", "f5":
		return t.probe()
	case "enter":
		return t.enter()
	}
	return nil
}

// enter opens the manager in the CLI, adds a repository, or says why not.
func (t *toolsTab) enter() tea.Cmd {
	l := t.lists[t.view]
	switch t.view {
	case viewManagers:
		if v := t.shownMgrs(); l.Cur < len(v) {
			return Do("tools", v[l.Cur].Name)
		}
	case viewRepos:
		if v := t.shownRepos(); l.Cur < len(v) {
			r := v[l.Cur]
			switch {
			case len(r.Add) > 0 && r.State != "enabled":
				return Do(r.Add...)
			case r.State == "enabled":
				return Flash(r.Name+" is already enabled", false)
			case r.URL != "":
				return Flash(r.Name+": "+r.URL, false)
			}
			return Flash(r.Name+" cannot be added from here", false)
		}
	case viewTools:
		if v := t.shownTools(); l.Cur < len(v) {
			if v[l.Cur].Path == "" {
				return Flash(v[l.Cur].Name+" is not installed", false)
			}
			return Flash(v[l.Cur].Path, false)
		}
	}
	return nil
}

func repoGlyph(state string) string {
	switch state {
	case "enabled":
		return ui.Accent.Render(ui.G.Installed)
	case "disabled":
		return ui.Muted.Render(ui.G.Off)
	}
	return ui.Muted.Render(ui.G.Available)
}

func pkgs(n int) string { return cli.Count(n) }

func repoCount(rs []platform.Repo) string {
	n, any := 0, false
	for _, r := range rs {
		if r.Kind != "aur" {
			any = true
		}
		if r.State == "enabled" && r.Kind != "aur" {
			n++
		}
	}
	if !any {
		return ""
	}
	return itoa(n)
}

func (t *toolsTab) View(w, h int) string {
	t.lw, t.listH = 0, 0
	var b strings.Builder
	// view selector
	x := 2
	b.WriteString("  ")
	for v, n := range toolsViews {
		s := ui.Muted.Render(" " + n + " ")
		if v == t.view {
			s = ui.TabOn.Render(n)
			s = " " + s + " "
		}
		t.tabX[v] = [2]int{x, x + lipgloss.Width(s)}
		x += lipgloss.Width(s) + 1
		b.WriteString(s + " ")
	}
	b.WriteString(ui.Muted.Render(" v switches"))
	head := b.String()

	body := h - 1
	var out string
	loading := t.busyM && len(t.mgrs) == 0
	if t.view == viewTools {
		loading = t.busyT && len(t.tools) == 0
	}
	if loading {
		out = "\n  " + ui.Muted.Render("looking at package managers ...")
	} else {
		lw, listH, detailW, detailH := w, body, 0, 0
		switch {
		case w >= 100:
			lw = w * 3 / 5
			detailW, detailH = w-lw-1, body
			t.lw = lw
		case body >= 17:
			// stacked: the list takes what it needs, the box the rest
			listH = max(5, min(t.count()+1, body-8))
			detailW, detailH = w, body-listH
		}
		t.listH = listH
		list := strings.Join(padLines(strings.Split(t.table(lw, listH), "\n"), listH), "\n")
		switch {
		case detailW == 0:
			out = list
		case t.lw == 0:
			out = list + "\n" + t.detail(detailW, detailH)
		default:
			out = lipgloss.JoinHorizontal(lipgloss.Top, list, " ", t.detail(detailW, detailH))
		}
	}
	ls := strings.Split(head+"\n"+out, "\n")
	if len(ls) > h {
		ls = ls[:h]
	}
	for i, l := range ls {
		ls[i] = ansi.Truncate(l, w, "")
	}
	return strings.Join(ls, "\n")
}

func padLines(ls []string, n int) []string {
	for len(ls) < n {
		ls = append(ls, "")
	}
	return ls[:min(len(ls), n)]
}

func (t *toolsTab) table(w, h int) string {
	l := &t.lists[t.view]
	var cols []Col
	var rows [][]string
	switch t.view {
	case viewRepos:
		wide := w >= 70
		cols = []Col{{"", 1, false}, {"REPOSITORY", 0, false}, {"MANAGER", 8, false}, {"STATE", 9, false}}
		if wide {
			cols = []Col{{"", 1, false}, {"REPOSITORY", 26, false}, {"MANAGER", 8, false}, {"KIND", 11, false}, {"STATE", 9, false}, {"NOTE", 0, false}}
		}
		for _, r := range t.shownRepos() {
			name := ui.Accent.Render(r.Name)
			if r.State != "enabled" {
				name = ui.Muted.Render(r.Name)
			}
			row := []string{repoGlyph(r.State), name, ui.Muted.Render(r.mgr), ui.Muted.Render(r.State)}
			if wide {
				note := r.Note
				if a := cli.RepoAction(r.Repo); a != "" {
					note = a
				}
				row = []string{repoGlyph(r.State), name, ui.Muted.Render(r.mgr), ui.Muted.Render(r.Kind), ui.Muted.Render(r.State), ui.Muted.Render(note)}
			}
			rows = append(rows, row)
		}
	case viewTools:
		wide := w >= 60
		cols = []Col{{"", 1, false}, {"NAME", 11, false}, {"VERSION", 12, false}, {"PATH", 0, false}}
		if wide {
			cols = []Col{{"", 1, false}, {"NAME", 11, false}, {"KIND", 10, false}, {"VERSION", 12, false}, {"PATH", 0, false}}
		}
		for _, d := range t.shownTools() {
			g, name, path := ui.Accent.Render(ui.G.Installed), ui.Accent.Render(d.Name), ui.Muted.Render(d.Path)
			if d.Path == "" {
				g, name, path = ui.Muted.Render(ui.G.Available), ui.Muted.Render(d.Name), ui.Muted.Render("not found")
			}
			row := []string{g, name, d.Version, path}
			if wide {
				row = []string{g, name, ui.Muted.Render(d.Kind), d.Version, path}
			}
			rows = append(rows, row)
		}
	default:
		switch {
		case w >= 75:
			cols = []Col{{"", 1, false}, {"NAME", 11, false}, {"KIND", 9, false}, {"VERSION", 10, false}, {"PKGS", 5, true}, {"REPOS", 5, true}, {"PATH", 0, false}}
		case w >= 56:
			cols = []Col{{"", 1, false}, {"NAME", 11, false}, {"KIND", 9, false}, {"VERSION", 10, false}, {"PKGS", 5, true}, {"REPOS", 5, true}}
		default:
			cols = []Col{{"", 1, false}, {"NAME", 11, false}, {"VERSION", 10, false}, {"PKGS", 5, true}}
		}
		for _, m := range t.shownMgrs() {
			g := " "
			if m.Primary {
				g = ui.Mark.Render(ui.G.Pointer)
			}
			row := []string{g, ui.Accent.Render(m.Name), ui.Muted.Render(string(m.Kind)), m.Version, pkgs(m.Packages), repoCount(m.Repos), ui.Muted.Render(m.Path)}
			switch len(cols) {
			case 4:
				row = []string{g, row[1], row[3], row[4]}
			case 6:
				row = row[:6]
			}
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return "\n  " + ui.Muted.Render("nothing matches")
	}
	return Table(cols, rows, l, w, h)
}

func (t *toolsTab) detail(w, h int) string {
	var title, body string
	l := t.lists[t.view]
	switch t.view {
	case viewRepos:
		if v := t.shownRepos(); l.Cur < len(v) {
			title, body = ui.Icon("tools")+v[l.Cur].Name, t.repoDetail(v[l.Cur], w)
		}
	case viewTools:
		if v := t.shownTools(); l.Cur < len(v) {
			title, body = ui.Icon("tools")+v[l.Cur].Name, toolDetail(v[l.Cur])
		}
	default:
		if v := t.shownMgrs(); l.Cur < len(v) {
			title, body = ui.Icon("tools")+v[l.Cur].Name, mgrDetail(v[l.Cur], w, h-2)
		}
	}
	ls := strings.Split(Box(title, body, w, true), "\n")
	if len(ls) > h { // keep the bottom border
		ls = append(ls[:h-1], ls[len(ls)-1])
	}
	return strings.Join(ls, "\n")
}

func mgrDetail(m platform.ManagerDetail, w, room int) string {
	kind := string(m.Kind)
	if m.Primary {
		kind += "  " + ui.Mark.Render(" primary ")
	}
	pk := ""
	if m.Packages >= 0 {
		pk = itoa(m.Packages)
	}
	lines := []string{KV([][2]string{{"Kind", kind}, {"Path", m.Path}, {"Version", m.Version}, {"Packages", pk}})}
	if len(m.Repos) > 0 {
		lines = append(lines, "", ui.Muted.Render("Repositories"))
		for _, r := range m.Repos {
			s := repoGlyph(r.State) + " " + r.Name
			if r.State != "enabled" {
				s = repoGlyph(r.State) + " " + ui.Muted.Render(r.Name+"  "+r.State)
			}
			lines = append(lines, s)
		}
	}
	if len(m.Commands) > 0 {
		lines = append(lines, "", ui.Muted.Render("Commands"))
		for _, c := range m.Commands {
			lines = append(lines, ui.Muted.Render(fmt.Sprintf("%-8s", c.Op))+" "+strings.Join(c.Argv, " "))
		}
	}
	out := strings.Split(strings.Join(lines, "\n"), "\n")
	if room > 0 && len(out) > room {
		out = append(out[:room-1], ui.Muted.Render("... enter shows everything"))
	}
	return strings.Join(out, "\n")
}

func (t *toolsTab) repoDetail(r repoRow, w int) string {
	servers := ""
	if r.Servers > 0 {
		servers = itoa(r.Servers)
	}
	body := KV([][2]string{{"Manager", r.mgr}, {"Kind", r.Kind}, {"State", repoGlyph(r.State) + " " + r.State}, {"Source", r.Source}, {"Servers", servers}, {"URL", r.URL}})
	if r.Note != "" {
		body += "\n\n" + ui.Silver.Render(wrap(r.Note, w-4))
	}
	switch {
	case len(r.Add) > 0 && r.State != "enabled":
		body += "\n\n" + ui.Key.Render("enter") + " szmelc " + strings.Join(r.Add, " ")
	case r.State != "enabled" && r.URL != "":
		body += "\n\n" + ui.Muted.Render("no szmelc command, see the URL")
	}
	return body
}

func toolDetail(d platform.ToolDetail) string {
	if d.Path == "" {
		return KV([][2]string{{"Kind", d.Kind}, {"State", ui.Muted.Render("not installed")}})
	}
	return KV([][2]string{{"Kind", d.Kind}, {"Path", d.Path}, {"Version", d.Version}})
}

func (t *toolsTab) Status() string {
	if t.typing || t.filter != "" {
		c := ""
		if t.typing {
			c = "█"
		}
		return "/" + t.filter + c
	}
	n := 0
	for _, d := range t.tools {
		if d.Path != "" {
			n++
		}
	}
	s := fmt.Sprintf("%d managers, %d repos, %d tools", len(t.mgrs), len(t.repos), n)
	if t.busy() {
		s += "  (probing ...)"
	}
	return s
}

func (t *toolsTab) Keys() []Hint {
	enter := "details"
	switch t.view {
	case viewRepos:
		enter = "add"
	case viewTools:
		enter = "path"
	}
	return []Hint{{"tab", "next list"}, {"enter", enter}, {"/", "filter"}, {"r", "re-probe"}}
}

func (t *toolsTab) Help() string {
	return `Every package manager found on this system, its repositories, and the helper tools that are available. Nothing here changes the system.

| Key | Action |
|---|---|
| tab, shift+tab, 1 2 3, v | switch the list: Managers, Repositories, Tools (wraps around) |
| up/down, j/k, wheel | move |
| click, click again | select, enter |
| enter | manager: full view (` + "`szmelc tools NAME`" + `); repository that szmelc can add: ` + "`szmelc repo add`" + `; tool: show its path |
| / | filter, esc clears |
| r, F5 | probe again |

Managers are grouped by kind: system, aur, universal, windows, language. The primary manager (the one szmelc installs with) has the aquamarine mark. Language managers are shown for information only. For AUR helpers the package count is the foreign packages pacman sees.

Marks on repositories: ` + ui.G.Installed + ` enabled, ` + ui.G.Off + ` disabled, ` + ui.G.Available + ` known but not set up. Well-known repositories that are missing (multilib, chaotic-aur, saur) are listed so they are easy to find.

Data comes from the package managers' own files (` + "`/etc/pacman.conf`" + `, apt sources, yum repo files) and from short ` + "`--version`" + ` and list calls, each limited to two seconds. The same data is printed by ` + "`szmelc tools`" + `, ` + "`szmelc tools repos`" + ` and ` + "`szmelc tools list`" + `, all with ` + "`--json`" + `.`
}
