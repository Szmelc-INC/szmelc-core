package engine

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/ultimate-tui/internal/config"
	"github.com/Szmelc-INC/ultimate-tui/internal/widget"
)

// barHint is one key chip in the status bar. prio decides what survives on
// a narrow terminal: hints are dropped highest-prio-number first, one at a
// time, so an 80-column bar loses "↑↓←→ focus" long before it loses "F1 help".
type barHint struct {
	key, label string
	prio       int
}

// statusHints are the context-aware hints for the current mode and focused
// widget, in display order.
func (m *Model) statusHints() []barHint {
	var raw, killable bool
	if m.focus >= 0 && m.focus < len(m.leaves) {
		w := m.leaves[m.focus].w
		if rk, ok := w.(widget.RawKeyConsumer); ok && rk.ConsumesRawKeys() {
			raw = true
		}
		_, killable = w.(widget.Interrupter)
	}
	if m.locked {
		if m.pendingEsc {
			return []barHint{
				{"esc", "again: send Esc to the pane", 0},
				{"any key", "release", 1},
			}
		}
		hs := []barHint{{"esc", "release", 0}}
		if raw {
			hs = append(hs, barHint{"esc esc", "send Esc", 3})
		}
		hs = append(hs, barHint{m.mod + "+…", "app keys", 4}, barHint{"F1", "help", 1})
		if killable {
			hs = append(hs, barHint{"^C", "stop process", 2})
		} else {
			hs = append(hs, barHint{"^C", "to pane", 5})
		}
		return hs
	}
	enter := "lock"
	if raw {
		enter = "type here"
	}
	return []barHint{
		{"↑↓←→", "focus", 4},
		{"enter", enter, 1},
		{m.mod + "+w", "pane menu", 6},
		{":", "commands", 3},
		{"F1", "help", 0},
		{"^C", "quit", 2},
	}
}

// statusBar renders the one-line bottom bar: a mode chip, the focused pane's
// title, and a right-aligned hint strip. Always exactly w cells, one line.
func (m *Model) statusBar(w int) string {
	th := m.theme()
	glyph := th.glyphNav
	if m.locked {
		glyph = th.glyphLock
	}
	mode := th.barMode.Render(" " + glyph + m.Mode() + " ")

	name := strings.ReplaceAll(m.Focused(), "\n", " ")
	if lipgloss.Width(name) > 28 {
		name = ansi.Truncate(name, 28, th.ellipsis)
	}
	left := mode + th.bar.Render("  "+name)

	// Each hint key is its own small filled chip (chipMuted — see its doc
	// comment) rather than plain colored text, so the bar reads as a row of
	// distinct badges instead of a single flat strip.
	hints := m.statusHints()
	render := func(hs []barHint) string {
		parts := make([]string, len(hs))
		for i, h := range hs {
			parts[i] = th.chipMuted.Render(h.key) + th.bar.Render(" "+h.label)
		}
		return strings.Join(parts, th.bar.Render(th.sep))
	}
	hint := render(hints)
	for len(hints) > 0 && w-lipgloss.Width(left)-lipgloss.Width(hint) < 2 {
		drop := 0
		for i, h := range hints {
			if h.prio > hints[drop].prio {
				drop = i
			}
		}
		hints = append(hints[:drop:drop], hints[drop+1:]...)
		hint = render(hints)
	}

	gap := w - lipgloss.Width(left) - lipgloss.Width(hint)
	if gap < 2 {
		// Too narrow even for one hint — keep the mode + name only.
		return th.bar.Width(w).MaxWidth(w).Render(ansi.Truncate(left, w, th.ellipsis))
	}
	return left + th.bar.Render(strings.Repeat(" ", gap)) + hint
}

// renderHelp splices the help panel (help.go) over the rendered frame.
func (m *Model) renderHelp(frame string) string {
	return m.splice(frame, m.helpPanel())
}

// panelContentOffsetY/X is where a panel's own content (the string every
// xxxPanel() builds) starts inside its rendered box: every panel is wrapped
// in th.helpBox, which is a 1-cell border plus Padding(1, 3) — border(1) +
// padding-top(1) = 2 rows down, border(1) + padding-left(3) = 4 cols in. That
// holds for every overlay (they all share th.helpBox), so a click's position
// within a panel's content — and hence which row it hit — is the same
// arithmetic everywhere; see handleOverlayMouse.
const (
	panelContentOffsetY = 2
	panelContentOffsetX = 4
)

// splice centers panel over frame (via overlayCenter) and stamps its bounding
// box (m.ovX/Y/W/H) so handleOverlayMouse can hit-test a click against it on
// the next mouse message. Every render*() overlay function must go through
// this instead of calling overlayCenter directly, or its panel is invisible
// to the mouse.
func (m *Model) splice(frame, panel string) string {
	top, left, ovW, ovH := overlayGeometry(panel, m.w, m.h)
	m.ovX, m.ovY, m.ovW, m.ovH = left, top, ovW, ovH
	return overlayCenter(frame, panel, m.w, m.h)
}

// overlayGeometry is the placement overlayCenter computes: overlay's origin
// (top, left) once centered over a w x h frame, and its own measured size
// (ovW, ovH). Split out so the mouse layer (see handleOverlayMouse) can stamp
// the same bounding box a render*() call just used, without re-deriving it by
// hand and risking drift from overlayCenter's own math.
func overlayGeometry(overlay string, w, h int) (top, left, ovW, ovH int) {
	lines := strings.Split(overlay, "\n")
	ovH = len(lines)
	for _, ln := range lines {
		if x := lipgloss.Width(ln); x > ovW {
			ovW = x
		}
	}
	top = (h - ovH) / 2
	if top < 0 {
		top = 0
	}
	left = (w - ovW) / 2
	if left < 0 {
		left = 0
	}
	return top, left, ovW, ovH
}

// overlayCenter places overlay centered on top of base, both measured in display
// cells. base is assumed to be w x h. Lines of overlay replace the middle span
// of the corresponding base lines, ANSI-safely.
func overlayCenter(base, overlay string, w, h int) string {
	baseLines := strings.Split(base, "\n")
	ovLines := strings.Split(overlay, "\n")
	top, left, ovW, _ := overlayGeometry(overlay, w, h)

	for i, ov := range ovLines {
		y := top + i
		if y < 0 || y >= len(baseLines) {
			continue
		}
		bl := baseLines[y]
		leftPart := ansi.Truncate(bl, left, "")
		leftPart += strings.Repeat(" ", max(0, left-lipgloss.Width(leftPart)))
		ov += strings.Repeat(" ", max(0, ovW-lipgloss.Width(ov)))
		rightStart := left + ovW
		rightPart := ansi.TruncateLeft(bl, rightStart, "")
		line := leftPart + "\x1b[0m" + ov + "\x1b[0m" + rightPart
		// Keep the composed line exactly w wide.
		if lipgloss.Width(line) > w {
			line = ansi.Truncate(line, w, "")
		} else {
			line += strings.Repeat(" ", w-lipgloss.Width(line))
		}
		baseLines[y] = line
	}
	return strings.Join(baseLines, "\n")
}

func padRight(s string, n int) string {
	if w := lipgloss.Width(s); w < n {
		return s + strings.Repeat(" ", n-w)
	}
	return s
}

func mapKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// isEmptyPane reports a bordered text pane with nothing to show — typically
// one just created by Split / New pane. Borderless empty text panes are left
// blank: those are deliberate spacers/strips, not panes waiting for content. Such a pane renders emptyPaneView instead of a
// blank box, so a new user is told what it is and how to fill it. The hint is
// drawn at render time only; it is never written into the config.
func isEmptyPane(p *config.Pane) bool {
	return p != nil && p.Type == "text" && strings.TrimSpace(p.Content) == "" &&
		(p.Border == nil || *p.Border)
}

// emptyPaneView is the empty-state body for isEmptyPane panes, word-wrapped
// to the pane and dimmed so it reads as guidance, not content.
func (m *Model) emptyPaneView(w, h int) string {
	th := m.theme()
	msg := "Empty pane.\n\n" +
		"Press " + m.mod + "+w (or right-click) and pick Edit to fill it.\n\n" +
		": commands · F1 help"
	lines := strings.Split(ansi.Wrap(msg, max(1, w-2), ""), "\n")
	for i, ln := range lines {
		lines[i] = " " + th.helpDim.Render(ln)
	}
	return clampLines(strings.Join(lines, "\n"), h)
}
