package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/sysinfo"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// liveEvery is how often the dashboard re-reads load, memory and uptime.
const liveEvery = 2 * time.Second

// dashTab is the fetch-style overview: logo, summary, usage meters.
type dashTab struct {
	st     *sysState
	active bool
	tick   int // generation of the live refresh; stale ticks stop
	sc     scroller
}

func (t *dashTab) ID() string      { return "dashboard" }
func (t *dashTab) Title() string   { return "Dashboard" }
func (t *dashTab) Init() tea.Cmd   { return nil }
func (t *dashTab) Capturing() bool { return false }

func liveCmd(gen int) tea.Cmd {
	return func() tea.Msg { return sysLiveMsg{gen, sysinfo.ReadLive()} }
}

func (t *dashTab) SetActive(on bool) tea.Cmd {
	t.active = on
	t.tick++
	if !on {
		return nil
	}
	return tea.Batch(t.st.ensure(), liveCmd(t.tick))
}

func (t *dashTab) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case sysFastMsg, sysProbeMsg:
		return t.st.update(msg)
	case sysTickMsg:
		if msg.gen == t.tick && t.active {
			return liveCmd(msg.gen)
		}
	case sysLiveMsg:
		if msg.gen != t.tick || !t.active {
			return nil
		}
		t.st.live(msg.l)
		if !msg.l.Supported {
			return nil
		}
		g := msg.gen
		return tea.Tick(liveEvery, func(time.Time) tea.Msg { return sysTickMsg{g} })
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

// dropOrder are the summary rows given up first when the window is short;
// the meters below show most of them anyway.
var dropOrder = []string{"Local IP", "Host", "Disk (/)", "Memory", "Terminal", "Packages"}

// head is the logo next to user@host and the summary, without the first
// drop rows of dropOrder.
func (t *dashTab) head(w, drop int) []string {
	i := t.st.info
	logo := w >= sysinfo.LogoWidth+40
	iw := w - 1
	if logo {
		iw = w - sysinfo.LogoWidth - 4
	}
	key := ui.Bold.Inherit(ui.Accent)
	user := key.Render(i.Host.User) + ui.Muted.Render("@") + key.Render(i.Host.Hostname)
	info := []string{user, ui.Line.Render(strings.Repeat(rule(), min(iw, lipgloss.Width(user))))}
	gone := map[string]bool{}
	for _, k := range dropOrder[:min(drop, len(dropOrder))] {
		gone[k] = true
	}
	rows := i.Summary()
	kw := 0
	for _, r := range rows {
		kw = max(kw, lipgloss.Width(r.Key))
	}
	for _, r := range rows {
		if r.Value != "" && !gone[r.Key] {
			info = append(info, key.Render(pad(r.Key, kw))+"  "+ansi.Truncate(r.Value, max(1, iw-kw-2), "…"))
		}
	}
	if drop <= len(dropOrder) {
		info = append(info, "")
	}
	info = append(info, sysinfo.Swatch(max(1, min(3, iw/8))))
	if !logo {
		return prefixAll(" ", info)
	}
	art := sysinfo.OSLogo(t.st.os, ui.G.Name == "ascii")
	top := max(0, (len(info)-len(art))/2)
	var out []string
	for n := 0; n < max(len(info), len(art)+top); n++ {
		l := strings.Repeat(" ", sysinfo.LogoWidth)
		if k := n - top; k >= 0 && k < len(art) {
			l = art[k]
		}
		r := ""
		if n < len(info) {
			r = info[n]
		}
		out = append(out, " "+l+"   "+r)
	}
	return out
}

// rule is the line drawing character of the glyph set.
func rule() string {
	if ui.G.Name == "ascii" {
		return "-"
	}
	return "─"
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func prefixAll(p string, ls []string) []string {
	for i := range ls {
		ls[i] = p + ls[i]
	}
	return ls
}

// gauge is one usage meter.
type gauge struct {
	name, value string
	frac        float64
}

func (t *dashTab) gauges() []gauge {
	i := t.st.info
	cpu := t.st.cpuFrac()
	load := ""
	if len(i.Host.Load) > 0 {
		load = fmt.Sprintf("  load %.2f", i.Host.Load[0])
	}
	m := i.Hardware.Memory
	var g []gauge
	if t.st.cpu >= 0 || load != "" {
		g = append(g, gauge{"CPU", fmt.Sprintf("%d%%%s", pct(cpu), load), cpu})
	}
	if m.Total > 0 {
		g = append(g, gauge{"Memory", short(m.Used, m.Total), ratio(m.Used, m.Total)})
	}
	if m.SwapTotal > 0 {
		g = append(g, gauge{"Swap", short(m.SwapUsed, m.SwapTotal), ratio(m.SwapUsed, m.SwapTotal)})
	}
	if r := i.RootMount(); r != nil {
		g = append(g, gauge{"Disk /", short(r.Used, r.Size), ratio(r.Used, r.Size)})
	}
	for _, b := range i.Hardware.Batteries {
		g = append(g, gauge{"Battery", fmt.Sprintf("%d%%  %s", b.Capacity, strings.ToLower(b.Status)), float64(b.Capacity) / 100})
	}
	return g
}

func pct(f float64) int { return int(f*100 + 0.5) }

func ratio(a, b uint64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func short(used, total uint64) string {
	if total == 0 {
		return "-"
	}
	u, t := ui.Bytes(used), ui.Bytes(total)
	if us, unit, ok := strings.Cut(u, " "); ok && strings.HasSuffix(t, " "+unit) {
		u = us
	}
	return fmt.Sprintf("%d%%  %s / %s", pct(ratio(used, total)), u, t)
}

// gaugeLine is a meter on one line of width w: a label of lw columns, the
// bar, then the value, which gets vw columns before the bar shrinks.
func gaugeLine(g gauge, w, lw, vw int) string {
	bw := max(6, min(30, w-lw-2-vw))
	return ui.Muted.Render(fit(g.name, lw, false)) + " " + ui.Bar(g.frac, bw) + " " + fit(g.value, w-lw-2-bw, false)
}

func valueWidth(gs []gauge) int {
	vw := 0
	for _, g := range gs {
		vw = max(vw, lipgloss.Width(g.value))
	}
	return vw
}

// gaugeRows lays meters out in cols columns inside width w.
func gaugeRows(gs []gauge, cols, w int) string {
	cw := (w - 3*(cols-1)) / cols
	vw := valueWidth(gs)
	var lines []string
	for n := 0; n < len(gs); n += cols {
		var cells []string
		for _, g := range gs[n:min(len(gs), n+cols)] {
			cells = append(cells, fit(gaugeLine(g, cw, 7, vw), cw, false))
		}
		lines = append(lines, strings.Join(cells, "   "))
	}
	return strings.Join(lines, "\n")
}

// gaugeCards draws each meter as a small box, cols to a row.
func gaugeCards(gs []gauge, cols, w int) string {
	cw := (w - (cols - 1)) / cols
	var rows []string
	for n := 0; n < len(gs); n += cols {
		var cards []string
		for _, g := range gs[n:min(len(gs), n+cols)] {
			inner := cw - 4
			cards = append(cards, Box(g.name, ui.Bar(g.frac, inner)+"\n"+ui.Silver.Render(fit(g.value, inner, false)), cw, false))
		}
		rows = append(rows, Columns(1, cards...))
	}
	return strings.Join(rows, "\n")
}

// extras are the boxes shown when the window has room: network, file
// systems, sensors; each at most rows+2 lines high and cw wide.
func (t *dashTab) extras(cw, rows int) []string {
	i := t.st.info
	if rows < 1 {
		return nil
	}
	var boxes []string
	var net, sen [][2]string
	for _, n := range i.Hardware.Network {
		if n.Up && !n.Virtual && len(n.IPv4)+len(n.IPv6) > 0 && len(net) < rows {
			net = append(net, [2]string{n.Name, strings.Join(append(append([]string{}, n.IPv4...), n.IPv6...), " ")})
		}
	}
	if len(net) > 0 {
		boxes = append(boxes, Box("Network", KV(net), cw, false))
	}
	if ms := i.Hardware.Mounts[:min(rows, len(i.Hardware.Mounts))]; len(ms) > 1 {
		var gs []gauge
		lw := 0
		for _, m := range ms {
			gs = append(gs, gauge{m.Path, short(m.Used, m.Size), ratio(m.Used, m.Size)})
			lw = max(lw, min(16, lipgloss.Width(m.Path)))
		}
		var fs []string
		for _, g := range gs {
			fs = append(fs, gaugeLine(g, cw-4, lw, valueWidth(gs)))
		}
		boxes = append(boxes, Box("File systems", strings.Join(fs, "\n"), cw, false))
	}
	for _, s := range i.Hardware.Sensors {
		if len(sen) < rows {
			sen = append(sen, [2]string{strings.TrimSpace(s.Chip + " " + s.Label), fmt.Sprintf("%.0f °C", s.Celsius)})
		}
	}
	if len(sen) > 0 {
		boxes = append(boxes, Box("Sensors", KV(sen), cw, false))
	}
	return boxes
}

// indent shifts every line of s right by one column.
func indent(s string) string {
	if s == "" {
		return ""
	}
	return " " + strings.ReplaceAll(s, "\n", "\n ")
}

func lines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func (t *dashTab) render(w, h int) string {
	gs := t.gauges()
	join := func(parts ...string) string { return strings.Join(nonEmpty(parts...), "\n") }
	head := t.head(w, 0)
	top := strings.Join(head, "\n")
	if len(gs) == 0 {
		return join(top, " ", "  "+ui.Muted.Render("Usage meters are "+or(t.st.info.Missing, "not available here")+"."))
	}
	// Wide: the extra boxes stand next to the summary.
	side := w >= 150
	if side {
		hw := 0
		for _, l := range head {
			hw = max(hw, min(lipgloss.Width(l), sysinfo.LogoWidth+4+70))
		}
		rw := w - hw - 3
		var stack []string
		left := len(head)
		for _, b := range t.extras(rw, max(1, min(6, len(head)/3))) {
			if lines(b) <= left {
				stack = append(stack, b)
				left -= lines(b)
			}
		}
		if len(stack) > 0 {
			for k := range head {
				head[k] = fit(head[k], hw, false)
			}
			top = Columns(2, strings.Join(head, "\n"), strings.Join(stack, "\n"))
		}
	}
	perRow := max(1, min(len(gs), (w-1)/38))
	rows := (len(gs) + perRow - 1) / perRow
	cols := (len(gs) + rows - 1) / rows
	if cards := gaugeCards(gs, cols, w-1); lines(top)+1+lines(cards) <= h {
		body := join(top, " ", indent(cards))
		if room := h - lines(body) - 1; !side && w >= 100 && room >= 3 {
			n := min(3, max(1, (w-2)/45))
			if ex := t.extras((w-2-(n-1))/n, room-2); len(ex) > 0 {
				body = join(body, indent(Columns(1, ex[:min(n, len(ex))]...)))
			}
		}
		return body
	}
	boxed := Box(ui.Icon("dashboard")+"Usage", gaugeRows(gs, perRow, w-5), w-1, false)
	for drop := 0; drop <= len(dropOrder)+1; drop++ {
		top = strings.Join(t.head(w, drop), "\n")
		if lines(top)+lines(boxed) <= h {
			return join(top, indent(boxed))
		}
	}
	return join(top, gaugeRows(gs, perRow, w-1))
}

func (t *dashTab) View(w, h int) string {
	if s := t.st.waiting(); s != "" {
		return s
	}
	out := t.render(w, h)
	if lines(out) > h {
		out = t.render(w-1, h)
	}
	return t.sc.view(out, w, h)
}

func (t *dashTab) Status() string {
	i := t.st.info
	if i == nil {
		return "collecting system info ..."
	}
	load := ""
	if len(i.Host.Load) == 3 {
		load = fmt.Sprintf("load %.2f %.2f %.2f", i.Host.Load[0], i.Host.Load[1], i.Host.Load[2])
	}
	mem := ""
	if m := i.Hardware.Memory; m.Total > 0 {
		mem = fmt.Sprintf("memory %d%%", pct(ratio(m.Used, m.Total)))
	}
	s := strings.Join(nonEmpty(i.OSName(), prefix("up ", sysinfo.Uptime(i.Host.Uptime)), load, mem), "  "+ui.G.Sep+"  ")
	if t.st.probing {
		s += "  " + ui.G.Sep + "  probing ..."
	}
	return s
}

func (t *dashTab) Keys() []Hint { return []Hint{{"r", "refresh"}} }

func (t *dashTab) Help() string {
	return `A fetch-style overview of this machine: the Szmelc mark next to user@host, OS, kernel, uptime,
packages, shell, desktop, terminal, CPU, GPU, memory and root disk; below it meters for CPU use,
memory, swap, the root file system and batteries, and on wide windows network, file systems and
sensors. CPU use, load, memory, uptime and batteries refresh every 2 seconds while this tab is open.

| Key | Action |
|---|---|
| up/down, wheel | scroll, when the window is too small |
| r, F5 | collect everything again |

The colour strip shows the current theme (F2 to change it). The same view on the command line:
` + "`szmelc fetch`" + `; details in the Hardware, Firmware and Software tabs or ` + "`szmelc fetch all`" + `.
Data comes from ` + "`/proc`, `/sys`" + `, the environment and short version probes; nothing here changes the system.`
}
