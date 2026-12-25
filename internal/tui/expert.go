package tui

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/sysinfo"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// expert is the state of the expert panel (F2 twice). Nothing in it is
// saved: debug helpers and harmless jokes for this session only.
type expert struct {
	frames, echo, rainbow, cake, walk bool
	faraon                            bool
	lastKey                           string
	frame                             time.Duration // time of the last View
	msgs                              []string      // newest last, at most 50
	count                             int           // messages since the last second
	rate                              int           // messages per second
	since                             time.Time
	walkX, konami, hue                int
	real                              sysinfo.OS // the system, while previewing others
	preview                           int        // 0 = the real system
}

// konamiCode unlocks Faraon mode.
var konamiCode = []string{"up", "up", "down", "down", "left", "right", "left", "right", "b", "a"}

var pythonQuotes = []string{
	"Nobody expects the Spanish Inquisition!",
	"It's just a flesh wound.",
	"We are the knights who say... Ni!",
	"And now for something completely different.",
	"Your mother was a hamster and your father smelt of elderberries.",
	"Always look on the bright side of life.",
	"This parrot is no more. It has ceased to be.",
	"Ni! Bring us a shrubbery!",
	"I fart in your general direction.",
	"What is the airspeed velocity of an unladen swallow?",
}

// walker is the Ministry of Silly Walks, two frames.
var walker = []string{"┌o┘", "└o┐"}

type expertTick struct{}

func expertTickCmd() tea.Cmd {
	return tea.Tick(150*time.Millisecond, func(time.Time) tea.Msg { return expertTick{} })
}

// note records a message for the log and the rate.
func (e *expert) note(msg tea.Msg) {
	if _, tick := msg.(expertTick); tick {
		return
	}
	e.count++
	if time.Since(e.since) >= time.Second {
		e.rate, e.count, e.since = e.count, 0, time.Now()
	}
	e.msgs = append(e.msgs, time.Now().Format("15:04:05.000")+" "+fmt.Sprintf("%T", msg))
	if len(e.msgs) > 50 {
		e.msgs = e.msgs[len(e.msgs)-50:]
	}
}

// key watches every key for the echo and the Konami code; it reports true
// when the code is complete.
func (e *expert) key(s string) bool {
	e.lastKey = s
	if s == konamiCode[e.konami] {
		e.konami++
	} else if s == konamiCode[0] {
		e.konami = 1
	} else {
		e.konami = 0
	}
	if e.konami == len(konamiCode) {
		e.konami = 0
		return true
	}
	return false
}

// animated reports whether a tick has to keep running.
func (e *expert) animated() bool { return e.walk || e.rainbow }

// status is what the expert helpers add to the status line.
func (e *expert) status() string {
	var p []string
	if e.frames {
		p = append(p, fmt.Sprintf("frame %s · %d msg/s", e.frame.Round(10*time.Microsecond), e.rate))
	}
	if e.echo && e.lastKey != "" {
		p = append(p, "key "+e.lastKey)
	}
	return strings.Join(p, " · ")
}

// decorate adds the jokes to the header line.
func (e *expert) decorate(name string) string {
	if e.cake {
		name = "🍰 " + name
	}
	if e.faraon {
		name = "𓂀 " + name
	}
	return name
}

// logoColours are the gradient ends of the header logo.
func (e *expert) logoColours() (string, string) {
	if !e.rainbow {
		return ui.Current.Mark, ui.Current.Accent
	}
	return hex(e.hue), hex(e.hue + 120)
}

// hex is a bright colour at hue h degrees.
func hex(h int) string { return fmt.Sprintf("#%06x", hsv(float64((h%360+360)%360))) }

// hsv turns a hue (s = v = 1) into 0xRRGGBB.
func hsv(h float64) int {
	x := 1 - abs(mod(h/60, 2)-1)
	var r, g, b float64
	switch {
	case h < 60:
		r, g = 1, x
	case h < 120:
		r, g = x, 1
	case h < 180:
		g, b = 1, x
	case h < 240:
		g, b = x, 1
	case h < 300:
		r, b = x, 1
	default:
		r, b = 1, x
	}
	return int(r*255)<<16 | int(g*255)<<8 | int(b*255)
}

func abs(f float64) float64    { return max(f, -f) }
func mod(a, b float64) float64 { return a - b*float64(int(a/b)) }

// expertItem is one line of the expert panel.
type expertItem struct {
	label, desc string
	on          func(e *expert) *bool // a switch, or nil for a button
	press       func(m *model) tea.Cmd
}

var expertItems = []expertItem{
	{label: "Frame stats", desc: "render time and messages per second in the status line", on: func(e *expert) *bool { return &e.frames }},
	{label: "Key echo", desc: "the name of every key in the status line", on: func(e *expert) *bool { return &e.echo }},
	{label: "Message log", desc: "the last messages the TUI handled", press: func(m *model) tea.Cmd { m.over = &msgLogView{}; return nil }},
	{label: "Reload monitors", desc: "read the F11 layouts again (szmelc monitor new, edits)", press: func(m *model) tea.Cmd { return m.reloadMonitors() }},
	{label: "Dump state", desc: "terminal, views, tabs and the message log to a file", press: dumpState},
	{label: "OS preview", desc: "the OS view as another system: its logo and colours (cycles)", press: previewOS},
	{label: "Colour profile", desc: "truecolor, 256, 16 colours, none (cycles, this session)", press: cycleProfile},
	{label: "Rainbow logo", desc: "the header logo cycles through the colours", on: func(e *expert) *bool { return &e.rainbow }},
	{label: "Sernik mode", desc: "a cheesecake in front of the logo", on: func(e *expert) *bool { return &e.cake }},
	{label: "Silly walk", desc: "the Ministry of Silly Walks crosses the header", on: func(e *expert) *bool { return &e.walk }},
	{label: "Quote", desc: "a line from Monty Python", press: func(*model) tea.Cmd {
		return Flash("“"+pythonQuotes[rand.IntN(len(pythonQuotes))]+"”", false)
	}},
}

// expertView is the expert control panel.
type expertView struct{ cur int }

func (v *expertView) update(m *model, msg tea.Msg) (bool, tea.Cmd) {
	n := len(expertItems)
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return false, nil
	}
	switch k.String() {
	case "esc", "q", "f2":
		return true, nil
	case "up", "k":
		v.cur = (v.cur - 1 + n) % n
	case "down", "j", "tab":
		v.cur = (v.cur + 1) % n
	case "enter", " ", "left", "right", "h", "l":
		it := expertItems[v.cur]
		if it.on != nil {
			p := it.on(m.ex)
			*p = !*p
			if *p && m.ex.animated() && (it.label == "Rainbow logo" || it.label == "Silly walk") {
				return false, expertTickCmd()
			}
			return false, nil
		}
		return false, it.press(m)
	}
	return false, nil
}

func (v *expertView) view(m *model, w, h int, z *zones) string {
	bw := min(w-2, 90)
	inner := bw - 4
	var lines []string
	lines = append(lines, ui.Bold.Inherit(ui.Silver).Render("Debug and extras · this session only, nothing is saved"))
	for i, it := range expertItems {
		mark := ui.Muted.Render("  ·  ")
		if it.on != nil {
			mark = ui.Muted.Render(" off ")
			if *it.on(m.ex) {
				mark = ui.Accent.Render(" on  ")
			}
		}
		row := pad(it.label, 14) + mark + ui.Muted.Render(it.desc)
		if i == v.cur {
			row = ui.Selected.Render(pad(it.label, 14)) + mark + ui.Silver.Render(it.desc)
		}
		lines = append(lines, ansiCut(row, inner))
		z.add(2, len(lines), row, "item:"+fmt.Sprint(i))
	}
	lines = append(lines, "", ui.Bold.Inherit(ui.Silver).Render("Terminal"))
	for _, kv := range termInfo(m) {
		lines = append(lines, ansiCut(ui.Muted.Render(pad(kv[0], 12))+kv[1], inner))
	}
	lines = append(lines, "", ui.Key.Render("↑↓")+ui.Muted.Render(" choose  ")+ui.Key.Render("enter")+ui.Muted.Render(" toggle  ")+
		ui.Key.Render("esc")+ui.Muted.Render(" close   psst: ↑↑↓↓←→←→ b a"))
	return Box("Expert mode · F2 F2", strings.Join(lines, "\n"), bw, true)
}

// termInfo describes the terminal and the build.
func termInfo(m *model) [][2]string {
	prof := map[int]string{0: "truecolor", 1: "256 colours", 2: "16 colours", 3: "no colour"}[int(lipgloss.ColorProfile())]
	return [][2]string{
		{"TERM", os.Getenv("TERM") + " " + os.Getenv("COLORTERM")},
		{"colours", prof + " · theme " + or(m.env.App.Option("theme"), "szmelc") + " · glyphs " + ui.G.Name},
		{"size", fmt.Sprintf("%d x %d", m.w, m.h)},
		{"system", m.os.ID + " " + m.os.Color + " · " + runtime.GOOS + "/" + runtime.GOARCH + " · " + runtime.Version()},
		{"szmelc", cli.Version + " · " + cli.ConfigPath()},
	}
}

// previewOS shows the next known system in the OS view; after the last one
// the real system comes back.
func previewOS(m *model) tea.Cmd {
	if m.ex.real.ID == "" {
		m.ex.real = m.os
	}
	all := sysinfo.KnownOS()
	m.ex.preview = (m.ex.preview + 1) % (len(all) + 1)
	o := m.ex.real
	if m.ex.preview > 0 {
		o = all[m.ex.preview-1]
	}
	m.os = o
	if d, ok := paneTabs["dashboard"].(*dashTab); ok {
		d.st.os = o
	}
	m.applyTheme()
	return Flash("OS view as "+or(o.Name, o.ID)+" "+o.Color+" (F12 to look)", false)
}

// cycleProfile steps the colour profile, for checking how the TUI degrades.
func cycleProfile(m *model) tea.Cmd {
	p := (lipgloss.ColorProfile() + 1) % 4
	lipgloss.SetColorProfile(p)
	m.applyTheme()
	return Flash("colour profile: "+map[int]string{0: "truecolor", 1: "256 colours", 2: "16 colours", 3: "no colour"}[int(p)], false)
}

// dumpState writes what a bug report needs.
func dumpState(m *model) tea.Cmd {
	d := os.Getenv("XDG_STATE_HOME")
	if d == "" {
		h, _ := os.UserHomeDir()
		d = filepath.Join(h, ".local", "state")
	}
	d = filepath.Join(d, "szmelc-core")
	var b strings.Builder
	for _, kv := range termInfo(m) {
		fmt.Fprintf(&b, "%-10s %s\n", kv[0], kv[1])
	}
	for i, v := range m.views {
		fmt.Fprintf(&b, "view %s %s:", viewKeys[i], v.sections[0].Title)
		for _, t := range v.sections[0].Tabs {
			fmt.Fprintf(&b, " %s", t.ID())
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "current: view %d tab %s\n\nmessages:\n%s\n", m.mode, m.cur().ID(), strings.Join(m.ex.msgs, "\n"))
	f := filepath.Join(d, "debug-"+time.Now().Format("20060102-150405")+".txt")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return Flash(err.Error(), true)
	}
	if err := os.WriteFile(f, []byte(b.String()), 0o644); err != nil {
		return Flash(err.Error(), true)
	}
	return Flash("state written to "+f, false)
}

// msgLogView shows the message log.
type msgLogView struct{}

func (v *msgLogView) update(m *model, msg tea.Msg) (bool, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc", "q", "enter", "f2":
			m.over = &expertView{cur: 2}
			return false, nil
		}
	}
	return false, nil
}

func (v *msgLogView) view(m *model, w, h int, z *zones) string {
	n := max(1, h-6)
	l := m.ex.msgs[max(0, len(m.ex.msgs)-n):]
	l = append(append([]string(nil), l...), "", ui.Muted.Render("esc back"))
	return Box("Message log · newest last", strings.Join(l, "\n"), min(w-2, 90), true)
}
