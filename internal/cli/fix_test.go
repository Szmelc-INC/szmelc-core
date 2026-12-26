package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
)

// The commands szmelc fix put back must survive its last step, which removes
// dead ones: what is dead is looked up before the repairs run.
func TestFixKeepsWhatItRepaired(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links")
	}
	h := t.TempDir()
	for k, v := range map[string]string{"HOME": h, "XDG_DATA_HOME": "", "XDG_BIN_HOME": ""} {
		t.Setenv(k, v)
	}
	build := func(app string) string { return filepath.Join(apps.DataDir(), "apps", app) }
	bin := func(n string) string { return filepath.Join(apps.BinDir(), n) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(build("foo"), 0o755))
	must(os.MkdirAll(apps.BinDir(), 0o755))
	must(os.WriteFile(filepath.Join(build("foo"), "foo"), []byte("#!/bin/sh\n"), 0o755))
	must(os.WriteFile(filepath.Join(apps.DataDir(), "state.json"), []byte(`{"apps":{"foo":{"bins":["foo"]}}}`), 0o644))
	must(os.Symlink(filepath.Join(build("foo"), "moved"), bin("foo"))) // stale, of an installed app
	must(os.Symlink(filepath.Join(build("old"), "old"), bin("old")))   // dead, comes back meanwhile
	must(os.Symlink(filepath.Join(build("gone"), "gone"), bin("gone")))
	st, err := apps.LoadState()
	must(err)

	fs := filesFindings(st)
	if len(fs) != 1 || strings.Contains(fs[0].Detail, "foo") || !strings.Contains(fs[0].Detail, "gone") {
		t.Fatalf("%+v", fs)
	}
	must(apps.Relink(st, "foo"))
	st.Apps["old"] = apps.Record{Bins: []string{"old"}}
	must(fs[0].steps[0].run())
	for n, want := range map[string]bool{"foo": true, "old": true, "gone": false} {
		if _, err := os.Lstat(bin(n)); (err == nil) != want {
			t.Errorf("%s in place: %v, want %v", n, err == nil, want)
		}
	}
}

func TestConfigDryRun(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	run := func(args ...string) error {
		var out bytes.Buffer
		root := NewRoot(&App{Out: &out, Err: &out, In: strings.NewReader("")})
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs(args)
		return root.ExecuteContext(context.Background())
	}
	f := filepath.Join(d, "szmelc-core", "config.json")
	if err := run("config", "launchers", "desktop", "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("a dry run saved the setting")
	}
	if run("config", "launchers", "nonsense", "--dry-run") == nil {
		t.Error("a dry run took a bad value")
	}
	if err := run("config", "launchers", "desktop"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), `"desktop"`) {
		t.Errorf("not saved: %s", b)
	}
}
