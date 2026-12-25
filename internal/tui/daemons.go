package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/procs"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

type daemonsLoaded struct {
	gen  int
	tick bool // part of the refresh chain: schedule the next one
	res  procs.Units
	err  error
}

type daemonsTick struct{ gen int }

type unitShown struct {
	key   string
	props map[string]string
	err   error
}

// daemonsTab lists services and timers of Szmelc software.
type daemonsTab struct {
	env    *Env
	res    procs.Units
	err    string
	list   List
	w, h   int
	filter string
	typing bool
	all    bool
	busy   bool
	loaded bool
	active bool
	gen    int
	props  map[string]map[string]string // unit key -> show properties
	fresh  map[string]bool              // props read since the last reload
	asking string
}

func newDaemonsTab(env *Env) Tab {
	return &daemonsTab{env: env, props: map[string]map[string]string{}, fresh: map[string]bool{}}
}

func (t *daemonsTab) ID() string      { return "daemons" }
func (t *daemonsTab) Title() string   { return "Daemons" }
func (t *daemonsTab) Init() tea.Cmd   { return nil }
func (t *daemonsTab) Capturing() bool { return t.typing }
func (t *daemonsTab) rows() int       { return max(1, t.h-2) }
func (t *daemonsTab) detail() bool    { return t.w >= 130 }

func (t *daemonsTab) SetActive(on bool) tea.Cmd {
	t.active = on
	t.gen++
	if !on {
		return nil
	}
	return t.load(!t.loaded, true)
}

func (t *daemonsTab) load(full, tick bool) tea.Cmd {
	t.busy = true
	app, gen := t.env.App, t.gen
	return func() tea.Msg {
		res, err := app.Services().List(app.Szmelc(), full)
		return daemonsLoaded{gen, tick, res, err}
	}
}

// view is the units shown: Szmelc ones (or all) that match the filter.
func (t *daemonsTab) view() []procs.Unit {
	var out []procs.Unit
	f := strings.ToLower(t.filter)
	for _, u := range t.res.Units {
		if (t.all || u.App != "") && strings.Contains(strings.ToLower(u.Name+" "+u.App+" "+u.Description+" "+u.Scope), f) {
			out = append(out, u)
		}
	}
	return out
}

func (t *daemonsTab) sel() (procs.Unit, bool) {
	if v := t.view(); t.list.Cur < len(v) {
		return v[t.list.Cur], true
	}
	return procs.Unit{}, false
}

func (t *daemonsTab) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case daemonsLoaded:
		t.busy, t.loaded = false, true
		keep, _ := t.sel()
		t.res, t.err = msg.res, ""
		if msg.err != nil {
			t.err = msg.err.Error()
		}
		t.fresh = map[string]bool{}
		t.reselect(keep.Key())
		var next tea.Cmd
		if msg.tick && msg.gen == t.gen && t.active {
			gen := t.gen
			next = tea.Tick(5*time.Second, func(time.Time) tea.Msg { return daemonsTick{gen} })
		}
		return tea.Batch(next, t.wantProps())
	case daemonsTick:
		if msg.gen == t.gen && t.active {
			return t.load(false, true)
		}
	case unitShown:
		if t.asking == msg.key {
			t.asking = ""
		}
		if msg.err == nil {
			t.props[msg.key], t.fresh[msg.key] = msg.props, true
		}
	case FinishedMsg:
		if t.loaded {
			t.env.App.ForgetSzmelc()
			return t.load(true, false)
		}
	case tea.MouseMsg:
		t.list.N = len(t.view())
		if t.list.Mouse(msg, 2, t.rows()) {
			return t.key(keyMsg("enter"))
		}
		return t.wantProps()
	case tea.KeyMsg:
		return tea.Batch(t.key(msg), t.wantProps())
	}
	return nil
}

func (t *daemonsTab) reselect(key string) {
	for i, u := range t.view() {
		if u.Key() == key {
			t.list.Cur = i
			return
		}
	}
}

// wantProps asks systemd about the selected unit when its box is shown.
func (t *daemonsTab) wantProps() tea.Cmd {
	u, ok := t.sel()
	if !ok || !t.detail() || t.res.Init != "systemd" || t.asking == u.Key() || t.fresh[u.Key()] {
		return nil
	}
	t.asking = u.Key()
	app, key := t.env.App, u.Key()
	return func() tea.Msg {
		p, _, err := app.Services().Show(u.Scope, u.Name)
		return unitShown{key, p, err}
	}
}

// editFilter handles a key while a filter is typed.
func editFilter(k tea.KeyMsg, filter *string, typing *bool) {
	switch k.Type {
	case tea.KeyEnter:
		*typing = false
	case tea.KeyEsc:
		*typing, *filter = false, ""
	case tea.KeyBackspace:
		if r := []rune(*filter); len(r) > 0 {
			*filter = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		*filter += string(k.Runes)
	}
}

func (t *daemonsTab) key(k tea.KeyMsg) tea.Cmd {
	if t.typing {
		editFilter(k, &t.filter, &t.typing)
		t.list.Cur, t.list.Top = 0, 0
		return nil
	}
	t.list.N = len(t.view())
	if t.list.Keys(k.String(), t.rows()) {
		return nil
	}
	u, ok := t.sel()
	switch k.String() {
	case "esc":
		t.filter = ""
	case "/":
		t.typing = true
	case "a":
		t.all, t.list.Cur, t.list.Top = !t.all, 0, 0
	case "r":
		return t.load(true, false)
	case "s", "S", "R", "e", "l", "enter":
		if !ok {
			return nil
		}
		args := map[string][]string{"s": {"start"}, "S": {"stop"}, "R": {"restart"}, "l": {"logs"}, "enter": nil}[k.String()]
		if k.String() == "e" {
			args = []string{"enable"}
			if u.Enabled == "enabled" || u.Enabled == "enabled-runtime" {
				args = []string{"disable"}
			}
		}
		args = append(append([]string{"daemons"}, args...), u.Name)
		if u.Scope == "user" {
			args = append(args, "--user")
		}
		return Do(args...)
	}
	return nil
}

func (t *daemonsTab) counts() (szm, run, failed int) {
	for _, u := range t.res.Units {
		if u.App != "" {
			szm++
			if u.Active == "active" {
				run++
			}
			if u.Active == "failed" {
				failed++
			}
		}
	}
	return
}

func (t *daemonsTab) View(w, h int) string {
	t.w, t.h = w, h
	if !t.loaded {
		return "\n  " + ui.Muted.Render("reading services ...")
	}
	if t.err != "" && len(t.res.Units) == 0 {
		return clip("\n  "+ui.Muted.Render(t.err), w, h)
	}
	szm, run, failed := t.counts()
	head := fmt.Sprintf("%s  %d Szmelc units, %d running", orInit(t.res.Init), szm, run)
	if failed > 0 {
		head += ", " + ui.Danger.Render(fmt.Sprintf("%d failed", failed))
	}
	head += ui.Muted.Render(fmt.Sprintf("  of %d units", len(t.res.Units)))
	if t.all {
		head += "  " + ui.Muted.Render("(all)")
	}
	v := t.view()
	if len(v) == 0 {
		hint := "nothing matches the filter"
		if t.filter == "" && !t.all {
			hint = fmt.Sprintf("No Szmelc daemons here (%d units in total). Press a to show all.", len(t.res.Units))
		}
		return clip(" "+head+"\n\n  "+ui.Muted.Render(hint), w, h)
	}
	lw := w
	if t.detail() {
		lw = w * 3 / 5
	}
	cols := []Col{{"", 1, false}, {"UNIT", 0, false}, {"SCOPE", 6, false}, {"STATE", 16, false}, {"ENABLED", 9, false}}
	next, wide := lw >= 80, lw >= 110
	if next {
		cols = append(cols, Col{"NEXT", 8, false})
	}
	if wide {
		cols[1].Width = 32
		cols = append(cols, Col{"DESCRIPTION", 0, false})
	}
	var rows [][]string
	for _, u := range v {
		name := u.Name
		if u.App != "" && t.all {
			name = ui.Accent.Render(name)
		}
		state := u.Active
		if u.Sub != "" && u.Sub != u.Active {
			state += "/" + u.Sub
		}
		r := []string{cli.UnitGlyph(u), name, ui.Muted.Render(u.Scope), state, ui.Muted.Render(u.Enabled)}
		if next {
			r = append(r, cli.NextRun(u.Next))
		}
		if wide {
			r = append(r, ui.Muted.Render(u.Description))
		}
		rows = append(rows, r)
	}
	body := " " + head + "\n" + Table(cols, rows, &t.list, lw, h-1)
	if !t.detail() {
		return clip(body, w, h)
	}
	u, _ := t.sel()
	return clip(lipgloss.JoinHorizontal(lipgloss.Top, clip(body, lw, h), " ", t.box(u, w-lw-1, h)), w, h)
}

func orInit(s string) string {
	if s == "" {
		return "no init"
	}
	return s
}

func (t *daemonsTab) box(u procs.Unit, w, h int) string {
	var body string
	if p := t.props[u.Key()]; p != nil {
		body = KV(cli.UnitFacts(p))
	} else {
		state := u.Active
		if u.Sub != "" {
			state += " (" + u.Sub + ")"
		}
		body = KV([][2]string{{"Unit", u.Name}, {"Description", u.Description}, {"State", state}, {"Enabled", u.Enabled},
			{"Next run", cli.NextRun(u.Next)}, {"Exec", strings.Join(u.Exec, " ")}, {"Path", u.Path}})
		if t.asking != "" {
			body += "\n" + ui.Muted.Render("asking systemd ...")
		}
	}
	if u.App != "" {
		body = ui.Muted.Render("App  ") + ui.Accent.Render(u.App) + "\n" + body
	}
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		lines = append(lines, ansi.Truncate(l, w-4, "…"))
	}
	keys := ui.Key.Render("s") + " start  " + ui.Key.Render("S") + " stop  " + ui.Key.Render("R") + " restart  " +
		ui.Key.Render("e") + " on/off  " + ui.Key.Render("l") + " logs"
	box := Box(ui.Icon("daemons")+u.Name+"  "+u.Scope, strings.Join(lines, "\n")+"\n\n"+ansi.Truncate(keys, w-4, ""), w, true)
	return clip(box, w, h)
}

func (t *daemonsTab) Status() string {
	if t.typing || t.filter != "" {
		c := ""
		if t.typing {
			c = "█"
		}
		return "/" + t.filter + c
	}
	if t.busy && !t.loaded {
		return "reading services ..."
	}
	if t.res.Note != "" {
		return t.res.Note
	}
	if u, ok := t.sel(); ok {
		s := u.Name + "  " + u.Description
		if len(u.Exec) > 0 {
			s += "  " + strings.Join(u.Exec, " ")
		}
		return s
	}
	return ""
}

func (t *daemonsTab) Keys() []Hint {
	return []Hint{{"s", "start"}, {"S", "stop"}, {"R", "restart"}, {"e", "enable/disable"}, {"l", "logs"},
		{"enter", "details"}, {"a", "all"}, {"/", "filter"}, {"r", "refresh"}}
}

func (t *daemonsTab) Help() string {
	return `Services, timers, sockets and path units of Szmelc software, system and user scope.
A unit is Szmelc when its name has a catalog app or program in it as a whole word, or it starts one;
a timer is Szmelc when the unit it triggers is.

| Key | Action |
|---|---|
| up/down, j/k, wheel | move |
| click, click again | select, details |
| enter | details (` + "`szmelc daemons UNIT`" + `) |
| s / S / R | start / stop / restart |
| e | enable, or disable when enabled |
| l | last log lines (` + "`szmelc daemons logs UNIT`" + `) |
| a | Szmelc only, or every unit |
| / | filter, esc clears |
| r, F5 | read again (refreshes by itself every 5 s) |

Marks: ` + ui.G.Running + ` active, ` + ui.G.Stopped + ` inactive, ` + ui.G.Failed + ` failed.

Data comes from ` + "`systemctl list-units`, `list-unit-files` and `show`" + ` (both ` + "`--user`" + ` and system);
OpenRC, runit and launchd are listed as far as they tell. Actions on system units run as root and
show their command before asking; user units need no root.`
}
