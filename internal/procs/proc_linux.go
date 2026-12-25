package procs

import (
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

const hz = 100 // USER_HZ, the unit of /proc times on every Linux port

func read(p string) string {
	b, _ := os.ReadFile(platform.Root + p)
	return string(b)
}

var users sync.Map // uid -> name

func userName(uid string) string {
	if v, ok := users.Load(uid); ok {
		return v.(string)
	}
	name := uid
	if u, err := user.LookupId(uid); err == nil {
		name = u.Username
	}
	users.Store(uid, name)
	return name
}

func (s *Sampler) sample() (Snapshot, error) {
	stat := read("/proc/stat")
	total, idle := cpuTimes(stat)
	var btime int64
	for _, l := range strings.Split(stat, "\n") {
		if v, ok := strings.CutPrefix(l, "btime "); ok {
			btime, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		}
	}
	snap := Snapshot{CPU: busy(total, idle, s.total, s.idle)}
	snap.MemTotal, snap.MemUsed = meminfo(read("/proc/meminfo"))
	ents, err := os.ReadDir(platform.Root + "/proc")
	if err != nil {
		return snap, err
	}
	page := uint64(os.Getpagesize())
	next := make(map[int][2]uint64, len(ents))
	for _, e := range ents {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		dir := "/proc/" + e.Name()
		p, ok := readProc(dir, page, btime)
		if !ok {
			continue
		}
		if prev, ok := s.prev[p.PID]; ok && prev[0] == p.since {
			p.CPU = share(p.ticks, prev[1], total, s.total)
		}
		next[p.PID] = [2]uint64{p.since, p.ticks}
		snap.Procs = append(snap.Procs, p)
	}
	s.prev, s.total, s.idle = next, total, idle
	return snap, nil
}

// readProc reads one /proc/PID directory. Exe and cwd of other users'
// processes are unreadable without root and stay empty.
func readProc(dir string, page uint64, btime int64) (Proc, bool) {
	pid, comm, f, err := statFields(read(dir + "/stat"))
	if err != nil {
		return Proc{}, false
	}
	num := func(i int) uint64 { n, _ := strconv.ParseUint(f[i], 10, 64); return n }
	ppid, _ := strconv.Atoi(f[1])
	tty, _ := strconv.Atoi(f[4])
	p := Proc{PID: pid, PPID: ppid, Name: comm, State: f[0], Threads: int(num(17)), RSS: num(21) * page,
		TTY: ttyName(tty), ticks: num(11) + num(12), since: num(19)}
	if btime > 0 {
		p.Start = time.Unix(btime, 0).Add(time.Duration(p.since) * time.Second / hz)
	}
	for _, l := range strings.Split(read(dir+"/status"), "\n") {
		if v, ok := strings.CutPrefix(l, "Uid:"); ok {
			if fs := strings.Fields(v); len(fs) > 0 {
				p.User = userName(fs[0])
			}
			break
		}
	}
	if c := strings.TrimRight(read(dir+"/cmdline"), "\x00"); c != "" {
		p.Args = strings.Split(c, "\x00")
	}
	p.Exe, _ = os.Readlink(platform.Root + dir + "/exe")
	p.Exe = strings.TrimSuffix(p.Exe, " (deleted)")
	p.Cwd, _ = os.Readlink(platform.Root + dir + "/cwd")
	return p, true
}
