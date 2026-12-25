package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/sysinfo"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

func (a *App) fetchCmd() *cobra.Command {
	return &cobra.Command{
		Use: "fetch [hardware|firmware|software|all]", Aliases: []string{"sysinfo", "dashboard"},
		Short: "System dashboard: OS, hardware, firmware, software",
		Long: "Without arguments, fetch shows the Szmelc logo next to a summary of this machine, like\n" +
			"neofetch. A section name prints that section in detail; all prints every section.\n" +
			"Everything is read from /proc, /sys and a few quick version probes; nothing changes.",
		Example: "  szmelc fetch\n  szmelc fetch hardware\n  szmelc fetch all\n  szmelc fetch --json",
		Args:    cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		ValidArgs: []string{"hardware\tCPU, memory, GPUs, disks, network, battery, sensors",
			"firmware\tboard, BIOS/UEFI, Secure Boot, TPM, microcode", "software\tOS, session, packages, runtimes",
			"all\tevery section"},
		RunE: func(cmd *cobra.Command, args []string) error {
			what := "summary"
			if len(args) == 1 {
				what = args[0]
			}
			i := sysinfo.Fast(a.platform())
			part := map[string]sysinfo.Part{"summary": sysinfo.All, "all": sysinfo.All, "hardware": sysinfo.ProbeHardware,
				"software": sysinfo.ProbeSoftware | sysinfo.ProbePackages}[what]
			if a.JSON {
				part = sysinfo.All
			}
			if part != 0 {
				i.Merge(sysinfo.Probe(cmd.Context(), i, part))
			}
			if a.JSON {
				return a.printJSON(i)
			}
			switch what {
			case "summary":
				a.fetch(i)
			case "all":
				for n, s := range sysinfo.Sections {
					if n > 0 {
						fmt.Fprintln(a.Out)
					}
					a.section(i, s)
				}
			default:
				a.section(i, what)
			}
			return nil
		},
	}
}

// fetch prints the logo next to the summary, or the summary alone when the
// output is narrow or not a terminal.
func (a *App) fetch(i *sysinfo.Info) {
	// The fetch is the OS dashboard on stdout: same logo, same colours.
	o := sysinfo.Identify()
	if t := a.Option("dash-theme"); t != "" && t != "os" {
		ui.Apply(t, ui.Palette{})
	} else if o.Color != "" {
		ui.Use(ui.Brand(o.Color))
	}
	key := ui.Bold.Inherit(ui.Accent)
	user := key.Render(i.Host.User) + ui.Muted.Render("@") + key.Render(i.Host.Hostname)
	line := "─"
	if ui.G.Name == "ascii" {
		line = "-"
	}
	info := []string{user, ui.Line.Render(strings.Repeat(line, lipgloss.Width(user)))}
	rows := i.Summary()
	kw := 0
	for _, r := range rows {
		kw = max(kw, lipgloss.Width(r.Key))
	}
	for _, r := range rows {
		if r.Value != "" {
			info = append(info, key.Render(fmt.Sprintf("%-*s", kw, r.Key))+"  "+r.Value)
		}
	}
	width := 0
	if f, ok := a.Out.(*os.File); ok && ui.IsTerminal(f) {
		width = sysinfo.Width(f)
		info = append(info, "", sysinfo.Swatch(3))
	}
	if width < sysinfo.LogoWidth+50 {
		for _, l := range info {
			fmt.Fprintln(a.Out, "  "+l)
		}
		return
	}
	logo := sysinfo.OSLogo(o, ui.G.Name == "ascii")
	top := max(0, (len(info)-len(logo))/2)
	for n := 0; n < max(len(info), len(logo)+top); n++ {
		l := strings.Repeat(" ", sysinfo.LogoWidth)
		if k := n - top; k >= 0 && k < len(logo) {
			l = logo[k]
		}
		r := ""
		if n < len(info) {
			r = info[n]
		}
		fmt.Fprintln(a.Out, strings.TrimRight("  "+l+"   "+r, " "))
	}
}

// section prints the groups of one section as titled tables.
func (a *App) section(i *sysinfo.Info, name string) {
	a.title(strings.ToUpper(name[:1]) + name[1:])
	for n, g := range i.Groups(name) {
		if n > 0 {
			fmt.Fprintln(a.Out)
		}
		fmt.Fprintln(a.Out, "  "+ui.Bold.Inherit(ui.Accent).Render(g.Title))
		var rows [][]string
		for _, r := range g.Rows {
			v := r.Value
			if r.Bar {
				v = ui.Bar(r.Frac, 16) + "  " + v
			}
			rows = append(rows, []string{ui.Muted.Render(r.Key), v})
		}
		ui.Table(a.Out, rows)
	}
}
