package sysinfo

import (
	"bufio"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// parseMeminfo reads /proc/meminfo: used memory is total minus available.
func parseMeminfo(s string) Memory {
	kv := map[string]uint64{}
	for _, l := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		f := strings.Fields(v)
		if len(f) == 0 {
			continue
		}
		n, _ := strconv.ParseUint(f[0], 10, 64)
		if len(f) > 1 && f[1] == "kB" {
			n *= 1024
		}
		kv[k] = n
	}
	m := Memory{Total: kv["MemTotal"], SwapTotal: kv["SwapTotal"]}
	avail, ok := kv["MemAvailable"]
	if !ok {
		avail = kv["MemFree"] + kv["Buffers"] + kv["Cached"]
	}
	if m.Total >= avail {
		m.Used = m.Total - avail
	}
	if m.SwapTotal >= kv["SwapFree"] {
		m.SwapUsed = m.SwapTotal - kv["SwapFree"]
	}
	return m
}

// cpuInfo is what /proc/cpuinfo tells.
type cpuInfo struct {
	CPU
	Microcode  string
	Hypervisor bool
}

// parseCPUInfo reads /proc/cpuinfo: threads are processor entries, cores the
// distinct (physical id, core id) pairs.
func parseCPUInfo(s string) cpuInfo {
	var c cpuInfo
	cores := map[string]bool{}
	var mhz float64
	nmhz := 0
	phys, core := "", ""
	for _, l := range strings.Split(s+"\n", "\n") {
		k, v, ok := strings.Cut(l, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok {
			if phys != "" || core != "" {
				cores[phys+"/"+core] = true
			}
			phys, core = "", ""
			continue
		}
		switch k {
		case "processor":
			c.Threads++
		case "model name", "Model", "cpu model":
			if c.Model == "" {
				c.Model = v
			}
		case "vendor_id", "CPU implementer":
			if c.Vendor == "" {
				c.Vendor = v
			}
		case "physical id":
			phys = v
		case "core id":
			core = v
		case "cpu MHz":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				mhz += f
				nmhz++
			}
		case "cache size":
			if c.Cache == "" {
				c.Cache = v
			}
		case "microcode":
			if c.Microcode == "" {
				c.Microcode = v
			}
		case "flags", "Features":
			if !c.Hypervisor {
				c.Hypervisor = strings.Contains(" "+v+" ", " hypervisor ")
			}
		}
	}
	c.Cores = len(cores)
	if nmhz > 0 {
		c.CurMHz = mhz / float64(nmhz)
	}
	c.Model = strings.Join(strings.Fields(c.Model), " ")
	return c
}

// parseLoadavg reads the first three numbers of /proc/loadavg.
func parseLoadavg(s string) []float64 {
	f := strings.Fields(s)
	var out []float64
	for i := 0; i < 3 && i < len(f); i++ {
		v, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			return nil
		}
		out = append(out, v)
	}
	return out
}

// parseUptime reads the seconds in /proc/uptime.
func parseUptime(s string) int64 {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return int64(v)
}

// parseStat reads the boot time and the summed CPU times of /proc/stat.
func parseStat(s string) (btime int64, busy, total uint64) {
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "btime":
			btime, _ = strconv.ParseInt(f[1], 10, 64)
		case "cpu":
			for i, v := range f[1:] {
				n, _ := strconv.ParseUint(v, 10, 64)
				if i >= 8 { // guest times are already in user and nice
					break
				}
				total += n
				if i != 3 && i != 4 { // idle, iowait
					busy += n
				}
			}
		}
	}
	return
}

// pseudoFS are file systems without disk space of their own; netFS can hang
// a statfs when the server is gone.
var pseudoFS = map[string]bool{
	"proc": true, "sysfs": true, "devtmpfs": true, "devpts": true, "tmpfs": true, "securityfs": true, "cgroup": true,
	"cgroup2": true, "pstore": true, "efivarfs": true, "bpf": true, "debugfs": true, "tracefs": true, "configfs": true,
	"fusectl": true, "mqueue": true, "hugetlbfs": true, "autofs": true, "binfmt_misc": true, "ramfs": true, "rpc_pipefs": true,
	"nsfs": true, "overlay": true, "squashfs": true, "fuse.portal": true, "fuse.gvfsd-fuse": true, "selinuxfs": true,
}

var netFS = map[string]bool{"nfs": true, "nfs4": true, "cifs": true, "smb3": true, "smbfs": true, "fuse.sshfs": true, "sshfs": true,
	"9p": true, "afs": true, "ceph": true, "glusterfs": true, "fuse.rclone": true, "davfs": true}

// parseMounts reads /proc/self/mounts and keeps real devices, one mount per
// device (btrfs subvolumes mount the same device many times).
func parseMounts(s string) []Mount {
	var out []Mount
	at := map[string]int{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 {
			continue
		}
		dev, path, fs := unescape(f[0]), unescape(f[1]), f[2]
		if pseudoFS[fs] || netFS[fs] || !strings.HasPrefix(dev, "/") || strings.HasPrefix(dev, "/dev/loop") {
			continue
		}
		if j, ok := at[dev]; ok {
			if len(path) < len(out[j].Path) {
				out[j].Path = path
			}
			continue
		}
		at[dev] = len(out)
		out = append(out, Mount{Device: dev, Path: path, FS: fs})
	}
	return out
}

// unescape turns the octal escapes of /proc/mounts (\040 for space) back.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

var chassis = []string{"", "Other", "Unknown", "Desktop", "Low profile desktop", "Pizza box", "Mini tower", "Tower", "Portable",
	"Laptop", "Notebook", "Handheld", "Docking station", "All in one", "Sub notebook", "Space-saving", "Lunch box",
	"Main server chassis", "Expansion chassis", "Sub chassis", "Bus expansion chassis", "Peripheral chassis", "RAID chassis",
	"Rack mount chassis", "Sealed-case PC", "Multi-system chassis", "Compact PCI", "Advanced TCA", "Blade", "Blade enclosure",
	"Tablet", "Convertible", "Detachable", "IoT gateway", "Embedded PC", "Mini PC", "Stick PC"}

// chassisName maps the SMBIOS chassis type number to words.
func chassisName(code string) string {
	n, err := strconv.Atoi(strings.TrimSpace(code))
	if err != nil || n <= 0 || n >= len(chassis) {
		return ""
	}
	return chassis[n]
}

// secureBoot reads an efivar: four attribute bytes, then the value.
func secureBoot(b []byte) string {
	if len(b) < 5 {
		return ""
	}
	if b[4] == 1 {
		return "on"
	}
	return "off"
}

// placeholders are DMI strings vendors leave unfilled.
var placeholders = []string{"to be filled", "default string", "not applicable", "not specified", "system product name",
	"system manufacturer", "system version", "o.e.m.", "none", "n/a", "0123456789", "invalid", "type1productconfigid"}

// cleanDMI drops placeholder values.
func cleanDMI(s string) string {
	s = strings.TrimSpace(s)
	l := strings.ToLower(s)
	for _, p := range placeholders {
		if strings.Contains(l, p) {
			return ""
		}
	}
	return s
}

// lspciDevice is one line of `lspci -mm`.
type lspciDevice struct{ Slot, Class, Vendor, Device string }

var lspciField = regexp.MustCompile(`"([^"]*)"|(\S+)`)

// parseLspci reads `lspci -mm` output: slot "class" "vendor" "device" ...
func parseLspci(s string) map[string]lspciDevice {
	out := map[string]lspciDevice{}
	for _, l := range strings.Split(s, "\n") {
		m := lspciField.FindAllStringSubmatch(l, -1)
		if len(m) < 4 {
			continue
		}
		f := make([]string, len(m))
		for i, g := range m {
			f[i] = g[1] + g[2]
		}
		d := lspciDevice{Slot: f[0], Class: f[1], Vendor: f[2], Device: f[3]}
		out[strings.TrimPrefix(d.Slot, "0000:")] = d
	}
	return out
}

var pciVendors = map[string]string{"0x10de": "NVIDIA", "0x1002": "AMD", "0x1022": "AMD", "0x8086": "Intel", "0x1af4": "Virtio",
	"0x15ad": "VMware", "0x1234": "QEMU", "0x80ee": "VirtualBox", "0x1414": "Microsoft", "0x5143": "Qualcomm", "0x14e4": "Broadcom",
	"0x1a03": "ASPEED", "0x102b": "Matrox"}

var versionRe = regexp.MustCompile(`\d+(\.\d+)+[\w.+~-]*|\d+`)

// versionOf finds the first version-looking token in program output,
// preferring one with dots.
func versionOf(s string) string {
	for _, l := range strings.Split(s, "\n") {
		for _, m := range versionRe.FindAllString(l, -1) {
			if strings.Contains(m, ".") {
				return strings.TrimRight(m, ".-")
			}
		}
	}
	return versionRe.FindString(s)
}

// countLines counts non-empty lines, skipping the first skip of them.
func countLines(s string, skip int) int {
	n := 0
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return max(0, n-skip)
}

// sensorRank puts the CPU first, then GPUs, then the rest.
func sensorRank(chip string) int {
	switch chip {
	case "k10temp", "zenpower", "coretemp", "cpu_thermal", "acpitz", "cpu":
		return 0
	case "amdgpu", "nvidia", "nouveau", "radeon", "i915", "xe":
		return 1
	}
	return 2
}

// rankSensors orders readings by sensorRank, keeping the order within.
func rankSensors(s []Sensor) []Sensor {
	slices.SortStableFunc(s, func(a, b Sensor) int {
		return sensorRank(strings.Split(a.Chip, "#")[0]) - sensorRank(strings.Split(b.Chip, "#")[0])
	})
	return s
}
