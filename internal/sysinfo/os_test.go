package sysinfo

import (
	"strings"
	"testing"
)

func TestAnsiHex(t *testing.T) {
	for in, want := range map[string]string{
		"38;2;23;147;209": "#1793d1", "0;34": "#2472c8", "1;34": "#3b8eea", "1;38;2;0;0;255": "#0000ff", "": "", "x": "",
	} {
		if got, _ := ansiHex(in); got != want {
			t.Errorf("ansiHex(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOSOf(t *testing.T) {
	arch := osOf(map[string]string{"ID": "arch", "NAME": "Arch Linux", "ANSI_COLOR": "38;2;23;147;209"})
	if arch.Color != "#1793d1" || arch.Name != "Arch Linux" {
		t.Errorf("arch = %+v", arch)
	}
	// No ANSI_COLOR: the colour of the ID or of what it is like.
	if o := osOf(map[string]string{"ID": "ubuntu"}); o.Color != osLogos["ubuntu"].color {
		t.Errorf("ubuntu colour = %q", o.Color)
	}
	if o := osOf(map[string]string{"ID": "garuda", "ID_LIKE": "arch"}); o.Color != osLogos["arch"].color {
		t.Errorf("arch-like colour = %q", o.Color)
	}
	// A 16-colour code does not beat the known brand colour.
	if o := osOf(map[string]string{"ID": "opensuse-tumbleweed", "ANSI_COLOR": "1;32"}); o.Color != osLogos["opensuse"].color {
		t.Errorf("opensuse colour = %q, want the table's", o.Color)
	}
	if o := osOf(map[string]string{"ID": "unknownos", "ANSI_COLOR": "0;34"}); o.Color != "#2472c8" {
		t.Errorf("unknown system with a 16-colour code: %q", o.Color)
	}
	if _, ok := lookup("opensuse-tumbleweed", nil); !ok {
		t.Error("opensuse-tumbleweed has no logo")
	}
}

func TestOSLogo(t *testing.T) {
	for _, o := range []OS{{ID: "arch"}, {ID: "somethingnew"}, {ID: "windows"}, {}} {
		ls := OSLogo(o, true)
		if len(ls) == 0 {
			t.Fatalf("%q: no logo", o.ID)
		}
		for _, l := range ls {
			if strings.Contains(l, "█") {
				t.Errorf("%q: ascii logo has block characters", o.ID)
			}
		}
	}
}
