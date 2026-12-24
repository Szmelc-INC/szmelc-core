package apps

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

func sandbox(t *testing.T) string {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("XDG_DATA_HOME", filepath.Join(h, "data"))
	t.Setenv("XDG_BIN_HOME", filepath.Join(h, "bin"))
	return h
}

func put(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestParallelStateKeepsEveryApp(t *testing.T) {
	sandbox(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := LoadState()
			if err == nil {
				err = s.set(fmt.Sprint("app", i), &Record{Version: "1"})
			}
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if s, err := LoadState(); err != nil || len(s.Apps) != 20 {
		t.Fatalf("%d apps, %v", len(s.Apps), err)
	}
}

func TestBrokenStateIsNotOverwritten(t *testing.T) {
	sandbox(t)
	put(t, filepath.Join(DataDir(), "state.json"), "{broken")
	if _, err := LoadState(); err == nil {
		t.Fatal("accepted a broken state file")
	}
}

func TestSwitchAndRemove(t *testing.T) {
	sandbox(t)
	st, _ := LoadState()
	put(t, filepath.Join(appDir("foo"), "foo"), "#!/bin/sh\n")
	if err := link("foo", []string{"foo"}); err != nil {
		t.Fatal(err)
	}
	if err := st.set("foo", &Record{Bins: []string{"foo"}}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(BinDir(), "foo")
	here := func() bool { _, err := os.Stat(p); return err == nil }
	for _, on := range []bool{false, true} {
		if err := Switch(st, "foo", on); err != nil || here() != on || st.Apps["foo"].Off == on {
			t.Fatalf("on=%v here=%v err=%v", on, here(), err)
		}
	}
	// While it is off, somebody else takes the name: it must survive everything.
	_ = Switch(st, "foo", false)
	put(t, p, "foreign")
	if Switch(st, "foo", true) == nil {
		t.Error("replaced a foreign command")
	}
	if err := Remove(st, "foo"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "foreign" {
		t.Error("a foreign command was touched")
	}
}

func TestIdentify(t *testing.T) {
	h := sandbox(t)
	a := &catalog.App{Name: "ocr", Module: "x/ocr"}
	for name, c := range map[string]struct {
		body string
		ok   bool
	}{
		"ours":    {"#!/bin/sh\n# Szmelc.INC tool\n", true},
		"foreign": {"#!/bin/sh\necho ocr\n", false},
		"binary":  {"\x7fELF szmelc", false},
	} {
		p := filepath.Join(h, name)
		put(t, p, c.body)
		if _, ok := identify(p, a); ok != c.ok {
			t.Errorf("%s: %v", name, ok)
		}
	}
	// The test binary is a Go program of another module.
	if self, err := os.Executable(); err == nil {
		if _, ok := identify(self, a); ok {
			t.Error("took a foreign Go binary for ours")
		}
	}
}

func TestPutSelfLeavesOtherPrograms(t *testing.T) {
	h := sandbox(t)
	p := filepath.Join(h, "bin", "szmelc")
	put(t, p, "#!/bin/bash\n# another program called szmelc\n")
	if PutSelf(p, []byte("new")) == nil {
		t.Error("overwrote a different szmelc")
	}
	if err := os.Symlink("/nowhere", filepath.Join(h, "dangling")); err != nil {
		t.Fatal(err)
	}
	if PutSelf(filepath.Join(h, "dangling"), []byte("new")) == nil {
		t.Error("replaced a dangling link")
	}
	if err := PutSelf(filepath.Join(h, "fresh", "szmelc"), []byte("new")); err != nil {
		t.Error(err)
	}
}

func TestAvailableOnWindows(t *testing.T) {
	goApp := &catalog.App{Build: &catalog.Build{Type: "go"}}
	for _, c := range []struct {
		app  *catalog.App
		goos string
		want bool
	}{
		{goApp, "windows", true},
		{&catalog.App{Build: &catalog.Build{Type: "go"}, OS: []string{"linux"}}, "windows", false},
		{&catalog.App{Build: &catalog.Build{Type: "copy"}}, "windows", false},
		{&catalog.App{}, "windows", false},
		{&catalog.App{}, "linux", true},
		{&catalog.App{OS: []string{"linux"}}, "darwin", false},
	} {
		if got := availableOn(c.app, c.goos); got != c.want {
			t.Errorf("%+v on %s: %v", c.app, c.goos, got)
		}
	}
}

func TestUserPathList(t *testing.T) {
	id := func(s string) string { return s }
	exp := func(s string) string { return strings.ReplaceAll(s, "%LOCALAPPDATA%", `C:\Users\x\AppData\Local`) }
	dir := `C:\Users\x\AppData\Local\szmelc-core\bin`
	if v, add := pathWith(`C:\a;C:\b;`, dir, id); !add || v != `C:\a;C:\b;`+dir {
		t.Errorf("add: %q", v)
	}
	if v, add := pathWith("", dir, id); !add || v != dir {
		t.Errorf("empty: %q", v)
	}
	if _, add := pathWith(`C:\a;%LOCALAPPDATA%\SZMELC-CORE\bin\`, dir, exp); add {
		t.Error("added a directory that was there under another spelling")
	}
	if v, rm := pathWithout(`C:\a;`+dir+`;C:\b`, dir, id); !rm || v != `C:\a;C:\b` {
		t.Errorf("remove: %q", v)
	}
	if v, rm := pathWithout(`C:\a`, dir, id); rm || v != `C:\a` {
		t.Errorf("remove missing: %q", v)
	}
}
