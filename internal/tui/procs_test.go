package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/procs"
)

func fixtureUnits() procs.Units {
	next := time.Now().Add(12 * time.Minute)
	return procs.Units{Init: "systemd", Units: []procs.Unit{
		{Name: "wrapi.service", Scope: "user", Load: "loaded", Active: "active", Sub: "running", Enabled: "enabled",
			Description: "WRAPI - AI chat wrapper API (localhost) with a long description that has to be cut somewhere",
			Exec:        []string{"/home/u/.local/bin/wrapi", "serve"}, Path: "/home/u/.config/systemd/user/wrapi.service", App: "wrapi"},
		{Name: "claude-budget-watch.timer", Scope: "user", Active: "active", Sub: "waiting", Enabled: "enabled", Next: next, App: "agentic-101"},
		{Name: "szmelc-mem-ingest.service", Scope: "system", Active: "failed", Sub: "failed", Enabled: "static", App: "szmelc"},
		{Name: "accounts-daemon.service", Scope: "system", Active: "active", Sub: "running", Enabled: "enabled", Description: "Accounts Service"},
	}}
}

func fixtureProcs() procs.Snapshot {
	start := time.Now().Add(-3 * time.Hour)
	return procs.Snapshot{CPU: 0.42, MemTotal: 64 << 30, MemUsed: 25 << 30, Procs: []procs.Proc{
		{PID: 1, Name: "systemd", User: "root", RSS: 12 << 20, Start: start, Args: []string{"/sbin/init"}},
		{PID: 4242, PPID: 1, Name: "wrapi", User: "silverx", RSS: 300 << 20, CPU: 12.5, Start: start, App: "wrapi", Threads: 9,
			Exe: "/home/u/.local/bin/wrapi", Cwd: "/home/u", Args: []string{"/home/u/.local/bin/wrapi", "serve", "--with", "a", "very", "long", "command", "line", "indeed"}},
		{PID: 4300, PPID: 4242, Name: "wrapi", User: "silverx", RSS: 17 << 20, CPU: 0.1, Start: start, App: "wrapi", Args: []string{"wrapi", "mcp"}},
		{PID: 999, PPID: 1, Name: "Isolated Web Co", User: "silverx", RSS: 2 << 30, CPU: 88, Start: start, Args: []string{"/usr/lib/firefox/firefox", "-contentproc"}},
	}}
}

// loaded opens a tab and feeds it fixture data.
func loaded(t *testing.T, w, h int, id string) model {
	t.Helper()
	m := testModel(t, w, h)
	m.goTab(id)
	mm, _ := m.Update(daemonsLoaded{res: fixtureUnits()})
	mm, _ = mm.Update(procsLoaded{snap: fixtureProcs()})
	return mm.(model)
}

func fits(t *testing.T, name string, s string, w, h int) {
	t.Helper()
	ls := strings.Split(s, "\n")
	if len(ls) > h {
		t.Errorf("%s: %d lines > %d", name, len(ls), h)
	}
	for i, l := range ls {
		if lipgloss.Width(l) > w {
			t.Errorf("%s: line %d is %d wide > %d", name, i, lipgloss.Width(l), w)
		}
	}
}

func TestSzmelcTabsFitWindow(t *testing.T) {
	for _, id := range []string{"daemons", "processes"} {
		for _, size := range [][2]int{{40, 10}, {80, 24}, {160, 45}} {
			m := loaded(t, size[0], size[1], id)
			if m.cur().ID() != id {
				t.Fatalf("on %s, want %s", m.cur().ID(), id)
			}
			for _, keys := range [][]string{nil, {"a"}, {"t"}, {"o", "o"}, {"/", "w", "r"}, {"/", "z", "z", "z", "enter"}, {"f1"}} {
				fits(t, id+" "+strings.Join(keys, ""), press(m, keys...).View(), size[0], size[1])
			}
		}
	}
}

func TestDaemonsTab(t *testing.T) {
	m := loaded(t, 160, 45, "daemons")
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "wrapi.service") || strings.Contains(v, "accounts-daemon") || !strings.Contains(v, "1 failed") {
		t.Fatalf("szmelc only view:\n%s", v)
	}
	if v = ansi.Strip(press(m, "a").View()); !strings.Contains(v, "accounts-daemon") {
		t.Fatalf("all view:\n%s", v)
	}
	tab := m.cur().(*daemonsTab)
	for _, k := range []string{"s", "S", "R", "e", "l", "enter"} {
		if tab.Update(keyMsg(k)) == nil {
			t.Errorf("%s: no command", k)
		}
	}
	// Nothing Szmelc: a hint with the total.
	m = testModel(t, 80, 24)
	m.goTab("daemons")
	mm, _ := m.Update(daemonsLoaded{res: procs.Units{Init: "systemd", Units: fixtureUnits().Units[3:]}})
	if v := ansi.Strip(mm.(model).View()); !strings.Contains(v, "No Szmelc daemons here (1 units in total)") {
		t.Fatalf("hint:\n%s", v)
	}
	// Stale ticks stop the chain; the current one goes on.
	if tab.Update(daemonsTick{gen: tab.gen - 1}) != nil {
		t.Fatal("stale tick reloaded")
	}
	tab.active = true
	if tab.Update(daemonsTick{gen: tab.gen}) == nil {
		t.Fatal("current tick did not reload")
	}
}

func TestProcsTab(t *testing.T) {
	m := loaded(t, 120, 30, "processes")
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "4242") || strings.Contains(v, "firefox") || !strings.Contains(v, "2 Szmelc") {
		t.Fatalf("szmelc only:\n%s", v)
	}
	tab := m.cur().(*procsTab)
	if tab.Update(keyMsg("k")) == nil || tab.Update(keyMsg("K")) == nil || tab.Update(keyMsg("enter")) == nil {
		t.Fatal("k, K or enter gave no command")
	}
	if tab.list.Cur != 0 {
		t.Fatal("k moved the selection")
	}
	m = press(m, "a", "t")
	tab = m.cur().(*procsTab)
	tr := tab.view()
	if tr[0].PID != 1 || tr[len(tr)-1].Depth == 0 && tr[len(tr)-1].PID == 4300 {
		t.Fatalf("tree %+v", tr)
	}
	m = press(m, "t", "o")
	if procs.Sorts[m.cur().(*procsTab).sort] != "mem" {
		t.Fatal("o did not cycle the sort")
	}
	if p := m.cur().(*procsTab).view()[0]; p.PID != 999 {
		t.Fatalf("mem sort first %d", p.PID)
	}
	// Mouse: rows start under the summary and the header.
	tab = m.cur().(*procsTab)
	tab.Update(tea.MouseMsg{X: 5, Y: 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if tab.list.Cur != 1 {
		t.Fatalf("click on content line 3 selected row %d", tab.list.Cur)
	}
}
