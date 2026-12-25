package tui

import (
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
)

// Tab is one page of the TUI. The shell owns the window: header, tab bars,
// footer and overlays (F1 help, F2 settings, ':' palette); a tab only draws
// its content area and reacts to the messages the shell hands it.
//
// Rules every tab follows:
//   - Anything that changes the system runs a szmelc command through Do, so the
//     TUI never does what the CLI does not show and confirm.
//   - Slow work runs in a tea.Cmd, never in Update or View.
//   - Mouse messages arrive with Y relative to the content area (0 = first
//     content line) and X relative to the window.
//   - Keys() lists the footer hints; clicking one sends that key to the tab.
type Tab interface {
	ID() string    // stable id: icons, F1 help, ':' palette ("apps", "daemons", ...)
	Title() string // tab bar label
	// Init runs once, when the TUI starts. Tabs that are slow to load should
	// wait for SetActive(true) instead.
	Init() tea.Cmd
	// SetActive tells the tab it became visible (true) or hidden (false).
	// Periodic refreshes should run only while active.
	SetActive(on bool) tea.Cmd
	// Update gets every message that is not a key or mouse event, and the key
	// and mouse events while the tab is visible and no overlay is open.
	Update(msg tea.Msg) tea.Cmd
	View(w, h int) string
	Help() string // markdown shown under F1, about this tab
	Keys() []Hint
	// Capturing is true while the tab reads text (a filter): the shell then
	// passes every key to it except ctrl+c.
	Capturing() bool
	// Status is the line shown at the bottom left when the shell has no
	// message of its own; "" for none.
	Status() string
}

// Hint is a footer entry: Key is the key name as tea.KeyMsg.String() gives it.
type Hint struct{ Key, Label string }

// Section is a group of tabs, shown as the top bar; its tabs form the second.
type Section struct {
	ID, Title string
	Tabs      []Tab
}

// Env is what tabs get from the shell.
type Env struct {
	App *cli.App
}

// flashMsg shows a message in the footer; danger colours it red.
type flashMsg struct {
	text   string
	danger bool
}

// Flash returns a command that shows a footer message.
func Flash(text string, danger bool) tea.Cmd {
	return func() tea.Msg { return flashMsg{text, danger} }
}

// FinishedMsg is broadcast to every tab when a command started with Do ends,
// so tabs can reload what it may have changed.
type FinishedMsg struct{ Err error }

// Do hands the terminal to a szmelc command and waits for Enter afterwards.
func Do(args ...string) tea.Cmd {
	self, err := os.Executable()
	if err != nil {
		return func() tea.Msg { return FinishedMsg{err} }
	}
	return tea.Exec(&action{exec.Command(self, args...)}, func(err error) tea.Msg { return FinishedMsg{err} })
}

// keyMsg turns a key name back into the message the terminal would send, so
// clicks on hints and buttons go through the same code as typing.
func keyMsg(name string) tea.KeyMsg {
	named := map[string]tea.KeyType{
		"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab,
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
		"backspace": tea.KeyBackspace, "delete": tea.KeyDelete, "f1": tea.KeyF1, "f2": tea.KeyF2, "f9": tea.KeyF9, "f10": tea.KeyF10, "f11": tea.KeyF11, "f12": tea.KeyF12,
		"f5": tea.KeyF5, "ctrl+r": tea.KeyCtrlR,
	}
	if t, ok := named[name]; ok {
		return tea.KeyMsg{Type: t}
	}
	if name == " " || name == "space" {
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
}
