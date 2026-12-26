package cli

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

//go:embed extras.sh
var extrasSh string

//go:embed extras.fish
var extrasFish string

//go:embed extras.ps1
var extrasPs1 string

// shellKind is the shell the extras are for when none is named: PowerShell on
// Windows unless a Unix-like shell (Git Bash, MSYS2) set SHELL.
func shellKind() string {
	switch {
	case filepath.Base(os.Getenv("SHELL")) == "fish":
		return "fish"
	case runtime.GOOS == "windows" && os.Getenv("SHELL") == "":
		return "pwsh"
	}
	return "sh"
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// msysPath turns C:\Users\x into /c/Users/x, the form Git Bash keeps in PATH.
func msysPath(p string) string {
	if runtime.GOOS != "windows" || len(p) < 2 || p[1] != ':' {
		return p
	}
	return "/" + strings.ToLower(p[:1]) + filepath.ToSlash(p[2:])
}

func (a *App) shellCmd() *cobra.Command {
	return &cobra.Command{
		Use: "shell [sh|fish|pwsh]", Short: "Print the shell extras: a few aliases, functions and PATH",
		Long: "Print code for your shell: short aliases and functions, and " + tilde(apps.BinDir()) + " in PATH.\n" +
			"Names that already exist are left alone. \"szmelc on shell\" loads it in every new shell.",
		Example: "eval \"$(szmelc shell)\"\nszmelc shell pwsh | Out-String | Invoke-Expression", Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: cobra.FixedCompletions([]cobra.Completion{"sh", "fish", "pwsh"}, cobra.ShellCompDirectiveNoFileComp),
		RunE: func(_ *cobra.Command, args []string) error {
			kind := shellKind()
			if len(args) == 1 {
				kind = args[0]
				if kind == "powershell" {
					kind = "pwsh"
				}
			}
			switch kind {
			case "fish":
				fmt.Fprint(a.Out, strings.ReplaceAll(extrasFish, "@BIN@", shQuote(msysPath(apps.BinDir()))))
			case "pwsh":
				fmt.Fprint(a.Out, strings.ReplaceAll(extrasPs1, "'@BIN@'", psQuote(apps.BinDir())))
			case "sh":
				fmt.Fprint(a.Out, strings.ReplaceAll(extrasSh, "@BIN@", shQuote(msysPath(apps.BinDir()))))
			default:
				return fmt.Errorf("unknown shell %q: use sh (also for bash, zsh and dash), fish or pwsh (PowerShell)", kind)
			}
			return nil
		},
	}
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

const hookStart, hookEnd = "# >>> szmelc-core >>>", "# <<< szmelc-core <<<"

// rcFile is the startup file of the user's shell, with links resolved so that
// a linked dotfile is edited instead of replaced.
func rcFile() string {
	h, _ := os.UserHomeDir()
	p := filepath.Join(h, ".profile")
	switch filepath.Base(os.Getenv("SHELL")) {
	case "zsh":
		d := os.Getenv("ZDOTDIR")
		if d == "" {
			d = h
		}
		p = filepath.Join(d, ".zshrc")
	case "bash":
		p = filepath.Join(h, ".bashrc")
	case "fish":
		d := os.Getenv("XDG_CONFIG_HOME")
		if d == "" {
			d = filepath.Join(h, ".config")
		}
		p = filepath.Join(d, "fish", "conf.d", "szmelc-core.fish")
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// rcFiles are the startup files the block goes into: both PowerShell profiles
// on Windows, else the one of the user's shell.
func rcFiles() []string {
	if shellKind() == "pwsh" {
		return apps.PowerShellProfiles()
	}
	return []string{rcFile()}
}

// shellHook returns the first startup file and whether the block is in any.
func shellHook() (string, bool) {
	fs := rcFiles()
	for _, f := range fs {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), hookStart) {
			return f, true
		}
	}
	return fs[0], false
}

// hookPlaces names the startup files for a plan.
func hookPlaces() string {
	var out []string
	for _, f := range rcFiles() {
		out = append(out, tilde(f))
	}
	return strings.Join(out, " and ")
}

func setShellHook(on bool) error {
	var errs []error
	for _, f := range rcFiles() {
		errs = append(errs, setHookIn(f, on))
	}
	return errors.Join(errs...)
}

func setHookIn(f string, on bool) error {
	b, err := os.ReadFile(f)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !on && err != nil {
		return nil
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(f); err == nil {
		mode = st.Mode().Perm()
	}
	s := string(b)
	if i := strings.Index(s, hookStart); i >= 0 {
		j := strings.Index(s[i:], hookEnd)
		if j < 0 {
			return fmt.Errorf("%s: the szmelc block has no end line, remove it by hand", f)
		}
		s = s[:i] + strings.TrimPrefix(strings.TrimPrefix(s[i+j+len(hookEnd):], "\r"), "\n")
	}
	if on {
		self, err := apps.Self()
		if err != nil {
			return err
		}
		if !apps.InstalledSelf(self) {
			return errors.New("install szmelc first, this copy is temporary: szmelc install --user")
		}
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += lineEnd(f)
		}
		s += hookBlock(f, self)
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return catalog.WriteFile(f, []byte(s), mode)
}

func lineEnd(f string) string {
	if strings.HasSuffix(f, ".ps1") {
		return "\r\n"
	}
	return "\n"
}

// hookBlock is the block startup file f gets: it loads the extras of the
// szmelc at self.
func hookBlock(f, self string) string {
	nl := lineEnd(f)
	q := shQuote(msysPath(self))
	body := "[ -x " + q + ` ] && eval "$(` + q + ` shell sh)"`
	switch {
	case strings.HasSuffix(f, ".fish"):
		body = "test -x " + q + "; and " + q + " shell fish | source"
	case strings.HasSuffix(f, ".ps1"):
		q = psQuote(self)
		body = "if (Test-Path -LiteralPath " + q + ") { & " + q + " shell pwsh | Out-String | Invoke-Expression }"
	}
	return hookStart + nl + body + nl + hookEnd + nl
}

// staleHooks are the startup files whose szmelc block is not the one this
// szmelc would write: it starts a szmelc that moved, or has no end line.
func staleHooks(self string) []string {
	var out []string
	for _, f := range rcFiles() {
		b, _ := os.ReadFile(f)
		s := strings.ReplaceAll(string(b), "\r\n", "\n")
		i := strings.Index(s, hookStart)
		if i < 0 {
			continue
		}
		if !strings.HasPrefix(s[i:], strings.ReplaceAll(hookBlock(f, self), "\r\n", "\n")) {
			out = append(out, f)
		}
	}
	return out
}
