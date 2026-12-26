package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// The setup wizard (szmelc wizard): a few pages that only collect choices;
// the CLI carries them out once the UI is closed (cli.RunWizard).

const (
	wInfo = iota
	wToggle
	wChoice
)

type wizItem struct {
	kind        int
	key         string // what it sets: core, shell, saur, launchers, fix, app:NAME
	label, desc string
	on          bool
	val         string
	vals        []string
}

func (it wizItem) selectable() bool { return it.kind != wInfo }

type wizPage struct {
	title, intro string
	items        []wizItem
}

type wizard struct {
	pages          []wizPage
	page, cur, top int
	w, h           int
	launchers0     string
	done           bool
}

func runWizard(a *cli.App) error {
	fmt.Fprintln(a.Out, ui.Muted.Render("  looking at this system ..."))
	d, err := a.WizardData()
	if err != nil {
		return err
	}
	final, err := tea.NewProgram(newWizard(d), tea.WithAltScreen()).Run()
	if err != nil {
		return err
	}
	w, ok := final.(*wizard)
	if !ok || !w.done {
		fmt.Fprintln(a.Out, "  wizard closed, nothing was changed")
		return nil
	}
	return a.RunWizard(cli.WizardCommands(w.choice()))
}

func info(label, desc string) wizItem { return wizItem{kind: wInfo, label: label, desc: desc} }

func newWizard(d *cli.WizardData) *wizard {
	p := d.System
	w := &wizard{w: 80, h: 24, launchers0: d.Launchers}

	// System
	sys := []wizItem{info("System", strings.TrimSpace(p.Name+" "+p.Version)+", "+p.OS+"/"+p.Arch)}
	if p.Kernel != "" {
		sys = append(sys, info("Kernel", p.Kernel+" "+p.Init))
	}
	rights := "a normal user"
	switch {
	case d.Admin && runtime.GOOS == "windows":
		rights = "Administrator"
	case d.Admin:
		rights = "root"
	case runtime.GOOS == "windows":
		rights += "; szmelc asks for Administrator (UAC) when a step needs it"
	case p.Elevate != "":
		rights += "; becomes root with " + p.Elevate + " when a step needs it"
	default:
		rights += "; no sudo, doas or the like found: only installs for you work"
	}
	sys = append(sys, info("Rights", rights))
	var mgrs []string
	for _, m := range p.Managers {
		n := m.Name
		if n == p.PrimaryMgr {
			n += " (main)"
		}
		mgrs = append(mgrs, n)
	}
	sys = append(sys, info("Packages", orNone(strings.Join(mgrs, ", "))))
	tools := strings.Join(d.Tools, " ")
	if len(d.Lacking) > 0 {
		tools += ui.Muted.Render("  missing: " + strings.Join(d.Lacking, " ") + " (installed when an app needs them)")
	}
	sys = append(sys, info("Tools", tools))
	core := "only a temporary copy runs: installing it comes later in this wizard"
	if d.Core != "" {
		core = d.Core
	}
	sys = append(sys, info("Szmelc", core))
	w.pages = append(w.pages, wizPage{title: "System", intro: "What szmelc found here. Nothing changes until the last page.", items: sys})

	// Checks
	var checks []wizItem
	fixable := false
	for _, f := range d.Findings {
		mark := ui.Accent.Render("✓")
		desc := ui.Muted.Render(f.Detail)
		if !f.OK {
			mark, desc = ui.Danger.Render("✗"), f.Detail
		}
		if f.Hint != "" {
			desc += ui.Muted.Render(" → " + f.Hint)
		}
		checks = append(checks, info(mark+" "+f.Name, desc))
		fixable = fixable || f.Fixable()
	}
	intro := "Everything is in order."
	if fixable {
		intro = "Some things are broken; szmelc fix can repair them."
		checks = append([]wizItem{{kind: wToggle, key: "fix", label: "Repair them", desc: "szmelc fix, after the other picks", on: true}}, checks...)
	} else if slices.ContainsFunc(d.Findings, func(f cli.Finding) bool { return !f.OK }) {
		intro = "Some things need you: see the hints."
	}
	w.pages = append(w.pages, wizPage{title: "Checks", intro: intro, items: checks})

	// Apps
	var list []wizItem
	for _, a := range d.Apps {
		if a.Installed {
			list = append(list, info(ui.Accent.Render("✓")+" "+a.Title, ui.Muted.Render("installed")))
			continue
		}
		list = append(list, wizItem{kind: wToggle, key: "app:" + a.Name, label: a.Title, desc: a.Desc})
	}
	w.pages = append(w.pages, wizPage{title: "Apps", intro: "Pick Szmelc apps to install (space; a: all, none).", items: list})

	// Options
	var opts []wizItem
	if d.Core == "" {
		opts = append(opts, wizItem{kind: wToggle, key: "core", label: "Install szmelc", on: true,
			desc: "for you, into " + apps.BinDir() + ", without root (szmelc install --user)"})
	}
	if !d.ShellOn {
		opts = append(opts, wizItem{kind: wToggle, key: "shell", label: "Shell extras", on: runtime.GOOS != "windows" && !inPath(apps.BinDir()),
			desc: "PATH and a few aliases (ll, la, mkcd, bak, unpack) in your shell's startup file"})
	}
	if d.NoSAUR {
		opts = append(opts, wizItem{kind: wToggle, key: "saur", label: "SAUR repository", on: true,
			desc: "signed, ready Szmelc packages for pacman instead of builds here"})
	}
	opts = append(opts, wizItem{kind: wChoice, key: "launchers", label: "Launchers", val: d.Launchers, vals: []string{"menu", "desktop", "off"},
		desc: "menu: an app menu entry for each app; desktop: also a desktop icon; off: none"})
	w.pages = append(w.pages, wizPage{title: "Options", intro: "How szmelc sets itself up.", items: opts})
	w.pages = append(w.pages, wizPage{title: "Summary"})
	w.focus()
	return w
}

func orNone(s string) string {
	if s == "" {
		return "none found"
	}
	return s
}

func inPath(dir string) bool { return slices.Contains(filepath.SplitList(os.Getenv("PATH")), dir) }

// choice is what the pages are set to.
func (w *wizard) choice() cli.WizardChoice {
	var c cli.WizardChoice
	for _, p := range w.pages {
		for _, it := range p.items {
			switch {
			case it.key == "launchers":
				if it.val != w.launchers0 {
					c.Launchers = it.val
				}
			case !it.on:
			case it.key == "core":
				c.InstallCore = true
			case it.key == "shell":
				c.Shell = true
			case it.key == "saur":
				c.AddSAUR = true
			case it.key == "fix":
				c.Fix = true
			case strings.HasPrefix(it.key, "app:"):
				c.Apps = append(c.Apps, strings.TrimPrefix(it.key, "app:"))
			}
		}
	}
	return c
}

func (w *wizard) items() []wizItem { return w.pages[w.page].items }

// focus puts the cursor on the first item to pick, or the first one.
func (w *wizard) focus() {
	w.cur = max(0, slices.IndexFunc(w.items(), wizItem.selectable))
}

// move goes d items on. It stops at items that only inform too, so that a
// long page scrolls; a page without items scrolls by lines.
func (w *wizard) move(d int) {
	if n := len(w.items()); n > 0 {
		w.cur = min(max(0, w.cur+d), n-1)
	} else {
		w.top = max(0, w.top+d) // View knows the end
	}
}

func (w *wizard) go2(page int) {
	if page < 0 || page >= len(w.pages) {
		return
	}
	w.page, w.top = page, 0
	w.focus()
}

func (w *wizard) toggle() {
	its := w.items()
	if w.cur >= len(its) {
		return
	}
	it := &w.pages[w.page].items[w.cur]
	switch it.kind {
	case wToggle:
		it.on = !it.on
	case wChoice:
		i := slices.Index(it.vals, it.val)
		it.val = it.vals[(i+1)%len(it.vals)]
	}
}

func (w *wizard) Init() tea.Cmd { return nil }

func (w *wizard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		w.w, w.h = msg.Width, msg.Height
	case tea.KeyMsg:
		last := w.page == len(w.pages)-1
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			return w, tea.Quit
		case "enter":
			if last {
				w.done = true
				return w, tea.Quit
			}
			w.go2(w.page + 1)
		case "tab", "right", "l", "pgdown":
			w.go2(w.page + 1)
		case "shift+tab", "left", "h", "pgup", "backspace":
			w.go2(w.page - 1)
		case "up", "k":
			w.move(-1)
		case "down", "j":
			w.move(1)
		case " ", "x":
			w.toggle()
		case "a":
			if w.pages[w.page].title == "Apps" {
				all := slices.ContainsFunc(w.items(), func(it wizItem) bool { return it.kind == wToggle && !it.on })
				for i := range w.pages[w.page].items {
					if w.pages[w.page].items[i].kind == wToggle {
						w.pages[w.page].items[i].on = all
					}
				}
			}
		}
	}
	return w, nil
}

// lines renders the current page, wrapped to the window, and says which of
// them show the item under the cursor.
func (w *wizard) lines() (lines []string, from, to int) {
	width := max(20, w.w-1)
	add := func(indent int, first, rest string) { // rest wraps, indented below itself
		for i, l := range strings.Split(ansi.Wrap(rest, max(10, width-indent), ""), "\n") {
			if i > 0 {
				first = strings.Repeat(" ", indent)
			}
			lines = append(lines, first+l)
		}
	}
	p := w.pages[w.page]
	if p.title == "Summary" {
		cmds := cli.WizardCommands(w.choice())
		if len(cmds) == 0 {
			add(2, "  ", "Nothing picked: ENTER closes the wizard without changes.")
			return lines, -1, -1
		}
		add(2, "  ", "ENTER runs these, one after another, in this terminal:")
		lines = append(lines, "")
		for _, c := range cmds {
			add(6, "    "+ui.Silver.Render("$")+" ", "szmelc "+strings.Join(c, " "))
		}
		lines = append(lines, "")
		add(2, "  ", ui.Muted.Render("Steps that need root or Administrator ask for it themselves."))
		return lines, -1, -1
	}
	add(2, "  ", p.intro)
	lines = append(lines, "")
	lw := 0
	for _, it := range p.items {
		lw = max(lw, lipgloss.Width(it.label)+4)
	}
	lw = min(lw, 28, width/2)
	for i, it := range p.items {
		box := "    "
		switch it.kind {
		case wToggle:
			box = "[ ] "
			if it.on {
				box = "[" + ui.Accent.Render("x") + "] "
			}
		case wChoice:
			box = "<>  "
		}
		head := box + it.label
		if it.kind == wChoice {
			head += ": " + ui.Accent.Render(it.val)
		}
		head += strings.Repeat(" ", max(0, lw-lipgloss.Width(head))) + " "
		pre := "  "
		if i == w.cur {
			pre, from = ui.Accent.Render(pad(ui.G.Pointer, 2)), len(lines)
		}
		if indent := 2 + lipgloss.Width(head); indent <= width*2/3 {
			add(indent, pre+head, it.desc)
		} else { // no room beside the label
			lines = append(lines, ansi.Truncate(pre+head, width, "…"))
			add(6, "      ", it.desc)
		}
		if i == w.cur {
			to = len(lines) - 1
		}
	}
	return lines, from, to
}

func (w *wizard) View() string {
	width := max(20, w.w-1)
	var crumbs []string
	for i, p := range w.pages {
		t := fmt.Sprintf("%d %s", i+1, p.title)
		if i == w.page {
			t = ui.Accent.Bold(true).Render(t)
		} else {
			t = ui.Muted.Render(t)
		}
		crumbs = append(crumbs, t)
	}
	head := " " + ui.Title.Render("Szmelc setup") + "  "
	if all := head + strings.Join(crumbs, ui.Muted.Render(" › ")); lipgloss.Width(all) <= width {
		head = all
	} else {
		head += crumbs[w.page] + ui.Muted.Render(fmt.Sprintf(" of %d", len(w.pages)))
	}

	// Scroll so that the item under the cursor stays in view, its first line
	// above all; the first item brings the intro back.
	lines, from, to := w.lines()
	room := max(1, w.h-6)
	if len(w.items()) > 0 {
		if w.cur == 0 {
			from = 0
		}
		w.top = min(max(w.top, to-room+1), from)
	}
	w.top = min(w.top, max(0, len(lines)-room))
	end := min(len(lines), w.top+room)

	var b strings.Builder
	b.WriteString("\n" + ansi.Truncate(head, width, "…") + "\n\n")
	for _, l := range lines[w.top:end] {
		b.WriteString(ansi.Truncate(l, width, "…") + "\n")
	}
	b.WriteString(strings.Repeat("\n", room-(end-w.top)))
	more := ""
	if n := len(lines) - end; n > 0 {
		more = fmt.Sprintf(" ↓ %d more lines", n)
	} else if w.top > 0 {
		more = fmt.Sprintf(" ↑ %d more lines", w.top)
	}
	keys := "←/→ page · ↑/↓ move · space pick · enter next · q quit"
	switch {
	case w.page == len(w.pages)-1:
		keys = "enter run · ← back · ↑/↓ scroll · q quit without changes"
	case w.pages[w.page].title == "Apps":
		keys = "←/→ page · ↑/↓ move · space pick · a all/none · enter next · q quit"
	}
	b.WriteString(ui.Muted.Render(more) + "\n " + ansi.Truncate(ui.Muted.Render(keys), width-1, "…"))
	return b.String()
}
