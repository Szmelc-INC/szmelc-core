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
		or(p.Mark, base.Mark), or(p.Muted, base.Muted), or(p.Line, base.Line), or(p.Panel, base.Panel)}
}

// Apply switches the styles to a theme with overrides, without touching the
// colour mode. The TUI uses it to change themes live.
func Apply(theme string, p Palette) { build(Merge(p, ThemeNamed(theme).Palette)) }

// Setup applies the colour mode (auto, always, never), the theme and the
// palette overrides.
func Setup(mode, theme string, p Palette, out io.Writer) {
	on := mode == "always"
	if mode != "always" && mode != "never" {
		f, ok := out.(*os.File)
		on = ok && os.Getenv("NO_COLOR") == "" && termenv.NewOutput(f).Profile != termenv.Ascii
	}
	switch {
	case !on:
		lipgloss.SetColorProfile(termenv.Ascii)
	case mode == "always":
		lipgloss.SetColorProfile(termenv.TrueColor)
	}
	Apply(theme, p)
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
