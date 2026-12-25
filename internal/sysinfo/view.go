package sysinfo

import (
	"fmt"
	"strings"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// Row is one line of a group: a key and a plain value, and a meter when Bar
// is set (Frac 0..1).
type Row struct {
	Key, Value string
	Frac       float64
	Bar        bool
}

// Group is a titled block of rows, shown as a box in the TUI and a table in
// the CLI.
type Group struct {
	Title string
	Rows  []Row
}

// Sections are the names Groups knows, in display order.
var Sections = []string{"hardware", "firmware", "software"}

func kv(k, v string) Row { return Row{Key: k, Value: strings.TrimSpace(v)} }

func meter(k, v string, frac float64) Row { return Row{Key: k, Value: v, Frac: frac, Bar: true} }

// Uptime formats seconds as "2d 4h 13m".
func Uptime(s int64) string {
	if s <= 0 {
		return ""
	}
	d, h, m := s/86400, s%86400/3600, s%3600/60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh %dm", d, h, m)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

func ghz(mhz float64) string {
	if mhz <= 0 {
		return ""
	}
	return fmt.Sprintf("%.2f GHz", mhz/1000)
}

func frac(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total)
}

func usage(used, total uint64) string {
	if total == 0 {
		return ""
	}
	return fmt.Sprintf("%s / %s  %d%%", ui.Bytes(used), ui.Bytes(total), int(frac(used, total)*100+0.5))
}

// OSName is the distribution with its version, or the OS.
func (i *Info) OSName() string {
	n := i.Host.Distro
	if n == "" {
		n = i.Host.OS
	}
	return strings.TrimSpace(n + " " + i.Host.Version)
}

// RootMount is the file system mounted on /, if known.
func (i *Info) RootMount() *Mount {
	for k := range i.Hardware.Mounts {
		if i.Hardware.Mounts[k].Path == "/" {
			return &i.Hardware.Mounts[k]
		}
	}
	return nil
}

// LoadFrac is the 1 minute load per thread, 0..1.
func (i *Info) LoadFrac() float64 {
	if len(i.Host.Load) == 0 || i.Hardware.CPU.Threads == 0 {
		return 0
	}
	return min(1, i.Host.Load[0]/float64(i.Hardware.CPU.Threads))
}

// CPUName is the model with the thread count.
func (i *Info) CPUName() string {
	c := i.Hardware.CPU
	s := c.Model
	if s == "" {
		s = "CPU"
	}
	if c.Threads > 0 {
		s += fmt.Sprintf(" (%d)", c.Threads)
	}
	if c.MaxMHz > 0 {
		s += " @ " + ghz(c.MaxMHz)
	}
	return s
}

// Label names a GPU as well as it is known.
func (g GPU) Label() string {
	if g.Name != "" {
		if g.Vendor != "" && !strings.Contains(strings.ToLower(g.Name), strings.ToLower(g.Vendor)) {
			return g.Vendor + " " + g.Name
		}
		return g.Name
	}
	v := g.Vendor
	if v == "" {
		v = "GPU " + g.VendorID
	}
	return strings.TrimSpace(v + " " + g.DeviceID)
}

// PackageLine lists the package counts: "1234 (pacman), 12 (flatpak)".
func (i *Info) PackageLine() string {
	var p []string
	for _, s := range i.Software.Packages {
		p = append(p, fmt.Sprintf("%d (%s)", s.Count, s.Manager))
	}
	return strings.Join(p, ", ")
}

// ShellLine is the shell with its version.
func (i *Info) ShellLine() string {
	return strings.TrimSpace(i.Software.Shell + " " + i.Software.ShellVersion)
}

// DesktopLine is the desktop and window manager.
func (i *Info) DesktopLine() string {
	s := i.Software
	d := s.Desktop
	if s.WM != "" {
		d = strings.TrimSpace(d + " (" + s.WM + ")")
	}
	if d == "" {
		return s.Session
	}
	if s.Session != "" {
		d += ", " + s.Session
	}
	return d
}

// Summary is the fetch-style block next to the logo.
func (i *Info) Summary() []Row {
	rows := []Row{kv("OS", i.OSName()+" "+i.Host.Arch), kv("Host", i.hostModel()), kv("Kernel", i.Host.Kernel),
		kv("Uptime", Uptime(i.Host.Uptime)), kv("Packages", i.PackageLine()), kv("Shell", i.ShellLine()),
		kv("DE/WM", i.DesktopLine()), kv("Terminal", i.Software.Terminal), kv("CPU", i.CPUName())}
	for _, g := range i.Hardware.GPUs {
		rows = append(rows, kv("GPU", g.Label()))
	}
	m := i.Hardware.Memory
	rows = append(rows, kv("Memory", usage(m.Used, m.Total)))
	if r := i.RootMount(); r != nil {
		rows = append(rows, kv("Disk (/)", usage(r.Used, r.Size)+"  "+r.FS))
	}
	if l := i.localIP(); l != "" {
		rows = append(rows, kv("Local IP", l))
	}
	return rows
}

func (i *Info) hostModel() string {
	f := i.Firmware
	return strings.TrimSpace(f.Product + " " + f.Version)
}

func (i *Info) localIP() string {
	for _, n := range i.Hardware.Network {
		if n.Up && len(n.IPv4) > 0 {
			return n.IPv4[0] + " (" + n.Name + ")"
		}
	}
	return ""
}

// Groups are the blocks of one section: hardware, firmware or software.
func (i *Info) Groups(section string) []Group {
	var g []Group
	switch section {
	case "hardware":
		g = i.hardware()
	case "firmware":
		g = i.firmware()
	case "software":
		g = i.software()
	}
	if i.Missing != "" {
		g = append(g, Group{"Unknown", []Row{kv("Note", "details are "+i.Missing)}})
	}
	var out []Group
	for _, x := range g {
		var rows []Row
		for _, r := range x.Rows {
			if r.Value != "" {
				rows = append(rows, r)
			}
		}
		if len(rows) > 0 {
			out = append(out, Group{x.Title, rows})
		}
	}
	return out
}

func (i *Info) hardware() []Group {
	h := i.Hardware
	c := h.CPU
	cores := ""
	if c.Cores > 0 {
		cores = fmt.Sprintf("%d cores, %d threads", c.Cores, c.Threads)
	} else if c.Threads > 0 {
		cores = fmt.Sprintf("%d threads", c.Threads)
	}
	load := ""
	if len(i.Host.Load) == 3 {
		load = fmt.Sprintf("%.2f %.2f %.2f", i.Host.Load[0], i.Host.Load[1], i.Host.Load[2])
	}
	freq := ghz(c.CurMHz)
	if c.MaxMHz > 0 {
		freq = strings.TrimSpace(freq + " (max " + ghz(c.MaxMHz) + ")")
	}
	out := []Group{
		{"CPU", []Row{kv("Model", c.Model), kv("Vendor", c.Vendor), kv("Cores", cores), kv("Clock", freq), kv("Cache", c.Cache),
			kv("Load", load), meter("Load %", fmt.Sprintf("%d%%", int(i.LoadFrac()*100+0.5)), i.LoadFrac())}},
		{"Memory", []Row{meter("RAM", usage(h.Memory.Used, h.Memory.Total), frac(h.Memory.Used, h.Memory.Total)),
			meter("Swap", usage(h.Memory.SwapUsed, h.Memory.SwapTotal), frac(h.Memory.SwapUsed, h.Memory.SwapTotal))}},
	}
	var gpu []Row
	for _, x := range h.GPUs {
		v := x.Label()
		if x.Driver != "" {
			v += "  [" + x.Driver + "]"
		}
		if x.VRAM > 0 {
			v += "  " + ui.Bytes(x.VRAM)
		}
		gpu = append(gpu, kv(x.Slot, v))
	}
	for _, d := range h.Displays {
		gpu = append(gpu, kv(d.Connector, d.Mode))
	}
	out = append(out, Group{"Graphics", gpu})
	var disks []Row
	for _, m := range h.Mounts {
		disks = append(disks, meter(m.Path, usage(m.Used, m.Size)+"  "+m.FS, frac(m.Used, m.Size)))
	}
	out = append(out, Group{"File systems", disks})
	var drives []Row
	for _, d := range h.Drives {
		drives = append(drives, kv(d.Name, strings.TrimSpace(ui.Bytes(d.Size)+"  "+d.Kind+"  "+d.Model)))
	}
	out = append(out, Group{"Drives", drives})
	var net []Row
	var virt []string
	for _, n := range h.Network {
		if n.Virtual {
			virt = append(virt, n.Name)
			continue
		}
		state := "down"
		if n.Up {
			state = "up"
		}
		if n.Speed > 0 {
			state += fmt.Sprintf(" %d Mb/s", n.Speed)
		}
		addr := strings.Join(append(append([]string{}, n.IPv4...), n.IPv6...), " ")
		net = append(net, kv(n.Name, strings.TrimSpace(state+"  "+addr)))
		if n.MAC != "" && n.Up {
			net = append(net, kv("", n.MAC))
		}
	}
	if len(virt) > 0 {
		net = append(net, kv("virtual", fmt.Sprintf("%d: %s", len(virt), strings.Join(virt, ", "))))
	}
	out = append(out, Group{"Network", net})
	var bat []Row
	for _, b := range h.Batteries {
		v := fmt.Sprintf("%d%%  %s", b.Capacity, b.Status)
		if b.Health > 0 {
			v += fmt.Sprintf("  health %d%%", b.Health)
		}
		bat = append(bat, meter(b.Name, v, float64(b.Capacity)/100))
	}
	out = append(out, Group{"Battery", bat})
	var sen []Row
	for _, s := range h.Sensors {
		k := s.Chip
		if s.Label != "" {
			k += " " + s.Label
		}
		sen = append(sen, meter(k, fmt.Sprintf("%.0f °C", s.Celsius), s.Celsius/100))
	}
	out = append(out, Group{"Sensors", sen})
	return out
}

func (i *Info) firmware() []Group {
	f := i.Firmware
	virt := ""
	if f.Hypervisor {
		virt = "virtual machine"
	}
	return []Group{
		{"System", []Row{kv("Vendor", f.Vendor), kv("Product", f.Product), kv("Version", f.Version), kv("Chassis", f.Chassis), kv("Runs as", virt)}},
		{"Board", []Row{kv("Vendor", f.BoardVendor), kv("Name", f.BoardName)}},
		{"BIOS / UEFI", []Row{kv("Vendor", f.BIOSVendor), kv("Version", f.BIOSVersion), kv("Date", f.BIOSDate), kv("Boot mode", f.BootMode)}},
		{"Security", []Row{kv("Secure Boot", f.SecureBoot), kv("TPM", f.TPM), kv("Microcode", f.Microcode)}},
		{"Kernel command line", []Row{kv("cmdline", f.Cmdline)}},
	}
}

func (i *Info) software() []Group {
	h, s := i.Host, i.Software
	boot := ""
	if h.Boot != nil {
		boot = h.Boot.Format("2006-01-02 15:04")
	}
	users := ""
	if h.Users > 0 {
		users = fmt.Sprint(h.Users)
	}
	out := []Group{
		{"System", []Row{kv("OS", i.OSName()), kv("ID", h.ID), kv("Kernel", s.Kernel), kv("Arch", h.Arch), kv("Hostname", h.Hostname),
			kv("Uptime", Uptime(h.Uptime)), kv("Booted", boot), kv("Users", users), kv("Init", s.Init), kv("Libc", s.Libc),
			kv("Locale", h.Locale), kv("Timezone", h.Timezone), kv("Environment", strings.Join(s.Environment, ", "))}},
		{"Session", []Row{kv("User", h.User), kv("Session", s.Session), kv("Desktop", s.Desktop), kv("WM", s.WM),
			kv("Terminal", s.Terminal), kv("Shell", i.ShellLine()), kv("Editor", s.Editor)}},
	}
	var pk []Row
	total := 0
	for _, p := range s.Packages {
		total += p.Count
	}
	for _, p := range s.Packages {
		pk = append(pk, meter(p.Manager, fmt.Sprint(p.Count), frac(uint64(p.Count), uint64(total))))
	}
	out = append(out, Group{"Packages", pk})
	var rt []Row
	for _, r := range s.Runtimes {
		rt = append(rt, kv(r.Name, strings.TrimSpace(r.Version+"  "+r.Path)))
	}
	out = append(out, Group{"Runtimes", rt})
	return out
}
