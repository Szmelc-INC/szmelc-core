package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestSetupTruecolor(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	var buf bytes.Buffer
	for _, c := range []struct {
		mode, tc string
		want     termenv.Profile
	}{
		{"always", "", termenv.TrueColor},
		{"always", "off", termenv.ANSI256},
		{"always", "on", termenv.TrueColor},
		{"never", "on", termenv.Ascii},
		{"auto", "on", termenv.Ascii}, // not a terminal: no colours at all
	} {
		Setup(c.mode, c.tc, "", Palette{}, &buf)
		if got := lipgloss.ColorProfile(); got != c.want {
			t.Errorf("Setup(%q, %q): profile %v, want %v", c.mode, c.tc, got, c.want)
		}
	}
}

func TestPaint(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	Setup("always", "", "szmelc", Palette{}, nil)
	on := "\x1b[48;2;11;11;11m"
	frame := Accent.Render("ab") + " c\nd"
	out := Paint(frame, 6)
	ls := strings.Split(out, "\n")
	if len(ls) != 2 {
		t.Fatalf("lines = %d", len(ls))
	}
	for i, l := range ls {
		if !strings.HasPrefix(l, on) || ansi.StringWidth(l) != 6 {
			t.Errorf("line %d = %q: want the bg first and width 6", i, l)
		}
	}
	if !strings.Contains(ls[0], "\x1b[0m"+on) {
		t.Errorf("bg not restored after a reset: %q", ls[0])
	}
	Setup("never", "", "szmelc", Palette{}, nil)
	if got := Paint(frame, 6); got != frame {
		t.Errorf("no colours: Paint changed the frame to %q", got)
	}
}

func TestClearsBg(t *testing.T) {
	for p, want := range map[string]bool{"": true, "0": true, "0;1;32": true, "49": true, "1;32": false,
		"48;2;0;0;0": false, "38;5;0": false, "38;5;0;0": true, "39": false} {
		if got := clearsBg(p); got != want {
			t.Errorf("clearsBg(%q) = %v, want %v", p, got, want)
		}
	}
}
