// Package ui holds the colours, aligned tables and terminal checks shared by
// the CLI and the TUI.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Palette can be changed in the config file; every colour left empty comes
// from the theme.
type Palette struct {
	Accent string `json:"accent,omitempty"` // fills
	Text   string `json:"text,omitempty"`   // accent-coloured text on dark
	Danger string `json:"danger,omitempty"`
	Silver string `json:"silver,omitempty"`
	Mark   string `json:"mark,omitempty"` // rare highlight
	Muted  string `json:"muted,omitempty"`
	Line   string `json:"line,omitempty"`  // borders and empty bar cells
	Panel  string `json:"panel,omitempty"` // background of bars and panels
	Bg     string `json:"bg,omitempty"`    // screen background of the TUI (background on)
}

// Default is the Szmelc palette.
var Default = Themes[0].Palette

// Current is the palette in use after Setup.
var Current = Default

// Styles used everywhere.
var Title, Accent, Danger, Silver, Mark, Muted, Bold, Selected, Line, Panel, Key, TabOn, TabOff lipgloss.Style

func init() { build(Default) }

func build(p Palette) {
	Current = p
	fg := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	Title = fg("#ffffff").Bold(true).Background(lipgloss.Color(p.Accent)).Padding(0, 1)
	Selected = fg("#ffffff").Background(lipgloss.Color(p.Accent))
	Accent, Danger, Silver, Muted, Line = fg(p.Text), fg(p.Danger), fg(p.Silver), fg(p.Muted), fg(p.Line)
	Mark = fg("#000000").Background(lipgloss.Color(p.Mark))
	Bold = lipgloss.NewStyle().Bold(true)
	Panel = lipgloss.NewStyle().Background(lipgloss.Color(p.Panel))
	Key = fg(p.Silver).Bold(true).Background(lipgloss.Color(p.Line)).Padding(0, 1)
	TabOn = fg("#ffffff").Bold(true).Background(lipgloss.Color(p.Accent)).Padding(0, 1)
	TabOff = fg(p.Silver).Background(lipgloss.Color(p.Panel)).Padding(0, 1)
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Merge fills the empty colours of p from base.
func Merge(p, base Palette) Palette {
	return Palette{or(p.Accent, base.Accent), or(p.Text, base.Text), or(p.Danger, base.Danger), or(p.Silver, base.Silver),
		or(p.Mark, base.Mark), or(p.Muted, base.Muted), or(p.Line, base.Line), or(p.Panel, base.Panel), or(p.Bg, base.Bg)}
}

// Apply switches the styles to a theme with overrides, without touching the
// colour mode. The TUI uses it to change themes live.
func Apply(theme string, p Palette) { build(Merge(p, ThemeNamed(theme).Palette)) }

// Use switches the styles to a whole palette, such as one made by Brand.
func Use(p Palette) { build(Merge(p, Default)) }

// Setup applies the colour mode (auto, always, never), the truecolor mode
// (auto, on, off: off falls back to 256 colours), the theme and the palette
// overrides.
func Setup(mode, truecolor, theme string, p Palette, out io.Writer) {
	prof := termenv.Ascii
	switch mode {
	case "always":
		prof = termenv.TrueColor
	case "never":
	default:
		if f, ok := out.(*os.File); ok && os.Getenv("NO_COLOR") == "" {
			prof = termenv.NewOutput(f).Profile
		}
	}
	if prof != termenv.Ascii {
		switch truecolor {
		case "on":
			prof = termenv.TrueColor
		case "off":
			prof = max(prof, termenv.ANSI256) // higher is fewer colours
		}
	}
	lipgloss.SetColorProfile(prof)
	Apply(theme, p)
}

// Paint fills the whole frame with the Bg colour of the palette: every line
// starts with it, gets it back after each reset of a styled span and is padded
// to w columns. Without colours or a Bg it returns the frame unchanged.
func Paint(frame string, w int) string {
	prof := lipgloss.ColorProfile()
	if prof == termenv.Ascii || Current.Bg == "" {
		return frame
	}
	seq := prof.Color(Current.Bg).Sequence(true)
	if seq == "" {
		return frame
	}
	on := termenv.CSI + seq + "m"
	ls := strings.Split(frame, "\n")
	for i, l := range ls {
		l = strings.ReplaceAll(l, "\x1b[0m", "\x1b[0m"+on)
		l = strings.ReplaceAll(l, "\x1b[m", "\x1b[m"+on)
		ls[i] = on + l + strings.Repeat(" ", max(0, w-lipgloss.Width(l))) + "\x1b[0m"
	}
	return strings.Join(ls, "\n")
}

// IsTerminal reports whether w is an interactive terminal.
func IsTerminal(w any) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0 && f.Name() != os.DevNull
}

// Table prints rows with aligned columns; cells may contain colours.
func Table(w io.Writer, rows [][]string) {
	var width []int
	for _, r := range rows {
		for i, c := range r {
			if i == len(width) {
				width = append(width, 0)
			}
			width[i] = max(width[i], lipgloss.Width(c))
		}
	}
	for _, r := range rows {
		var b strings.Builder
		b.WriteString("  ")
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", width[i]-lipgloss.Width(c)+2))
			}
		}
		fmt.Fprintln(w, strings.TrimRight(b.String(), " "))
	}
}

// Cut shortens plain text to n columns.
func Cut(s string, n int) string {
	if lipgloss.Width(s) <= n {
		return s
	}
	r := []rune(s)
	if n < 2 || len(r) < n {
		return ""
	}
	return strings.TrimRight(string(r[:n-1]), " ") + "…"
}
