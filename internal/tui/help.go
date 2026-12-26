package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	gansi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

const globalHelp = `
## Everywhere

| Key | Action |
|---|---|
| F9, F10, F11, F12 | the views, each with its own tabs: Szmelc, Tools, Monitors (ULTIMATE TUI layouts), the OS dashboard (in the system's colours) |
| F1, ? | this help, about the tab you are looking at |
| F2, , | settings and control panel |
| :, ctrl+p | command palette; type any szmelc command too |
| tab, shift+tab | next, previous tab, wrapping around; through the lists of a tab that has its own (F10) |
| 1-9 | tab N of this view (the lists of F10) |
| esc | one level up: closes a filter or window, releases a pane; enough of them return to the tab bar, where tab and 1-9 pick tabs again |
| [ ], ctrl+left/right, F3 | previous, next view |
| F5 | refresh this tab |
| q, ctrl+c | quit |

The mouse works everywhere: click sections, tabs, the keys in the bottom line, the
buttons in F2 and the lines of the palette; the wheel scrolls. Turn it off with
` + "`szmelc config mouse off`" + ` if you need to select text.
`

// helpView shows the markdown help of the current tab and the global keys.
type helpView struct {
	title, md string
	vp        viewport.Model
	w, h      int
}

func newHelp(m *model) *helpView {
	t := m.cur()
	return &helpView{title: "Help: " + t.Title(), md: "# " + ui.Icon(t.ID()) + t.Title() + "\n\n" + t.Help() + "\n" + globalHelp}
}

// markdownStyle is the dark glamour style in the colours of the theme.
func markdownStyle() gansi.StyleConfig {
	s := styles.DarkStyleConfig
	c := func(v string) *string { return &v }
	p := ui.Current
	zero := uint(0)
	s.Document.Margin = &zero
	s.Document.Color = c(p.Silver)
	s.Heading.Color = c(p.Text)
	s.H1.Color, s.H1.BackgroundColor = c("#ffffff"), c(p.Accent)
	s.H2.Color = c(p.Text)
	s.H3.Color = c(p.Text)
	s.Link.Color = c(p.Text)
	s.Code.Color = c(p.Mark)
	s.Code.BackgroundColor = c(p.Panel)
	s.Strong.Color = c("#ffffff")
	s.Table.Color = c(p.Silver)
	return s
}

func renderMarkdown(md string, w int) string {
	opts := []glamour.TermRendererOption{glamour.WithStyles(markdownStyle()), glamour.WithWordWrap(w)}
	if lipgloss.ColorProfile() == termenv.Ascii {
		opts = []glamour.TermRendererOption{glamour.WithStandardStyle("notty"), glamour.WithWordWrap(w)}
	}
	r, err := glamour.NewTermRenderer(opts...)
	if err != nil {
		return md
	}
	out, err := r.Render(md)
	if err != nil {
		return md
	}
	return strings.Trim(out, "\n")
}

func (v *helpView) layout(w, h int) {
	bw, bh := min(w-4, 90), max(5, h-4)
	if bw != v.w || bh != v.h {
		v.w, v.h = bw, bh
		v.vp = viewport.New(bw-4, bh-3)
		v.vp.SetContent(renderMarkdown(v.md, bw-6))
	}
}

func (v *helpView) update(m *model, msg tea.Msg) (bool, tea.Cmd) {
	v.layout(m.w, m.h)
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "q", "f1", "?", "enter":
			return true, nil
		}
	case tea.MouseMsg:
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
			if id := m.z.at(msg.X, msg.Y); id == "close" {
				return true, nil
			}
		}
	}
	var cmd tea.Cmd
	v.vp, cmd = v.vp.Update(msg)
	return false, cmd
}

func (v *helpView) view(m *model, w, h int, z *zones) string {
	v.layout(w, h)
	pct := ""
	if v.vp.TotalLineCount() > v.vp.Height {
		pct = ui.Muted.Render(strings.Repeat(" ", 1) + itoa(int(v.vp.ScrollPercent()*100)) + "%  ")
	}
	foot := ui.Key.Render("esc") + ui.Muted.Render(" close  ") + ui.Key.Render("↑↓") + ui.Muted.Render(" scroll  ") + pct
	body := v.vp.View() + "\n" + foot
	box := Box(v.title, body, v.w, true)
	z.add(2, strings.Count(box, "\n")-1, ui.Key.Render("esc")+" close", "close")
	return box
}
