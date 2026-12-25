package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/sysinfo"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// newSystemTabs are the tabs of the System dashboard section, before Tools.
// They share one collection: the dashboard tab receives the messages and
// keeps it current, the section tabs only draw it.
func newSystemTabs(env *Env) []Tab {
	st := &sysState{env: env, cpu: -1, os: sysinfo.Identify()}
	tabs := []Tab{
		&dashTab{st: st},
		&sysTab{st: st, id: "hardware", title: "Hardware"},
		&sysTab{st: st, id: "firmware", title: "Firmware"},
		&sysTab{st: st, id: "software", title: "Software"},
	}
	for _, t := range tabs {
		paneTabs[t.ID()] = t
	}
	registerPanes()
	return append(tabs, &monitorTab{live: tabs[0]})
}

type (
	sysFastMsg struct {
		gen  int
		info *sysinfo.Info
	}
	sysProbeMsg struct {
		gen int
		p   sysinfo.Probes
	}
	sysTickMsg struct{ gen int }
	sysLiveMsg struct {
		gen int
		l   sysinfo.Live
	}
)

// sysState is the collected info shared by the System tabs.
type sysState struct {
	os      sysinfo.OS
	env     *Env
	info    *sysinfo.Info
	gen     int // collection; stale results are dropped
	loading bool
	probing bool
	prev    sysinfo.Live
	cpu     float64 // CPU use between the last two samples, -1 unknown
}

// load collects again: files first, programs after.
func (s *sysState) load() tea.Cmd {
	s.gen++
	g := s.gen
	s.loading = true
	app := s.env.App
	return func() tea.Msg { return sysFastMsg{g, sysinfo.Fast(app.Platform())} }
}

func (s *sysState) ensure() tea.Cmd {
	if s.info == nil && !s.loading {
		return s.load()
	}
	return nil
}

// update handles the collection messages; only the dashboard calls it, so
// each message is applied once.
func (s *sysState) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case sysFastMsg:
		if msg.gen != s.gen {
			return nil
		}
		if old := s.info; old != nil {
			// Keep the slow part until the new probes arrive.
			msg.info.Merge(sysinfo.Probes{Packages: old.Software.Packages, Runtimes: old.Software.Runtimes, ShellVersion: old.Software.ShellVersion})
		}
		s.info, s.loading, s.probing = msg.info, false, true
		info, g := msg.info, msg.gen
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 4*sysinfo.Timeout)
			defer cancel()
			return sysProbeMsg{g, sysinfo.Probe(ctx, info, sysinfo.All)}
		}
	case sysProbeMsg:
		if msg.gen == s.gen && s.info != nil {
			s.info.Merge(msg.p)
			s.probing = false
		}
	}
	return nil
}

// live applies a sample and works out the CPU use since the previous one.
func (s *sysState) live(l sysinfo.Live) {
	if !l.Supported {
		return
	}
	if s.prev.CPU > 0 && l.CPU > s.prev.CPU {
		s.cpu = float64(l.Busy-s.prev.Busy) / float64(l.CPU-s.prev.CPU)
	}
	s.prev = l
	if s.info != nil {
		s.info.Apply(l)
	}
}

func (s *sysState) cpuFrac() float64 {
	if s.cpu >= 0 {
		return max(0, min(1, s.cpu))
	}
	if s.info != nil {
		return s.info.LoadFrac()
	}
	return 0
}

func (s *sysState) waiting() string {
	if s.info == nil {
		return "\n  " + ui.Muted.Render("collecting system info ...")
	}
	return ""
}

// scroller keeps the first visible line of a tall view.
type scroller struct{ top, total, h int }

func (sc *scroller) keys(k string) bool {
	page := max(1, sc.h-1)
	switch k {
	case "up", "k":
		sc.top--
	case "down", "j":
		sc.top++
	case "pgup", "ctrl+b":
		sc.top -= page
	case "pgdown", "ctrl+f", " ":
		sc.top += page
	case "home", "g":
		sc.top = 0
	case "end", "G":
		sc.top = sc.total
	default:
		return false
	}
	sc.clamp()
	return true
}

func (sc *scroller) mouse(m tea.MouseMsg) {
	switch m.Button {
	case tea.MouseButtonWheelUp:
		sc.top -= 3
	case tea.MouseButtonWheelDown:
		sc.top += 3
	}
	sc.clamp()
}

func (sc *scroller) clamp() { sc.top = max(0, min(sc.top, sc.total-sc.h)) }

// view shows h lines of s from the scroll position, cut to w columns, with
// a scrollbar when s is taller.
func (sc *scroller) view(s string, w, h int) string {
	ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
	sc.total, sc.h = len(ls), h
	sc.clamp()
	ls = ls[sc.top:min(len(ls), sc.top+h)]
	for i := range ls {
		ls[i] = ansi.Truncate(ls[i], w, "")
	}
	out := strings.Join(ls, "\n")
	if sc.total > h {
		out = scrollbar(out, w, h, 0, sc.top, h, sc.total)
	}
	return out
}

// groupBox draws one sysinfo group as a box of key/value rows and meters.
func groupBox(g sysinfo.Group, w int) string {
	inner := w - 4
	if len(g.Rows) == 1 && lipgloss.Width(g.Rows[0].Value) > inner-lipgloss.Width(g.Rows[0].Key)-2 {
		return Box(g.Title, ui.Silver.Render(wrapHard(g.Rows[0].Value, inner)), w, false)
	}
	kw := 0
	for _, r := range g.Rows {
		kw = max(kw, lipgloss.Width(r.Key))
	}
	kw = min(kw, max(6, inner/3))
	bw := max(6, min(24, (inner-kw-2)/3))
	var b strings.Builder
	for _, r := range g.Rows {
		v := ui.Silver.Render(r.Value)
		if r.Bar {
			v = ui.Bar(r.Frac, bw) + " " + v
		}
		b.WriteString(ui.Muted.Render(fit(r.Key, kw, false)) + "  " + v + "\n")
	}
	return Box(g.Title, b.String(), w, false)
}

// wrapHard breaks text into lines of at most w columns, splitting words that
// are longer than a line.
func wrapHard(s string, w int) string {
	var out []string
	for _, l := range strings.Split(wrap(s, w), "\n") {
		for w > 0 && lipgloss.Width(l) > w {
			r := []rune(l)
			out = append(out, string(r[:w]))
			l = string(r[w:])
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// layout puts boxes into n columns of width cw, each box into the column
// that is shortest so far.
func layout(boxes []string, n, cw int) string {
	if n <= 1 {
		return strings.Join(boxes, "\n")
	}
	cols := make([][]string, n)
	hs := make([]int, n)
	for _, b := range boxes {
		c := 0
		for i := range hs {
			if hs[i] < hs[c] {
				c = i
			}
		}
		cols[c] = append(cols[c], b)
		hs[c] += strings.Count(b, "\n") + 1
	}
	var blocks []string
	for _, c := range cols {
		if len(c) > 0 {
			blocks = append(blocks, lipgloss.NewStyle().Width(cw).Render(strings.Join(c, "\n")))
		}
	}
	return Columns(1, blocks...)
}

func sysColumns(w int) int {
	switch {
	case w >= 150:
		return 3
	case w >= 90:
		return 2
	}
	return 1
}

// sysTab is one detail section: hardware, firmware or software.
type sysTab struct {
	st        *sysState
	id, title string
	sc        scroller
}

func (t *sysTab) ID() string      { return t.id }
func (t *sysTab) Title() string   { return t.title }
func (t *sysTab) Init() tea.Cmd   { return nil }
func (t *sysTab) Capturing() bool { return false }

func (t *sysTab) SetActive(on bool) tea.Cmd {
	if on {
		return t.st.ensure()
	}
	return nil
}

func (t *sysTab) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.MouseMsg:
		t.sc.mouse(msg)
	case tea.KeyMsg:
		if t.sc.keys(msg.String()) {
			return nil
		}
		if msg.String() == "r" {
			return tea.Batch(t.st.load(), Flash("collecting again ...", false))
		}
	}
	return nil
}

func (t *sysTab) render(w int) string {
	n := sysColumns(w)
	cw := (w - (n - 1)) / n
	var boxes []string
	for _, g := range t.st.info.Groups(t.id) {
		boxes = append(boxes, groupBox(g, cw))
	}
	if t.st.probing && t.id != "firmware" {
		boxes = append(boxes, " "+ui.Muted.Render("probing versions and packages ..."))
	}
	return layout(boxes, n, cw)
}

func (t *sysTab) View(w, h int) string {
	if s := t.st.waiting(); s != "" {
		return s
	}
	out := t.render(w)
	if strings.Count(out, "\n")+1 > h {
		out = t.render(w - 1)
	}
	return t.sc.view(out, w, h)
}

func (t *sysTab) Status() string {
	i := t.st.info
	sep := "  " + ui.G.Sep + "  "
	switch {
	case i == nil:
		return "collecting system info ..."
	case t.id == "hardware":
		h := i.Hardware
		return fmt.Sprintf("%d threads, %s RAM, %d GPU, %d drives, %d interfaces", h.CPU.Threads, ui.Bytes(h.Memory.Total), len(h.GPUs), len(h.Drives), len(h.Network))
	case t.id == "firmware":
		f := i.Firmware
		return strings.Join(nonEmpty(strings.TrimSpace(f.Vendor+" "+f.Product), f.BootMode, prefix("Secure Boot ", f.SecureBoot), prefix("TPM ", f.TPM)), sep)
	}
	return strings.Join(nonEmpty(i.OSName(), i.PackageLine(), fmt.Sprintf("%d runtimes", len(i.Software.Runtimes))), sep)
}

func prefix(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}

func nonEmpty(v ...string) []string {
	var out []string
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func (t *sysTab) Keys() []Hint {
	return []Hint{{"r", "refresh"}, {"pgdown", "page"}, {"home", "top"}, {"end", "bottom"}}
}

var sysHelp = map[string]string{
	"hardware": `The parts of this machine: CPU, memory and swap, GPUs with connected displays, mounted file systems,
drives, network interfaces, batteries and temperature sensors.

Sources: ` + "`/proc/cpuinfo`, `/proc/meminfo`, `/proc/self/mounts` (statfs), `/sys/block`, `/sys/class/drm`, " +
		"`/sys/class/net`, `/sys/class/power_supply`, `/sys/class/hwmon`" + `; GPU names from ` + "`lspci -mm`" + ` when it is installed.`,
	"firmware": `The board and its firmware: vendor and product, chassis, BIOS/UEFI version and date, boot mode, Secure Boot,
TPM, CPU microcode and the kernel command line.

Sources: ` + "`/sys/class/dmi/id`, `/sys/firmware/efi` (efivars), `/sys/class/tpm`, `/proc/cpuinfo`, `/proc/cmdline`" + `.
Placeholder strings vendors leave in DMI ("To be filled by O.E.M.") are hidden.`,
	"software": `What runs here: distribution, kernel, init, libc, locale and time zone; the session (Wayland, X11, tty),
desktop and window manager, terminal, shell and editor; installed package counts per manager and the
language runtimes found in PATH with their versions.

Sources: ` + "`/etc/os-release`" + `, the environment, parent processes, and quick probes (` + "`pacman -Qq`, `dpkg-query`, `rpm -qa`, " +
		"`flatpak list`, `go version`, `python3 --version`, ..." + `), each limited to 2 seconds.`,
}

func (t *sysTab) Help() string {
	return sysHelp[t.id] + `

| Key | Action |
|---|---|
| up/down, j/k, wheel | scroll |
| pgup/pgdown, space | page |
| home/end, g/G | top, bottom |
| r, F5 | collect again |

The same data: ` + "`szmelc fetch " + t.id + "`" + `, or ` + "`szmelc fetch --json`" + `.
Nothing on this tab changes the system.`
}
