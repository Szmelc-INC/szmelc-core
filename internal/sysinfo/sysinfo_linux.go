package sysinfo

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func fast(i *Info) {
	h, hw, fw := &i.Host, &i.Hardware, &i.Firmware
	if a := read("/proc/sys/kernel/arch"); a != "" {
		h.Arch = a
	}
	if h.Kernel == "" {
		h.Kernel = read("/proc/sys/kernel/osrelease")
		i.Software.Kernel = h.Kernel
	}
	l := ReadLive()
	h.Uptime, h.Load = l.Uptime, l.Load
	if l.Boot > 0 {
		t := time.Unix(l.Boot, 0)
		h.Boot = &t
	}
	h.Users = len(glob("/run/user/[0-9]*"))
	hw.Memory = l.Memory

	c := parseCPUInfo(read("/proc/cpuinfo"))
	if c.Threads == 0 {
		c.Threads = hw.CPU.Threads
	}
	hw.CPU = c.CPU
	if khz, err := strconv.ParseFloat(read("/sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq"), 64); err == nil {
		hw.CPU.MaxMHz = khz / 1000
	}
	if hw.CPU.Model == "" {
		hw.CPU.Model = strings.Trim(read("/sys/firmware/devicetree/base/model"), "\x00")
	}
	fw.Microcode, fw.Hypervisor = c.Microcode, c.Hypervisor

	hw.GPUs = gpus()
	hw.Mounts = mounts()
	hw.Drives = drives()
	hw.Batteries = batteries()
	hw.Displays = displays()
	hw.Sensors = sensors()
	firmware(fw)
}

// ReadLive reads the fast-changing values.
func ReadLive() Live {
	l := Live{Supported: true}
	l.Uptime = parseUptime(read("/proc/uptime"))
	l.Load = parseLoadavg(read("/proc/loadavg"))
	l.Memory = parseMeminfo(read("/proc/meminfo"))
	l.Boot, l.Busy, l.CPU = parseStat(read("/proc/stat"))
	l.Batteries = batteries()
	if m := statfs(Mount{Device: "/", Path: "/"}); m.Size > 0 {
		l.Root = &m
	}
	return l
}

func statfs(m Mount) Mount {
	var st unix.Statfs_t
	if unix.Statfs(sys(m.Path), &st) != nil {
		return m
	}
	bs := uint64(st.Bsize)
	m.Size, m.Free = st.Blocks*bs, st.Bavail*bs
	if st.Blocks >= st.Bfree {
		m.Used = (st.Blocks - st.Bfree) * bs
	}
	return m
}

func mounts() []Mount {
	var out []Mount
	for _, m := range parseMounts(read("/proc/self/mounts")) {
		if m = statfs(m); m.Size > 0 {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Path < out[b].Path })
	return out
}

var cardRe = regexp.MustCompile(`^card[0-9]+$`)

func gpus() []GPU {
	var out []GPU
	for _, d := range glob("/sys/class/drm/card*") {
		if !cardRe.MatchString(filepath.Base(d)) {
			continue
		}
		dev := d + "/device"
		g := GPU{VendorID: read(dev + "/vendor"), DeviceID: read(dev + "/device")}
		if g.VendorID == "" {
			continue
		}
		g.Vendor = pciVendors[g.VendorID]
		for _, l := range strings.Split(read(dev+"/uevent"), "\n") {
			k, v, _ := strings.Cut(l, "=")
			switch k {
			case "DRIVER":
				g.Driver = v
			case "PCI_SLOT_NAME":
				g.Slot = strings.TrimPrefix(v, "0000:")
			}
		}
		if n, err := strconv.ParseUint(read(dev+"/mem_info_vram_total"), 10, 64); err == nil {
			g.VRAM = n
		}
		out = append(out, g)
	}
	return out
}

func drives() []Drive {
	var out []Drive
	for _, d := range glob("/sys/block/*") {
		name := filepath.Base(d)
		for _, skip := range []string{"loop", "ram", "zram", "dm-", "md", "sr", "fd", "nbd"} {
			if strings.HasPrefix(name, skip) {
				name = ""
			}
		}
		sectors, _ := strconv.ParseUint(read(d+"/size"), 10, 64)
		if name == "" || sectors == 0 {
			continue
		}
		v := Drive{Name: name, Size: sectors * 512, Model: strings.Join(strings.Fields(read(d+"/device/model")), " ")}
		switch {
		case read(d+"/removable") == "1":
			v.Kind = "removable"
		case strings.HasPrefix(name, "nvme"):
			v.Kind = "NVMe"
		case strings.HasPrefix(name, "mmcblk"):
			v.Kind = "eMMC/SD"
		case read(d+"/queue/rotational") == "1":
			v.Kind = "HDD"
		default:
			v.Kind = "SSD"
		}
		out = append(out, v)
	}
	return out
}

func batteries() []Battery {
	var out []Battery
	for _, d := range glob("/sys/class/power_supply/*") {
		if read(d+"/type") != "Battery" || read(d+"/scope") == "Device" {
			continue
		}
		b := Battery{Name: filepath.Base(d), Model: read(d + "/model_name"), Status: read(d + "/status")}
		b.Capacity, _ = strconv.Atoi(read(d + "/capacity"))
		full, _ := strconv.ParseFloat(firstOf(read(d+"/energy_full"), read(d+"/charge_full")), 64)
		design, _ := strconv.ParseFloat(firstOf(read(d+"/energy_full_design"), read(d+"/charge_full_design")), 64)
		if design > 0 && full > 0 {
			b.Health = int(full/design*100 + 0.5)
		}
		out = append(out, b)
	}
	return out
}

func firstOf(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func displays() []Display {
	var out []Display
	for _, d := range glob("/sys/class/drm/card*-*") {
		if read(d+"/status") != "connected" {
			continue
		}
		name := filepath.Base(d)
		if _, c, ok := strings.Cut(name, "-"); ok {
			name = c
		}
		mode, _, _ := strings.Cut(read(d+"/modes"), "\n")
		out = append(out, Display{Connector: name, Mode: mode})
	}
	return out
}

func sensors() []Sensor {
	var out []Sensor
	seen := map[string]int{}
	for _, d := range glob("/sys/class/hwmon/hwmon*") {
		chip := read(d + "/name")
		// Two drives of a kind: nvme, nvme#2.
		if seen[chip]++; seen[chip] > 1 {
			chip += "#" + strconv.Itoa(seen[chip])
		}
		inputs := glob(d + "/temp*_input")
		sort.Strings(inputs)
		for n, in := range inputs {
			if n >= 3 {
				break
			}
			v, err := strconv.ParseFloat(read(in), 64)
			if err != nil || v <= 0 {
				continue
			}
			label := read(strings.TrimSuffix(in, "_input") + "_label")
			out = append(out, Sensor{Chip: chip, Label: label, Celsius: v / 1000})
		}
	}
	return rankSensors(out)
}

func firmware(fw *Firmware) {
	dmi := func(f string) string { return cleanDMI(read("/sys/class/dmi/id/" + f)) }
	fw.Vendor, fw.Product, fw.Version = dmi("sys_vendor"), dmi("product_name"), dmi("product_version")
	fw.BoardVendor, fw.BoardName = dmi("board_vendor"), dmi("board_name")
	fw.BIOSVendor, fw.BIOSVersion, fw.BIOSDate = dmi("bios_vendor"), dmi("bios_version"), dmi("bios_date")
	fw.Chassis = chassisName(read("/sys/class/dmi/id/chassis_type"))
	if _, err := os.Stat(sys("/sys/firmware/efi")); err == nil {
		fw.BootMode = "UEFI"
		if b := read("/sys/firmware/efi/fw_platform_size"); b != "" {
			fw.BootMode += " " + b + "-bit"
		}
		for _, f := range glob("/sys/firmware/efi/efivars/SecureBoot-*") {
			if b, err := os.ReadFile(sys(f)); err == nil {
				fw.SecureBoot = secureBoot(b)
			}
		}
		for _, f := range glob("/sys/firmware/efi/efivars/SetupMode-*") {
			if b, err := os.ReadFile(sys(f)); err == nil && secureBoot(b) == "on" {
				fw.SecureBoot = "setup mode"
			}
		}
	} else if _, err := os.Stat(sys("/sys/firmware")); err == nil {
		fw.BootMode = "legacy BIOS"
	}
	if t := glob("/sys/class/tpm/tpm*"); len(t) > 0 {
		fw.TPM = "present"
		if v := read(t[0] + "/tpm_version_major"); v != "" {
			fw.TPM = v + ".0"
		}
	}
	fw.Cmdline = read("/proc/cmdline")
}

// parents lists the names of the ancestor processes, nearest first.
func parents() []string {
	var out []string
	pid := os.Getppid()
	for n := 0; pid > 1 && n < 12; n++ {
		st := read("/proc/" + strconv.Itoa(pid) + "/stat")
		// pid (comm) state ppid ...: comm may hold spaces and parens.
		a, b := strings.IndexByte(st, '('), strings.LastIndexByte(st, ')')
		if a < 0 || b < a {
			break
		}
		out = append(out, st[a+1:b])
		f := strings.Fields(st[b+1:])
		if len(f) < 2 {
			break
		}
		pid, _ = strconv.Atoi(f[1])
	}
	return out
}
