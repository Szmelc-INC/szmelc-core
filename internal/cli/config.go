package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

type config struct {
	Color   string `json:"color,omitempty"`   // auto, always, never
	Elevate string `json:"elevate,omitempty"` // sudo, doas, run0, pkexec
	ui.Palette
}

func configPath() string {
	d := os.Getenv("XDG_CONFIG_HOME")
	if d == "" {
		d, _ = os.UserConfigDir()
	}
	return filepath.Join(d, "szmelc-core", "config.json")
}

func loadConfig() (config, error) {
	var c config
	b, err := os.ReadFile(configPath())
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	if err != nil {
		return c, fmt.Errorf("%s: %w", configPath(), err)
	}
	return c, nil
}

// fields maps option names to their values.
func (c *config) fields() map[string]*string {
	m := map[string]*string{}
	for _, v := range []reflect.Value{reflect.ValueOf(c).Elem(), reflect.ValueOf(&c.Palette).Elem()} {
		for i := range v.NumField() {
			if p, ok := v.Field(i).Addr().Interface().(*string); ok {
				n, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
				m[n] = p
			}
		}
	}
	return m
}

func (a *App) configCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "config [option [value]]",
		Short: "Show or change settings",
		Long: "Show or change settings. Options: color (auto, always, never), elevate (the command used to\n" +
			"become root: sudo, doas, run0, pkexec) and the colours accent, text, danger, silver, mark, muted.\n" +
			"An empty value restores the default.",
		Example: "szmelc config\nszmelc config elevate pkexec\nszmelc config accent '#105c5c'",
		Args:    cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			fs := a.cfg.fields()
			if len(args) == 0 {
				if a.JSON {
					return a.printJSON(a.cfg)
				}
				var names []string
				for n := range fs {
					names = append(names, n)
				}
				sort.Strings(names)
				rows := [][]string{}
				for _, n := range names {
					v := *fs[n]
					if v == "" {
						v = ui.Muted.Render("default")
					}
					rows = append(rows, []string{ui.Accent.Render(n), v})
				}
				a.title("Settings")
				ui.Table(a.Out, rows)
				fmt.Fprintln(a.Out, "\n  "+ui.Muted.Render(configPath()))
				return nil
			}
			p := fs[args[0]]
			if p == nil {
				return fmt.Errorf("unknown option %q, see: szmelc config --help", args[0])
			}
			if len(args) == 1 {
				fmt.Fprintln(a.Out, *p)
				return nil
			}
			if args[0] == "color" && args[1] != "" && args[1] != "auto" && args[1] != "always" && args[1] != "never" {
				return errors.New("color must be auto, always or never")
			}
			*p = args[1]
			b, err := json.MarshalIndent(a.cfg, "", "  ")
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(configPath()), 0o755); err != nil {
				return err
			}
			return catalog.WriteFile(configPath(), append(b, '\n'), 0o644)
		},
	}
}
