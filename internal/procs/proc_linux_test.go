package procs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

func TestSampleFakeProc(t *testing.T) {
	root := t.TempDir()
	write := func(p, s string) {
		p = filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	stat := func(user, sys int) string {
		return "cpu  " + itoa(user) + " 0 " + itoa(sys) + " 1000 0 0 0 0 0 0\nbtime 1700000000\n"
	}
	pstat := func(ticks int) string {
		return "77 (wrapi) S 1 77 77 0 -1 0 0 0 0 0 " + itoa(ticks) + " 0 0 0 20 0 4 0 500 0 10 0 0"
	}
	write("proc/stat", stat(0, 0))
	write("proc/meminfo", "MemTotal: 2000 kB\nMemAvailable: 500 kB\n")
	write("proc/77/stat", pstat(100))
	write("proc/77/status", "Name:\twrapi\nUid:\t0\t0\t0\t0\n")
	write("proc/77/cmdline", "/usr/bin/python3\x00/home/u/.local/bin/wrapi\x00serve\x00")
	write("proc/self/stat", "garbage")
	platform.Root = root
	defer func() { platform.Root = "" }()

	var s Sampler
	if _, err := s.Sample(testMatcher()); err != nil {
		t.Fatal(err)
	}
	write("proc/stat", stat(300, 100)) // 400 ticks passed
	write("proc/77/stat", pstat(200))  // 100 of them in pid 77
	snap, err := s.Sample(testMatcher())
	if err != nil || len(snap.Procs) != 1 {
		t.Fatalf("%v %+v", err, snap)
	}
	p := snap.Procs[0]
	if p.CPU != 25 || p.App != "wrapi" || p.Threads != 4 || p.RSS != 10*uint64(os.Getpagesize()) || p.User != "root" || p.Start.Unix() != 1700000005 {
		t.Fatalf("%+v", p)
	}
	if snap.CPU < 0.999 || snap.MemUsed != 1500*1024 {
		t.Fatalf("cpu %v mem %d", snap.CPU, snap.MemUsed)
	}
}

func itoa(n int) string {
	b := []byte{}
	for {
		b = append([]byte{byte('0' + n%10)}, b...)
		if n /= 10; n == 0 {
			return string(b)
		}
	}
}
