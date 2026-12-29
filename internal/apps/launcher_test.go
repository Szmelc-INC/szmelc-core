package apps

import (
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

func TestAppTitle(t *testing.T) {
	for _, c := range []struct{ name, repo, want string }{
		{"commandos", "Szmelc-INC/CommanDOS", "CommanDOS"},
		{"bash-armor", "Szmelc-INC/BashArmor", "BashArmor"},
		{"agentic-101", "Szmelc-INC/Agentic-101", "Agentic-101"},
		{"modern-shell", "Szmelc-INC/Modern-Shell", "Modern Shell"},
		{"wrapi", "Szmelc-INC/WrAPI", "WrAPI"},
		{"pipefire", "Szmelc-INC/pipefire", "Pipefire"},
		{"szmelc-router", "Szmelc-INC/szmelc-router", "Szmelc Router"},
		{"cdvd", "Szmelc-INC/cdvd", "CDVD"},
		{"cr0", "Szmelc-INC/CR0N0S", "CR0"},
		{"termo", "Szmelc-INC/Terminal-Motion-Engine", "Termo"},
		{"ada-agent", "Szmelc-INC/Assertion-Driven-Architecture", "Ada Agent"},
	} {
		if got := AppTitle(&catalog.App{Name: c.name, Repo: c.repo}); got != c.want {
			t.Errorf("AppTitle(%s) = %q, want %q", c.name, got, c.want)
		}
	}
	if got := AppTitle(&catalog.App{Name: "cr0", Repo: "Szmelc-INC/CR0N0S", Title: "CR0N0S"}); got != "CR0N0S" {
		t.Errorf("the title of the catalog comes first, got %q", got)
	}
}

func TestIconLabel(t *testing.T) {
	for in, want := range map[string]string{
		"Termo": "T", "BashArmor": "BA", "claude-budget": "CB", "ctp": "CTP", "OCR": "OCR",
		"CommanDOS": "CD", "Agentic-101": "A1", "wiki-random-article": "WR", "żółw": "W", "": "S",
	} {
		if got := iconLabel(in); got != want {
			t.Errorf("iconLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIcons(t *testing.T) {
	for _, label := range []string{"", "T", "CB", "CTP"} {
		b := IconPNG(label, "seed")
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil || img.Bounds().Dx() != iconSize {
			t.Fatalf("icon %q: %v %v", label, err, img)
		}
		// Corners are transparent (rounded), the middle is painted.
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Errorf("icon %q: corner not transparent", label)
		}
		if _, _, _, a := img.At(iconSize/2, iconSize/2).RGBA(); a == 0 {
			t.Errorf("icon %q: middle transparent", label)
		}
		ico := ICO(b)
		if len(ico) != 22+len(b) || !bytes.Equal(ico[:4], []byte{0, 0, 1, 0}) || !bytes.Equal(ico[22:], b) {
			t.Errorf("bad ICO header")
		}
		icns := ICNS(b)
		if string(icns[:4]) != "icns" || string(icns[8:12]) != "ic08" || len(icns) != 16+len(b) {
			t.Errorf("bad ICNS")
		}
	}
}

func TestExecArg(t *testing.T) {
	for in, want := range map[string]string{
		"/usr/bin/termo":       "/usr/bin/termo",
		"/home/a b/termo":      `"/home/a b/termo"`,
		`/x/$y"z`:              `"/x/\$y\"z"`,
		"/x/100%":              "/x/100%%",
		`C:\a b`:               `"C:\\a b"`,
		"https://github.com/x": "https://github.com/x",
	} {
		if got := execArg(in); got != want {
			t.Errorf("execArg(%q) = %q, want %q", in, got, want)
		}
	}
	// The file value escapes the backslash again: four for one, as the spec says.
	if got := deValue(execArg(`/a\b c`)); got != `"/a\\\\b c"` {
		t.Errorf("Exec value = %q", got)
	}
}

func TestPlan(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "termo")
	os.WriteFile(target, nil, 0o755)
	l := Launcher{App: "termo", Program: "termo", Name: "Termo", Target: target, Hold: true}
	gone := Launcher{App: "old", Program: "old", Name: "Old", Target: target}
	had := l
	had.Desktop = true
	create, remove := Plan([]Launcher{l}, []Launcher{had, gone}, nil)
	if len(create) != 0 || len(remove) != 1 || remove[0].App != "old" {
		t.Fatalf("unchanged: create %v remove %v", create, remove)
	}
	renamed := l
	renamed.Name = "Termo 2"
	create, _ = Plan([]Launcher{renamed}, []Launcher{had}, nil)
	if len(create) != 1 || !create[0].Desktop {
		t.Fatalf("a changed launcher is created again and keeps its desktop shortcut: %v", create)
	}
	withIcon := l
	withIcon.Icon = "https://example.com/icon.png"
	if create, _ = Plan([]Launcher{withIcon}, []Launcher{had}, nil); len(create) != 1 {
		t.Fatalf("a new icon makes the launcher again")
	}
	broken := had
	broken.Files = []string{filepath.Join(dir, "missing.desktop")}
	if create, _ = Plan([]Launcher{l}, []Launcher{broken}, nil); len(create) != 1 {
		t.Fatalf("a broken launcher is created again")
	}
	if create, remove = Plan([]Launcher{l}, nil, []string{"termo"}); len(create)+len(remove) != 0 {
		t.Fatalf("a skipped app gets no launcher: %v %v", create, remove)
	}
}

func TestForApp(t *testing.T) {
	t.Setenv("XDG_BIN_HOME", t.TempDir())
	t.Setenv("PATH", "")
	for _, p := range []string{"agentic", "ctp", "claude-budget"} {
		os.WriteFile(filepath.Join(BinDir(), exe(p)), []byte("#!/bin/sh\n"), 0o755)
	}
	a := &catalog.App{Name: "agentic-101", Repo: "Szmelc-INC/Agentic-101", Desc: "toolbox", TUI: []string{"agentic"},
		Build: &catalog.Build{Type: "go", Out: map[string]string{"agentic": ".", "ctp": ".", "claude-budget": ".", "gone": "."}}}
	a.Args = map[string][]string{"ctp": {"tui"}}
	ls := ForApp(Status{App: a, Name: a.Name, Via: ViaCore})
	var names []string
	for _, l := range ls {
		names = append(names, l.Name)
		if l.Hold != (l.Program == "claude-budget" || l.Program == "ctp") || (len(l.Args) > 0) != (l.Program == "ctp") || l.Desc != "toolbox" || !strings.HasPrefix(l.Target, BinDir()) {
			t.Errorf("launcher %+v", l)
		}
	}
	if got := strings.Join(names, ","); got != "Agentic-101 · agentic,Agentic-101 · claude-budget,Agentic-101 · ctp" {
		t.Errorf("names: %s", got) // "gone" is not on disk: no launcher
	}
	if ForApp(Status{App: a, Name: a.Name, Via: ViaCore, Off: true}) != nil {
		t.Error("an app switched off has no launchers")
	}
	if ForApp(Status{App: a, Name: a.Name}) != nil {
		t.Error("an app not installed has no launchers")
	}
}

// linuxHome points every directory of launchers into a temporary home.
func linuxHome(t *testing.T) (home string) {
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", "")
	return home
}

func TestLaunchersLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux files")
	}
	home := linuxHome(t)
	os.MkdirAll(filepath.Join(home, "Desktop"), 0o755)
	target := filepath.Join(home, "bin", "termo")
	os.MkdirAll(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte("#!/bin/sh\necho hi\n"), 0o755)
	l := Launcher{App: "termo", Program: "termo", Name: "Termo", Desc: "GIFs; as ASCII", URL: "https://github.com/Szmelc-INC/termo", Target: target, Hold: true, Desktop: true}
	core := CoreLauncher(target)
	made, err := CreateLaunchers([]Launcher{l, core})
	if err != nil || len(made) != 2 {
		t.Fatalf("create: %v %v", made, err)
	}
	data := filepath.Join(home, ".local", "share")
	entry := filepath.Join(data, "applications", "szmelc-termo.desktop")
	b, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Name=Termo\n", "Comment=GIFs; as ASCII\n", "Icon=szmelc-termo\n", "Terminal=true\n",
		"Exec=" + filepath.Join(DataDir(), "launchers", "termo") + "\n", "TryExec=" + target + "\n",
		"Keywords=Szmelc;termo;\n", "Categories=X-Szmelc;ConsoleOnly;\n", "Path=" + home + "\n", "X-Szmelc-App=termo\n",
		"Exec=xdg-open https://github.com/Szmelc-INC/termo\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("desktop entry lacks %q:\n%s", want, b)
		}
	}
	if p, err := exec.LookPath("/usr/bin/desktop-file-validate"); err == nil {
		if out, err := exec.Command(p, entry).CombinedOutput(); err != nil {
			t.Errorf("desktop-file-validate: %v\n%s", err, out)
		}
	}
	for _, f := range []string{
		filepath.Join(data, "icons", "hicolor", "256x256", "apps", "szmelc-termo.png"),
		filepath.Join(data, "icons", "hicolor", "256x256", "apps", "szmelc-core.png"),
		filepath.Join(data, "icons", "hicolor", "256x256", "apps", "szmelc.png"),
		filepath.Join(data, "applications", "szmelc-core.desktop"),
		filepath.Join(data, "desktop-directories", "szmelc.directory"),
		filepath.Join(home, ".config", "menus", "applications-merged", "szmelc.menu"),
	} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	if st, err := os.Stat(filepath.Join(home, "Desktop", "szmelc-termo.desktop")); err != nil || st.Mode()&0o100 == 0 {
		t.Errorf("desktop shortcut missing or not executable: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "Desktop", "szmelc-core.desktop")); err == nil {
		t.Errorf("desktop shortcut nobody asked for")
	}
	// The keep-open script runs the program and then a shell.
	out, err := exec.Command("/bin/sh", "-c", `SHELL=/bin/true "$0"`, filepath.Join(DataDir(), "launchers", "termo")).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "hi\n") || !strings.Contains(string(out), "termo ended") {
		t.Errorf("keep-open script: %v %q", err, out)
	}
	have, _ := LoadLaunchers()
	if len(have) != 2 || have[0].Problem() != "" || have[1].Problem() != "" {
		t.Fatalf("manifest: %+v", have)
	}
	// Once the app is gone, fix plans to remove its launcher and keeps Core's.
	create, remove := Plan([]Launcher{core}, have, nil)
	if len(create) != 0 || len(remove) != 1 || remove[0].App != "termo" {
		t.Fatalf("plan: %v %v", create, remove)
	}
	gone, err := RemoveLaunchers(OfApps("termo"), true)
	if err != nil || len(gone) != 1 {
		t.Fatalf("remove: %v %v", gone, err)
	}
	if s := Skipped(); len(s) != 1 || s[0] != "termo" {
		t.Errorf("removed by hand, skipped: %v", s)
	}
	for _, f := range gone[0].Files {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s left behind", f)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "menus", "applications-merged", "szmelc.menu")); err != nil {
		t.Errorf("the submenu goes only with the last launcher")
	}
	if _, err := RemoveLaunchers(func(Launcher) bool { return true }, false); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateLaunchers([]Launcher{l}); err != nil || len(Skipped()) != 0 {
		t.Fatalf("created again, not skipped: %v %v", Skipped(), err)
	}
	if _, err := RemoveLaunchers(func(Launcher) bool { return true }, false); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{manifestPath(), filepath.Join(home, ".config", "menus", "applications-merged", "szmelc.menu"),
		filepath.Join(data, "icons", "hicolor", "256x256", "apps", "szmelc.png")} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s left behind after the last launcher", f)
		}
	}
}

func TestLaunchersMac(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need extra rights on Windows")
	}
	home := t.TempDir()
	d := dirs{Menu: filepath.Join(home, "Applications", "Szmelc"), Desktop: filepath.Join(home, "Desktop"), Wrap: filepath.Join(home, "wrap"), Home: home}
	os.MkdirAll(d.Desktop, 0o755)
	l := Launcher{App: "termo", Program: "termo", Name: "Termo & co", Target: "/usr/local/bin/termo", Hold: true, Desktop: true}
	made, err := writeLaunchers("darwin", d, []Launcher{l})
	if err != nil || len(made) != 1 {
		t.Fatal(made, err)
	}
	app := filepath.Join(d.Menu, "Termo & co.app", "Contents")
	plist, _ := os.ReadFile(filepath.Join(app, "Info.plist"))
	if !strings.Contains(string(plist), "<string>Termo &amp; co</string>") || !strings.Contains(string(plist), "com.szmelc.szmelc-termo") {
		t.Errorf("Info.plist:\n%s", plist)
	}
	run, _ := os.ReadFile(filepath.Join(app, "MacOS", "launch"))
	if string(run) != "#!/bin/sh\nexec open -a Terminal '"+filepath.Join(d.Wrap, "termo")+"'\n" {
		t.Errorf("launch script: %q", run)
	}
	if target, err := os.Readlink(filepath.Join(d.Desktop, "Termo & co.app")); err != nil || target != filepath.Dir(app) {
		t.Errorf("desktop link: %v %s", err, target)
	}
}

func TestLaunchersWindows(t *testing.T) {
	t.Setenv("SystemRoot", `C:\Windows`)
	home := t.TempDir()
	d := dirs{Menu: filepath.Join(home, "Programs", "Szmelc"), Desktop: filepath.Join(home, "Desktop"), Icons: filepath.Join(home, "icons"), Home: `C:\Users\Sernik`}
	var got []shortcut
	defer func(f func([]shortcut) error) { runShortcuts = f }(runShortcuts)
	runShortcuts = func(l []shortcut) error { got = l; return nil }
	ls := []Launcher{
		{App: "termo", Program: "termo", Name: "Termo", Desc: "GIFs", Target: `C:\Users\Ser'nik\bin\termo.exe`, Hold: true, Desktop: true},
		CoreLauncher(`C:\Users\Sernik\AppData\Local\szmelc-core\bin\szmelc.exe`),
	}
	made, err := writeLaunchers("windows", d, ls)
	if err != nil || len(made) != 2 || len(got) != 3 {
		t.Fatalf("made %v, shortcuts %v, %v", made, got, err)
	}
	ps := `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`
	want := shortcut{Path: filepath.Join(d.Menu, "Termo (Szmelc).lnk"), Target: ps,
		Args: `-NoLogo -NoExit -Command "& 'C:\Users\Ser''nik\bin\termo.exe'"`, Dir: `C:\Users\Sernik`,
		Icon: filepath.Join(d.Icons, "szmelc-termo.ico"), Desc: "GIFs"}
	if got[0] != want {
		t.Errorf("shortcut\n got %+v\nwant %+v", got[0], want)
	}
	if got[1].Path != filepath.Join(d.Desktop, "Termo (Szmelc).lnk") {
		t.Errorf("desktop shortcut %+v", got[1])
	}
	if c := got[2]; c.Path != filepath.Join(d.Menu, "Szmelc Core.lnk") || c.Args != "" || !strings.HasSuffix(c.Target, `szmelc.exe`) {
		t.Errorf("core shortcut %+v", c)
	}
	if len(made[0].Files) != 3 { // icon, menu, desktop
		t.Errorf("files %v", made[0].Files)
	}
}

// A launcher made by an older version for a program that has an interface of
// its own is renewed without the keep-open script.
func TestHoldDropped(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux files")
	}
	home := linuxHome(t)
	target := filepath.Join(home, "cr0")
	os.WriteFile(target, nil, 0o755)
	old := Launcher{App: "cr0", Program: "cr0", Name: "CR0", Target: target, Hold: true}
	if _, err := CreateLaunchers([]Launcher{old}); err != nil {
		t.Fatal(err)
	}
	wrap := filepath.Join(DataDir(), "launchers", "cr0")
	if _, err := os.Stat(wrap); err != nil {
		t.Fatal(err)
	}
	l := old
	l.Name, l.Hold = "CR0N0S", false
	have, _ := LoadLaunchers()
	create, _ := Plan([]Launcher{l}, have, nil)
	if _, err := CreateLaunchers(create); err != nil || len(create) != 1 {
		t.Fatal(create, err)
	}
	if _, err := os.Stat(wrap); err == nil {
		t.Error("the keep-open script stayed")
	}
	b, _ := os.ReadFile(filepath.Join(home, ".local", "share", "applications", "szmelc-cr0.desktop"))
	if !strings.Contains(string(b), "Name=CR0N0S\n") || !strings.Contains(string(b), "Exec="+target+"\n") {
		t.Errorf("entry:\n%s", b)
	}
	have, _ = LoadLaunchers()
	if create, remove := Plan([]Launcher{l}, have, nil); len(create)+len(remove) != 0 {
		t.Errorf("not in order after fix: %v %v", create, remove)
	}
}

func TestUserDesktop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("XDG directories")
	}
	cfg := t.TempDir()
	if got := userDesktop("/h", cfg); got != "/h/Desktop" {
		t.Errorf("default %s", got)
	}
	os.WriteFile(filepath.Join(cfg, "user-dirs.dirs"), []byte("# x\nXDG_DESKTOP_DIR=\"$HOME/Pulpit\"\n"), 0o644)
	if got := userDesktop("/h", cfg); got != "/h/Pulpit" {
		t.Errorf("user-dirs %s", got)
	}
}

// A program with launcher arguments starts with them and closes its terminal.
func TestLauncherArgs(t *testing.T) {
	t.Setenv("SystemRoot", `C:\Windows`)
	l := Launcher{App: "cr0n0s", Program: "cr0", Name: "CR0N0S", Target: "/opt/my bin/cr0", Args: []string{"ui", "--view=jobs"}}
	entry := string(desktopEntry(&l, "szmelc-cr0", start(dirs{}, &l, false), "/home/u"))
	if !strings.Contains(entry, "\nExec=\"/opt/my bin/cr0\" ui --view=jobs\n") {
		t.Errorf("desktop entry:\n%s", entry)
	}
	if script(&l, false) != nil {
		t.Error("Linux needs no wrapper for arguments")
	}
	home := t.TempDir()
	d := dirs{Menu: filepath.Join(home, "Applications"), Wrap: filepath.Join(home, "wrap"), Home: home}
	if runtime.GOOS != "windows" {
		if _, err := writeLaunchers("darwin", d, []Launcher{l}); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(d.Wrap, "cr0"))
		if !strings.HasSuffix(string(b), "cd || exit\nexec '/opt/my bin/cr0' 'ui' '--view=jobs' \"$@\"\n") {
			t.Errorf("macOS wrapper: %q", b)
		}
		run, _ := os.ReadFile(filepath.Join(d.Menu, "CR0N0S.app", "Contents", "MacOS", "launch"))
		if !strings.Contains(string(run), filepath.Join(d.Wrap, "cr0")) {
			t.Errorf("macOS launch: %q", run)
		}
	}
	w := l
	w.Target = `C:\bin\cr0.exe`
	if s := shortcuts(d, &w, "i.ico")[0]; s.Target != w.Target || s.Args != "ui --view=jobs" {
		t.Errorf("Windows shortcut %+v", s)
	}
	w.Hold = true
	if s := shortcuts(d, &w, "i.ico")[0]; s.Args != `-NoLogo -NoExit -Command "& 'C:\bin\cr0.exe' 'ui' '--view=jobs'"` {
		t.Errorf("Windows keep-open shortcut %+v", s)
	}
	if !strings.Contains(string(holdScript(&l)), "\n'/opt/my bin/cr0' 'ui' '--view=jobs' \"$@\"\n") {
		t.Errorf("hold script: %s", holdScript(&l))
	}
	l.Target = filepath.Join(home, "cr0")
	os.WriteFile(l.Target, nil, 0o755)
	if c, _ := Plan([]Launcher{l}, []Launcher{l}, nil); len(c) != 0 {
		t.Error("same launcher renewed")
	}
	old := l
	old.Args = nil
	if c, _ := Plan([]Launcher{l}, []Launcher{old}, nil); len(c) != 1 {
		t.Error("changed arguments renew the launcher")
	}
}
