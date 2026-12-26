package apps

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The files of launchers on each system. writeLaunchers takes the system as
// an argument, so every writer but the Windows one (which needs PowerShell)
// runs in tests anywhere.

// dirs are where launcher files go.
type dirs struct {
	Menu    string // Linux: applications; Windows: Start Menu\Programs\Szmelc; macOS: ~/Applications/Szmelc
	Desktop string // the user's desktop
	Icons   string // Linux: the hicolor theme's 256×256 apps; Windows: Core's icons
	Wrap    string // keep-open scripts (Linux, macOS)
	Data    string // Linux: XDG data home, for the Szmelc submenu
	Config  string // Linux: XDG config home, for the Szmelc submenu
	Home    string // working directory of the programs
}

// writeLaunchers writes the files of the launchers and returns them with
// Files set; a launcher that failed is left out and its error joined.
func writeLaunchers(goos string, d dirs, ls []Launcher) ([]Launcher, error) {
	if goos == "windows" {
		return writeWindows(d, ls)
	}
	var made []Launcher
	var errs error
	for _, l := range ls {
		var err error
		if goos == "darwin" {
			err = writeMac(d, &l)
		} else {
			err = writeLinux(d, &l)
		}
		if err != nil {
			errs = errors.Join(errs, fmt.Errorf("launcher %s: %w", l.Name, err))
			for _, f := range l.Files {
				_ = os.RemoveAll(f)
			}
			continue
		}
		made = append(made, l)
	}
	return made, errs
}

// putFile writes a file, making its directory, and records it in l.Files.
func putFile(l *Launcher, path string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, b, mode); err != nil {
		return err
	}
	if err := os.Chmod(path, mode); err != nil { // WriteFile keeps the mode of an existing file
		return err
	}
	l.Files = append(l.Files, path)
	return nil
}

func iconOf(l *Launcher) []byte {
	if l.App == CoreName {
		return IconPNG("", "")
	}
	if l.art != nil {
		return l.art
	}
	label := l.Name
	if _, prog, ok := strings.Cut(l.Name, " · "); ok || len(l.Program) <= 3 { // CR0 says more than the C of CR0N0S
		label = cmp.Or(prog, l.Program)
	}
	return IconPNG(iconLabel(label), l.Key())
}

// entryID is the name of a launcher's files: szmelc-<program>, szmelc-core.
func entryID(l *Launcher) string {
	if l.App == CoreName {
		return "szmelc-core"
	}
	return "szmelc-" + fileName(l.Program)
}

// holdScript runs the program in the home directory, then leaves the user in
// an interactive shell, so the output of a tool that ends at once stays.
func holdScript(l *Launcher) []byte {
	p := shQuote(l.Program)
	name := strings.NewReplacer("\n", " ", "\r", " ").Replace(l.Name)
	return []byte("#!/bin/sh\n" +
		"# " + name + ": made by szmelc launcher. Runs " + l.Program + " in your home directory,\n" +
		"# then keeps the terminal open.\n" +
		"cd || exit\n" +
		shCommand(l) + " \"$@\"\n" +
		"printf '\\n\\033[2m%s ended; this terminal stays open (try: %s --help)\\033[0m\\n' " + p + " " + p + "\n" +
		"exec \"${SHELL:-/bin/sh}\" -i\n")
}

// argsScript starts the program with its launcher arguments: macOS opens a
// file in Terminal without any.
func argsScript(l *Launcher) []byte {
	return []byte("#!/bin/sh\n# " + strings.NewReplacer("\n", " ", "\r", " ").Replace(l.Name) + ": made by szmelc launcher.\n" +
		"cd || exit\n" +
		"exec " + shCommand(l) + " \"$@\"\n")
}

// shCommand is the program and its launcher arguments, quoted for sh.
func shCommand(l *Launcher) string {
	words := []string{shQuote(l.Target)}
	for _, a := range l.Args {
		words = append(words, shQuote(a))
	}
	return strings.Join(words, " ")
}

// script is the wrapper a launcher runs through, or nil: the keep-open script,
// or on macOS one that adds the launcher arguments.
func script(l *Launcher, mac bool) []byte {
	switch {
	case l.Hold:
		return holdScript(l)
	case mac && len(l.Args) > 0:
		return argsScript(l)
	}
	return nil
}

// start is the program a launcher runs: its wrapper script or the program.
func start(d dirs, l *Launcher, mac bool) string {
	if script(l, mac) != nil {
		return filepath.Join(d.Wrap, fileName(l.Program))
	}
	return l.Target
}

func writeLinux(d dirs, l *Launcher) error {
	id := entryID(l)
	if err := putFile(l, filepath.Join(d.Icons, id+".png"), iconOf(l), 0o644); err != nil {
		return err
	}
	if b := script(l, false); b != nil {
		if err := putFile(l, start(d, l, false), b, 0o755); err != nil {
			return err
		}
	}
	entry := desktopEntry(l, id, start(d, l, false), d.Home)
	if err := putFile(l, filepath.Join(d.Menu, id+".desktop"), entry, 0o644); err != nil {
		return err
	}
	if l.Desktop && d.Desktop != "" {
		if _, err := os.Stat(d.Desktop); err == nil {
			// Desktops start only entries that are executable, GNOME only trusted ones.
			f := filepath.Join(d.Desktop, id+".desktop")
			if err := putFile(l, f, entry, 0o755); err != nil {
				return err
			}
			if p, err := exec.LookPath("gio"); err == nil && os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				_ = exec.CommandContext(ctx, p, "set", f, "metadata::trusted", "true").Run()
				cancel()
			}
		}
	}
	return nil
}

// desktopEntry is the freedesktop.org desktop entry of a launcher.
func desktopEntry(l *Launcher, id, prog, home string) []byte {
	var b strings.Builder
	kv := func(k, v string) { fmt.Fprintf(&b, "%s=%s\n", k, deValue(v)) }
	b.WriteString("[Desktop Entry]\n")
	kv("Type", "Application")
	kv("Version", "1.5")
	kv("Name", l.Name)
	if l.Desc != "" {
		kv("Comment", l.Desc)
	}
	kv("Icon", id)
	cmd := execArg(prog)
	if prog == l.Target {
		for _, a := range l.Args {
			cmd += " " + execArg(a)
		}
	}
	b.WriteString("Exec=" + deValue(cmd) + "\n")
	kv("TryExec", l.Target)
	if home != "" {
		kv("Path", home)
	}
	kv("Terminal", "true")
	categories := "X-Szmelc;ConsoleOnly;"
	if l.App == CoreName {
		categories = "X-Szmelc;System;ConsoleOnly;"
	}
	b.WriteString("Categories=" + categories + "\n")
	keys := []string{"Szmelc"}
	for _, k := range []string{l.App, l.Program} {
		if k != "" && !containsFold(keys, k) {
			keys = append(keys, k)
		}
	}
	b.WriteString("Keywords=" + deList(keys) + "\n")
	kv("StartupNotify", "false")
	kv("X-Szmelc-App", l.App)
	if l.URL != "" {
		b.WriteString("Actions=project;\n\n[Desktop Action project]\n")
		kv("Name", "Project page")
		b.WriteString("Exec=xdg-open " + deValue(execArg(l.URL)) + "\n")
	}
	return []byte(b.String())
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// deValue escapes a desktop entry string value.
func deValue(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`).Replace(s)
}

func deList(items []string) string {
	var b strings.Builder
	for _, it := range items {
		b.WriteString(strings.ReplaceAll(deValue(it), ";", `\;`) + ";")
	}
	return b.String()
}

// execArg quotes one argument of a desktop entry's Exec key. The result is
// then escaped like any string value (deValue).
func execArg(s string) string {
	if strings.ContainsAny(s, " \t\n\"'\\><~|&;$*?#()`") {
		s = `"` + strings.NewReplacer(`"`, `\"`, "`", "\\`", `$`, `\$`, `\`, `\\`).Replace(s) + `"`
	}
	return strings.ReplaceAll(s, "%", "%%")
}

// The Szmelc submenu: desktops that follow the XDG menu spec (KDE, Xfce,
// MATE, Cinnamon, LXQt) show the launchers in a "Szmelc" folder, like the
// Start Menu; GNOME finds them by the keyword Szmelc.
const szmelcMenu = `<!DOCTYPE Menu PUBLIC "-//freedesktop//DTD Menu 1.0//EN"
 "http://www.freedesktop.org/standards/menu-spec/1.0/menu.dtd">
<!-- Made by szmelc launcher -->
<Menu>
  <Name>Applications</Name>
  <Menu>
    <Name>Szmelc</Name>
    <Directory>szmelc.directory</Directory>
    <Include><Category>X-Szmelc</Category></Include>
  </Menu>
</Menu>
`

const szmelcDirectory = "[Desktop Entry]\nType=Directory\nName=Szmelc\nComment=Szmelc software\nIcon=szmelc\n"

func menuFiles(d dirs) map[string][]byte {
	return map[string][]byte{
		filepath.Join(d.Config, "menus", "applications-merged", "szmelc.menu"): []byte(szmelcMenu),
		filepath.Join(d.Data, "desktop-directories", "szmelc.directory"):       []byte(szmelcDirectory),
		filepath.Join(d.Icons, "szmelc.png"):                                   IconPNG("", ""),
	}
}

// finishMenu keeps what all launchers share in line with the manifest: the
// Szmelc submenu on Linux, the Szmelc folder on Windows and macOS (removed
// when empty), and the icon cache.
func finishMenu(goos string, d dirs) {
	ls, _ := LoadLaunchers()
	switch goos {
	case "linux", "freebsd", "openbsd", "netbsd", "dragonfly":
		for f, b := range menuFiles(d) {
			if len(ls) == 0 {
				_ = os.Remove(f)
				continue
			}
			if cur, err := os.ReadFile(f); err != nil || string(cur) != string(b) {
				_ = os.MkdirAll(filepath.Dir(f), 0o755)
				_ = os.WriteFile(f, b, 0o644)
			}
		}
		// GTK ignores new icons while an outdated cache is there.
		theme := filepath.Dir(filepath.Dir(d.Icons))
		if _, err := os.Stat(filepath.Join(theme, "icon-theme.cache")); err == nil {
			if p, err := exec.LookPath("gtk-update-icon-cache"); err == nil {
				_ = exec.Command(p, "-q", "-t", "-f", theme).Run()
			}
		}
	default:
		if len(ls) == 0 {
			_ = os.Remove(d.Menu) // only when empty
		}
	}
}

// userDesktop is the desktop directory from user-dirs.dirs, else ~/Desktop.
func userDesktop(home, config string) string {
	if f, err := os.Open(filepath.Join(config, "user-dirs.dirs")); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "XDG_DESKTOP_DIR=")
			if !ok {
				continue
			}
			v = strings.Trim(v, `"`)
			if rest, ok := strings.CutPrefix(v, "$HOME"); ok {
				v = home + rest
			}
			if filepath.IsAbs(v) {
				return v
			}
		}
	}
	return filepath.Join(home, "Desktop")
}

func writeMac(d dirs, l *Launcher) error {
	app := filepath.Join(d.Menu, fileName(l.Name)+".app")
	_ = os.RemoveAll(app)
	l.Files = append(l.Files, app)
	if b := script(l, true); b != nil {
		if err := putFile(l, start(d, l, true), b, 0o755); err != nil {
			return err
		}
	}
	c := filepath.Join(app, "Contents")
	files := []struct {
		path string
		data []byte
		mode os.FileMode
	}{
		{filepath.Join(c, "Info.plist"), infoPlist(l), 0o644},
		{filepath.Join(c, "MacOS", "launch"), []byte("#!/bin/sh\nexec open -a Terminal " + shQuote(start(d, l, true)) + "\n"), 0o755},
		{filepath.Join(c, "Resources", "icon.icns"), ICNS(iconOf(l)), 0o644},
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(f.path, f.data, f.mode); err != nil {
			return err
		}
	}
	if l.Desktop && d.Desktop != "" {
		link := filepath.Join(d.Desktop, fileName(l.Name)+".app")
		_ = os.Remove(link)
		if err := os.Symlink(app, link); err != nil {
			return err
		}
		l.Files = append(l.Files, link)
	}
	return nil
}

func infoPlist(l *Launcher) []byte {
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
	id := "com.szmelc." + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return '-'
	}, entryID(l))
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>` + esc(l.Name) + `</string>
  <key>CFBundleDisplayName</key><string>` + esc(l.Name) + `</string>
  <key>CFBundleIdentifier</key><string>` + id + `</string>
  <key>CFBundleExecutable</key><string>launch</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleGetInfoString</key><string>` + esc(l.Desc) + `</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
</dict>
</plist>
`)
}

// shortcut is one Windows .lnk (runShortcuts).
type shortcut struct {
	Path   string `json:"path"`
	Target string `json:"target"`
	Args   string `json:"args"`
	Dir    string `json:"dir"`
	Icon   string `json:"icon"` // .ico file, first icon
	Desc   string `json:"desc"`
}

// winName is a launcher's name in the Start Menu. Windows search matches the
// words of a shortcut's name, not its folder, so the name says Szmelc.
func winName(l *Launcher) string {
	if l.App == CoreName {
		return l.Name
	}
	return fileName(l.Name + " (Szmelc)")
}

func powerShell() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return root + `\System32\WindowsPowerShell\v1.0\powershell.exe`
}

// winQuote is one argument of a Windows command line.
func winQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// psQuote is a PowerShell single-quoted string.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// shortcuts are the .lnk files of a launcher (its icon is written already).
func shortcuts(d dirs, l *Launcher, icon string) []shortcut {
	desc := l.Desc
	if r := []rune(desc); len(r) > 250 {
		desc = string(r[:250])
	}
	s := shortcut{Target: l.Target, Dir: d.Home, Icon: icon, Desc: desc}
	var win, ps []string
	for _, a := range l.Args {
		win, ps = append(win, winQuote(a)), append(ps, psQuote(a))
	}
	s.Args = strings.Join(win, " ")
	if l.Hold {
		s.Target, s.Args = powerShell(), `-NoLogo -NoExit -Command "& `+strings.Join(append([]string{psQuote(l.Target)}, ps...), " ")+`"`
	}
	s.Path = filepath.Join(d.Menu, winName(l)+".lnk")
	out := []shortcut{s}
	if l.Desktop && d.Desktop != "" {
		s.Path = filepath.Join(d.Desktop, winName(l)+".lnk")
		out = append(out, s)
	}
	return out
}

func writeWindows(d dirs, ls []Launcher) ([]Launcher, error) {
	var list []shortcut
	var made []Launcher
	var errs error
	for _, l := range ls {
		icon := filepath.Join(d.Icons, entryID(&l)+".ico")
		if err := putFile(&l, icon, ICO(iconOf(&l)), 0o644); err != nil {
			errs = errors.Join(errs, fmt.Errorf("launcher %s: %w", l.Name, err))
			continue
		}
		for _, s := range shortcuts(d, &l, icon) {
			list = append(list, s)
			l.Files = append(l.Files, s.Path)
		}
		made = append(made, l)
	}
	if len(list) == 0 {
		return made, errs
	}
	if err := runShortcuts(list); err != nil {
		for _, l := range made {
			for _, f := range l.Files {
				_ = os.Remove(f)
			}
		}
		return nil, errors.Join(errs, err)
	}
	return made, errs
}
