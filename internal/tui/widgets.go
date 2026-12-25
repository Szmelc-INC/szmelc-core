package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// List is the selection and scroll state of a list of N rows, shown rows at
// a time. Tabs keep one per list and call Move, Mouse and Window.
type List struct{ Cur, Top, N int }

// Move moves the selection by d rows and keeps it visible.
func (l *List) Move(d, rows int) {
	rows = max(1, rows)
	l.Cur = max(0, min(l.N-1, l.Cur+d))
	l.Cur = max(0, l.Cur)
	if l.Cur < l.Top {
		l.Top = l.Cur
	}
	if l.Cur >= l.Top+rows {
		l.Top = l.Cur - rows + 1
	}
	l.Top = max(0, min(l.Top, l.N-rows))
}

// Keys handles the usual movement keys; it reports whether k was one.
func (l *List) Keys(k string, rows int) bool {
	switch k {
	case "up", "k":
		l.Move(-1, rows)
	case "down", "j":
		l.Move(1, rows)
	case "pgup", "ctrl+b":
		l.Move(-rows, rows)
	case "pgdown", "ctrl+f":
		l.Move(rows, rows)
	case "home", "g":
		l.Move(-l.N, rows)
	case "end", "G":
		l.Move(l.N, rows)
	default:
		return false
	}
	return true
}

// Mouse handles the wheel and clicks for a list whose first row is drawn on
// content line first. It returns true when an already selected row was
// clicked again, which tabs treat as Enter.
func (l *List) Mouse(m tea.MouseMsg, first, rows int) (again bool) {
	switch {
	case m.Button == tea.MouseButtonWheelUp:
		l.Move(-3, rows)
	case m.Button == tea.MouseButtonWheelDown:
		l.Move(3, rows)
	case m.Button == tea.MouseButtonLeft && m.Action == tea.MouseActionPress:
		i := l.Top + m.Y - first
		if m.Y < first || m.Y >= first+rows || i >= l.N {
			return false
		}
		again = i == l.Cur
		l.Cur = i
		l.Move(0, rows)
	}
	return again
}

// Window returns the range of rows to draw.
func (l *List) Window(rows int) (from, to int) {
	return l.Top, min(l.N, l.Top+max(1, rows))
}

// Col is a table column: a fixed Width, or Width 0 to take the rest.
type Col struct {
	Title string
	Width int
	Right bool
}

// Table draws a header and the visible rows of a list, with the selected row
// highlighted across the full width. Cells may contain colours.
func Table(cols []Col, rows [][]string, l *List, w, h int) string {
	var b strings.Builder
	widths := fitCols(cols, w)
	line := func(cells []string, st *lipgloss.Style) string {
		var s strings.Builder
		s.WriteString(" ")
		for i, c := range cols {
			v := ""
			if i < len(cells) {
				v = cells[i]
			}
			if st != nil {
				v = ansi.Strip(v)
			}
			v = fit(v, widths[i], c.Right)
			s.WriteString(v)
			if i < len(cols)-1 {
				s.WriteString("  ")
			}
		}
		out := s.String()
		if st != nil {
			return st.Render(pad(out, w))
		}
		return out
	}
	hdr := make([]string, len(cols))
	for i, c := range cols {
		hdr[i] = c.Title
	}
	b.WriteString(ui.Bold.Inherit(ui.Muted).Render(ansi.Strip(line(hdr, nil))) + "\n")
	l.N = len(rows)
	l.Move(0, h-1)
	from, to := l.Window(h - 1)
	for i := from; i < to; i++ {
		if i == l.Cur {
			b.WriteString(line(rows[i], &ui.Selected) + "\n")
		} else {
			b.WriteString(line(rows[i], nil) + "\n")
		}
	}
	if len(rows) > h-1 && h > 2 {
		return scrollbar(strings.TrimSuffix(b.String(), "\n"), w, h, 1, from, h-1, len(rows))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// fitCols gives the flexible columns whatever the fixed ones leave.
func fitCols(cols []Col, w int) []int {
	widths := make([]int, len(cols))
	used, flex := 1+2*(len(cols)-1), 0
	for i, c := range cols {
		widths[i] = c.Width
		used += c.Width
		if c.Width == 0 {
			flex++
		}
	}
	for i, c := range cols {
		if c.Width == 0 {
			widths[i] = max(4, (w-used)/max(1, flex))
		}
	}
	return widths
}

// fit pads or cuts s to exactly n columns.
func fit(s string, n int, right bool) string {
	if n <= 0 {
		return ""
	}
	if lipgloss.Width(s) > n {
		s = ansi.Truncate(s, n, "…")
	}
	gap := strings.Repeat(" ", max(0, n-lipgloss.Width(s)))
	if right {
		return gap + s
	}
	return s + gap
}

func pad(s string, n int) string { return fit(s, n, false) }

// scrollbar draws a thin bar on the right edge of lines [top, top+rows).
func scrollbar(s string, w, h, top, at, rows, total int) string {
	ls := strings.Split(s, "\n")
	if total <= rows || rows <= 0 {
		return s
	}
	size := max(1, rows*rows/total)
	pos := at * (rows - size) / max(1, total-rows)
	for i := 0; i < rows && top+i < len(ls); i++ {
		c := ui.Line.Render("│")
		if i >= pos && i < pos+size {
			c = ui.Accent.Render("┃")
		}
		ls[top+i] = pad(ansi.Truncate(ls[top+i], w-1, ""), w-1) + c
	}
	_ = h
	return strings.Join(ls, "\n")
}

// Box draws body inside a rounded frame of width w with the title in the top
// border. A focused box has an accent border.
func Box(title, body string, w int, focus bool) string {
	bst := ui.Line
	if focus {
		bst = ui.Accent
	}
	w = max(6, w)
	inner := w - 4
	t := ""
	if title != "" {
		t = " " + ui.Bold.Inherit(ui.Accent).Render(ansi.Truncate(title, inner-2, "…")) + " "
	}
	top := bst.Render("╭─") + t + bst.Render(strings.Repeat("─", max(0, w-3-lipgloss.Width(t)))+"╮")
	var b strings.Builder
	b.WriteString(top + "\n")
	for _, l := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
		b.WriteString(bst.Render("│") + " " + pad(l, inner) + " " + bst.Render("│") + "\n")
	}
	b.WriteString(bst.Render("╰" + strings.Repeat("─", w-2) + "╯"))
	return b.String()
}

// KV draws aligned "key  value" lines; keys are muted.
func KV(rows [][2]string) string {
	kw := 0
	for _, r := range rows {
		kw = max(kw, lipgloss.Width(r[0]))
	}
	var b strings.Builder
	for _, r := range rows {
		if strings.TrimSpace(r[1]) == "" {
			continue
		}
		b.WriteString(ui.Muted.Render(pad(r[0], kw)) + "  " + r[1] + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Columns puts blocks next to each other with a gap, top aligned.
func Columns(gap int, blocks ...string) string {
	var parts []string
	for i, b := range blocks {
		if i > 0 {
			parts = append(parts, strings.Repeat(" ", gap))
		}
		parts = append(parts, b)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

// Badge is a short label on a coloured fill.
func Badge(s string, danger bool) string {
	if danger {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff")).Background(lipgloss.Color(ui.Current.Danger)).Padding(0, 1).Render(s)
	}
	return ui.TabOn.Render(s)
}

// zone is a clickable area of one line.
type zone struct {
	x0, x1, y int
	id        string
}

// zones collects the clickable areas of one frame.
type zones struct{ list []zone }

func (z *zones) add(x, y int, s, id string) int {
	w := lipgloss.Width(s)
	z.list = append(z.list, zone{x, x + w, y, id})
	return x + w
}

func (z *zones) at(x, y int) string {
	for i := len(z.list) - 1; i >= 0; i-- {
		if c := z.list[i]; y == c.y && x >= c.x0 && x < c.x1 {
			return c.id
		}
	}
	return ""
}

// overlay draws fg centred over bg, keeping bg visible but dimmed around
// it, and returns where fg starts.
func overlay(bg, fg string, w, h int) (string, int, int) {
	bl := strings.Split(bg, "\n")
	for len(bl) < h {
		bl = append(bl, "")
	}
	for i := range bl {
		bl[i] = ui.Line.Render(pad(ansi.Strip(bl[i]), w))
	}
	fl := strings.Split(fg, "\n")
	fw := lipgloss.Width(fg)
	x, y := max(0, (w-fw)/2), max(0, (h-len(fl))/2)
	for i, l := range fl {
		if y+i >= len(bl) {
			break
		}
		base := bl[y+i]
		bl[y+i] = ansi.Truncate(base, x, "") + l + ansi.Cut(base, x+lipgloss.Width(l), w)
	}
	return strings.Join(bl[:h], "\n"), x, y
}

func itoa(n int) string { return strconv.Itoa(n) }
