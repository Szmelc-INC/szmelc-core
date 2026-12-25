// Package sysinfo describes the machine for the fetch command and the System
// tabs: host, hardware, firmware and software. Collection comes in two steps:
// Fast reads files only, Probe runs programs (each under a short timeout) and
// is merged afterwards. Every field is optional; what a system does not tell
// stays empty. Nothing here changes the system.
package sysinfo

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

// Info is everything known about this machine.
type Info struct {
	Host     Host     `json:"host"`
	Hardware Hardware `json:"hardware"`
	Firmware Firmware `json:"firmware"`
	Software Software `json:"software"`
	// Missing names what this system cannot tell ("not available on darwin").
	Missing string `json:"missing,omitempty"`
}

// Host is the operating system and the running instance.
type Host struct {
	User     string     `json:"user,omitempty"`
	Hostname string     `json:"hostname,omitempty"`
	OS       string     `json:"os,omitempty"` // runtime.GOOS
	Distro   string     `json:"distro,omitempty"`
	Version  string     `json:"version,omitempty"`
	ID       string     `json:"id,omitempty"`
	Kernel   string     `json:"kernel,omitempty"`
	Arch     string     `json:"arch,omitempty"`
	Uptime   int64      `json:"uptime_seconds,omitempty"`
	Boot     *time.Time `json:"boot_time,omitempty"`
	Load     []float64  `json:"load,omitempty"` // 1, 5, 15 minutes
	Users    int        `json:"users,omitempty"`
	Locale   string     `json:"locale,omitempty"`
	Timezone string     `json:"timezone,omitempty"`
}

// Hardware is what the machine is made of.
type Hardware struct {
	CPU       CPU       `json:"cpu"`
	Memory    Memory    `json:"memory"`
	GPUs      []GPU     `json:"gpus,omitempty"`
	Mounts    []Mount   `json:"mounts,omitempty"`
	Drives    []Drive   `json:"drives,omitempty"`
	Batteries []Battery `json:"batteries,omitempty"`
	Displays  []Display `json:"displays,omitempty"`
	Network   []Iface   `json:"network,omitempty"`
	Sensors   []Sensor  `json:"sensors,omitempty"`
}

// CPU is the processor.
type CPU struct {
	Model   string  `json:"model,omitempty"`
	Vendor  string  `json:"vendor,omitempty"`
	Cores   int     `json:"cores,omitempty"`
	Threads int     `json:"threads,omitempty"`
	MaxMHz  float64 `json:"max_mhz,omitempty"`
	CurMHz  float64 `json:"current_mhz,omitempty"`
	Cache   string  `json:"cache,omitempty"`
}

// Memory is RAM and swap in bytes.
type Memory struct {
	Total     uint64 `json:"total,omitempty"`
	Used      uint64 `json:"used,omitempty"`
	SwapTotal uint64 `json:"swap_total,omitempty"`
	SwapUsed  uint64 `json:"swap_used,omitempty"`
}

// GPU is a graphics device.
type GPU struct {
	Name     string `json:"name,omitempty"`
	Vendor   string `json:"vendor,omitempty"`
	VendorID string `json:"vendor_id,omitempty"`
	DeviceID string `json:"device_id,omitempty"`
	Driver   string `json:"driver,omitempty"`
	Slot     string `json:"pci_slot,omitempty"`
	VRAM     uint64 `json:"vram,omitempty"`
}

// Mount is a mounted file system with its usage in bytes.
type Mount struct {
	Device string `json:"device"`
	Path   string `json:"path"`
	FS     string `json:"fs,omitempty"`
	Size   uint64 `json:"size,omitempty"`
	Used   uint64 `json:"used,omitempty"`
	Free   uint64 `json:"free,omitempty"`
}

// Drive is a block device.
type Drive struct {
	Name  string `json:"name"`
	Model string `json:"model,omitempty"`
	Size  uint64 `json:"size,omitempty"`
	Kind  string `json:"kind,omitempty"` // NVMe, SSD, HDD, removable
}

// Battery is a power supply of type Battery.
type Battery struct {
	Name     string `json:"name"`
	Model    string `json:"model,omitempty"`
	Capacity int    `json:"capacity"` // percent
	Status   string `json:"status,omitempty"`
	Health   int    `json:"health,omitempty"` // percent of design capacity
}

// Display is a connected output.
type Display struct {
	Connector string `json:"connector"`
	Mode      string `json:"mode,omitempty"`
}

// Iface is a network interface.
type Iface struct {
	Name string   `json:"name"`
	MAC  string   `json:"mac,omitempty"`
	IPv4 []string `json:"ipv4,omitempty"`
	IPv6 []string `json:"ipv6,omitempty"`
	Up   bool     `json:"up"`
	// Virtual is a bridge, tunnel or veth: no device behind it.
	Virtual bool `json:"virtual,omitempty"`
	Speed   int  `json:"speed_mbps,omitempty"`
}

// Sensor is a temperature reading.
type Sensor struct {
	Chip    string  `json:"chip"`
	Label   string  `json:"label,omitempty"`
	Celsius float64 `json:"celsius"`
}

// Firmware is the board, BIOS/UEFI and platform security.
type Firmware struct {
	Vendor      string `json:"vendor,omitempty"`
	Product     string `json:"product,omitempty"`
	Version     string `json:"product_version,omitempty"`
	Chassis     string `json:"chassis,omitempty"`
	BoardVendor string `json:"board_vendor,omitempty"`
	BoardName   string `json:"board_name,omitempty"`
	BIOSVendor  string `json:"bios_vendor,omitempty"`
	BIOSVersion string `json:"bios_version,omitempty"`
	BIOSDate    string `json:"bios_date,omitempty"`
	BootMode    string `json:"boot_mode,omitempty"`   // UEFI 64-bit, legacy BIOS
	SecureBoot  string `json:"secure_boot,omitempty"` // on, off, setup mode
	TPM         string `json:"tpm,omitempty"`
	Microcode   string `json:"microcode,omitempty"`
	Cmdline     string `json:"cmdline,omitempty"`
	Hypervisor  bool   `json:"hypervisor,omitempty"`
}

// Software is what runs on the machine.
type Software struct {
	Kernel       string    `json:"kernel,omitempty"`
	Init         string    `json:"init,omitempty"`
	Libc         string    `json:"libc,omitempty"`
	Shell        string    `json:"shell,omitempty"`
	ShellVersion string    `json:"shell_version,omitempty"`
	Session      string    `json:"session,omitempty"` // wayland, x11, tty
	Desktop      string    `json:"desktop,omitempty"`
	WM           string    `json:"wm,omitempty"`
	Terminal     string    `json:"terminal,omitempty"`
	Editor       string    `json:"editor,omitempty"`
	Environment  []string  `json:"environment,omitempty"` // wsl, container, ...
	Packages     []PkgSet  `json:"packages,omitempty"`
	Runtimes     []Runtime `json:"runtimes,omitempty"`
}

// PkgSet is the number of packages one manager has installed.
type PkgSet struct {
	Manager string `json:"manager"`
	Count   int    `json:"count"`
}

// Runtime is a language toolchain found in PATH.
type Runtime struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
}

// Live is what changes from second to second; the dashboard re-reads it.
type Live struct {
	Uptime    int64
	Boot      int64 // unix seconds
	Load      []float64
	Memory    Memory
	Busy, CPU uint64 // summed CPU times since boot: busy and total
	Batteries []Battery
	Root      *Mount // usage of /
	Supported bool
}

// Root is prefixed to absolute paths when reading system files, so tests can
// point collection at a fixture tree.
var Root = ""

func sys(p string) string { return Root + p }

// read returns the trimmed content of a file, or "".
func read(p string) string {
	b, err := os.ReadFile(sys(p))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func glob(pattern string) []string {
	m, _ := filepath.Glob(sys(pattern))
	for i := range m {
		m[i] = strings.TrimPrefix(m[i], Root)
	}
	return m
}

// Fast collects everything that only needs files. p may be nil.
func Fast(p *platform.Info) *Info {
	i := &Info{}
	i.Host.OS, i.Host.Arch = runtime.GOOS, runtime.GOARCH
	i.Host.Hostname, _ = os.Hostname()
	i.Host.User = firstEnv("USER", "USERNAME", "LOGNAME")
	i.Host.Locale = firstEnv("LC_ALL", "LC_MESSAGES", "LANG")
	i.Host.Timezone = timezone()
	i.Hardware.CPU.Threads = runtime.NumCPU()
	i.Hardware.Network = interfaces()
	if p != nil {
		i.Host.Distro, i.Host.Version, i.Host.ID, i.Host.Kernel = p.Name, p.Version, p.ID, p.Kernel
		i.Software.Kernel, i.Software.Init, i.Software.Libc = p.Kernel, p.Init, p.Libc
		i.Software.Environment = p.Env
	}
	i.Software.Shell = shellName()
	i.Software.Editor = firstEnv("VISUAL", "EDITOR")
	session(&i.Software)
	fast(i)
	i.Software.Terminal = terminal()
	return i
}

// Collect is Fast followed by Probe.
func Collect(ctx context.Context, p *platform.Info) *Info {
	i := Fast(p)
	i.Merge(Probe(ctx, i, All))
	return i
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

func shellName() string {
	s := filepath.Base(os.Getenv("SHELL"))
	if s == "." || s == "/" {
		return ""
	}
	return s
}

func timezone() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return strings.TrimPrefix(tz, ":")
	}
	if l, err := os.Readlink(sys("/etc/localtime")); err == nil {
		if _, z, ok := strings.Cut(l, "zoneinfo/"); ok {
			return z
		}
	}
	if z := read("/etc/timezone"); z != "" {
		return z
	}
	name, _ := time.Now().Zone()
	return name
}
