package sysinfo

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	colorful "github.com/lucasb-eyer/go-colorful"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// The Szmelc mark: a heavy S with one cracked plate, house art.
var logoUnicode = []string{
	"      ▄▄████████▄▄",
	"   ▄███▀▀      ▀▀███▄",
	"  ███              ▀▀",
	"  ▀███▄▄▄▄",
	"    ▀▀██████ ██▄▄▄",
	"          ▀▀▀▀████▄",
	"  ▄▄              ███",
	"  ▀███▄▄      ▄▄███▀",
	"     ▀▀████████▀▀",
	"",
	"    S Z M E L C",
}

var logoASCII = []string{
	"      .########.",
	"   .###''    ''###.",
	"  ###            ''",
	"  '###....",
	"    ''###### ##...",
	"          ''''####.",
	"  ..             ###",
	"  '###..     ..###'",
	"     ''########''",
	"",
	"    S Z M E L C",
}

// LogoWidth is the width of every logo in columns.
const LogoWidth = 24

// Logo returns the Szmelc mark as lines of LogoWidth columns, coloured along a
// diagonal blend of the current theme; ascii picks the plain variant.
func Logo(ascii bool) []string {
	src := logoUnicode
	if ascii {
		src = logoASCII
	}
	return paint(src, true)
}

// OSLogo is the logo of the system, coloured like Logo; an unknown Linux
// gets Tux and no system at all gets the Szmelc mark.
func OSLogo(o OS, ascii bool) []string {
	l, ok := lookup(o.ID, o.Like)
	if !ok && o.ID != "" {
		l, ok = osLogos["linux"], true
	}
	if !ok {
		return Logo(ascii)
	}
	src := l.art
	if ascii {
		src = make([]string, len(l.art))
		for i, s := range l.art {
			src[i] = strings.ReplaceAll(s, "█", "#")
		}
	}
	return paint(src, false)
}

// paint pads the lines to LogoWidth and blends them from silver-text at the
// top to text-accent at the bottom; label makes the last line a bold caption.
func paint(src []string, label bool) []string {
	p := ui.Current
	out := make([]string, len(src))
	for i, l := range src {
		t := float64(i) / float64(max(1, len(src)-1))
		l += strings.Repeat(" ", max(0, LogoWidth-lipgloss.Width(l)))
		if label && i == len(src)-1 {
			out[i] = ui.Bold.Render(ui.Gradient(l, p.Silver, p.Text))
			continue
		}
		out[i] = ui.Gradient(l, mix(p.Silver, p.Text, t), mix(p.Text, p.Accent, t))
	}
	return out
}

// mix blends two hex colours; bad input keeps a.
func mix(a, b string, t float64) string {
	x, err1 := colorful.Hex(a)
	y, err2 := colorful.Hex(b)
	if err1 != nil || err2 != nil {
		return a
	}
	return x.BlendLab(y, t).Clamped().Hex()
}

// Swatch is a strip of the theme colours in bar cells.
func Swatch(cell int) string {
	p := ui.Current
	var b strings.Builder
	for _, c := range []string{p.Accent, p.Text, p.Mark, p.Silver, p.Muted, p.Danger, p.Line, p.Panel} {
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(strings.Repeat(ui.G.Full, cell)))
	}
	return b.String()
}
