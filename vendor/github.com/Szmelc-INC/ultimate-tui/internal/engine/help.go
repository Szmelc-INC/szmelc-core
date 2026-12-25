package engine

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The F1 / "?" help overlay. It is built from the shared command registry
// (commands.go), grouped, sized to the terminal (never wider or taller than
// the frame — at 80x24 everything is reachable by scrolling) and searchable:
// "/" starts a filter that keeps only rows whose key or description contains
// the typed text.

// helpChrome is how many content rows the help panel spends on things other
// than the scrolling body: title, search/hint line, blank, blank, footer.
const helpChrome = 5

// openHelp shows the help overlay from a clean state (no filter, top).
func (m *Model) openHelp() {
	m.overlay = ovHelp
	m.helpScroll = 0
	m.helpQuery = ""
	m.helpSearching = false
}

// helpContentWidth is the usable width inside the help box: the frame minus a
// one-cell margin each side, minus the box's border+padding (2 + 6), capped
// so a huge terminal doesn't produce one-line-per-screen-width rows.
func (m *Model) helpContentWidth() int {
	return clampInt(m.w-2-8, 20, 88)
}

// helpBodyHeight is how many body rows fit: frame height minus a one-row
// margin top and bottom, the box (border+padding = 4) and helpChrome.
func (m *Model) helpBodyHeight() int {
	return max(1, m.h-2-4-helpChrome)
}

// helpLines renders the (filtered) body: one heading per group, one row per
// entry, descriptions word-wrapped under their own column.
func (m *Model) helpLines(width int) []string {
	th := m.theme()
	q := strings.ToLower(strings.TrimSpace(m.helpQuery))

	type row struct{ key, desc string }
	groups := map[string][]row{}
	keyW := 0
	for _, c := range m.commands() {
		if c.group == "" {
			continue // palette-only (e.g. "go <pane>")
		}
		k := m.keyLabel(c)
		if k == "" {
			k = ": " + c.id // reachable only from the palette
		}
		desc := c.desc
		if q != "" && !strings.Contains(strings.ToLower(k+" "+desc+" "+c.id+" "+c.title), q) {
			continue
		}
		groups[c.group] = append(groups[c.group], row{k, desc})
		keyW = max(keyW, lipgloss.Width(k))
	}
	keyW = min(keyW, max(8, width/3))
	descW := max(10, width-keyW-2)

	var out []string
	for _, g := range groupOrder {
		rows := groups[g]
		if len(rows) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, th.helpSection.Render(g))
		for _, r := range rows {
			k := r.key
			if lipgloss.Width(k) > keyW {
				k = ansi.Truncate(k, keyW, th.ellipsis)
			}
			wrapped := strings.Split(ansi.Wrap(r.desc, descW, ""), "\n")
			for i, d := range wrapped {
				kcol := strings.Repeat(" ", keyW)
				if i == 0 {
					kcol = th.helpKey.Render(padRight(k, keyW))
				}
				out = append(out, kcol+"  "+th.helpDesc.Render(d))
			}
		}
	}
	if len(out) == 0 {
		out = append(out, th.helpDim.Render("nothing matches “"+m.helpQuery+"” — Esc clears the search"))
	}
	return out
}

func (m *Model) helpPanel() string {
	th := m.theme()
	cw := m.helpContentWidth()
	body := m.helpLines(cw)
	vis := m.helpBodyHeight()
	maxScroll := max(0, len(body)-vis)
	m.helpScroll = clampInt(m.helpScroll, 0, maxScroll)

	var b strings.Builder
	b.WriteString(th.helpTitle.Render("ULTIMATE TUI — keys"))
	b.WriteString("\n")
	switch {
	case m.helpSearching:
		b.WriteString(th.helpKey.Render("/ ") + th.helpDesc.Render(m.helpQuery) + th.helpKey.Render("▏"))
	case m.helpQuery != "":
		b.WriteString(th.helpDim.Render("filter: “" + m.helpQuery + "” · Esc clears"))
	default:
		b.WriteString(th.helpDim.Render("/ search · : command palette · keys work in NAV mode"))
	}
	b.WriteString("\n\n")

	end := min(len(body), m.helpScroll+vis)
	shown := body[m.helpScroll:end]
	for i := 0; i < vis; i++ {
		ln := ""
		if i < len(shown) {
			ln = shown[i]
		}
		b.WriteString(padRight(ansi.Truncate(ln, cw, th.ellipsis), cw))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	foot := "Esc close · / search"
	if maxScroll > 0 {
		foot = "↑↓ PgUp PgDn scroll · " + foot
		foot += fmt.Sprintf("   %d–%d of %d", m.helpScroll+1, end, len(body))
	}
	b.WriteString(th.helpDim.Render(ansi.Truncate(foot, cw, th.ellipsis)))
	return th.helpBox.Render(b.String())
}

// helpScrollBy moves the help body by d rows; helpPanel clamps on render.
func (m *Model) helpScrollBy(d int) {
	m.helpScroll = max(0, m.helpScroll+d)
}

// handleHelpKey drives the help overlay. Outside search mode the classic
// close keys (F1, Esc, q, Enter, Space, ?) still close it; "/" starts a
// search. In search mode printable keys edit the filter, Enter keeps it and
// leaves search mode, Esc clears it.
func (m *Model) handleHelpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "ctrl+c":
		return m.openConfirmQuit()
	case "f1":
		m.overlay = ovNone
		return m, nil
	case "up":
		m.helpScrollBy(-1)
		return m, nil
	case "down":
		m.helpScrollBy(1)
		return m, nil
	case "pgup":
		m.helpScrollBy(-m.helpBodyHeight())
		return m, nil
	case "pgdown":
		m.helpScrollBy(m.helpBodyHeight())
		return m, nil
	}

	if m.helpSearching {
		switch {
		case key == "esc":
			m.helpQuery, m.helpSearching, m.helpScroll = "", false, 0
		case key == "enter":
			m.helpSearching = false
		case key == "backspace":
			if r := []rune(m.helpQuery); len(r) > 0 {
				m.helpQuery = string(r[:len(r)-1])
				m.helpScroll = 0
			}
		case msg.Type == tea.KeySpace:
			m.helpQuery += " "
			m.helpScroll = 0
		case msg.Type == tea.KeyRunes && !msg.Alt:
			m.helpQuery += string(msg.Runes)
			m.helpScroll = 0
		}
		return m, nil
	}

	switch key {
	case "/":
		m.helpSearching = true
	case "k":
		m.helpScrollBy(-1)
	case "j":
		m.helpScrollBy(1)
	case "home", "g":
		m.helpScroll = 0
	case "end", "G":
		m.helpScroll = 1 << 20 // clamped by helpPanel
	case "esc":
		if m.helpQuery != "" {
			m.helpQuery, m.helpScroll = "", 0
			return m, nil
		}
		m.overlay = ovNone
	case "q", "enter", " ", "?":
		m.overlay = ovNone
	}
	return m, nil
}
