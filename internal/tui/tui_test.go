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
	"github.com/Szmelc-INC/szmelc-core/internal/sysinfo"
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
	m = clickOn(t, m, "key:f12")
	if m.mode != vOS {
		t.Fatalf("F12 chip click: view %d", m.mode)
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
	if m = press(m, "]"); m.mode != vTools {
		t.Fatal("] did not switch the view")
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

func TestViews(t *testing.T) {
	m := newModel(&Env{App: &cli.App{}})
	if m.mode != vSzmelc || m.has("dashboard") || m.has("tools") || !m.has("apps") {
		t.Fatal("F9 Szmelc must carry only the Szmelc tabs")
	}
	n := len(m.all())
	for i, want := range []string{"apps", "tools", "monitor", "dashboard"} {
		mm, _ := m.key(keyMsg(viewKeys[i]))
		m = mm.(model)
		if m.mode != i || m.cur().ID() != want || len(m.all()) != n {
			t.Fatalf("%s: view %d tab %s (%d of %d tabs)", viewKeys[i], m.mode, m.cur().ID(), len(m.all()), n)
		}
	}
	m.goTab("apps")
	if m.mode != vSzmelc || m.cur().ID() != "apps" {
		t.Errorf("goTab across views: view %d tab %s", m.mode, m.cur().ID())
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
	if m.mode != vMonitors || m.cur().ID() != "monitor" {
		t.Fatalf("goTab monitor: mode %d tab %s", m.mode, m.cur().ID())
	}
	if v := m.cur().View(60, 10); !strings.Contains(v, "hello monitor") {
		t.Errorf("monitor view:\n%s", v)
	}
	// Inside, Tab goes to the layout; ctrl+left leaves for the previous monitor.
	m = press(m, "enter", "tab")
	if m.cur().ID() != "monitor" || !m.in {
		t.Fatalf("tab inside left the monitor: %s, in %v", m.cur().ID(), m.in)
	}
	mm, _ := m.key(tea.KeyMsg{Type: tea.KeyCtrlLeft})
	if m := mm.(model); m.cur().ID() == "monitor" || !m.in {
		t.Errorf("ctrl+left stayed on %s or left the panes (in %v)", m.cur().ID(), m.in)
	}
}

func TestMonitorFocusStack(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	os.MkdirAll(filepath.Join(dir, "szmelc-core"), 0o755)
	os.WriteFile(filepath.Join(dir, "szmelc-core", "monitor.json"),
		[]byte(`{"name":"t","layout":{"pane":{"type":"text","content":"x"}}}`), 0o644)
	m := newModel(&Env{App: &cli.App{}})
	m.goTab("monitor")
	m.cur().View(60, 10)
	if !m.atBar() {
		t.Fatal("a monitor does not open on the tab bar")
	}
	n := len(m.sections[m.sec].Tabs)
	// The tab bar: Tab and the digits pick monitors, wrapping around.
	if m = press(m, "tab"); m.tab[m.sec] != 1 {
		t.Fatalf("tab on the bar: tab %d", m.tab[m.sec])
	}
	if m = press(m, "shift+tab", "shift+tab"); m.tab[m.sec] != n-1 {
		t.Fatalf("shift+tab did not wrap: tab %d of %d", m.tab[m.sec], n)
	}
	if m = press(m, "1"); m.cur().ID() != "monitor" || !m.atBar() {
		t.Fatalf("1: on %s, at bar %v", m.cur().ID(), m.atBar())
	}
	// Enter goes in, Enter again locks the pane; Esc releases it, Esc again
	// returns to the bar, where Tab cycles monitors again.
	m = press(m, "enter", "enter")
	if !m.in || m.cur().(*monitorTab).Top() {
		t.Fatalf("enter enter: in %v, top %v", m.in, m.cur().(*monitorTab).Top())
	}
	if m = press(m, "tab"); m.cur().ID() != "monitor" {
		t.Fatalf("tab in a locked pane switched to %s", m.cur().ID())
	}
	if m = press(m, "esc"); !m.in || !m.cur().(*monitorTab).Top() {
		t.Fatalf("first esc: in %v, top %v", m.in, m.cur().(*monitorTab).Top())
	}
	if m = press(m, "esc"); !m.atBar() {
		t.Fatal("second esc did not return to the tab bar")
	}
	if m = press(m, "tab"); m.tab[m.sec] != 1 {
		t.Errorf("tab after climbing out: tab %d", m.tab[m.sec])
	}
	// An arrow goes in by itself; a click on the footer's esc climbs out.
	if m = press(m, "1", "down"); !m.in {
		t.Error("an arrow on the bar did not go into the panes")
	}
	if m = clickOn(t, m, "hint:esc"); !m.atBar() {
		t.Error("clicking the esc hint did not return to the tab bar")
	}
}

func TestTabCarousel(t *testing.T) {
	m := testModel(t, 120, 30)
	if m = press(m, "tab", "tab", "tab"); m.cur().ID() != "apps" {
		t.Errorf("tab x3 did not wrap: on %s", m.cur().ID())
	}
	if m = press(m, "shift+tab"); m.cur().ID() != "processes" {
		t.Errorf("shift+tab did not wrap: on %s", m.cur().ID())
	}
	if m = press(m, "2"); m.cur().ID() != "daemons" {
		t.Errorf("2: on %s", m.cur().ID())
	}
	// F10 has one tab with three lists: they are the carousel there.
	m = press(m, "f10")
	tools := m.cur().(*toolsTab)
	for i, want := range []int{1, 2, 0} {
		if m = press(m, "tab"); tools.view != want {
			t.Errorf("tools tab #%d: list %d, want %d", i+1, tools.view, want)
		}
	}
	if m = press(m, "shift+tab"); tools.view != 2 {
		t.Errorf("tools shift+tab did not wrap: list %d", tools.view)
	}
	if m = press(m, "1"); tools.view != 0 {
		t.Errorf("tools 1: list %d", tools.view)
	}
	if m = press(m, "3"); tools.view != 2 {
		t.Errorf("tools 3: list %d", tools.view)
	}
}

func TestCarouselPick(t *testing.T) {
	c := Carousel{Cur: 2, N: 3}
	for k, want := range map[string]int{"tab": 0, "shift+tab": 1, "1": 0, "3": 2} {
		if got, ok := c.Pick(k); !ok || got != want {
			t.Errorf("Pick(%q) = %d, %v; want %d", k, got, ok, want)
		}
	}
	for _, k := range []string{"4", "0", "x", "enter"} {
		if _, ok := c.Pick(k); ok {
			t.Errorf("Pick(%q) took the key", k)
		}
	}
	if _, ok := (Carousel{}).Pick("tab"); ok {
		t.Error("an empty carousel took tab")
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

func TestExpertMode(t *testing.T) {
	m := testModel(t, 120, 30)
	m = press(m, "f2")
	if _, ok := m.over.(*settingsView); !ok {
		t.Fatalf("F2: %T", m.over)
	}
	m = press(m, "f2")
	if _, ok := m.over.(*expertView); !ok {
		t.Fatalf("F2 F2: %T", m.over)
	}
	m = press(m, "enter") // Frame stats on
	if !m.ex.frames || !strings.Contains(ansi.Strip(m.View()), "msg/s") {
		t.Error("frame stats not shown")
	}
	m = press(m, "esc")
	for _, k := range konamiCode {
		m = press(m, k)
	}
	if !m.ex.faraon {
		t.Error("Konami code did not start Faraon mode")
	}
}

func TestStartView(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := &cli.App{}
	if err := a.SetOption("start-view", "os"); err != nil {
		t.Fatal(err)
	}
	m := newModel(&Env{App: a})
	if m.mode != vOS || m.cur().ID() != "dashboard" {
		t.Errorf("start-view os: view %d tab %s", m.mode, m.cur().ID())
	}
	if m.Init() == nil {
		t.Error("start-view os: Init starts nothing, the dashboard would never collect")
	}
	a.SetOption("start-view", "last")
	a.SetOption("last-view", "monitors")
	if m := newModel(&Env{App: a}); m.mode != vMonitors {
		t.Errorf("start-view last: view %d", m.mode)
	}
}

func TestReloadMonitors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	m := newModel(&Env{App: &cli.App{}})
	n := len(m.views[vMonitors].sections[0].Tabs)
	os.MkdirAll(filepath.Join(dir, "szmelc-core", "monitors"), 0o755)
	os.WriteFile(filepath.Join(dir, "szmelc-core", "monitors", "x.json"), []byte(`{"name":"x","layout":{"pane":{"type":"text","content":"x"}}}`), 0o644)
	m.reloadMonitors()
	if got := len(m.views[vMonitors].sections[0].Tabs); got != n+1 {
		t.Errorf("after reload: %d tabs, want %d", got, n+1)
	}
}

func TestAltDigitsInMonitors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	os.MkdirAll(filepath.Join(dir, "szmelc-core"), 0o755)
	os.WriteFile(filepath.Join(dir, "szmelc-core", "monitor.json"), []byte(`{"name":"t","layout":{"pane":{"type":"text","content":"x"}}}`), 0o644)
	m := newModel(&Env{App: &cli.App{}})
	m.goTab("monitor")
	m.cur().View(40, 10)
	mm, _ := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2"), Alt: true})
	if id := mm.(model).cur().ID(); id == "monitor" {
		t.Errorf("alt+2 stayed on %s", id)
	}
}

func TestOSPreview(t *testing.T) {
	m := newModel(&Env{App: &cli.App{}})
	real := m.os
	previewOS(&m)
	if m.os.ID == real.ID && sysinfo.KnownOS()[0].ID != real.ID {
		t.Fatal("preview did not change the OS")
	}
	for range sysinfo.KnownOS() {
		previewOS(&m)
	}
	if m.os.ID != real.ID {
		t.Errorf("after a full cycle: %q, want the real %q", m.os.ID, real.ID)
	}
}
