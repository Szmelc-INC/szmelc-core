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

// Palette can be changed in the config file.
type Palette struct {
	Accent string `json:"accent,omitempty"` // fills
	Text   string `json:"text,omitempty"`   // accent-coloured text on dark
	Danger string `json:"danger,omitempty"`
	Silver string `json:"silver,omitempty"`
	Mark   string `json:"mark,omitempty"` // rare highlight
	Muted  string `json:"muted,omitempty"`
}

// Default is the Szmelc palette.
var Default = Palette{Accent: "#105c5c", Text: "#1f8a8a", Danger: "#b83a3a", Silver: "#c0c0c0", Mark: "#7fffd4", Muted: "#7a7a7a"}

// Styles used everywhere.
var Title, Accent, Danger, Silver, Mark, Muted, Bold, Selected lipgloss.Style

func init() { build(Default) }

func build(p Palette) {
	fg := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	Title = fg("#ffffff").Bold(true).Background(lipgloss.Color(p.Accent)).Padding(0, 1)
	Selected = fg("#ffffff").Background(lipgloss.Color(p.Accent))
	Accent, Danger, Silver, Muted = fg(p.Text), fg(p.Danger), fg(p.Silver), fg(p.Muted)
	Mark = fg("#000000").Background(lipgloss.Color(p.Mark))
	Bold = lipgloss.NewStyle().Bold(true)
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Setup applies the colour mode (auto, always, never) and palette overrides.
func Setup(mode string, p Palette, out io.Writer) {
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
	d := Default
	build(Palette{or(p.Accent, d.Accent), or(p.Text, d.Text), or(p.Danger, d.Danger), or(p.Silver, d.Silver), or(p.Mark, d.Mark), or(p.Muted, d.Muted)})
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
