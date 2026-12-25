package procs

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestStatFields(t *testing.T) {
	line := "4242 (we (ird) name) S 1 4242 4242 34817 -1 4194304 128 0 0 0 250 50 0 0 20 0 3 0 1000 6524928 995 18446744073709551615 0"
	pid, comm, f, err := statFields(line)
	if err != nil || pid != 4242 || comm != "we (ird) name" {
		t.Fatalf("got %d %q %v", pid, comm, err)
	}
	if f[0] != "S" || f[1] != "1" || f[11] != "250" || f[12] != "50" || f[17] != "3" || f[19] != "1000" || f[21] != "995" {
		t.Fatalf("fields %q", f)
	}
	if ttyName(34817) != "pts/1" || ttyName(1024+3) != "tty3" || ttyName(0) != "" {
		t.Fatalf("tty %q %q", ttyName(34817), ttyName(1027))
	}
	for _, bad := range []string{"", "12 noparens S 1", "x (a) S 1"} {
		if _, _, _, err := statFields(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestCPUMath(t *testing.T) {
	total, idle := cpuTimes("cpu  100 20 30 800 50 0 0 0 7 7\ncpu0 1 1 1 1\n")
	if total != 1000 || idle != 850 {
		t.Fatalf("total %d idle %d", total, idle)
	}
	if got := share(150, 100, 2000, 1000); got != 5 {
		t.Fatalf("share %v", got)
	}
	if share(10, 20, 2000, 1000) != 0 || share(1, 0, 1000, 1000) != 0 {
		t.Fatal("share of a reused pid or no time must be 0")
	}
	if got := busy(2000, 1600, 1000, 850); math.Abs(got-0.25) > 1e-9 {
		t.Fatalf("busy %v", got)
	}
	if busy(2000, 1600, 0, 0) != -1 {
		t.Fatal("first sample must be unknown")
	}
	tot, used := meminfo("MemTotal:       1000 kB\nMemFree: 100 kB\nMemAvailable:    250 kB\n")
	if tot != 1000*1024 || used != 750*1024 {
		t.Fatalf("mem %d %d", tot, used)
	}
}

func TestParsePSAndTasklist(t *testing.T) {
	now := time.Now()
	ps := parsePS("  1     0 root      0.0  1234   2-03:04:05 /sbin/launchd\n 77 1 sx 12.5 2048 01:30 /Applications/My App.app/Contents/MacOS/my app --flag\nbad line\n", now)
	if len(ps) != 2 || ps[1].PID != 77 || ps[1].CPU != 12.5 || ps[1].RSS != 2048*1024 || ps[1].Name != "My" {
		t.Fatalf("%+v", ps)
	}
	if d := ps[0].Age(now); d != 2*24*time.Hour+3*time.Hour+4*time.Minute+5*time.Second {
		t.Fatalf("age %v", d)
	}
	tl := parseTasklist(`"System Idle Process","0","Services","0","8 K"` + "\n" + `"szmelc.exe","4242","Console","1","12,345 K"` + "\n")
	if len(tl) != 2 || tl[1].Name != "szmelc.exe" || tl[1].PID != 4242 || tl[1].RSS != 12345*1024 {
		t.Fatalf("%+v", tl)
	}
}

func TestSortAndTree(t *testing.T) {
	ps := []Proc{{PID: 1, Name: "init", RSS: 5}, {PID: 10, PPID: 1, Name: "b", CPU: 2}, {PID: 11, PPID: 1, Name: "a", CPU: 9}, {PID: 12, PPID: 10, Name: "c"}, {PID: 50, PPID: 49, Name: "orphan"}}
	tr := Tree(ps, "cpu")
	var got []string
	for _, p := range tr {
		got = append(got, strings.Repeat(" ", p.Depth)+p.Name)
	}
	if strings.Join(got, ",") != "init, a, b,  c,orphan" && strings.Join(got, ",") != "orphan,init, a, b,  c" {
		t.Fatalf("tree %q", got)
	}
	Sort(ps, "name")
	if ps[0].Name != "a" || ps[len(ps)-1].Name != "orphan" {
		t.Fatalf("name sort %v", ps)
	}
}
