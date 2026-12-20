package cli

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

//go:embed extras.sh
var extrasSh string

//go:embed extras.fish
var extrasFish string

func (a *App) shellCmd() *cobra.Command {
	return &cobra.Command{
		Use: "shell [sh|fish]", Short: "Print the shell extras: a few aliases, functions and PATH",
		Long: "Print code for your shell: short aliases and functions, and " + tilde(apps.BinDir()) + " in PATH.\n" +
			"Names that already exist are left alone. \"szmelc on shell\" loads it in every new shell.",
		Example: `eval "$(szmelc shell)"`, Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: cobra.FixedCompletions([]cobra.Completion{"sh", "fish"}, cobra.ShellCompDirectiveNoFileComp),
		RunE: func(_ *cobra.Command, args []string) error {
			fish := filepath.Base(os.Getenv("SHELL")) == "fish"
			if len(args) == 1 {
				if args[0] != "sh" && args[0] != "fish" {
					return fmt.Errorf("unknown shell %q: use sh (also for bash, zsh and dash) or fish", args[0])
				}
				fish = args[0] == "fish"
			}
			dir := "'" + strings.ReplaceAll(apps.BinDir(), "'", `'\''`) + "'"
			if fish {
				fmt.Fprint(a.Out, strings.ReplaceAll(extrasFish, "@BIN@", dir))
				return nil
			}
			fmt.Fprint(a.Out, strings.ReplaceAll(extrasSh, "@BIN@", dir))
			return nil
		},
	}
}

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

// shellHook returns the startup file and whether the block is in it.
func shellHook() (string, bool) {
	f := rcFile()
	b, _ := os.ReadFile(f)
	return f, strings.Contains(string(b), hookStart)
}

func setShellHook(on bool) error {
	f := rcFile()
	b, err := os.ReadFile(f)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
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
		s = s[:i] + strings.TrimPrefix(s[i+j+len(hookEnd):], "\n")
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
			s += "\n"
		}
		q := "'" + strings.ReplaceAll(self, "'", `'\''`) + "'"
		body := "[ -x " + q + ` ] && eval "$(` + q + ` shell sh)"`
		if strings.HasSuffix(f, ".fish") {
			body = "test -x " + q + "; and " + q + " shell fish | source"
		}
		s += hookStart + "\n" + body + "\n" + hookEnd + "\n"
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return catalog.WriteFile(f, []byte(s), mode)
}
