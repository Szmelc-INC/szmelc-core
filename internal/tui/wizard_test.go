package tui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

func testWizard(d cli.WizardData, w, h int) *wizard {
	if d.System == nil {
		d.System = &platform.Info{Name: "Arch Linux", OS: "linux", Arch: "amd64"}
	}
	if d.Launchers == "" {
		d.Launchers = "menu"
	}
	wz := newWizard(&d)
	wz.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return wz
}

func (w *wizard) press(keys ...string) *wizard {
	for _, k := range keys {
		w.Update(keyMsg(k))
	}
	return w
}

func wizardApps(n int) (out []cli.WizardApp) {
	for i := range n {
		out = append(out, cli.WizardApp{Name: fmt.Sprintf("app%02d", i), Title: fmt.Sprintf("App %02d", i), Desc: "does things"})
	}
	return out
}

func TestWizardChoices(t *testing.T) {
	apps := wizardApps(3)
	apps[0].Installed = true
	w := testWizard(cli.WizardData{NoSAUR: true, Apps: apps, ShellOn: true,
		Findings: []cli.Finding{{Name: "git", Program: "git", Detail: "missing"}}}, 80, 24)
	want := [][]string{{"install", "--user"}, {"repo", "add", "saur"}, {"fix"}}
	if got := cli.WizardCommands(w.choice()); !reflect.DeepEqual(got, want) {
		t.Fatalf("defaults: %v", got)
	}
	w.press("enter", " ", "enter", "a") // no repairs, every app
	w.press("enter", "down", "down", " ")
	want = [][]string{{"install", "--user"}, {"config", "launchers", "desktop"}, {"repo", "add", "saur"}, {"install", "app01", "app02"}}
	if got := cli.WizardCommands(w.choice()); !reflect.DeepEqual(got, want) {
		t.Fatalf("picked: %v", got)
	}
	if w.press("enter"); w.done || w.pages[w.page].title != "Summary" {
		t.Fatal("ENTER before the summary must not finish")
	}
	if w.press("enter"); !w.done {
		t.Fatal("ENTER on the summary must finish")
	}
	if w = testWizard(cli.WizardData{}, 80, 24).press("tab", "tab", "tab", "tab", "q"); w.done {
		t.Fatal("q on the summary must not run anything")
	}
}

// Everything a page says can be scrolled to, whatever can be picked there.
func TestWizardShowsAll(t *testing.T) {
	var fs []cli.Finding
	for i := range 40 {
		fs = append(fs, cli.Finding{Name: fmt.Sprintf("check%02d", i), Detail: "something is wrong here", Hint: strings.Repeat("do this by hand ", 6) + fmt.Sprintf("end%02d", i)})
	}
	w := testWizard(cli.WizardData{Core: "/usr/bin/szmelc", Findings: fs, Apps: wizardApps(60)}, 80, 24)
	seen := func(downs int) string {
		var b strings.Builder
		for range downs {
			b.WriteString(ansi.Strip(w.View()))
			w.press("down")
		}
		return b.String()
	}
	w.press("tab")
	s := seen(41)
	for i := range 40 {
		if !strings.Contains(s, fmt.Sprintf("check%02d", i)) || !strings.Contains(s, fmt.Sprintf("end%02d", i)) {
			t.Errorf("finding %d is never shown whole", i)
		}
	}
	w.press("tab", "a", "tab", "tab")
	s = seen(30)
	for i := range 60 {
		if !strings.Contains(s, fmt.Sprintf("app%02d", i)) {
			t.Errorf("the summary never shows app%02d", i)
		}
	}
}

func TestWizardFitsWindow(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {80, 24}, {160, 50}} {
		w := testWizard(cli.WizardData{NoSAUR: true, Apps: wizardApps(60), Tools: []string{"git"}, Lacking: []string{"go", "make"}}, size[0], size[1])
		for p := range w.pages {
			for range 5 {
				ls := strings.Split(w.View(), "\n")
				if len(ls) > size[1] {
					t.Errorf("%v page %d: %d lines", size, p, len(ls))
				}
				for i, l := range ls {
					if lipgloss.Width(l) > size[0] {
						t.Errorf("%v page %d: line %d is %d wide", size, p, i, lipgloss.Width(l))
					}
				}
				w.press("down")
			}
			w.press("tab")
		}
	}
}
