package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/sysinfo"
)

// fixtureInfo is a made-up machine with every part filled.
func fixtureInfo() *sysinfo.Info {
	boot := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	return &sysinfo.Info{
		Host: sysinfo.Host{User: "scrap", Hostname: "junkyard", OS: "linux", Distro: "Arch Linux", Version: "rolling", ID: "arch",
			Kernel: "6.12.1-arch1-1", Arch: "x86_64", Uptime: 3*86400 + 4*3600 + 5*60, Boot: &boot, Load: []float64{1.25, 0.9, 0.7},
			Users: 1, Locale: "en_US.UTF-8", Timezone: "Europe/Warsaw"},
		Hardware: sysinfo.Hardware{
			CPU:    sysinfo.CPU{Model: "AMD Ryzen 7 5800X 8-Core Processor", Vendor: "AuthenticAMD", Cores: 8, Threads: 16, MaxMHz: 4850, CurMHz: 3600, Cache: "512 KB"},
			Memory: sysinfo.Memory{Total: 64 << 30, Used: 20 << 30, SwapTotal: 8 << 30, SwapUsed: 1 << 30},
			GPUs:   []sysinfo.GPU{{Name: "Navi 48 [Radeon AI PRO R9700]", Vendor: "AMD", VendorID: "0x1002", DeviceID: "0x7551", Driver: "amdgpu", Slot: "2d:00.0", VRAM: 32 << 30}},
			Mounts: []sysinfo.Mount{{Device: "/dev/nvme0n1p2", Path: "/", FS: "ext4", Size: 400 << 30, Used: 200 << 30, Free: 200 << 30},
				{Device: "/dev/nvme0n1p1", Path: "/boot", FS: "vfat", Size: 1 << 30, Used: 300 << 20}, {Device: "/dev/sda1", Path: "/mnt/a very long mount path for testing", FS: "btrfs", Size: 4 << 40, Used: 3900 << 30}},
			Drives:    []sysinfo.Drive{{Name: "nvme0n1", Model: "Samsung SSD 980 PRO 1TB", Size: 1 << 40, Kind: "NVMe"}, {Name: "sda", Model: "WDC WD40", Size: 4 << 40, Kind: "HDD"}},
			Batteries: []sysinfo.Battery{{Name: "BAT0", Capacity: 81, Status: "Discharging", Health: 92}},
			Displays:  []sysinfo.Display{{Connector: "DP-1", Mode: "2560x1440"}},
			Network:   []sysinfo.Iface{{Name: "enp1s0", MAC: "02:00:00:00:00:01", IPv4: []string{"192.0.2.10"}, IPv6: []string{"2001:db8::10"}, Up: true, Speed: 1000}, {Name: "wlan0", Up: false}},
			Sensors:   []sysinfo.Sensor{{Chip: "k10temp", Label: "Tctl", Celsius: 48}, {Chip: "nvme", Label: "Composite", Celsius: 39}},
		},
		Firmware: sysinfo.Firmware{Vendor: "Micro-Star International Co., Ltd.", Product: "MS-7C56", Version: "2.0", Chassis: "Desktop",
			BoardVendor: "Micro-Star International Co., Ltd.", BoardName: "B550-A PRO", BIOSVendor: "American Megatrends International, LLC.",
			BIOSVersion: "A.L0", BIOSDate: "03/12/2024", BootMode: "UEFI 64-bit", SecureBoot: "off", TPM: "2.0", Microcode: "0xa201211",
			Cmdline: "BOOT_IMAGE=/vmlinuz-linux root=UUID=00000000-0000-0000-0000-000000000000 rw loglevel=3 quiet amd_pstate=active nvme_core.default_ps_max_latency_us=0"},
		Software: sysinfo.Software{Kernel: "6.12.1-arch1-1", Init: "systemd", Libc: "glibc", Shell: "zsh", ShellVersion: "5.9", Session: "wayland",
			Desktop: "Hyprland", Terminal: "kitty", Editor: "nvim", Packages: []sysinfo.PkgSet{{Manager: "pacman", Count: 1234}, {Manager: "flatpak", Count: 25}},
			Runtimes: []sysinfo.Runtime{{Name: "Go", Version: "1.24.2", Path: "/usr/bin"}, {Name: "Python", Version: "3.13.1", Path: "/usr/bin"}, {Name: "Node.js", Version: "22.1.0", Path: "/usr/bin"}}},
	}
}

// sparseInfo is what a system without /proc and /sys gives.
func sparseInfo() *sysinfo.Info {
	return &sysinfo.Info{Host: sysinfo.Host{OS: "darwin", Arch: "arm64", Hostname: "mac"}, Missing: "not available on darwin",
		Hardware: sysinfo.Hardware{CPU: sysinfo.CPU{Threads: 8}, Network: []sysinfo.Iface{{Name: "en0", Up: true, IPv4: []string{"192.0.2.5"}}}}}
}

func sysModel(t *testing.T, w, h int, tab string) model {
	t.Helper()
	return sysModelWith(t, w, h, tab, fixtureInfo())
}

func sysModelWith(t *testing.T, w, h int, tab string, info *sysinfo.Info) model {
	t.Helper()
	m := testModel(t, w, h)
	m.goTab(tab)
	gen := 0
	for _, x := range m.all() {
		if d, ok := x.(*dashTab); ok {
			gen = d.st.gen
		}
	}
	mm, _ := m.Update(sysFastMsg{gen, info})
	m = mm.(model)
	mm, _ = m.Update(sysProbeMsg{gen, sysinfo.Probes{}})
	return mm.(model)
}

func TestSystemTabsFit(t *testing.T) {
	var snap strings.Builder
	for _, size := range [][2]int{{40, 10}, {80, 24}, {120, 30}, {160, 45}, {200, 60}} {
		for _, id := range []string{"dashboard", "hardware", "firmware", "software"} {
			m := sysModel(t, size[0], size[1], id)
			if m.cur().ID() != id {
				t.Fatalf("goTab(%s): on %s", id, m.cur().ID())
			}
			for _, keys := range [][]string{nil, {"end"}, {"pgdown", "up"}} {
				mm := press(m, keys...)
				frame := mm.View()
				ls := strings.Split(frame, "\n")
				if len(ls) > size[1] {
					t.Errorf("%s %v %v: %d lines", id, size, keys, len(ls))
				}
				for i, l := range ls {
					if lipgloss.Width(l) > size[0] {
						t.Errorf("%s %v %v: line %d is %d wide", id, size, keys, i, lipgloss.Width(l))
					}
				}
				if strings.Contains(frame, "collecting system info") {
					t.Errorf("%s %v: fixture not shown", id, size)
				}
				if keys == nil {
					snap.WriteString("=== " + id + " " + itoa(size[0]) + "x" + itoa(size[1]) + "\n" + ansi.Strip(frame) + "\n")
				}
			}
		}
	}
	if out := os.Getenv("SZMELC_SYS_SNAPSHOT"); out != "" {
		os.WriteFile(out, []byte(snap.String()), 0o644)
	}
}

func TestSystemTabsSparse(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {80, 24}, {160, 45}} {
		for _, id := range []string{"dashboard", "hardware", "firmware", "software"} {
			frame := sysModelWith(t, size[0], size[1], id, sparseInfo()).View()
			ls := strings.Split(frame, "\n")
			if len(ls) > size[1] {
				t.Errorf("%s %v: %d lines", id, size, len(ls))
			}
			for i, l := range ls {
				if lipgloss.Width(l) > size[0] {
					t.Errorf("%s %v: line %d is %d wide", id, size, i, lipgloss.Width(l))
				}
			}
			if size[0] == 160 && !strings.Contains(ansi.Strip(frame), "not available on darwin") {
				t.Errorf("%s: no 'not available' note", id)
			}
		}
	}
}

func TestSystemTabsShowData(t *testing.T) {
	for id, want := range map[string][]string{
		"dashboard": {"scrap", "junkyard", "Arch Linux", "Ryzen 7", "Radeon AI PRO", "1234 (pacman)", "CPU", "Memory", "Battery"},
		"hardware":  {"Ryzen 7", "16 threads", "nvme0n1", "enp1s0", "k10temp", "BAT0", "DP-1"},
		"firmware":  {"MS-7C56", "UEFI 64-bit", "Secure Boot", "2.0", "0xa201211", "B550-A PRO", "Desktop"},
		"software":  {"Hyprland", "kitty", "zsh 5.9", "pacman", "1234", "Python", "3.13.1", "systemd"},
	} {
		frame := ansi.Strip(sysModel(t, 200, 60, id).View())
		for _, s := range want {
			if !strings.Contains(frame, s) {
				t.Errorf("%s: %q missing", id, s)
			}
		}
	}
}

func TestDashboardLiveTicks(t *testing.T) {
	st := &sysState{env: &Env{}, cpu: -1, info: fixtureInfo()}
	d := &dashTab{st: st}
	d.SetActive(true)
	g := d.tick
	l := sysinfo.Live{Supported: true, Busy: 100, CPU: 1000, Uptime: 10, Memory: sysinfo.Memory{Total: 100, Used: 50}}
	if d.Update(sysLiveMsg{g, l}) == nil {
		t.Fatal("live sample did not schedule the next tick")
	}
	l.Busy, l.CPU = 400, 2000
	d.Update(sysLiveMsg{g, l})
	if st.cpu < 0.29 || st.cpu > 0.31 {
		t.Fatalf("cpu use %v, want 0.3", st.cpu)
	}
	if st.info.Host.Uptime != 10 || st.info.Hardware.Memory.Used != 50 {
		t.Fatalf("live sample not applied: %+v", st.info.Host)
	}
	d.SetActive(false)
	if d.Update(sysTickMsg{g}) != nil || d.Update(sysLiveMsg{g, l}) != nil {
		t.Fatal("stale tick kept running after the tab was hidden")
	}
}

func TestSysStateDropsStale(t *testing.T) {
	st := &sysState{env: &Env{}, cpu: -1}
	st.gen = 2
	st.update(sysFastMsg{1, fixtureInfo()})
	if st.info != nil {
		t.Fatal("stale collection applied")
	}
	if st.update(sysFastMsg{2, fixtureInfo()}) == nil || st.info == nil || !st.probing {
		t.Fatal("collection not applied or no probe started")
	}
}
