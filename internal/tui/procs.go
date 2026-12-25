package tui

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/procs"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

type procsLoaded struct {
	gen  int
	tick bool
	snap procs.Snapshot
	err  error
}

type procsTick struct{ gen int }

// sampler is shared by the refresh chain and manual refreshes.
type sampler struct {
	sync.Mutex
	s procs.Sampler
}

// procsTab is a task manager for Szmelc software.
type procsTab struct {
	env    *Env
	smp    *sampler
	snap   procs.Snapshot
	err    string
	list   List
	w, h   int
	filter string
	typing bool
	all    bool
	tree   bool
	sort   int // index in procs.Sorts
	loaded bool
	active bool
	gen    int
}

func newProcsTab(env *Env) Tab { return &procsTab{env: env, smp: &sampler{}} }

func (t *procsTab) ID() string      { return "processes" }
func (t *procsTab) Title() string   { return "Processes" }
func (t *procsTab) Init() tea.Cmd   { return nil }
func (t *procsTab) Capturing() bool { return t.typing }
func (t *procsTab) rows() int       { return max(1, t.h-2) }
func (t *procsTab) detail() bool    { return t.w >= 130 }

func (t *procsTab) SetActive(on bool) tea.Cmd {
	t.active = on
	t.gen++
	if !on {
		return nil
	}
	return t.load(true)
}

func (t *procsTab) load(tick bool) tea.Cmd {
	app, smp, gen := t.env.App, t.smp, t.gen
	return func() tea.Msg {
		m := app.Szmelc()
		smp.Lock()
		defer smp.Unlock()
		snap, err := smp.s.Sample(m)
		return procsLoaded{gen, tick, snap, err}
	}
}

// view is the processes shown, sorted (or as a tree) and filtered.
func (t *procsTab) view() []procs.Proc {
	var out []procs.Proc
	f := strings.ToLower(t.filter)
	for _, p := range t.snap.Procs {
		if (t.all || p.App != "") && strings.Contains(strings.ToLower(strconv.Itoa(p.PID)+" "+p.Name+" "+p.App+" "+p.User+" "+p.Command()), f) {
			out = append(out, p)
		}
	}
	by := procs.Sorts[t.sort]
	if t.tree {
		return procs.Tree(out, by)
	}
	procs.Sort(out, by)
	return out
}

func (t *procsTab) sel() (procs.Proc, bool) {
	if v := t.view(); t.list.Cur < len(v) {
		return v[t.list.Cur], true
	}
	return procs.Proc{}, false
}

func (t *procsTab) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case procsLoaded:
		keep, had := t.sel()
		t.snap, t.loaded, t.err = msg.snap, true, ""
		if msg.err != nil {
			t.err = msg.err.Error()
		}
		if had {
			for i, p := range t.view() {
				if p.PID == keep.PID {
					t.list.Cur = i
					break
				}
			}
		}
		if msg.tick && msg.gen == t.gen && t.active {
			gen := t.gen
			return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return procsTick{gen} })
		}
	case procsTick:
		if msg.gen == t.gen && t.active {
			return t.load(true)
		}
	case FinishedMsg:
		if t.loaded {
			t.env.App.ForgetSzmelc()
			return t.load(false)
		}
	case tea.MouseMsg:
		t.list.N = len(t.view())
		if t.list.Mouse(msg, 2, t.rows()) {
			return t.key(keyMsg("enter"))
		}
	case tea.KeyMsg:
		return t.key(msg)
	}
	return nil
}

func (t *procsTab) key(k tea.KeyMsg) tea.Cmd {
	if t.typing {
		editFilter(k, &t.filter, &t.typing)
		t.list.Cur, t.list.Top = 0, 0
		return nil
	}
	p, ok := t.sel()
	// k and K kill here, so they go before the list's vim keys.
	switch k.String() {
	case "k", "K":
		if !ok {
			return nil
		}
		if k.String() == "K" {
			return Do("ps", "kill", "--force", strconv.Itoa(p.PID))
		}
		return Do("ps", "kill", strconv.Itoa(p.PID))
	}
	t.list.N = len(t.view())
	if t.list.Keys(k.String(), t.rows()) {
		return nil
	}
	switch k.String() {
	case "esc":
		t.filter = ""
	case "/":
		t.typing = true
	case "a":
		t.all, t.list.Cur, t.list.Top = !t.all, 0, 0
	case "t":
		t.tree = !t.tree
	case "o":
		t.sort = (t.sort + 1) % len(procs.Sorts)
	case "r":
		return t.load(false)
	case "enter":
		if ok {
			return Do("ps", strconv.Itoa(p.PID))
		}
	}
	return nil
}

func (t *procsTab) szmelcCount() int {
	n := 0
	for _, p := range t.snap.Procs {
		if p.App != "" {
			n++
		}
	}
	return n
}

func (t *procsTab) header(w int) string {
	bar := 10
	if w < 110 {
		bar = 4
	}
	var parts []string
	if t.snap.CPU >= 0 {
		parts = append(parts, ui.Muted.Render("cpu ")+fmt.Sprintf("%.0f%% ", t.snap.CPU*100)+ui.Bar(t.snap.CPU, bar))
	}
	if t.snap.MemTotal > 0 {
		f := float64(t.snap.MemUsed) / float64(t.snap.MemTotal)
		parts = append(parts, ui.Muted.Render("mem ")+ui.Bytes(t.snap.MemUsed)+" / "+ui.Bytes(t.snap.MemTotal)+" "+ui.Bar(f, bar))
	}
	parts = append(parts, fmt.Sprintf("%d procs, %s Szmelc", len(t.snap.Procs), ui.Accent.Render(strconv.Itoa(t.szmelcCount()))))
	mode := "sort " + procs.Sorts[t.sort]
	if t.tree {
		mode += ", tree"
	}
	if t.all {
		mode += ", all"
	}
	line := " " + strings.Join(parts, "   ")
	if m := "   " + ui.Muted.Render(mode); lipgloss.Width(line+m) <= w {
		line += m
	}
	return ansi.Truncate(line, w, "")
}

func (t *procsTab) View(w, h int) string {
	t.w, t.h = w, h
	if !t.loaded {
		return "\n  " + ui.Muted.Render("reading processes ...")
	}
	if t.err != "" && len(t.snap.Procs) == 0 {
		return clip("\n  "+ui.Muted.Render(t.err), w, h)
	}
	head := t.header(w)
	v := t.view()
	if len(v) == 0 {
		hint := "nothing matches the filter"
		if t.filter == "" && !t.all {
			hint = fmt.Sprintf("No Szmelc software is running (%d processes in total). Press a to show all.", len(t.snap.Procs))
		}
		return clip(head+"\n\n  "+ui.Muted.Render(hint), w, h)
	}
	lw := w
	if t.detail() {
		lw = w * 3 / 5
	}
	cols := []Col{{"PID", 7, true}, {"NAME", 18, false}}
	if lw >= 90 {
		cols = append(cols, Col{"USER", 9, false})
	}
	cols = append(cols, Col{"CPU%", 11, false}, Col{"MEM", 9, true})
	if lw >= 80 {
		cols = append(cols, Col{"AGE", 6, true})
	}
	cols = append(cols, Col{"COMMAND", 0, false})
	now := time.Now()
	var rows [][]string
	for _, p := range v {
		name := strings.Repeat("  ", min(p.Depth, 6)) + p.Name
		if p.App != "" {
			name = strings.Repeat("  ", min(p.Depth, 6)) + ui.Accent.Render(p.Name)
			if p.App != p.Name {
				name += " " + ui.Muted.Render(p.App)
			}
		}
		cpu := ui.Muted.Render("   -")
		if p.CPU >= 0 {
			cpu = fmt.Sprintf("%5.1f ", p.CPU) + ui.Bar(p.CPU/100, 5)
		}
		r := []string{strconv.Itoa(p.PID), name}
		if lw >= 90 {
			r = append(r, ui.Muted.Render(p.User))
		}
		r = append(r, cpu, ui.Bytes(p.RSS))
		if lw >= 80 {
			r = append(r, cli.Age(p.Age(now)))
		}
		r = append(r, ui.Muted.Render(p.Command()))
		rows = append(rows, r)
	}
	body := head + "\n" + Table(cols, rows, &t.list, lw, h-1)
	if !t.detail() {
		return clip(body, w, h)
	}
	p, _ := t.sel()
	return clip(lipgloss.JoinHorizontal(lipgloss.Top, clip(body, lw, h), " ", t.box(p, w-lw-1, h)), w, h)
}

func (t *procsTab) box(p procs.Proc, w, h int) string {
	parent, _ := t.snap.Find(p.PPID)
	var lines []string
	for _, l := range strings.Split(KV(cli.ProcFacts(p, parent.Name)), "\n") {
		lines = append(lines, ansi.Truncate(l, w-4, "…"))
	}
	keys := ui.Key.Render("k") + " stop  " + ui.Key.Render("K") + " kill  " + ui.Key.Render("enter") + " details"
	return clip(Box(ui.Icon("processes")+p.Name, strings.Join(lines, "\n")+"\n\n"+ansi.Truncate(keys, w-4, ""), w, true), w, h)
}

func (t *procsTab) Status() string {
	if t.typing || t.filter != "" {
		c := ""
		if t.typing {
			c = "█"
		}
		return "/" + t.filter + c
	}
	if !t.loaded {
		return "reading processes ..."
	}
	if t.snap.Note != "" && !t.detail() {
		return t.snap.Note
	}
	p, ok := t.sel()
	if !ok {
		return ""
	}
	var s []string
	for _, kv := range [][2]string{{"exe", p.Exe}, {"cwd", p.Cwd}, {"tty", p.TTY}} {
		if kv[1] != "" {
			s = append(s, kv[0]+" "+kv[1])
		}
	}
	if p.Threads > 0 {
		s = append(s, strconv.Itoa(p.Threads)+" threads")
	}
	if par, ok := t.snap.Find(p.PPID); ok {
		s = append(s, "parent "+strconv.Itoa(par.PID)+" "+par.Name)
	}
	return strings.Join(s, "  ")
}

func (t *procsTab) Keys() []Hint {
	return []Hint{{"k", "stop"}, {"K", "kill"}, {"enter", "details"}, {"o", "sort"}, {"t", "tree"},
		{"a", "all"}, {"/", "filter"}, {"r", "refresh"}}
}

func (t *procsTab) Help() string {
	return `Running processes, Szmelc software first: which app each one belongs to, CPU, memory and age.
A process is Szmelc when its program (or the script an interpreter runs) is a catalog program.

| Key | Action |
|---|---|
| up/down, j, wheel | move (k is stop here) |
| click, click again | select, details |
| enter | details (` + "`szmelc ps PID`" + `) |
| k | ask it to end: SIGTERM (` + "`szmelc ps kill PID`" + `) |
| K | kill it: SIGKILL (` + "`szmelc ps kill --force PID`" + `) |
| o | sort by cpu, mem, pid, name, age |
| t | tree: children under their parents |
| a | Szmelc only, or every process |
| / | filter, esc clears |
| r, F5 | read again (refreshes by itself every 2 s) |

CPU% is the share of the whole machine between two refreshes, from ` + "`/proc`" + ` on Linux;
other systems ask ` + "`ps`" + ` or ` + "`tasklist`" + ` (no CPU on Windows). Every kill asks first.`
}
