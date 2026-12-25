package sysinfo

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseMeminfo(t *testing.T) {
	m := parseMeminfo("MemTotal:       16000000 kB\nMemFree:  1000000 kB\nMemAvailable:   12000000 kB\nSwapTotal: 2000000 kB\nSwapFree: 1500000 kB\n")
	want := Memory{Total: 16000000 * 1024, Used: 4000000 * 1024, SwapTotal: 2000000 * 1024, SwapUsed: 500000 * 1024}
	if m != want {
		t.Fatalf("got %+v", m)
	}
	// Old kernels have no MemAvailable.
	if m := parseMeminfo("MemTotal: 100 kB\nMemFree: 10 kB\nBuffers: 10 kB\nCached: 30 kB\n"); m.Used != 50*1024 {
		t.Fatalf("without MemAvailable: %+v", m)
	}
}

const cpuinfo = `processor	: 0
vendor_id	: GenuineIntel
model name	: Intel(R) Core(TM)   i5-8250U CPU @ 1.60GHz
physical id	: 0
core id		: 0
cpu MHz		: 1800.000
cache size	: 6144 KB
microcode	: 0xf4
flags		: fpu vme hypervisor sse

processor	: 1
physical id	: 0
core id		: 0
cpu MHz		: 2200.000

processor	: 2
physical id	: 0
core id		: 1
cpu MHz		: 2000.000
`

func TestParseCPUInfo(t *testing.T) {
	c := parseCPUInfo(cpuinfo)
	if c.Model != "Intel(R) Core(TM) i5-8250U CPU @ 1.60GHz" || c.Vendor != "GenuineIntel" || c.Threads != 3 || c.Cores != 2 ||
		c.CurMHz != 2000 || c.Cache != "6144 KB" || c.Microcode != "0xf4" || !c.Hypervisor {
		t.Fatalf("got %+v", c)
	}
}

func TestParseSmall(t *testing.T) {
	if l := parseLoadavg("0.52 0.58 0.59 2/1203 12345"); !reflect.DeepEqual(l, []float64{0.52, 0.58, 0.59}) {
		t.Errorf("loadavg %v", l)
	}
	if u := parseUptime("350735.47 234388.90"); u != 350735 {
		t.Errorf("uptime %d", u)
	}
	b, busy, total := parseStat("cpu  100 10 50 800 40 5 5 0 0 0\ncpu0 1 2 3 4\nbtime 1700000000\n")
	if b != 1700000000 || total != 1010 || busy != 170 {
		t.Errorf("stat %d %d %d", b, busy, total)
	}
	if c := chassisName("10"); c != "Notebook" {
		t.Errorf("chassis 10 = %q", c)
	}
	if c := chassisName("99"); c != "" {
		t.Errorf("chassis 99 = %q", c)
	}
	if s := secureBoot([]byte{6, 0, 0, 0, 1}); s != "on" {
		t.Errorf("secure boot %q", s)
	}
	if s := secureBoot([]byte{6, 0}); s != "" {
		t.Errorf("short efivar %q", s)
	}
	for in, want := range map[string]string{"To Be Filled By O.E.M.": "", "Default string": "", " B550-A PRO ": "B550-A PRO"} {
		if got := cleanDMI(in); got != want {
			t.Errorf("cleanDMI(%q) = %q", in, got)
		}
	}
}

func TestParseMounts(t *testing.T) {
	ms := parseMounts(`proc /proc proc rw 0 0
/dev/nvme0n1p2 / btrfs rw,subvol=/@ 0 0
/dev/nvme0n1p2 /home btrfs rw,subvol=/@home 0 0
/dev/nvme0n1p1 /boot vfat rw 0 0
tmpfs /tmp tmpfs rw 0 0
server:/export /mnt/nfs nfs4 rw 0 0
/dev/loop3 /snap/core squashfs ro 0 0
/dev/sdb1 /media/my\040disk ext4 rw 0 0
`)
	want := []Mount{{Device: "/dev/nvme0n1p2", Path: "/", FS: "btrfs"}, {Device: "/dev/nvme0n1p1", Path: "/boot", FS: "vfat"},
		{Device: "/dev/sdb1", Path: "/media/my disk", FS: "ext4"}}
	if !reflect.DeepEqual(ms, want) {
		t.Fatalf("got %+v", ms)
	}
}

func TestParseLspci(t *testing.T) {
	d := parseLspci(`00:02.0 "VGA compatible controller" "Intel Corporation" "TigerLake-LP GT2 [Iris Xe Graphics]" -r01 "Lenovo" "Device 22d8"
2d:00.0 "VGA compatible controller" "Advanced Micro Devices, Inc. [AMD/ATI]" "Navi 48 [Radeon AI PRO R9700]" -rc0 "" ""`)
	if d["00:02.0"].Device != "TigerLake-LP GT2 [Iris Xe Graphics]" || d["2d:00.0"].Vendor != "Advanced Micro Devices, Inc. [AMD/ATI]" {
		t.Fatalf("got %+v", d)
	}
}

func TestVersionOf(t *testing.T) {
	for in, want := range map[string]string{
		"go version go1.24.2 linux/amd64":     "1.24.2",
		"Python 3.13.1":                       "3.13.1",
		"22.11.0":                             "22.11.0",
		"rustc 1.83.0 (90b35a623 2024-11-26)": "1.83.0",
		"openjdk version \"21.0.5\" 2024-10-15\nOpenJDK Runtime":    "21.0.5",
		"zsh 5.9 (x86_64-pc-linux-gnu)":                             "5.9",
		"GNU bash, version 5.2.37(1)-release (x86_64-pc-linux-gnu)": "5.2.37",
		"fish, version 4.0.0":                                       "4.0.0",
	} {
		if got := versionOf(in); got != want {
			t.Errorf("versionOf(%q) = %q, want %q", in, got, want)
		}
	}
	if n := countLines("a\nb\n\nc\n", 1); n != 2 {
		t.Errorf("countLines %d", n)
	}
}

func TestGroupsHideEmpty(t *testing.T) {
	i := &Info{Firmware: Firmware{Vendor: "ACME", Cmdline: "quiet"}}
	gs := i.Groups("firmware")
	if len(gs) != 2 || gs[0].Title != "System" || len(gs[0].Rows) != 1 || gs[1].Rows[0].Value != "quiet" {
		t.Fatalf("got %+v", gs)
	}
	i.Missing = "not available on plan9"
	if gs := i.Groups("hardware"); !strings.Contains(gs[len(gs)-1].Rows[0].Value, "plan9") {
		t.Fatalf("missing note: %+v", gs)
	}
}

func TestSummaryAndLogo(t *testing.T) {
	i := &Info{Host: Host{Distro: "Debian GNU/Linux", Version: "12", Arch: "arm64", Uptime: 90061},
		Hardware: Hardware{CPU: CPU{Model: "Cortex-A72", Threads: 4}}, Software: Software{Packages: []PkgSet{{Manager: "dpkg", Count: 812}}}}
	rows := map[string]string{}
	for _, r := range i.Summary() {
		rows[r.Key] = r.Value
	}
	if rows["OS"] != "Debian GNU/Linux 12 arm64" || rows["Uptime"] != "1d 1h 1m" || rows["Packages"] != "812 (dpkg)" || rows["CPU"] != "Cortex-A72 (4)" {
		t.Fatalf("summary %v", rows)
	}
	for _, ascii := range []bool{false, true} {
		l := Logo(ascii)
		if len(l) != len(logoUnicode) {
			t.Fatalf("logo lines %d", len(l))
		}
	}
	for _, l := range append(append([]string{}, logoUnicode...), logoASCII...) {
		if n := len([]rune(l)); n > LogoWidth {
			t.Errorf("logo line %q is %d wide", l, n)
		}
	}
}
