package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/procs"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// shared holds what the TUI tabs and commands reuse within one run.
var shared struct {
	sync.Mutex
	match map[*App]*procs.Matcher
	svc   map[*App]*procs.Services
}

// Szmelc is the matcher for Szmelc software, built once: every app name and
// program in the catalog, programs Core installed, links in the bin
// directory that point into Core's data directory, and "szmelc" itself.
func (a *App) Szmelc() *procs.Matcher {
	shared.Lock()
	defer shared.Unlock()
	if m := shared.match[a]; m != nil {
		return m
	}
	if a.ctx == nil {
		a.ctx = context.Background()
	}
	names := map[string]string{}
	c, st, _ := a.load()
	if c != nil {
		for i := range c.Apps {
			app := &c.Apps[i]
			names[app.Name] = app.Name
			for _, p := range app.Programs() {
				names[p] = app.Name
			}
		}
	}
	if st != nil {
		for name, r := range st.Apps {
			for _, b := range r.Bins {
				names[filepath.Base(b)] = name
			}
		}
	}
	data := apps.DataDir()
	if ents, err := os.ReadDir(apps.BinDir()); err == nil {
		for _, e := range ents {
			if t, err := os.Readlink(filepath.Join(apps.BinDir(), e.Name())); err == nil && strings.HasPrefix(t, data) && names[e.Name()] == "" {
				names[e.Name()] = "szmelc"
			}
		}
	}
	m := procs.NewMatcher(names, data)
	if shared.match == nil {
		shared.match = map[*App]*procs.Matcher{}
	}
	shared.match[a] = m
	return m
}

// ForgetSzmelc drops the matcher, so the next one sees what was just
// installed or removed.
func (a *App) ForgetSzmelc() {
	shared.Lock()
	defer shared.Unlock()
	delete(shared.match, a)
}

// SzmelcNames lists the program and app names that count as Szmelc.
func (a *App) SzmelcNames() []string {
	n := a.Szmelc().Names()
	slices.Sort(n)
	return n
}

// Services lists this system's units, keeping slow facts between calls.
func (a *App) Services() *procs.Services {
	shared.Lock()
	defer shared.Unlock()
	if s := shared.svc[a]; s != nil {
		return s
	}
	if shared.svc == nil {
		shared.svc = map[*App]*procs.Services{}
	}
	s := &procs.Services{Init: a.platform().Init}
	shared.svc[a] = s
	return s
}

// UnitGlyph is the coloured state mark of a unit.
func UnitGlyph(u procs.Unit) string {
	switch u.Active {
	case "active", "activating", "reloading", "refreshing":
		return ui.Accent.Render(ui.G.Running)
	case "failed":
		return ui.Danger.Render(ui.G.Failed)
	}
	return ui.Muted.Render(ui.G.Stopped)
}

// Age is a short duration: 45s, 12m, 3h04m, 5d.
func Age(d time.Duration) string {
	switch {
	case d <= 0:
		return ""
	case d < time.Minute:
		return strconv.Itoa(int(d.Seconds())) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return strconv.Itoa(int(d.Hours()/24)) + "d"
}

// NextRun is when a timer fires next, relative: "in 12m".
func NextRun(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	if d := time.Until(t); d > 0 {
		return "in " + Age(d)
	}
	return "now"
}

// UnitFacts turns `systemctl show` properties into labelled rows.
func UnitFacts(p map[string]string) [][2]string {
	num := func(k string) (uint64, bool) {
		n, err := strconv.ParseUint(p[k], 10, 64)
		return n, err == nil && n != 1<<64-1
	}
	state := p["ActiveState"]
	if s := p["SubState"]; s != "" {
		state += " (" + s + ")"
	}
	rows := [][2]string{{"Unit", p["Id"]}, {"Description", p["Description"]}, {"State", state}, {"Enabled", p["UnitFileState"]}}
	if n, ok := num("MainPID"); ok && n > 0 {
		rows = append(rows, [2]string{"Main PID", strconv.FormatUint(n, 10)})
	}
	if n, ok := num("MemoryCurrent"); ok {
		rows = append(rows, [2]string{"Memory", ui.Bytes(n)})
	}
	if n, ok := num("CPUUsageNSec"); ok && n > 0 {
		rows = append(rows, [2]string{"CPU time", time.Duration(n).Round(time.Millisecond).String()})
	}
	if t := procs.Timestamp(p["ActiveEnterTimestamp"]); !t.IsZero() {
		rows = append(rows, [2]string{"Since", t.Format("2006-01-02 15:04") + "  " + Age(time.Since(t)) + " ago"})
	}
	if t := procs.Timestamp(p["NextElapseUSecRealtime"]); !t.IsZero() {
		rows = append(rows, [2]string{"Next run", t.Format("2006-01-02 15:04") + "  " + NextRun(t)})
	}
	if t := procs.Timestamp(p["LastTriggerUSec"]); !t.IsZero() {
		rows = append(rows, [2]string{"Last run", t.Format("2006-01-02 15:04") + "  " + Age(time.Since(t)) + " ago"})
	}
	rows = append(rows, [2]string{"Triggers", p["Triggers"]}, [2]string{"Exec", strings.Join(procs.ExecArgv(p["ExecStart"]), " ")},
		[2]string{"Path", p["FragmentPath"]})
	return rows
}

// ProcFacts turns a process into labelled rows; parent is the parent's name.
func ProcFacts(p procs.Proc, parent string) [][2]string {
	cpu := ""
	if p.CPU >= 0 {
		cpu = fmt.Sprintf("%.1f%%", p.CPU)
	}
	started := ""
	if !p.Start.IsZero() {
		started = p.Start.Format("2006-01-02 15:04") + "  " + Age(time.Since(p.Start)) + " ago"
	}
	par := ""
	if p.PPID > 0 {
		par = strconv.Itoa(p.PPID) + " " + parent
	}
	thr := ""
	if p.Threads > 0 {
		thr = strconv.Itoa(p.Threads)
	}
	return [][2]string{{"PID", strconv.Itoa(p.PID)}, {"Name", p.Name}, {"App", p.App}, {"User", p.User}, {"State", p.State},
		{"Parent", par}, {"Threads", thr}, {"Memory", ui.Bytes(p.RSS)}, {"CPU", cpu}, {"Started", started},
		{"Exe", p.Exe}, {"Cwd", p.Cwd}, {"TTY", p.TTY}, {"Command", p.Command()}}
}

func kvTable(rows [][2]string) [][]string {
	var out [][]string
	for _, r := range rows {
		if strings.TrimSpace(r[1]) != "" {
			out = append(out, []string{ui.Muted.Render(r[0]), r[1]})
		}
	}
	return out
}

func (a *App) daemonsCmd() *cobra.Command {
	var all, user bool
	c := &cobra.Command{
		Use: "daemons [unit]", Aliases: []string{"services"}, Short: "Szmelc daemons and services: list, details, start, stop, logs",
		Long: "List the services, timers, sockets and path units of Szmelc software, system and user scope,\n" +
			"or show one unit. Szmelc means: named after a catalog app or program, or running one.\n" +
			"systemd is fully supported; OpenRC, runit and launchd are listed as far as they tell.",
		Example: "szmelc daemons\nszmelc daemons --all\nszmelc daemons wrapi.service\nszmelc daemons restart wrapi.service --user\nszmelc daemons logs wrapi.service --lines 100",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 1 {
				return a.unitDetails(args[0], scopeOf(user))
			}
			return a.listUnits(all)
		},
	}
	c.Flags().BoolVarP(&all, "all", "a", false, "list every unit, not only Szmelc ones")
	c.PersistentFlags().BoolVar(&user, "user", false, "the unit is a user unit (found by itself when not given)")
	for _, verb := range procs.Verbs {
		c.AddCommand(&cobra.Command{
			Use: verb + " <unit>...", Short: strings.ToUpper(verb[:1]) + verb[1:] + " units (system units as root)", Args: cobra.MinimumNArgs(1),
			Example: "szmelc daemons " + verb + " wrapi.service --user",
			RunE:    func(_ *cobra.Command, args []string) error { return a.unitAction(verb, scopeOf(user), args) },
		})
	}
	n := 50
	logs := &cobra.Command{
		Use: "logs <unit>", Aliases: []string{"log"}, Short: "The last log lines of a unit (journalctl, no root)", Args: cobra.ExactArgs(1),
		Example: "szmelc daemons logs wrapi.service --user --lines 200",
		RunE:    func(_ *cobra.Command, args []string) error { return a.unitLogs(args[0], scopeOf(user), n) },
	}
	logs.Flags().IntVarP(&n, "lines", "l", 50, "how many lines (-n is --dry-run)")
	c.AddCommand(logs)
	return c
}

func scopeOf(user bool) string {
	if user {
		return "user"
	}
	return ""
}

func (a *App) listUnits(all bool) error {
	res, err := a.Services().List(a.Szmelc(), true)
	if err != nil {
		return err
	}
	shown := res.Units
	if !all {
		shown = nil
		for _, u := range res.Units {
			if u.App != "" {
				shown = append(shown, u)
			}
		}
	}
	if a.JSON {
		res.Units = shown
		if res.Units == nil {
			res.Units = []procs.Unit{}
		}
		return a.printJSON(res)
	}
	a.title("Daemons " + ui.Muted.Render(res.Init))
	rows := [][]string{}
	for _, u := range shown {
		name := u.Name
		if u.App != "" {
			name = ui.Accent.Render(name)
		}
		state := u.Active
		if u.Sub != "" && u.Sub != u.Active {
			state += "/" + u.Sub
		}
		rows = append(rows, []string{UnitGlyph(u), name, ui.Muted.Render(u.Scope), state, ui.Muted.Render(u.Enabled),
			NextRun(u.Next), ui.Muted.Render(ui.Cut(u.Description, 50))})
	}
	ui.Table(a.Out, rows)
	if len(shown) == 0 {
		a.say("%s", ui.Muted.Render(fmt.Sprintf("no Szmelc units here (%d in total); --all lists everything", len(res.Units))))
	}
	if res.Note != "" {
		a.say("%s", ui.Muted.Render(res.Note))
	}
	return nil
}

func (a *App) unitDetails(name, scope string) error {
	p, sc, err := a.Services().Show(scope, name)
	if err != nil {
		return err
	}
	if a.JSON {
		return a.printJSON(map[string]any{"scope": sc, "properties": p})
	}
	a.title(p["Id"] + " " + ui.Muted.Render(sc))
	ui.Table(a.Out, kvTable(UnitFacts(p)))
	return nil
}

// resolveScope finds the scope of a unit when it was not given.
func (a *App) resolveScope(name, scope string) string {
	if scope != "" {
		return scope
	}
	if a.Services().Init == "systemd" {
		if _, sc, err := a.Services().Show("", name); err == nil {
			return sc
		}
	}
	return "system"
}

func (a *App) unitAction(verb, scope string, units []string) error {
	init := a.Services().Init
	var steps []step
	for _, u := range units {
		sc := a.resolveScope(u, scope)
		argv, err := procs.Action(init, verb, sc, u)
		if err != nil {
			return err
		}
		if sc == "system" {
			argv = a.Platform().AsRoot(argv...)
		}
		steps = append(steps, step{argv: argv})
	}
	return a.perform(strings.ToUpper(verb[:1])+verb[1:]+" "+strings.Join(units, ", "), steps)
}

func (a *App) unitLogs(name, scope string, n int) error {
	argv, err := procs.LogsArgv(a.Services().Init, a.resolveScope(name, scope), name, n)
	if err != nil {
		return err
	}
	a.say("%s", ui.Muted.Render("$ "+quote(argv)))
	c := exec.CommandContext(a.ctx, argv[0], argv[1:]...)
	c.Stdout, c.Stderr = a.Out, a.Err
	return c.Run()
}

// snapshot samples processes; on Linux twice, so CPU use is known.
func (a *App) snapshot() (procs.Snapshot, error) {
	var s procs.Sampler
	m := a.Szmelc()
	if runtime.GOOS == "linux" {
		if _, err := s.Sample(m); err != nil {
			return procs.Snapshot{}, err
		}
		time.Sleep(300 * time.Millisecond)
	}
	return s.Sample(m)
}

func (a *App) psCmd() *cobra.Command {
	var all bool
	sortBy := "cpu"
	c := &cobra.Command{
		Use: "ps [pid]", Aliases: []string{"procs"}, Short: "Szmelc processes, like a task manager",
		Long: "List running Szmelc software (matched by program name, path or the script an interpreter runs)\n" +
			"with CPU, memory and age, or show one process. CPU is the share of the whole machine.\n" +
			"Kill shows what it will do and asks first, like every change.",
		Example: "szmelc ps\nszmelc ps --all --sort mem\nszmelc ps 4242\nszmelc ps kill 4242\nszmelc ps kill --force 4242",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if !slices.Contains(procs.Sorts, sortBy) {
				return fmt.Errorf("--sort: one of %s", strings.Join(procs.Sorts, ", "))
			}
			if len(args) == 1 {
				pid, err := strconv.Atoi(args[0])
				if err != nil {
					return fmt.Errorf("%q is not a pid", args[0])
				}
				return a.procDetails(pid)
			}
			return a.listProcs(all, sortBy)
		},
	}
	c.Flags().BoolVarP(&all, "all", "a", false, "list every process, not only Szmelc ones")
	c.Flags().StringVarP(&sortBy, "sort", "s", "cpu", "order: "+strings.Join(procs.Sorts, ", "))
	c.RegisterFlagCompletionFunc("sort", cobra.FixedCompletions(procs.Sorts, cobra.ShellCompDirectiveNoFileComp))
	var force bool
	kill := &cobra.Command{
		Use: "kill <pid>...", Short: "Ask processes to end (SIGTERM), or kill them with --force", Args: cobra.MinimumNArgs(1),
		Example: "szmelc ps kill 4242\nszmelc ps kill --force 4242 4243",
		RunE:    func(_ *cobra.Command, args []string) error { return a.killProcs(args, force) },
	}
	kill.Flags().BoolVarP(&force, "force", "f", false, "SIGKILL: no chance to clean up")
	c.AddCommand(kill)
	return c
}

func (a *App) listProcs(all bool, sortBy string) error {
	snap, err := a.snapshot()
	if err != nil {
		return err
	}
	szm := 0
	var shown []procs.Proc
	for _, p := range snap.Procs {
		if p.App != "" {
			szm++
		}
		if all || p.App != "" {
			shown = append(shown, p)
		}
	}
	procs.Sort(shown, sortBy)
	total := len(snap.Procs)
	if a.JSON {
		snap.Procs = shown
		if snap.Procs == nil {
			snap.Procs = []procs.Proc{}
		}
		return a.printJSON(snap)
	}
	a.title("Processes")
	sum := []string{}
	if snap.CPU >= 0 {
		sum = append(sum, ui.Muted.Render("cpu ")+fmt.Sprintf("%.0f%% ", snap.CPU*100)+ui.Bar(snap.CPU, 10))
	}
	if snap.MemTotal > 0 {
		f := float64(snap.MemUsed) / float64(snap.MemTotal)
		sum = append(sum, ui.Muted.Render("memory ")+ui.Bytes(snap.MemUsed)+" / "+ui.Bytes(snap.MemTotal)+" "+ui.Bar(f, 10))
	}
	sum = append(sum, fmt.Sprintf("%d processes, %s Szmelc", total, ui.Accent.Render(strconv.Itoa(szm))))
	a.say("%s", strings.Join(sum, "   "))
	fmt.Fprintln(a.Out)
	now := time.Now()
	rows := [][]string{{ui.Muted.Render("PID"), ui.Muted.Render("NAME"), ui.Muted.Render("USER"), ui.Muted.Render("CPU%"),
		ui.Muted.Render("MEM"), ui.Muted.Render("AGE"), ui.Muted.Render("COMMAND")}}
	for _, p := range shown {
		name := p.Name
		if p.App != "" {
			name = ui.Accent.Render(name)
			if p.App != p.Name {
				name += ui.Muted.Render(" " + p.App)
			}
		}
		cpu := "-"
		if p.CPU >= 0 {
			cpu = fmt.Sprintf("%.1f", p.CPU)
		}
		rows = append(rows, []string{strconv.Itoa(p.PID), name, ui.Muted.Render(p.User), cpu, ui.Bytes(p.RSS),
			Age(p.Age(now)), ui.Muted.Render(ui.Cut(p.Command(), 70))})
	}
	if len(shown) > 0 {
		ui.Table(a.Out, rows)
	} else {
		a.say("%s", ui.Muted.Render(fmt.Sprintf("no Szmelc software running (%d processes in total); --all lists everything", total)))
	}
	if snap.Note != "" {
		a.say("%s", ui.Muted.Render(snap.Note))
	}
	return nil
}

func (a *App) procDetails(pid int) error {
	snap, err := a.snapshot()
	if err != nil {
		return err
	}
	p, ok := snap.Find(pid)
	if !ok {
		return fmt.Errorf("no process %d", pid)
	}
	if a.JSON {
		return a.printJSON(p)
	}
	parent, _ := snap.Find(p.PPID)
	a.title(p.Name + " " + ui.Muted.Render(strconv.Itoa(p.PID)))
	ui.Table(a.Out, kvTable(ProcFacts(p, parent.Name)))
	return nil
}

func (a *App) killProcs(args []string, force bool) error {
	var s procs.Sampler
	snap, _ := s.Sample(a.Szmelc())
	sig, what := "SIGTERM", "Stop"
	if force {
		sig, what = "SIGKILL", "Kill"
	}
	var steps []step
	for _, arg := range args {
		pid, err := strconv.Atoi(arg)
		if err != nil || pid <= 0 {
			return fmt.Errorf("%q is not a pid", arg)
		}
		text := "send " + sig + " to " + arg
		if p, ok := snap.Find(pid); ok {
			text += " (" + p.Name + ")"
		} else if len(snap.Procs) > 0 {
			return fmt.Errorf("no process %d", pid)
		}
		switch pid {
		case 1:
			text += "  " + ui.Danger.Render("careful: this is init")
		case os.Getpid():
			text += "  " + ui.Danger.Render("careful: this is szmelc itself")
		}
		steps = append(steps, step{text: text, run: func() error { return procs.Signal(pid, force) }})
	}
	if len(steps) == 0 {
		return errors.New("no pid given")
	}
	if runtime.GOOS == "windows" && !force {
		a.say("%s", ui.Muted.Render("windows can only kill: processes get no chance to clean up"))
	}
	return a.perform(what+" "+strings.Join(args, ", "), steps)
}
