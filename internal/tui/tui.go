// Package tui is the interactive view: one list of Szmelc software and a few
// keys. Every action runs the matching szmelc command in the same terminal, so
// the TUI can do nothing the CLI does not show and confirm.
package tui

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

type loaded struct {
	list []apps.Status
	err  error
}

type finished struct{ err error }

type model struct {
	load      func() ([]apps.Status, error)
	all       []apps.Status
	cur, top  int
	w, h      int
	filter    string
	typing    bool
	installed bool // only installed ones
	help      bool
	busy      bool
	msg       string
}

// Run opens the TUI.
func Run(a *cli.App) error {
	m := model{load: a.Statuses, busy: true, w: 80, h: 24}
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

func (m model) reload() tea.Cmd {
	return func() tea.Msg { l, err := m.load(); return loaded{l, err} }
}

func (m model) Init() tea.Cmd { return m.reload() }

func (m model) view() []apps.Status {
	var out []apps.Status
	f := strings.ToLower(m.filter)
	for _, s := range m.all {
		if (!m.installed || s.Installed()) && strings.Contains(strings.ToLower(s.Name+" "+s.App.Desc), f) {
			out = append(out, s)
		}
	}
	return out
}

// do hands the terminal to a szmelc command and waits for Enter afterwards.
func do(args ...string) tea.Cmd {
	self, err := os.Executable()
	if err != nil {
		return func() tea.Msg { return finished{err} }
	}
	return tea.Exec(&action{exec.Command(self, args...)}, func(err error) tea.Msg { return finished{err} })
}

type action struct{ *exec.Cmd }

func (a *action) SetStdin(r io.Reader)  { a.Stdin = r }
func (a *action) SetStdout(w io.Writer) { a.Stdout = w }
func (a *action) SetStderr(w io.Writer) { a.Stderr = w }
func (a *action) Run() error {
	fmt.Fprint(a.Stdout, "\033[H\033[2J") // the normal screen still shows the previous action
	err := a.Cmd.Run()
	fmt.Fprint(a.Stdout, "\n"+ui.Muted.Render("  Press Enter to return"))
	b := make([]byte, 1)
	for {
		if n, rerr := a.Stdin.Read(b); rerr != nil || n > 0 && (b[0] == '\n' || b[0] == '\r') {
			return err
		}
	}
}

func (m model) rows() int { return max(1, m.h-6) }

func (m *model) move(d int) {
	n := len(m.view())
	m.cur = max(0, min(n-1, m.cur+d))
	if m.cur < m.top {
		m.top = m.cur
	}
	if m.cur >= m.top+m.rows() {
		m.top = m.cur - m.rows() + 1
	}
	m.top = max(0, min(m.top, n-m.rows()))
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.move(0)
	case loaded:
		m.busy = false
		if msg.err != nil {
			m.msg = msg.err.Error()
		} else {
			m.all = msg.list
		}
		m.move(0)
	case finished:
		m.busy, m.msg = true, ""
		if msg.err != nil {
			m.msg = "the last command did not succeed"
		}
		return m, m.reload()
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if k.String() == "ctrl+c" {
		return m, tea.Quit
	}
	if m.typing {
		switch k.Type {
		case tea.KeyEnter:
			m.typing = false
		case tea.KeyEsc:
			m.typing, m.filter = false, ""
		case tea.KeyBackspace:
			if r := []rune(m.filter); len(r) > 0 {
				m.filter = string(r[:len(r)-1])
			}
		case tea.KeyRunes, tea.KeySpace:
			m.filter += string(k.Runes)
		}
		m.cur, m.top = 0, 0
		return m, nil
	}
	if m.help {
		m.help = false
		return m, nil
	}
	var s apps.Status
	if v := m.view(); m.cur < len(v) {
		s = v[m.cur]
	}
	m.msg = ""
	switch k.String() {
	case "q":
		return m, tea.Quit
	case "esc":
		if m.filter == "" && !m.installed {
			return m, tea.Quit
		}
		m.filter, m.installed = "", false
		m.move(0)
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "pgup":
		m.move(-m.rows())
	case "pgdown":
		m.move(m.rows())
	case "home", "g":
		m.move(-len(m.all))
	case "end", "G":
		m.move(len(m.all))
	case "/":
		m.typing = true
	case "tab":
		m.installed, m.cur, m.top = !m.installed, 0, 0
	case "?":
		m.help = true
	case "r":
		m.busy = true
		return m, m.reload()
	case "s":
		return m, do("detect")
	case "U":
		return m, do("update")
	case "enter", "i", "u", "x", " ":
		return m.act(k.String(), s)
	}
	return m, nil
}

func (m model) act(key string, s apps.Status) (tea.Model, tea.Cmd) {
	self := s.Name == "szmelc"
	switch {
	case s.Name == "" || m.busy:
	case key == "enter" && !self:
		return m, do("info", s.Name)
	case key == "i" && self && s.Via == "session":
		return m, do("install", "--user")
	case key == "i" && !s.Installed():
		return m, do("install", s.Name)
	case key == "i":
		m.msg = s.Name + " is already installed"
	case key == "u" && s.Update:
		return m, do("update", s.Name)
	case key == "u":
		m.msg = s.Name + " has no update"
	case key == "x" && s.Installed() && s.Via != "session":
		return m, do("uninstall", s.Name)
	case key == " " && s.Installed() && !self:
		return m, do("toggle", s.Name)
	case key != "enter":
		m.msg = s.Name + " is not installed"
	}
	return m, nil
}

const helpText = `
  up/down, j/k   move                 i       install
  /              filter               u       update this app
  tab            installed only       U       update everything
  enter          details              space   switch on or off
  s              this system          x       uninstall
  r              refresh              q, esc  quit

  Every action shows its commands and asks before changing anything.

  Press any key to return`

func (m model) View() string {
	var b strings.Builder
	title := ui.Title.Render("Szmelc Core") + " " + ui.Muted.Render(cli.Version)
	switch {
	case m.busy:
		title += ui.Muted.Render("  checking versions ...")
	case m.installed:
		title += ui.Silver.Render("  installed only")
	}
	b.WriteString(title + "\n\n")
	if m.help {
		b.WriteString(strings.TrimPrefix(helpText, "\n"))
		return clip(b.String(), m.w, m.h)
	}
	v := m.view()
	nameW := 0
	for _, s := range m.all {
		nameW = max(nameW, lipgloss.Width(s.Name))
	}
	for i := m.top; i < min(len(v), m.top+m.rows()); i++ {
		s := v[i]
		mark := "·"
		switch {
		case s.Update:
			mark = "↑"
		case s.Off:
			mark = "○"
		case s.Installed():
			mark = "✓"
		}
		name := s.Name + strings.Repeat(" ", nameW-lipgloss.Width(s.Name))
		desc := ui.Cut(s.App.Desc, m.w-nameW-8)
		if i == m.cur {
			line := fmt.Sprintf(" %s %s  %s", mark, name, desc)
			b.WriteString(ui.Selected.Render(line+strings.Repeat(" ", max(0, m.w-lipgloss.Width(line)))) + "\n")
			continue
		}
		if s.Installed() {
			mark, name = ui.Accent.Render(mark), ui.Accent.Render(name)
		} else {
			mark = ui.Muted.Render(mark)
		}
		fmt.Fprintf(&b, " %s %s  %s\n", mark, name, desc)
	}
	if len(v) == 0 && !m.busy {
		b.WriteString(ui.Muted.Render("  nothing matches") + "\n")
	}
	for n := max(1, len(v)); n < m.rows(); n++ {
		b.WriteString("\n")
	}
	b.WriteString("\n")
	switch {
	case m.typing || m.filter != "" && m.msg == "":
		cursor := ""
		if m.typing {
			cursor = "█"
		}
		b.WriteString(" /" + m.filter + cursor)
	case m.msg != "":
		b.WriteString(" " + ui.Danger.Render(m.msg))
	case m.cur < len(v) && v[m.cur].Installed():
		b.WriteString(" " + cli.Versions(v[m.cur]) + "  " + cli.Note(v[m.cur]))
	case m.cur < len(v):
		b.WriteString(ui.Muted.Render(" not installed"))
	}
	b.WriteString("\n" + ui.Muted.Render(" i install  u update  x uninstall  space on/off  / filter  tab installed  ? help  q quit"))
	return clip(b.String(), m.w, m.h)
}

// clip keeps every line inside the window, so a narrow terminal cuts instead of
// wrapping and scrolling.
func clip(s string, w, h int) string {
	ls := strings.Split(s, "\n")
	ls = ls[:min(len(ls), max(1, h))]
	st := lipgloss.NewStyle().MaxWidth(max(1, w))
	for i := range ls {
		ls[i] = st.Render(ls[i])
	}
	return strings.Join(ls, "\n")
}
