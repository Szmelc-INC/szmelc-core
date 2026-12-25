package procs

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Proc is one running process.
type Proc struct {
	PID     int       `json:"pid"`
	PPID    int       `json:"ppid"`
	User    string    `json:"user,omitempty"`
	Name    string    `json:"name"`
	State   string    `json:"state,omitempty"`
	Threads int       `json:"threads,omitempty"`
	RSS     uint64    `json:"rss"`            // bytes
	CPU     float64   `json:"cpu"`            // percent of the whole machine since the last sample
	Start   time.Time `json:"start,omitzero"` // zero when unknown
	Exe     string    `json:"exe,omitempty"`
	Cwd     string    `json:"cwd,omitempty"`
	TTY     string    `json:"tty,omitempty"`
	Args    []string  `json:"args,omitempty"`
	App     string    `json:"app,omitempty"` // the Szmelc app it belongs to
	Depth   int       `json:"-"`             // tree view indent

	ticks uint64 // utime+stime, Linux only
	since uint64 // start time in ticks, tells reused pids apart
}

// Command is the command line, or the name in brackets for kernel threads.
func (p Proc) Command() string {
	if len(p.Args) == 0 {
		return "[" + p.Name + "]"
	}
	return strings.Join(p.Args, " ")
}

// Age is how long the process has run, zero when unknown.
func (p Proc) Age(now time.Time) time.Duration {
	if p.Start.IsZero() {
		return 0
	}
	return now.Sub(p.Start)
}

// Snapshot is the process table at one moment.
type Snapshot struct {
	Procs    []Proc    `json:"procs"`
	CPU      float64   `json:"cpu"` // 0..1 busy share of all CPUs since the last sample, -1 unknown
	MemTotal uint64    `json:"mem_total,omitempty"`
	MemUsed  uint64    `json:"mem_used,omitempty"`
	Taken    time.Time `json:"taken"`
	Note     string    `json:"note,omitempty"` // what this system cannot tell
}

// Sampler takes snapshots; CPU use is the difference between two of them.
type Sampler struct {
	prev        map[int][2]uint64 // pid -> since, ticks
	total, idle uint64
}

// Sample reads the process table now and marks Szmelc processes.
func (s *Sampler) Sample(m *Matcher) (Snapshot, error) {
	snap, err := s.sample()
	for i := range snap.Procs {
		p := &snap.Procs[i]
		if p.App = m.Program(p.Exe); p.App == "" {
			if p.App = m.Argv(p.Args); p.App == "" {
				p.App = m.Program(p.Name)
			}
		}
	}
	snap.Taken = time.Now()
	return snap, err
}

// Find returns the process with that pid.
func (s Snapshot) Find(pid int) (Proc, bool) {
	for _, p := range s.Procs {
		if p.PID == pid {
			return p, true
		}
	}
	return Proc{}, false
}

// Sorts are the orders Sort knows, in the order the TUI cycles them.
var Sorts = []string{"cpu", "mem", "pid", "name", "age"}

// Sort orders processes: cpu and mem highest first, age newest first.
func Sort(ps []Proc, by string) {
	less := map[string]func(a, b Proc) bool{
		"cpu":  func(a, b Proc) bool { return a.CPU > b.CPU || a.CPU == b.CPU && a.RSS > b.RSS },
		"mem":  func(a, b Proc) bool { return a.RSS > b.RSS },
		"pid":  func(a, b Proc) bool { return a.PID < b.PID },
		"name": func(a, b Proc) bool { return strings.ToLower(a.Name) < strings.ToLower(b.Name) },
		"age":  func(a, b Proc) bool { return a.Start.After(b.Start) },
	}[by]
	if less == nil {
		less = func(a, b Proc) bool { return a.PID < b.PID }
	}
	sort.SliceStable(ps, func(i, j int) bool { return less(ps[i], ps[j]) })
}

// Tree puts children under their parents (each level sorted by by) and sets
// Depth. Processes whose parent is not in the list are roots.
func Tree(ps []Proc, by string) []Proc {
	in := map[int]bool{}
	for _, p := range ps {
		in[p.PID] = true
	}
	kids := map[int][]Proc{}
	var roots []Proc
	for _, p := range ps {
		if p.PPID != p.PID && in[p.PPID] {
			kids[p.PPID] = append(kids[p.PPID], p)
		} else {
			roots = append(roots, p)
		}
	}
	out := make([]Proc, 0, len(ps))
	seen := map[int]bool{}
	var walk func(list []Proc, d int)
	walk = func(list []Proc, d int) {
		Sort(list, by)
		for _, p := range list {
			if seen[p.PID] {
				continue
			}
			seen[p.PID] = true
			p.Depth = d
			out = append(out, p)
			walk(kids[p.PID], d+1)
		}
	}
	walk(roots, 0)
	return out
}

// Signal asks a process to end (SIGTERM) or kills it (SIGKILL). Windows
// can only kill.
func Signal(pid int, force bool) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return p.Kill()
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := p.Signal(sig); err != nil {
		return fmt.Errorf("pid %d: %w", pid, err)
	}
	return nil
}

// output runs a command with a short timeout.
func output(argv ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
	if ctx.Err() != nil {
		return string(b), fmt.Errorf("%s: timed out", argv[0])
	}
	return string(b), err
}

// statFields splits /proc/PID/stat into pid, comm and the fields after the
// comm. The comm may hold spaces and parentheses, so it ends at the last ')'.
func statFields(s string) (pid int, comm string, rest []string, err error) {
	open, end := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if open < 0 || end < open {
		return 0, "", nil, errors.New("bad stat line")
	}
	pid, err = strconv.Atoi(strings.TrimSpace(s[:open]))
	if err != nil {
		return 0, "", nil, err
	}
	rest = strings.Fields(s[end+1:])
	if len(rest) < 22 {
		return 0, "", nil, errors.New("short stat line")
	}
	return pid, s[open+1 : end], rest, nil
}

// cpuTimes reads the first "cpu" line of /proc/stat: total and idle ticks
// (idle includes iowait).
func cpuTimes(stat string) (total, idle uint64) {
	for _, l := range strings.Split(stat, "\n") {
		f := strings.Fields(l)
		if len(f) < 5 || f[0] != "cpu" {
			continue
		}
		for i, v := range f[1:] {
			n, _ := strconv.ParseUint(v, 10, 64)
			if i >= 8 { // guest and guest_nice are already in user and nice
				break
			}
			total += n
			if i == 3 || i == 4 {
				idle += n
			}
		}
		return total, idle
	}
	return 0, 0
}

// share is the part of the whole machine used between two samples, in percent.
func share(ticks, prevTicks, total, prevTotal uint64) float64 {
	if total <= prevTotal || ticks < prevTicks {
		return 0
	}
	return 100 * float64(ticks-prevTicks) / float64(total-prevTotal)
}

// busy is the busy share of all CPUs between two samples, or -1.
func busy(total, idle, prevTotal, prevIdle uint64) float64 {
	if prevTotal == 0 || total <= prevTotal || idle < prevIdle {
		return -1
	}
	return 1 - float64(idle-prevIdle)/float64(total-prevTotal)
}

// meminfo returns total and used (total - available) memory in bytes.
func meminfo(s string) (total, used uint64) {
	var avail uint64
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			total = n * 1024
		case "MemAvailable:":
			avail = n * 1024
		}
	}
	if avail > total {
		return total, 0
	}
	return total, total - avail
}

// ttyName decodes tty_nr from /proc/PID/stat.
func ttyName(n int) string {
	if n <= 0 {
		return ""
	}
	major, minor := (n>>8)&0xfff, (n&0xff)|((n>>12)&0xfff00)
	switch {
	case major >= 136 && major <= 143:
		return "pts/" + strconv.Itoa(minor+(major-136)*256)
	case major == 4 && minor < 64:
		return "tty" + strconv.Itoa(minor)
	case major == 4:
		return "ttyS" + strconv.Itoa(minor-64)
	}
	return fmt.Sprintf("%d:%d", major, minor)
}

// etime parses ps elapsed time: [[dd-]hh:]mm:ss.
func etime(s string) time.Duration {
	var d time.Duration
	if day, rest, ok := strings.Cut(s, "-"); ok {
		n, _ := strconv.Atoi(day)
		d, s = time.Duration(n)*24*time.Hour, rest
	}
	parts := strings.Split(s, ":")
	mult := []time.Duration{time.Second, time.Minute, time.Hour}
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[len(parts)-1-i])
		if err != nil {
			return 0
		}
		d += time.Duration(n) * mult[i]
	}
	return d
}

// parsePS reads `ps -axww -o pid=,ppid=,user=,%cpu=,rss=,etime=,args=`.
// args is last because it is the only column that holds spaces.
func parsePS(out string, now time.Time) []Proc {
	var ps []Proc
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 7 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		cpu, _ := strconv.ParseFloat(f[3], 64)
		rss, _ := strconv.ParseUint(f[4], 10, 64)
		p := Proc{PID: pid, PPID: ppid, User: f[2], CPU: cpu, RSS: rss * 1024, Args: f[6:]}
		if d := etime(f[5]); d > 0 {
			p.Start = now.Add(-d)
		}
		p.Name = filepath.Base(f[6])
		ps = append(ps, p)
	}
	return ps
}

// parseTasklist reads `tasklist /fo csv /nh`: name, pid, session, session
// number, memory like "12,345 K".
func parseTasklist(out string) []Proc {
	r := csv.NewReader(strings.NewReader(out))
	r.FieldsPerRecord = -1
	recs, _ := r.ReadAll()
	var ps []Proc
	for _, f := range recs {
		if len(f) < 5 {
			continue
		}
		pid, err := strconv.Atoi(f[1])
		if err != nil {
			continue
		}
		mem := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, f[4])
		kb, _ := strconv.ParseUint(mem, 10, 64)
		ps = append(ps, Proc{PID: pid, Name: f[0], RSS: kb * 1024})
	}
	return ps
}
