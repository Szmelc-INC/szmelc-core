package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// stubTab holds the place of a tab that is not written yet.
type stubTab struct{ id, title, text string }

func (t *stubTab) ID() string             { return t.id }
func (t *stubTab) Title() string          { return t.title }
func (t *stubTab) Init() tea.Cmd          { return nil }
func (t *stubTab) SetActive(bool) tea.Cmd { return nil }
func (t *stubTab) Update(tea.Msg) tea.Cmd { return nil }
func (t *stubTab) View(w, h int) string   { return "\n  " + ui.Muted.Render(t.text) }
func (t *stubTab) Help() string           { return t.text }
func (t *stubTab) Keys() []Hint           { return nil }
func (t *stubTab) Capturing() bool        { return false }
func (t *stubTab) Status() string         { return "" }
