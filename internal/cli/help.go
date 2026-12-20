package cli

import (
	"regexp"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

var (
	flagLine = regexp.MustCompile(`^(\s+)(\S.*?)(\s{2,})(.*)$`)
	funcs    sync.Once // cobra keeps template functions in a global map
)

func installHelp(root *cobra.Command) {
	funcs.Do(func() {
		cobra.AddTemplateFunc("heading", func(s string) string { return ui.Title.Render(s) })
		cobra.AddTemplateFunc("cmd", func(s string) string { return ui.Accent.Render(s) })
		cobra.AddTemplateFunc("muted", func(s string) string { return ui.Muted.Render(s) })
		cobra.AddTemplateFunc("example", func(s string) string {
			return "  " + ui.Silver.Render("$ ") + strings.ReplaceAll(s, "\n", "\n  "+ui.Silver.Render("$ "))
		})
		cobra.AddTemplateFunc("flags", func(s string) string {
			ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
			for i, l := range ls {
				if m := flagLine.FindStringSubmatch(l); m != nil {
					ls[i] = m[1] + ui.Accent.Render(m[2]) + m[3] + m[4]
				}
			}
			return strings.Join(ls, "\n")
		})
	})
	root.SetUsageTemplate(usage)
	root.SetHelpTemplate(`{{with (or .Long .Short)}}{{. | trimTrailingWhitespaces}}

{{end}}{{.UsageString}}`)
}

const usage = `{{heading "Usage"}}{{if .Runnable}}
  {{cmd .UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{cmd (print .CommandPath " <command>")}}{{end}}{{if .Aliases}}

{{heading "Aliases"}}
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

{{heading "Examples"}}
{{example .Example}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if not .Groups}}

{{heading "Commands"}}{{range $cmds}}{{if .IsAvailableCommand}}
  {{cmd (rpad .Name .NamePadding)}} {{.Short}}{{end}}{{end}}{{else}}{{range $g := .Groups}}

{{heading $g.Title}}{{range $cmds}}{{if and (eq .GroupID $g.ID) (or .IsAvailableCommand (eq .Name "help"))}}
  {{cmd (rpad .Name .NamePadding)}} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

{{heading "Flags"}}
{{flags .LocalFlags.FlagUsages}}{{end}}{{if .HasAvailableInheritedFlags}}

{{heading "Global flags"}}
{{flags .InheritedFlags.FlagUsages}}{{end}}{{if .HasAvailableSubCommands}}

{{muted (print "Run '" .CommandPath " <command> --help' for details.")}}{{end}}
`
