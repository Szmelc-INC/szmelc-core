package engine

import (
	"sort"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The ":" command palette: every runnable command of the shared registry
// (commands.go), fuzzy-filtered as you type, with its description and key.
// Up/Down pick, Tab completes the typed name, Enter runs, Esc closes. It is
// the "I don't remember the key" escape hatch — nothing has to be memorised.

// paletteHeader is the number of content rows above the first item row:
// title, input line, blank. paletteMouseClick relies on it.
const paletteHeader = 3

// paletteMatch is one ranked palette row.
type paletteMatch struct {
	cmd   command
	score int
}

// openPalette shows the palette with an empty query.
func (m *Model) openPalette() {
	m.overlay = ovPalette
	m.palQuery = ""
	m.palRow = 0
	m.palTop = 0
	m.palNote = ""
}

// paletteMatches ranks the runnable commands against the query. An id match
// outranks a title match, which outranks a description match; ties keep the
// registry order so related commands stay together.
func (m *Model) paletteMatches() []paletteMatch {
	var out []paletteMatch
	for _, c := range m.commands() {
		if c.run == nil || c.id == "" {
			continue
		}
		best, ok := fuzzyScore(m.palQuery, c.id)
		if ok {
			best += 100
		}
		if s, ok2 := fuzzyScore(m.palQuery, c.title); ok2 && (!ok || s+50 > best) {
			best, ok = s+50, true
		}
		if !ok && m.palQuery != "" && strings.Contains(strings.ToLower(c.desc), strings.ToLower(m.palQuery)) {
			best, ok = 1, true
		}
		if ok {
			out = append(out, paletteMatch{c, best})
		}
	}
	if m.palQuery != "" {
		sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	}
	return out
}

// paletteRows is how many item rows fit at the current terminal height.
func (m *Model) paletteRows() int {
	return clampInt(m.h-2-4-paletteHeader-2, 1, 12)
}

func (m *Model) paletteRun(ms []paletteMatch) (tea.Model, tea.Cmd) {
	if m.palRow < 0 || m.palRow >= len(ms) {
		m.palNote = "no command matches — Backspace to edit, Esc to close"
		return m, nil
	}
	m.overlay = ovNone
	return ms[m.palRow].cmd.run(m)
}

// paletteComplete is Tab: extend the query to the longest common prefix of
// the ids that start with it; if that adds nothing, take the selected row's
// id outright.
func (m *Model) paletteComplete(ms []paletteMatch) {
	if len(ms) == 0 {
		return
	}
	var pre []string
	for _, x := range ms {
		if strings.HasPrefix(x.cmd.id, strings.ToLower(m.palQuery)) {
			pre = append(pre, x.cmd.id)
		}
	}
	if lcp := commonPrefix(pre); len(lcp) > len(m.palQuery) {
		m.palQuery = lcp
	} else if m.palRow >= 0 && m.palRow < len(ms) {
		m.palQuery = ms[m.palRow].cmd.id
	}
	m.palRow, m.palTop = 0, 0
	// Keep the completed command selected even if ranking reorders.
	for i, x := range m.paletteMatches() {
		if x.cmd.id == m.palQuery {
			m.palRow = i
			break
		}
	}
}

func commonPrefix(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	p := ss[0]
	for _, s := range ss[1:] {
		for !strings.HasPrefix(s, p) {
			p = p[:len(p)-1]
		}
	}
	return p
}

func (m *Model) paletteMove(d int) {
	n := len(m.paletteMatches())
	if n == 0 {
		return
	}
	m.palRow = (m.palRow + d + n) % n
}

func (m *Model) handlePaletteKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	ms := m.paletteMatches()
	m.palNote = ""
	switch msg.String() {
	case "ctrl+c":
		return m.openConfirmQuit()
	case "esc":
		m.overlay = ovNone
		return m, nil
	case "enter":
		return m.paletteRun(ms)
	case "tab":
		m.paletteComplete(ms)
		return m, nil
	case "up", "shift+tab", "ctrl+p":
		m.paletteMove(-1)
		return m, nil
	case "down", "ctrl+n":
		m.paletteMove(1)
		return m, nil
	case "backspace":
		if r := []rune(m.palQuery); len(r) > 0 {
			m.palQuery = string(r[:len(r)-1])
		}
		m.palRow, m.palTop = 0, 0
		return m, nil
	case "ctrl+u":
		m.palQuery, m.palRow, m.palTop = "", 0, 0
		return m, nil
	}
	switch msg.Type {
	case tea.KeySpace:
		m.palQuery += " "
	case tea.KeyRunes:
		if msg.Alt {
			return m, nil
		}
		m.palQuery += string(msg.Runes)
	default:
		return m, nil
	}
	m.palRow, m.palTop = 0, 0
	return m, nil
}

// paletteMouseClick runs the item row under a click (content-relative row).
func (m *Model) paletteMouseClick(row int) (tea.Model, tea.Cmd) {
	i := row - paletteHeader
	if i < 0 || i >= m.paletteRows() {
		return m, nil
	}
	ms := m.paletteMatches()
	if m.palTop+i >= len(ms) {
		return m, nil
	}
	m.palRow = m.palTop + i
	return m.paletteRun(ms)
}

func (m *Model) renderPalette(frame string) string {
	return m.splice(frame, m.palettePanel())
}

func (m *Model) palettePanel() string {
	th := m.theme()
	cw := m.helpContentWidth()
	ms := m.paletteMatches()
	rows := m.paletteRows()
	if len(ms) > 0 {
		m.palRow = clampInt(m.palRow, 0, len(ms)-1)
	}
	if m.palRow < m.palTop {
		m.palTop = m.palRow
	}
	if m.palRow >= m.palTop+rows {
		m.palTop = m.palRow - rows + 1
	}

	idW := 0
	for _, x := range ms {
		idW = max(idW, len([]rune(x.cmd.id)))
	}
	idW = min(idW, max(10, cw/3))

	var b strings.Builder
	b.WriteString(th.helpTitle.Render("commands") + th.helpDim.Render("  type to filter · Tab completes"))
	b.WriteString("\n")
	b.WriteString(th.helpKey.Render(": ") + th.helpDesc.Render(m.palQuery) + th.helpKey.Render("▏"))
	b.WriteString("\n\n")
	for i := 0; i < rows; i++ {
		j := m.palTop + i
		var ln string
		switch {
		case j < len(ms):
			c := ms[j].cmd
			k := m.keyLabel(c)
			left := padRight(ansi.Truncate(c.id, idW, th.ellipsis), idW) + "  "
			right := ""
			if k != "" && k != c.id { // a config key's id already is its key
				right = "  " + k
			}
			descW := max(4, cw-2-lipgloss.Width(left)-lipgloss.Width(right))
			desc := padRight(ansi.Truncate(c.desc, descW, th.ellipsis), descW)
			if j == m.palRow {
				ln = th.menuSel.Render(padRight("› "+left+desc+right, cw))
			} else {
				ln = "  " + th.helpKey.Render(left) + th.helpDesc.Render(desc) + th.helpDim.Render(right)
			}
		case j == 0 && len(ms) == 0:
			ln = th.helpDim.Render("  no command matches “" + m.palQuery + "”")
		}
		b.WriteString(padRight(ansi.Truncate(ln, cw, ""), cw))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	foot := "↑↓ pick · Enter run · Tab complete · Esc close"
	if m.palNote != "" {
		foot = m.palNote
	} else if len(ms) > rows {
		foot += "   " + strconv.Itoa(m.palRow+1) + "/" + strconv.Itoa(len(ms))
	}
	b.WriteString(th.helpDim.Render(ansi.Truncate(foot, cw, th.ellipsis)))
	return th.helpBox.Render(b.String())
}
