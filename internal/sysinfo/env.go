package sysinfo

import (
	"net"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// interfaces lists the network interfaces except loopback.
func interfaces() []Iface {
	list, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []Iface
	for _, n := range list {
		if n.Flags&net.FlagLoopback != 0 {
			continue
		}
		f := Iface{Name: n.Name, MAC: n.HardwareAddr.String(), Up: n.Flags&net.FlagUp != 0}
		if runtime.GOOS == "linux" {
			_, err := os.Stat(sys("/sys/class/net/" + n.Name + "/device"))
			f.Virtual = err != nil
		}
		if addrs, err := n.Addrs(); err == nil {
			for _, a := range addrs {
				ip, _, err := net.ParseCIDR(a.String())
				if err != nil {
					continue
				}
				if ip.To4() != nil {
					f.IPv4 = append(f.IPv4, ip.String())
				} else if !ip.IsLinkLocalUnicast() {
					f.IPv6 = append(f.IPv6, ip.String())
				}
			}
		}
		if s, err := strconv.Atoi(read("/sys/class/net/" + n.Name + "/speed")); err == nil && s > 0 {
			f.Speed = s
		}
		out = append(out, f)
	}
	// Hardware with an address first, then by name.
	sort.SliceStable(out, func(a, b int) bool {
		ha, hb := len(out[a].IPv4)+len(out[a].IPv6) > 0, len(out[b].IPv4)+len(out[b].IPv6) > 0
		if ha != hb {
			return ha
		}
		if out[a].Virtual != out[b].Virtual {
			return !out[a].Virtual
		}
		return out[a].Name < out[b].Name
	})
	return out
}

// session fills the graphical session from the environment.
func session(s *Software) {
	s.Session = strings.ToLower(os.Getenv("XDG_SESSION_TYPE"))
	switch {
	case s.Session != "" && s.Session != "unspecified":
	case os.Getenv("WAYLAND_DISPLAY") != "":
		s.Session = "wayland"
	case os.Getenv("DISPLAY") != "":
		s.Session = "x11"
	case os.Getenv("SSH_CONNECTION") != "":
		s.Session = "ssh"
	case runtime.GOOS != "windows" && runtime.GOOS != "darwin":
		s.Session = "tty"
	}
	s.Desktop = strings.ReplaceAll(firstEnv("XDG_CURRENT_DESKTOP", "DESKTOP_SESSION", "XDG_SESSION_DESKTOP"), ":", ", ")
	for _, w := range [][2]string{
		{"HYPRLAND_INSTANCE_SIGNATURE", "Hyprland"}, {"SWAYSOCK", "sway"}, {"NIRI_SOCKET", "niri"}, {"I3SOCK", "i3"},
		{"WAYFIRE_CONFIG_FILE", "Wayfire"}, {"RIVER_INIT", "river"}, {"KDE_FULL_SESSION", "KWin"}, {"GNOME_SETUP_DISPLAY", "Mutter"},
	} {
		if os.Getenv(w[0]) != "" {
			s.WM = w[1]
			break
		}
	}
	if s.Desktop == "" {
		s.Desktop = s.WM
	}
	if strings.EqualFold(s.Desktop, s.WM) {
		s.WM = ""
	}
}

// terminals maps environment variables that terminal emulators set.
var terminals = [][2]string{
	{"KITTY_WINDOW_ID", "kitty"}, {"ALACRITTY_WINDOW_ID", "Alacritty"}, {"ALACRITTY_SOCKET", "Alacritty"}, {"WEZTERM_PANE", "WezTerm"},
	{"GHOSTTY_RESOURCES_DIR", "Ghostty"}, {"KONSOLE_VERSION", "Konsole"}, {"FOOT_PID", "foot"}, {"TILIX_ID", "Tilix"},
	{"TERMINATOR_UUID", "Terminator"}, {"WT_SESSION", "Windows Terminal"}, {"TERMUX_VERSION", "Termux"}, {"VTE_VERSION", "VTE terminal"},
}

// notTerminals are processes between the terminal and szmelc.
var notTerminals = map[string]bool{"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true, "tcsh": true,
	"csh": true, "nu": true, "elvish": true, "xonsh": true, "pwsh": true, "go": true, "szmelc": true, "sudo": true, "doas": true,
	"su": true, "env": true, "make": true, "watch": true, "script": true, "login": true, "systemd": true, "init": true}

// terminal names the terminal emulator.
func terminal() string {
	if t := os.Getenv("TERM_PROGRAM"); t != "" {
		if v := os.Getenv("TERM_PROGRAM_VERSION"); v != "" {
			t += " " + v
		}
		return t
	}
	for _, t := range terminals {
		if os.Getenv(t[0]) != "" {
			return t[1]
		}
	}
	mux := ""
	if os.Getenv("TMUX") != "" {
		mux = "tmux"
	} else if os.Getenv("STY") != "" {
		mux = "screen"
	}
	for _, n := range parents() {
		// Some programs name their process after their version.
		if notTerminals[n] || strings.HasPrefix(n, "tmux") || n == "screen" || n == "" || n[0] >= '0' && n[0] <= '9' {
			continue
		}
		if n == "sshd" || strings.HasPrefix(n, "sshd-") {
			return join("ssh", mux)
		}
		return join(n, mux)
	}
	if mux != "" {
		return mux
	}
	return os.Getenv("TERM")
}

func join(a, b string) string {
	if b == "" {
		return a
	}
	return a + " (" + b + ")"
}
