package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

type appsLoaded struct {
	list []apps.Status
	err  error
}

// appsTab is the list of Szmelc software: install, update, switch, remove.
type appsTab struct {
	env       *Env
	all       []apps.Status
	list      List
	h         int
	filter    string
	typing    bool
	installed bool // only installed ones
	busy      bool
	err       string
}

func newAppsTab(env *Env) *appsTab { return &appsTab{env: env, busy: true} }

func (t *appsTab) ID() string    { return "apps" }
func (t *appsTab) Title() string { return "Apps" }

func (t *appsTab) reload() tea.Cmd {
	t.busy = true
	return func() tea.Msg { l, err := t.env.App.Statuses(); return appsLoaded{l, err} }
}

func (t *appsTab) Init() tea.Cmd            { return t.reload() }
func (t *appsTab) SetActive(bool) tea.Cmd   { return nil }
func (t *appsTab) Capturing() bool          { return t.typing }
func (t *appsTab) rows() int                { return max(1, t.h-1) }
func (t *appsTab) sel() (apps.Status, bool) { v := t.view(); return t.at(v) }

func (t *appsTab) at(v []apps.Status) (apps.Status, bool) {
	if t.list.Cur < len(v) {
		return v[t.list.Cur], true
	}
	return apps.Status{}, false
}

func (t *appsTab) view() []apps.Status {
	var out []apps.Status
	f := strings.ToLower(t.filter)
	for _, s := range t.all {
		if (!t.installed || s.Installed()) && strings.Contains(strings.ToLower(s.Name+" "+s.App.Desc), f) {
			out = append(out, s)
		}
	}
	return out
}

func (t *appsTab) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case appsLoaded:
		t.busy = false
		if msg.err != nil {
			t.err = msg.err.Error()
			return Flash(t.err, true)
		}
		t.all, t.err = msg.list, ""
	case FinishedMsg:
		return t.reload()
	case tea.MouseMsg:
		t.list.N = len(t.view())
		if t.list.Mouse(msg, 1, t.rows()) {
			return t.key(keyMsg("enter"))
		}
	case tea.KeyMsg:
		return t.key(msg)
	}
	return nil
}

func (t *appsTab) key(k tea.KeyMsg) tea.Cmd {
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
		t.list.Cur, t.list.Top = 0, 0
		return nil
	}
	t.list.N = len(t.view())
	if t.list.Keys(k.String(), t.rows()) {
		return nil
	}
	s, ok := t.sel()
	switch k.String() {
	case "esc":
		t.filter, t.installed = "", false
	case "/":
		t.typing = true
	case "t":
		t.installed, t.list.Cur, t.list.Top = !t.installed, 0, 0
	case "r":
		return t.reload()
	case "s":
		return Do("detect")
	case "U":
		return Do("update")
	case "enter", "i", "u", "x", " ":
		if ok {
			return t.act(k.String(), s)
		}
	}
	return nil
}

func (t *appsTab) act(key string, s apps.Status) tea.Cmd {
	self := s.Name == "szmelc"
	switch {
	case t.busy:
		return Flash("still checking versions", false)
	case key == "enter" && !self:
		return Do("info", s.Name)
	case key == "enter":
		return Do("version")
	case key == "i" && self && s.Via == "session":
		return Do("install", "--user")
	case key == "i" && !s.Installed():
		return Do("install", s.Name)
	case key == "i":
		return Flash(s.Name+" is already installed", false)
	case key == "u" && s.Update:
		return Do("update", s.Name)
	case key == "u":
		return Flash(s.Name+" has no update", false)
	case key == "x" && s.Installed() && s.Via != "session":
		return Do("uninstall", s.Name)
	case key == " " && s.Installed() && !self:
		return Do("toggle", s.Name)
	case !s.Installed():
		return Flash(s.Name+" is not installed", true)
	}
	return nil
}

func mark(s apps.Status) string {
	switch {
	case s.Update:
		return ui.Mark.Render(ui.G.Update)
	case s.Off:
		return ui.Muted.Render(ui.G.Off)
	case s.Installed():
		return ui.Accent.Render(ui.G.Installed)
	}
	return ui.Muted.Render(ui.G.Available)
}

func (t *appsTab) View(w, h int) string {
	t.h = h
	if t.busy && len(t.all) == 0 {
		return "\n  " + ui.Muted.Render("checking versions ...")
	}
	v := t.view()
	detail := w >= 110
	lw := w
	if detail {
		lw = w * 3 / 5
	}
	cols := []Col{{"", 1, false}, {"NAME", 14, false}, {"INSTALLED", 13, false}, {"LATEST", 13, false}, {"VIA", 7, false}, {"DESCRIPTION", 0, false}}
	var rows [][]string
	for _, s := range v {
		name := s.Name
		if s.Installed() {
			name = ui.Accent.Render(name)
		}
		latest := ui.Muted.Render(s.Remote)
		if s.Update {
			latest = ui.Silver.Render(s.Remote)
		}
		rows = append(rows, []string{mark(s), name, s.Local, latest, ui.Muted.Render(s.Via), ui.Muted.Render(s.App.Desc)})
	}
	if len(v) == 0 {
		return "\n  " + ui.Muted.Render("nothing matches")
	}
	list := Table(cols, rows, &t.list, lw, h)
	if !detail {
		return list
	}
	s, _ := t.at(v)
	return lipgloss.JoinHorizontal(lipgloss.Top, pad("", 0)+list, " ", t.details(s, w-lw-1, h))
}

func (t *appsTab) details(s apps.Status, w, h int) string {
	state := ui.Muted.Render("not installed")
	switch {
	case s.Update:
		state = ui.Mark.Render(" update ") + " " + ui.Silver.Render(s.Local+" → "+s.Remote)
	case s.Off:
		state = ui.Muted.Render("switched off")
	case s.Installed():
		state = ui.Accent.Render(ui.G.Installed + " installed")
	}
	rows := [][2]string{
		{"State", state},
		{"Version", cli.Versions(s)},
		{"Via", s.Via},
		{"Package", s.Package},
		{"Path", s.Path},
		{"Repo", ui.Accent.Render(s.App.URL())},
		{"Needs", strings.Join(s.App.Needs, ", ")},
		{"Runs on", strings.Join(s.App.OS, ", ")},
	}
	body := ui.Silver.Render(wrap(s.App.Desc, w-4)) + "\n\n" + KV(rows)
	if n := cli.Note(s); n != "" {
		body += "\n\n" + ui.Muted.Render(wrap(n, w-4))
	}
	actions := []string{}
	if !s.Installed() {
		actions = append(actions, ui.Key.Render("i")+" install")
	} else {
		if s.Update {
			actions = append(actions, ui.Key.Render("u")+" update")
		}
		actions = append(actions, ui.Key.Render("space")+" on/off", ui.Key.Render("x")+" remove")
	}
	body += "\n\n" + strings.Join(actions, "  ")
	box := Box(ui.Icon("apps")+s.Name, body, w, true)
	return strings.Join(strings.Split(box, "\n")[:min(h, strings.Count(box, "\n")+1)], "\n")
}

// wrap breaks plain text into lines of at most w columns.
func wrap(s string, w int) string {
	if w < 8 {
		return s
	}
	var out, line []string
	n := 0
	for _, word := range strings.Fields(s) {
		if n+len([]rune(word)) > w && len(line) > 0 {
			out = append(out, strings.Join(line, " "))
			line, n = nil, 0
		}
		line = append(line, word)
		n += len([]rune(word)) + 1
	}
	if len(line) > 0 {
		out = append(out, strings.Join(line, " "))
	}
	return strings.Join(out, "\n")
}

func (t *appsTab) Status() string {
	if t.typing || t.filter != "" {
		c := ""
		if t.typing {
			c = "█"
		}
		return "/" + t.filter + c
	}
	if t.busy {
		return "checking versions ..."
	}
	if s, ok := t.sel(); ok && s.Installed() {
		return s.Name + "  " + cli.Versions(s) + "  " + cli.Note(s)
	}
	inst, upd := 0, 0
	for _, s := range t.all {
		if s.Installed() {
			inst++
		}
		if s.Update {
			upd++
		}
	}
	f := ""
	if t.installed {
		f = "  (installed only)"
	}
	return fmt.Sprintf("%d apps, %d installed, %d updates%s", len(t.all), inst, upd, f)
}

func (t *appsTab) Keys() []Hint {
	return []Hint{{"i", "install"}, {"u", "update"}, {"U", "update all"}, {"x", "uninstall"}, {" ", "on/off"},
		{"enter", "details"}, {"/", "filter"}, {"t", "installed"}, {"s", "system"}, {"r", "refresh"}}
}

func (t *appsTab) Help() string {
	return `Every piece of Szmelc software the catalog knows, with what is installed here.

| Key | Action |
|---|---|
| up/down, j/k, wheel | move |
| click, click again | select, details |
| enter | details (` + "`szmelc info`" + `) |
| i | install |
| u | update this app |
| U | update everything (` + "`szmelc update`" + `) |
| space | switch on or off |
| x | uninstall |
| / | filter, esc clears |
| t | installed only |
| s | this system (` + "`szmelc detect`" + `) |
| r, F5 | check versions again |

Marks: ` + ui.G.Installed + ` installed, ` + ui.G.Update + ` update available, ` + ui.G.Off + ` switched off, ` + ui.G.Available + ` not installed.

Every action shows its commands and asks before changing anything.`
}
