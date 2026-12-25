package sysinfo

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

// OS is who the system says it is: enough for its logo and colours.
type OS struct {
	ID    string   // os-release ID, "windows" or "macos"
	Like  []string // os-release ID_LIKE
	Name  string   // NAME, e.g. "Arch Linux"
	Color string   // official colour as #rrggbb, "" when unknown
}

// osOf is the OS of an os-release file's fields.
func osOf(m map[string]string) OS {
	o := OS{ID: strings.ToLower(m["ID"]), Like: strings.Fields(strings.ToLower(m["ID_LIKE"])), Name: m["NAME"]}
	// A 24-bit ANSI_COLOR is the brand colour; a 16-colour code is only a
	// hint, so the known colour of the system goes first.
	c, exact := ansiHex(m["ANSI_COLOR"])
	if l, ok := lookup(o.ID, o.Like); ok && !exact {
		c = l.color
	}
	o.Color = c
	return o
}

// Identify reads the system's identity; it is cheap (one small file).
func Identify() OS {
	switch runtime.GOOS {
	case "windows":
		return OS{ID: "windows", Name: "Windows", Color: osLogos["windows"].color}
	case "darwin":
		return OS{ID: "macos", Name: "macOS", Color: osLogos["macos"].color}
	}
	for _, p := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		if f, err := os.Open(p); err == nil {
			defer f.Close()
			return osOf(platform.ParseOSRelease(f))
		}
	}
	return OS{ID: "linux", Name: "Linux", Color: osLogos["linux"].color}
}

// ansi16 are the usual colours of the 16 ANSI foreground codes.
var ansi16 = map[int]string{
	30: "#4d4d4d", 31: "#cd3131", 32: "#0dbc79", 33: "#e5e510", 34: "#2472c8", 35: "#bc3fbc", 36: "#11a8cd", 37: "#e5e5e5",
	90: "#666666", 91: "#f14c4c", 92: "#23d18b", 93: "#f5f543", 94: "#3b8eea", 95: "#d670d6", 96: "#29b8db", 97: "#ffffff",
}

// ansiHex turns an os-release ANSI_COLOR (SGR parameters such as
// "38;2;23;147;209" or "0;34") into #rrggbb, or ""; exact tells a 24-bit
// colour from one of the 16 ANSI colours.
func ansiHex(s string) (hex string, exact bool) {
	f := strings.Split(strings.TrimSpace(s), ";")
	n := make([]int, len(f))
	for i, x := range f {
		v, err := strconv.Atoi(x)
		if err != nil {
			return "", false
		}
		n[i] = v
	}
	for i := 0; i+4 < len(n); i++ {
		if n[i] == 38 && n[i+1] == 2 && n[i+2] < 256 && n[i+3] < 256 && n[i+4] < 256 {
			return fmt.Sprintf("#%02x%02x%02x", n[i+2], n[i+3], n[i+4]), true
		}
	}
	for i := len(n) - 1; i >= 0; i-- {
		if c, ok := ansi16[n[i]]; ok {
			if n[0] == 1 && n[i] < 90 { // bold = the bright variant
				c = ansi16[n[i]+60]
			}
			return c, false
		}
	}
	return "", false
}

type osLogo struct {
	color string
	art   []string
}

// lookup finds the logo of an ID, its base before a dash
// (opensuse-tumbleweed) or one of the IDs it is like.
func lookup(id string, like []string) (osLogo, bool) {
	base, _, _ := strings.Cut(id, "-")
	for _, k := range append([]string{id, base}, like...) {
		if l, ok := osLogos[k]; ok {
			return l, true
		}
	}
	return osLogo{}, false
}

// KnownOS lists every system with a built-in logo, sorted by ID, for previews.
func KnownOS() []OS {
	ids := make([]string, 0, len(osLogos))
	for id := range osLogos {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]OS, len(ids))
	for i, id := range ids {
		out[i] = OS{ID: id, Name: id, Color: osLogos[id].color}
	}
	return out
}
