package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	colorful "github.com/lucasb-eyer/go-colorful"
)

// Theme is a named palette. All themes are dark; none is purple.
type Theme struct {
	Name, Desc string
	Palette
}

// Themes lists the built-in themes, the default first.
var Themes = []Theme{
	{"szmelc", "teal on graphite, the house colours", Palette{Accent: "#105c5c", Text: "#1f8a8a", Danger: "#b83a3a", Silver: "#c0c0c0", Mark: "#7fffd4", Muted: "#7a7a7a", Line: "#262626", Panel: "#131313", Bg: "#0b0b0b"}},
	{"mono", "greys only, for screenshots and tired eyes", Palette{Accent: "#3a3a3a", Text: "#e0e0e0", Danger: "#b83a3a", Silver: "#a8a8a8", Mark: "#ffffff", Muted: "#6a6a6a", Line: "#2a2a2a", Panel: "#121212", Bg: "#0a0a0a"}},
	{"blood", "Szmelc danger red", Palette{Accent: "#750f0f", Text: "#d04545", Danger: "#ff6a6a", Silver: "#c8b8b8", Mark: "#ffb3b3", Muted: "#806a6a", Line: "#2c1a1a", Panel: "#140b0b", Bg: "#0c0606"}},
	{"amber", "old phosphor terminal", Palette{Accent: "#6b4a00", Text: "#ffb000", Danger: "#ff5f3a", Silver: "#e6cc99", Mark: "#ffd36b", Muted: "#8a7350", Line: "#2a2416", Panel: "#120f08", Bg: "#0a0805"}},
	{"matrix", "green rain", Palette{Accent: "#0d4d1f", Text: "#33dd66", Danger: "#ff4545", Silver: "#b4e0bc", Mark: "#a0ffb4", Muted: "#4f7a5a", Line: "#13261a", Panel: "#08120b", Bg: "#040a06"}},
	{"ice", "steel blue", Palette{Accent: "#0f3d5c", Text: "#4fb3e8", Danger: "#e05a5a", Silver: "#c8d8e8", Mark: "#bfefff", Muted: "#6a7f8f", Line: "#1a2633", Panel: "#0b1117", Bg: "#06090d"}},
}

// ThemeNamed returns the theme with that name, or the default.
func ThemeNamed(name string) Theme {
	for _, t := range Themes {
		if strings.EqualFold(t.Name, name) {
			return t
		}
	}
	return Themes[0]
}

// ThemeNames lists the theme names in order.
func ThemeNames() []string {
	var n []string
	for _, t := range Themes {
		n = append(n, t.Name)
	}
	return n
}

// Glyphs are the characters used for marks, icons and drawing.
type Glyphs struct {
	Name                              string
	Installed, Update, Off, Available string
	Pointer, Bullet, Dot, Sep         string
	Full, Empty                       string // bar cells
	Running, Stopped, Failed          string
	Icons                             map[string]string // per tab
}

// GlyphSets lists the character sets, the default first.
var GlyphSets = []Glyphs{
	{Name: "unicode", Installed: "✓", Update: "↑", Off: "○", Available: "·", Pointer: "▸", Bullet: "•", Dot: "●", Sep: "│",
		Full: "█", Empty: "░", Running: "●", Stopped: "○", Failed: "✗",
		Icons: map[string]string{"apps": "◆", "daemons": "⚙", "processes": "≡", "system": "▣", "dashboard": "◈", "hardware": "▦", "firmware": "◫", "software": "◩", "tools": "⚒", "monitor": "▤", "monitors": "▤", "szmelc": "◆"}},
	{Name: "ascii", Installed: "+", Update: "^", Off: "o", Available: ".", Pointer: ">", Bullet: "*", Dot: "*", Sep: "|",
		Full: "#", Empty: "-", Running: "*", Stopped: "o", Failed: "x",
		Icons: map[string]string{}},
	{Name: "nerd", Installed: "\uf00c", Update: "\uf062", Off: "\uf204", Available: "\uf10c", Pointer: "\uf0da", Bullet: "\uf111", Dot: "\uf111", Sep: "│",
		Full: "█", Empty: "░", Running: "\uf111", Stopped: "\uf10c", Failed: "\uf00d",
		Icons: map[string]string{"apps": "\uf1b2", "daemons": "\uf085", "processes": "\uf0ae", "system": "\uf108", "dashboard": "\uf0e4", "hardware": "\uf2db", "firmware": "\uf2c2", "software": "\uf121", "tools": "\uf0ad", "monitor": "\uf080", "monitors": "\uf080", "szmelc": "\uf1b2"}},
}

// G is the glyph set in use.
var G = GlyphSets[0]

// UseGlyphs picks a glyph set by name; unknown names keep the default.
func UseGlyphs(name string) {
	G = GlyphSets[0]
	for _, g := range GlyphSets {
		if strings.EqualFold(g.Name, name) {
			G = g
		}
	}
}

// GlyphNames lists the glyph set names in order.
func GlyphNames() []string {
	var n []string
	for _, g := range GlyphSets {
		n = append(n, g.Name)
	}
	return n
}

// Icon returns the icon for a tab id followed by a space, or nothing.
func Icon(id string) string {
	if i := G.Icons[id]; i != "" {
		return i + " "
	}
	return ""
}

// Gradient colours each character of s along a blend between two colours.
func Gradient(s, from, to string) string {
	a, err1 := colorful.Hex(from)
	b, err2 := colorful.Hex(to)
	r := []rune(s)
	if err1 != nil || err2 != nil || len(r) == 0 {
		return s
	}
	var out strings.Builder
	for i, c := range r {
		t := 0.0
		if len(r) > 1 {
			t = float64(i) / float64(len(r)-1)
		}
		out.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(a.BlendLab(b, t).Clamped().Hex())).Render(string(c)))
	}
	return out.String()
}

// Bar draws a w cell meter filled to frac (0..1); high values turn red.
func Bar(frac float64, w int) string {
	if w <= 0 {
		return ""
	}
	frac = max(0, min(1, frac))
	n := int(frac*float64(w) + 0.5)
	st := Accent
	if frac >= 0.85 {
		st = Danger
	}
	return st.Render(strings.Repeat(G.Full, n)) + Line.Render(strings.Repeat(G.Empty, w-n))
}

// Bytes formats a size in binary units.
func Bytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	d, e := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		d *= unit
		e++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(d), "KMGTPE"[e])
}

// Swatch shows the colours of a palette as small blocks.
func Swatch(p Palette) string {
	var b strings.Builder
	for _, c := range []string{p.Accent, p.Text, p.Silver, p.Mark, p.Danger, p.Muted} {
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render("██"))
	}
	return b.String()
}

// Brand derives a whole dark palette from one colour, such as the official
// colour of an operating system: dark fills, the colour itself for text
// (lightened when too dark to read), a pale highlight and tinted greys.
func Brand(hex string) Palette {
	c, err := colorful.Hex(hex)
	if err != nil {
		return Default
	}
	if l, _, _ := c.Lab(); l < 0.55 {
		c = c.BlendLab(colorful.Color{R: 1, G: 1, B: 1}, 0.55-l).Clamped()
	}
	mix := func(base string, t float64) string {
		b, _ := colorful.Hex(base)
		return b.BlendLab(c, t).Clamped().Hex()
	}
	return Palette{
		Accent: mix("#000000", 0.55), Text: c.Hex(), Danger: "#e05a5a", Silver: mix("#c8c8c8", 0.12),
		Mark: mix("#ffffff", 0.45), Muted: mix("#7a7a7a", 0.12), Line: mix("#1c1c1c", 0.12),
		Panel: mix("#111111", 0.08), Bg: mix("#090909", 0.05),
	}
}
