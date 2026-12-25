package tui

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

func toolsFixture() ([]platform.ManagerDetail, []platform.ToolDetail) {
	long := "https://example.org/a/very/long/path/that/never/fits/in/a/narrow/terminal/at/all"
	ms := []platform.ManagerDetail{
		{Name: "pacman", Kind: platform.KindSystem, Path: "/usr/bin/pacman", Primary: true, Version: "7.1.0", Packages: 2664,
			Repos: []platform.Repo{
				{Name: "core", Kind: "official", State: "enabled", Source: "/etc/pacman.conf", Servers: 3},
				{Name: "multilib", Kind: "official", State: "disabled", URL: long, Note: "uncomment [multilib] and its Include in /etc/pacman.conf"},
				{Name: "saur", Kind: "szmelc", State: "available", Add: []string{"repo", "add", "saur"}},
				{Name: "aur", Kind: "aur", State: "enabled", Note: "reachable via yay"},
			},
			Commands: []platform.CmdLine{{Op: "install", Argv: []string{"sudo", "pacman", "-S", "--needed", "<pkg>"}}, {Op: "remove", Argv: []string{"sudo", "pacman", "-Rs", "<pkg>"}}, {Op: "upgrade", Argv: []string{"sudo", "pacman", "-Syyu"}}}},
		{Name: "yay", Kind: platform.KindAUR, Path: "/usr/bin/yay", Version: "12.3.5", Packages: 12},
		{Name: "flatpak", Kind: platform.KindUniversal, Path: "/usr/bin/flatpak", Version: "1.15.8", Packages: -1, Repos: []platform.Repo{{Name: "flathub", Kind: "remote", State: "enabled"}}},
		{Name: "pip", Kind: platform.KindLanguage, Path: long, Version: "24.0", Packages: 3},
	}
	ts := []platform.ToolDetail{
		{Name: "curl", Kind: "download", Path: "/usr/bin/curl", Version: "8.5.0"},
		{Name: "aria2c", Kind: "download"},
		{Name: "git", Kind: "vcs", Path: "/usr/bin/git", Version: "2.43.0"},
	}
	return ms, ts
}

func toolsModel(t *testing.T, w, h int) (model, *toolsTab) {
	t.Helper()
	m := testModel(t, w, h)
	m.goTab("tools")
	tab, ok := m.cur().(*toolsTab)
	if !ok {
		t.Fatalf("tab is %T", m.cur())
	}
	tab.gen = 1
	ms, ts := toolsFixture()
	mm, _ := m.Update(toolsMgrMsg{1, ms})
	mm, _ = mm.(model).Update(toolsToolMsg{1, ts})
	return mm.(model), tab
}

func TestToolsViewFitsWindow(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {80, 24}, {100, 30}, {160, 45}} {
		for _, keys := range [][]string{nil, {"v"}, {"v", "v"}, {"/", "p"}, {"down", "down"}, {"v", "down", "down", "down"}} {
			m, _ := toolsModel(t, size[0], size[1])
			ls := strings.Split(press(m, keys...).View(), "\n")
			if len(ls) > size[1] {
				t.Errorf("%v %v: %d lines", size, keys, len(ls))
			}
			for i, l := range ls {
				if lipgloss.Width(l) > size[0] {
					t.Errorf("%v %v: line %d is %d wide: %q", size, keys, i, lipgloss.Width(l), ansi.Strip(l))
				}
			}
		}
	}
}

func TestToolsViewsAndFilter(t *testing.T) {
	m, tab := toolsModel(t, 160, 45)
	if got := tab.Status(); got != "4 managers, 5 repos, 2 tools" {
		t.Errorf("status: %q", got)
	}
	plain := ansi.Strip(m.View())
	for _, want := range []string{"pacman", "7.1.0", "2664", "Repositories", "sudo pacman -Syyu", "primary"} {
		if !strings.Contains(plain, want) {
			t.Errorf("managers view lacks %q", want)
		}
	}
	m = press(m, "v")
	plain = ansi.Strip(m.View())
	for _, want := range []string{"multilib", "saur", "flathub", "available"} {
		if !strings.Contains(plain, want) {
			t.Errorf("repos view lacks %q", want)
		}
	}
	m = press(m, "v")
	if plain = ansi.Strip(m.View()); !strings.Contains(plain, "not found") || !strings.Contains(plain, "8.5.0") {
		t.Errorf("tools view: %s", plain)
	}
	m = press(m, "/", "g", "i", "t", "enter")
	if n := tab.count(); n != 1 {
		t.Errorf("filter git: %d rows", n)
	}
	if m = press(m, "esc"); tab.count() != 3 {
		t.Errorf("esc did not clear the filter: %d", tab.count())
	}
}

func TestToolsEnter(t *testing.T) {
	m, tab := toolsModel(t, 120, 30)
	if cmd := tab.enter(); cmd == nil {
		t.Error("enter on a manager runs szmelc tools NAME")
	}
	m = press(m, "v", "down", "down") // saur: available, szmelc can add it
	if cmd := tab.enter(); cmd == nil {
		t.Error("enter on saur should run szmelc repo add")
	}
	press(m, "up", "up") // core is enabled: only a message
	if v := tab.shownRepos(); v[tab.lists[viewRepos].Cur].Name != "core" {
		t.Fatalf("cursor on %s", v[tab.lists[viewRepos].Cur].Name)
	}
	msg := tab.enter()()
	if f, ok := msg.(flashMsg); !ok || !strings.Contains(f.text, "already enabled") {
		t.Errorf("enter on an enabled repo: %#v", msg)
	}
}

func TestToolsStaleProbeIgnored(t *testing.T) {
	_, tab := toolsModel(t, 100, 30)
	tab.gen = 2
	ms, _ := toolsFixture()
	tab.Update(toolsMgrMsg{1, ms[:1]})
	if len(tab.mgrs) != 4 {
		t.Errorf("stale result replaced the list: %d", len(tab.mgrs))
	}
}

func TestToolsMouse(t *testing.T) {
	m, tab := toolsModel(t, 120, 30)
	m.View()
	tab.Update(tea.MouseMsg{X: tab.tabX[viewTools][0] + 1, Y: 0, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if tab.view != viewTools {
		t.Errorf("clicking the selector: view %d", tab.view)
	}
	tab.Update(tea.MouseMsg{X: 5, Y: 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if tab.lists[viewTools].Cur != 1 {
		t.Errorf("click selected row %d", tab.lists[viewTools].Cur)
	}
}

// TestToolsSnapshot writes plain frames to $SZMELC_TUI_SNAPSHOT for a look by eye.
func TestToolsSnapshot(t *testing.T) {
	out := os.Getenv("SZMELC_TOOLS_SNAPSHOT")
	if out == "" {
		t.Skip("set SZMELC_TOOLS_SNAPSHOT to a file")
	}
	var b strings.Builder
	for _, size := range [][2]int{{80, 24}, {140, 30}} {
		for _, keys := range [][]string{nil, {"v"}, {"v", "v"}} {
			m, _ := toolsModel(t, size[0], size[1])
			b.WriteString("=== " + strings.Join(keys, " ") + "\n" + ansi.Strip(press(m, keys...).View()) + "\n")
		}
	}
	os.WriteFile(out, []byte(b.String()), 0o644)
}
