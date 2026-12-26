// Package ultui embeds an ULTIMATE TUI layout as a component of another
// bubbletea program: the host forwards messages, draws View in its own frame
// and gets an ExitMsg where the standalone runner would quit.
package ultui

import (
	"fmt"
	"reflect"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/ultimate-tui/internal/config"
	"github.com/Szmelc-INC/ultimate-tui/internal/engine"
)

// ExitMsg replaces tea.Quit: the user confirmed quitting the layout. The
// host decides what that means (leave the tab, close the view, ...).
type ExitMsg struct{}

// Model is one running layout.
type Model struct{ m *engine.Model }

// New parses a layout (the same JSON as `ultui run`) and builds it with the
// user's global ultui options (theme, style, mod key, status bar).
func New(layout []byte) (*Model, error) {
	cfg, err := config.Parse(layout)
	if err != nil {
		return nil, err
	}
	opts := engine.DefaultOptions()
	if gc, err := config.LoadGlobal(); err == nil && gc != nil {
		opts = engine.OptionsFromGlobal(gc)
	}
	m, err := engine.NewWithOptions(cfg, opts)
	if err != nil {
		return nil, err
	}
	return &Model{m: m}, nil
}

// Validate reports whether a layout would load, without starting anything.
func Validate(layout []byte) error {
	_, err := config.Parse(layout)
	return err
}

// Init starts the widgets (their processes and tickers).
func (m *Model) Init() tea.Cmd { return wrap(m.m.Init()) }

// Update handles a message. Send it a tea.WindowSizeMsg with the size of the
// area the layout gets, not the whole terminal.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	_, cmd := m.m.Update(msg)
	return wrap(cmd)
}

// View draws the layout at the last size it was given.
func (m *Model) View() string { return m.m.View() }

// AtTop reports whether the layout is at its top focus level: no pane locked,
// no overlay (help, palette, menu, editor, ...) open and no Esc buffered for
// a raw pane. Then an Esc means nothing to the layout and the host may use it
// to move its own focus up (back to its tab bar, say); otherwise the host
// should pass the Esc on, so each press climbs one level.
func (m *Model) AtTop() bool { return m.m.AtTop() }

// Close stops the child processes and frees the ptys.
func (m *Model) Close() { m.m.Close() }

// sequence is the type of tea.Sequence's message, which is not exported.
var sequence = reflect.TypeOf(tea.Sequence(func() tea.Msg { return nil }, func() tea.Msg { return nil })())

// wrap turns every tea.Quit the engine returns, also inside batches and
// sequences, into ExitMsg, so an embedded layout never ends its host.
func wrap(c tea.Cmd) tea.Cmd {
	if c == nil {
		return nil
	}
	return func() tea.Msg {
		msg := c()
		switch v := msg.(type) {
		case tea.QuitMsg:
			return ExitMsg{}
		case tea.BatchMsg:
			out := make(tea.BatchMsg, len(v))
			for i, x := range v {
				out[i] = wrap(x)
			}
			return out
		}
		if msg != nil && reflect.TypeOf(msg) == sequence {
			rv := reflect.ValueOf(msg)
			out := reflect.MakeSlice(rv.Type(), rv.Len(), rv.Len())
			for i := range rv.Len() {
				out.Index(i).Set(reflect.ValueOf(wrap(rv.Index(i).Interface().(tea.Cmd))))
			}
			return out.Interface()
		}
		return msg
	}
}

// Colors is a palette as hex strings; empty fields keep ULTIMATE TUI's own.
type Colors = engine.Colors

// Theme makes the layout use the host's colours (chrome, borders, status
// bar); call it again whenever the host's theme changes.
func (m *Model) Theme(c Colors) {
	name := fmt.Sprintf("host-%p", m)
	engine.SetPalette(name, c)
	m.m.SetTheme(name)
}
