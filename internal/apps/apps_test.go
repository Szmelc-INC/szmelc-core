package apps

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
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
	put(t, filepath.Join(appDir("foo"), names("foo")[0]), "#!/bin/sh\n")
	if err := link("foo", []string{"foo"}); err != nil {
		t.Fatal(err)
	}
	if err := st.set("foo", &Record{Bins: []string{"foo"}}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(BinDir(), names("foo")[0])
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

func TestAvailableOn(t *testing.T) {
	goApp := &catalog.App{Build: &catalog.Build{Type: "go"}}
	for _, c := range []struct {
		app  *catalog.App
		goos string
		want bool
	}{
		{goApp, "windows", true},
		{&catalog.App{Build: &catalog.Build{Type: "go"}, OS: []string{"linux"}}, "windows", false},
		{&catalog.App{Build: &catalog.Build{Type: "copy"}}, "windows", true},
		{&catalog.App{Build: &catalog.Build{Type: "tree"}}, "windows", true},
		{&catalog.App{Build: &catalog.Build{Type: "make"}, OS: []string{"linux", "windows"}}, "windows", true},
		{&catalog.App{Build: &catalog.Build{Type: "rust"}}, "windows", false},
		{&catalog.App{}, "windows", false},
		{&catalog.App{}, "linux", true},
		{&catalog.App{OS: []string{"linux"}}, "darwin", false},
		// no recipe = only an Arch package: Linux only, whatever os says (T-0078)
		{&catalog.App{}, "darwin", false},
		{&catalog.App{}, "freebsd", false},
		{&catalog.App{OS: []string{"darwin"}}, "darwin", false},
		{&catalog.App{Build: &catalog.Build{Type: "go"}}, "darwin", true},
		{&catalog.App{Build: &catalog.Build{Type: "rust"}}, "freebsd", true},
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

func TestProgramFiles(t *testing.T) {
	bash := func() (string, error) { return `C:\Git\bin\bash.exe`, nil }
	noBash := func() (string, error) { return "", errors.New("no bash") }
	final := `C:\Users\x\AppData\Local\szmelc-core\apps\foo`
	cases := []struct {
		goos, src, data, script string
		want                    map[string]string // name -> part of its content
		fail                    bool
	}{
		{goos: "linux", src: "foo.sh", data: "#!/bin/sh\n", want: map[string]string{"foo": "#!/bin/sh\n"}},
		{goos: "linux", src: "foo.sh", data: "#!/bin/sh\n", script: "/a/tree/foo.sh", want: map[string]string{"foo": "exec '/a/tree/foo.sh' \"$@\""}},
		{goos: "windows", src: "dvd", data: "MZ\x90", want: map[string]string{"foo.exe": "MZ"}},
		{goos: "windows", src: "x.ps1", data: "Write-Host", want: map[string]string{"foo.ps1": "Write-Host", "foo.cmd": `-File "` + final + `\foo.ps1" %*`}},
		{goos: "windows", src: "main.ps1", data: "Write-Host", script: final + `\tree\main.ps1`, want: map[string]string{"foo.cmd": `ExecutionPolicy Bypass -File "` + final + `\tree\main.ps1" %*`}},
		{goos: "windows", src: "foo", data: "#!/usr/bin/env bash\n", want: map[string]string{"foo": "#!", "foo.cmd": `"C:\Git\bin\bash.exe" "C:/Users/x/AppData/Local/szmelc-core/apps/foo/foo" %*`}},
		{goos: "windows", src: "go.bat", data: "@echo hi", want: map[string]string{"foo.cmd": "@echo hi"}},
		{goos: "windows", src: "foo.py", data: "#!/usr/bin/env python3\n", fail: true},
		{goos: "windows", src: "foo.txt", data: "hello", fail: true},
	}
	for _, c := range cases {
		got, err := programFiles(c.goos, "foo", c.src, []byte(c.data), final, c.script, bash)
		if (err != nil) != c.fail {
			t.Errorf("%s %s: error %v", c.goos, c.src, err)
			continue
		}
		if len(got) != len(c.want) {
			t.Errorf("%s %s: files %v", c.goos, c.src, got)
		}
		for n, part := range c.want {
			if !strings.Contains(string(got[n]), part) {
				t.Errorf("%s %s: %s = %q, want %q in it", c.goos, c.src, n, got[n], part)
			}
		}
	}
	if _, err := programFiles("windows", "foo", "foo", []byte("#!/bin/bash\n"), final, "", noBash); err == nil {
		t.Error("a bash script without bash was accepted")
	}
	l := string(launcher("foo", `"100%.exe"`))
	if !strings.Contains(l, "\r\n") || !strings.HasSuffix(l, "exit /b %errorlevel%\r\n") || cmdQuote("100%") != `"100%%"` {
		t.Errorf("launcher %q", l)
	}
}

// A tree app keeps its whole clone; its command is a launcher that runs the
// script inside, so the script finds the files next to it.
func TestInstallTree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	h := sandbox(t)
	repo := filepath.Join(h, "repo")
	put(t, filepath.Join(repo, "tool"), "#!/bin/sh\ncat \"$(dirname \"$0\")/data.txt\"\n")
	put(t, filepath.Join(repo, "data.txt"), "from the tree\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+repo+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/o/tool.git")
	st, err := LoadState()
	if err != nil {
		t.Fatal(err)
	}
	a := &catalog.App{Name: "tool", Repo: "o/tool", Build: &catalog.Build{Type: "tree", Out: map[string]string{"tool": "tool"}}}
	if _, err := Install(context.Background(), st, a, io.Discard); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(filepath.Join(BinDir(), "tool")).CombinedOutput()
	if err != nil || string(out) != "from the tree\n" {
		t.Fatalf("tool: %v %q", err, out)
	}
	if err := Remove(st, "tool"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(BinDir(), "tool")); err == nil {
		t.Error("the command is still there")
	}
}
