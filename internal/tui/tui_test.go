package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
	"github.com/Szmelc-INC/szmelc-core/internal/cli"
)

func testModel(t *testing.T, w, h int) model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newModel(&Env{App: &cli.App{}})
	mm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m = mm.(model)
	app := &catalog.App{Name: "termo", Repo: "Szmelc-INC/termo", Desc: "a terminal thing"}
	mm, _ = m.Update(appsLoaded{list: []apps.Status{
		{Name: "szmelc", Via: "session", Local: "0.3.0", App: &catalog.App{Name: "szmelc", Desc: "this program"}},
		{Name: "termo", Via: apps.ViaCore, Local: "0.1.0", Remote: "0.2.0", Update: true, App: app},
	}})
	return mm.(model)
}

// clickOn clicks the middle of the zone with that id.
func clickOn(t *testing.T, m model, id string) model {
	t.Helper()
	m.View()
	for _, z := range m.z.list {
		if z.id == id {
			mm, _ := m.Update(tea.MouseMsg{X: (z.x0 + z.x1) / 2, Y: z.y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
			return mm.(model)
		}
	}
	t.Fatalf("no zone %q in %v", id, m.z.list)
	return m
}

func press(m model, keys ...string) model {
	for _, k := range keys {
		mm, _ := m.Update(keyMsg(k))
		m = mm.(model)
	}
	return m
}

func TestMouseSwitchesTabsAndSections(t *testing.T) {
	m := testModel(t, 120, 30)
	m = clickOn(t, m, "tab:1")
	if m.cur().ID() != "daemons" {
		t.Fatalf("tab click: on %s", m.cur().ID())
	}
	m = clickOn(t, m, "sec:1")
	if m.sec != 1 {
		t.Fatalf("section click: section %d", m.sec)
	}
	m = clickOn(t, m, "key:f2")
	if _, ok := m.over.(*settingsView); !ok {
		t.Fatalf("F2 keycap did not open settings: %T", m.over)
	}
}

func TestKeys(t *testing.T) {
	m := testModel(t, 100, 30)
	if m = press(m, "tab"); m.cur().ID() != "daemons" {
		t.Fatalf("tab: %s", m.cur().ID())
	}
	if m = press(m, "]"); m.sec != 1 {
		t.Fatal("] did not switch the section")
	}
	if m = press(m, "f1"); m.over == nil {
		t.Fatal("F1 did not open help")
	}
	if m = press(m, "esc"); m.over != nil {
		t.Fatal("esc did not close help")
	}
	m = press(m, ":", "g", "o", " ", "a", "p", "p", "s", "enter")
	if m.over != nil || m.cur().ID() != "apps" {
		t.Fatalf("palette 'go apps': over %T, tab %s", m.over, m.cur().ID())
	}
}

func TestSettingsSavesTheme(t *testing.T) {
	m := testModel(t, 100, 30)
	m = press(m, "f2", "right")
	if got := m.env.App.Option("theme"); got != "mono" {
		t.Fatalf("theme after right: %q", got)
	}
	b, err := os.ReadFile(cli.ConfigPath())
	if err != nil || !strings.Contains(string(b), `"theme": "mono"`) {
		t.Fatalf("config not saved: %s %v", b, err)
	}
}

func TestViewFitsWindow(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {80, 24}, {160, 50}} {
		m := testModel(t, size[0], size[1])
		for _, keys := range [][]string{nil, {"f1"}, {"f2"}, {":"}, {"tab", "tab", "tab"}} {
			mm := press(m, keys...)
			ls := strings.Split(mm.View(), "\n")
			if len(ls) > size[1] {
				t.Errorf("%v %v: %d lines", size, keys, len(ls))
			}
			for i, l := range ls {
				if lipgloss.Width(l) > size[0] {
					t.Errorf("%v %v: line %d is %d wide", size, keys, i, lipgloss.Width(l))
				}
			}
		}
	}
}

// TestSnapshot writes plain frames to $SZMELC_TUI_SNAPSHOT for a look by eye.
func TestSnapshot(t *testing.T) {
	out := os.Getenv("SZMELC_TUI_SNAPSHOT")
	if out == "" {
		t.Skip("set SZMELC_TUI_SNAPSHOT to a file")
	}
	m := testModel(t, 120, 26)
	var b strings.Builder
	for _, keys := range [][]string{nil, {"f1"}, {"f2"}, {":", "t", "h"}, {"]"}} {
		b.WriteString("=== " + strings.Join(keys, " ") + "\n" + ansi.Strip(press(m, keys...).View()) + "\n")
	}
	os.WriteFile(out, []byte(b.String()), 0o644)
}

func TestF12Toggle(t *testing.T) {
	m := newModel(&Env{App: &cli.App{}})
	if m.mode != modeSzmelc || m.has("dashboard") || !m.has("apps") {
		t.Fatal("the Szmelc view must not carry the dashboard tabs")
	}
	n := len(m.all())
	m.toggle()
	if m.mode != modeOS || !m.has("dashboard") || m.has("apps") || len(m.all()) != n {
		t.Fatalf("after F12: mode %d, tabs %d of %d", m.mode, len(m.all()), n)
	}
	m.goTab("apps")
	if m.mode != modeSzmelc || m.cur().ID() != "apps" {
		t.Errorf("goTab across modes: mode %d tab %s", m.mode, m.cur().ID())
	}
}

func TestMonitorEmbedsUltui(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	os.MkdirAll(filepath.Join(dir, "szmelc-core"), 0o755)
	os.WriteFile(filepath.Join(dir, "szmelc-core", "monitor.json"),
		[]byte(`{"name":"t","layout":{"pane":{"type":"text","content":"hello monitor"}}}`), 0o644)
	m := newModel(&Env{App: &cli.App{}})
	m.goTab("monitor")
	if m.mode != modeOS || m.cur().ID() != "monitor" {
		t.Fatalf("goTab monitor: mode %d tab %s", m.mode, m.cur().ID())
	}
	if v := m.cur().View(60, 10); !strings.Contains(v, "hello monitor") {
		t.Errorf("monitor view:\n%s", v)
	}
	// Tab goes to the layout; ctrl+left leaves for the previous dashboard tab.
	mm, _ := m.key(tea.KeyMsg{Type: tea.KeyTab})
	m = mm.(model)
	if m.cur().ID() != "monitor" {
		t.Fatalf("tab left the monitor: %s", m.cur().ID())
	}
	mm, _ = m.key(tea.KeyMsg{Type: tea.KeyCtrlLeft})
	if id := mm.(model).cur().ID(); id != "software" {
		t.Errorf("ctrl+left: %s, want software", id)
	}
}

func TestMonitorGoPanes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	os.MkdirAll(filepath.Join(dir, "szmelc-core"), 0o755)
	os.WriteFile(filepath.Join(dir, "szmelc-core", "monitor.json"), []byte(`{"name":"t","layout":{"direction":"row","children":[
		{"size":"50%","pane":{"type":"szmelc-dashboard","title":" dash pane"}},
		{"size":"*","pane":{"type":"szmelc-hardware","title":" hw pane"}}]}}`), 0o644)
	m := newModel(&Env{App: &cli.App{}})
	m.goTab("monitor")
	v := m.cur().View(100, 20)
	for _, want := range []string{"dash pane", "hw pane"} {
		if !strings.Contains(v, want) {
			t.Errorf("monitor view lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "Monitor:") {
		t.Errorf("layout did not load:\n%s", v)
	}
}
