package ultui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/ultimate-tui/internal/config"
	"github.com/Szmelc-INC/ultimate-tui/internal/widget"
)

// Widget is the body of a pane written in Go by the host program. Keys
// reach it only while its pane is focused (and locked, for typing); every
// other message is broadcast to all panes.
type Widget interface {
	Init() tea.Cmd
	Update(msg tea.Msg) tea.Cmd
	// View draws the body for width x height cells; longer lines are cut and
	// missing ones padded, so it need not be exact.
	View(width, height int) string
}

// Pane is what a layout says about a pane of a registered kind.
type Pane struct {
	Type, Title, Content, Command string
	Items                         []string
}

// Register makes kind usable as a pane "type" in layouts, with new building
// one widget per pane. Call it before New, typically from init; a kind
// that is already registered (built in or not) panics.
func Register(kind string, new func(Pane) (Widget, error)) {
	widget.Register(kind, func(p *config.Pane) (widget.Widget, error) {
		w, err := new(Pane{Type: p.Type, Title: p.Title, Content: p.Content, Command: p.Command, Items: p.Items})
		if err != nil {
			return nil, err
		}
		return &hosted{w: w}, nil
	})
}

// hosted adapts a Widget to the engine's contract.
type hosted struct{ w Widget }

func (h *hosted) Init() tea.Cmd { return h.w.Init() }

func (h *hosted) Update(msg tea.Msg) (widget.Widget, tea.Cmd) { return h, h.w.Update(msg) }

func (h *hosted) View(w, ht int) string { return exact(h.w.View(w, ht), w, ht) }

// Close frees what the widget holds, when it has a Close method; the
// engine calls it when the program ends.
func (h *hosted) Close() error {
	if c, ok := h.w.(interface{ Close() }); ok {
		c.Close()
	}
	return nil
}

// exact cuts or pads s to w x h cells.
func exact(s string, w, h int) string {
	ls := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	out := make([]string, h)
	for i := range out {
		l := ""
		if i < len(ls) {
			l = ansi.Truncate(ls[i], w, "")
		}
		out[i] = l + strings.Repeat(" ", max(0, w-lipgloss.Width(l)))
	}
	return strings.Join(out, "\n")
}
