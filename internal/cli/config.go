package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

type config struct {
	Color      string `json:"color,omitempty"`      // auto, always, never
	Truecolor  string `json:"truecolor,omitempty"`  // auto, on, off (256 colours)
	Background string `json:"background,omitempty"` // on, off (TUI paints the theme background)
	Elevate    string `json:"elevate,omitempty"`    // sudo, doas, run0, pkexec
	Theme      string `json:"theme,omitempty"`      // see ui.Themes
	DashTheme  string `json:"dash-theme,omitempty"` // os or a theme: colours of the F12 OS dashboard
	StartView  string `json:"start-view,omitempty"` // szmelc, tools, monitors, os, last: the TUI's first view
	LastView   string `json:"last-view,omitempty"`  // the view the TUI was closed in (start-view last)
	Glyphs     string `json:"glyphs,omitempty"`     // unicode, ascii, nerd
	Mouse      string `json:"mouse,omitempty"`      // on, off (TUI)
	Launchers  string `json:"launchers,omitempty"`  // menu, desktop, off: launchers made by install
	ui.Palette
}

// choices are the allowed values of the options that have a fixed set.
var choices = map[string][]string{
	"color":      {"auto", "always", "never"},
	"elevate":    {"sudo", "doas", "run0", "pkexec"},
	"theme":      ui.ThemeNames(),
	"dash-theme": append([]string{"os"}, ui.ThemeNames()...),
	"start-view": {"szmelc", "tools", "monitors", "os", "last"},
	"last-view":  {"szmelc", "tools", "monitors", "os"},
	"glyphs":     ui.GlyphNames(),
	"mouse":      {"on", "off"},
	"launchers":  {"menu", "desktop", "off"},
	"truecolor":  {"auto", "on", "off"},
	"background": {"on", "off"},
}

// Choices returns the allowed values of an option, or nil for free text.
func Choices(name string) []string { return choices[name] }

// ConfigPath is where the settings are saved.
func ConfigPath() string { return configPath() }

// Option returns the current value of a setting ("" is the default).
func (a *App) Option(name string) string {
	if p := a.cfg.fields()[name]; p != nil {
		return *p
	}
	return ""
}

func checkOption(name, value string) error {
	if c := choices[name]; value != "" && c != nil && !slices.Contains(c, value) {
		return fmt.Errorf("%s must be one of: %s", name, strings.Join(c, ", "))
	}
	return nil
}

// SetOption checks, changes and saves one setting; "" restores the default.
func (a *App) SetOption(name, value string) error {
	p := a.cfg.fields()[name]
	if p == nil {
		return fmt.Errorf("unknown option %q, see: szmelc config --help", name)
	}
	if err := checkOption(name, value); err != nil {
		return err
	}
	*p = value
	b, err := json.MarshalIndent(a.cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(configPath()), 0o755); err != nil {
		return err
	}
	if name == "elevate" {
		os.Setenv("SZMELC_ELEVATE", value)
		a.info = nil
	}
	return catalog.WriteFile(configPath(), append(b, '\n'), 0o644)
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
			"become root: sudo, doas, run0, pkexec), theme (" + strings.Join(ui.ThemeNames(), ", ") + "),\n" +
			"glyphs (unicode, ascii, nerd), mouse (on, off: mouse in the TUI), truecolor (auto, on, off: 24-bit\n" +
			"colour or 256 colours), background (on, off: the TUI paints the theme background), dash-theme (os:\n" +
			"the system's official colour, or a theme, for the F12 OS dashboard), start-view (szmelc, tools,\n" +
			"monitors, os, or last: the view the TUI opens with) and the colours\n" +
			"accent, text, danger, silver, mark, muted, line, panel, bg, which override the theme. An empty value restores the default.\n" +
			"The TUI changes all of them live under F2.",
		Example: "szmelc config\nszmelc config elevate sudo\nszmelc config theme amber\nszmelc config accent '#105c5c'",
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
			if a.DryRun {
				if err := checkOption(args[0], args[1]); err != nil {
					return err
				}
				a.say("%s", ui.Muted.Render("dry run: would set "+args[0]+" to "+quote(args[1:])))
				return nil
			}
			return a.SetOption(args[0], args[1])
		},
	}
}

// Palette returns the colour overrides from the config file.
func (a *App) Palette() ui.Palette { return a.cfg.Palette }
