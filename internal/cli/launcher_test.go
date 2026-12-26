package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestLauncherCommands runs create, list, remove and fix against a home of
// its own with a one-app catalog in the cache, so nothing is downloaded.
func TestLauncherCommands(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux launcher files")
	}
	h := t.TempDir()
	for k, v := range map[string]string{"HOME": h, "XDG_DATA_HOME": filepath.Join(h, "data"), "XDG_CONFIG_HOME": filepath.Join(h, "config"),
		"XDG_CACHE_HOME": filepath.Join(h, "cache"), "XDG_BIN_HOME": filepath.Join(h, "bin"), "PATH": filepath.Join(h, "path")} {
		t.Setenv(k, v)
	}
	files := map[string]string{
		"cache/szmelc-core/catalog.json":  `{"schema": 1, "apps": [{"name": "termo", "repo": "Szmelc-INC/termo", "desc": "GIFs as ASCII", "bins": ["termo"]}]}`,
		"cache/szmelc-core/packages.json": `[]`,
		"path/termo":                      "#!/bin/sh\n# a Szmelc program\n",
	}
	for f, s := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(h, f)), 0o755)
		if err := os.WriteFile(filepath.Join(h, f), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	entry := filepath.Join(h, "data", "applications", "szmelc-termo.desktop")
	list := func() (rows []struct{ App, State string }) {
		out, err := run("launcher", "list", "--json")
		if err != nil || json.Unmarshal([]byte(out), &rows) != nil {
			t.Fatalf("list: %v %s", err, out)
		}
		return rows
	}
	if rows := list(); len(rows) != 1 || rows[0].App != "termo" || rows[0].State != "missing" {
		t.Fatalf("before: %+v", rows)
	}
	if out, err := run("launcher", "create", "--dry-run"); err != nil || !strings.Contains(out, "Termo") {
		t.Fatalf("dry run: %v %s", err, out)
	}
	if _, err := os.Stat(entry); err == nil {
		t.Fatal("a dry run made a launcher")
	}
	if out, err := run("launcher", "create", "--yes"); err != nil {
		t.Fatalf("create: %v %s", err, out)
	}
	if rows := list(); len(rows) != 1 || rows[0].State != "ok" {
		t.Fatalf("after create: %+v", rows)
	}
	if _, err := os.Stat(entry); err != nil {
		t.Fatal(err)
	}
	if out, err := run("launcher", "remove", "termo", "--yes"); err != nil || !strings.Contains(out, "Termo removed") {
		t.Fatalf("remove: %v %s", err, out)
	}
	// Removed by hand: fix does not bring it back, create does.
	if out, err := run("launcher", "fix", "--yes"); err != nil || !strings.Contains(out, "in order") {
		t.Fatalf("fix: %v %s", err, out)
	}
	if _, err := os.Stat(entry); err == nil {
		t.Fatal("fix brought back a launcher removed by hand")
	}
	if out, err := run("launcher", "create", "termo", "--yes"); err != nil {
		t.Fatalf("create termo: %v %s", err, out)
	}
	// The program is gone: fix drops its launcher.
	os.Remove(filepath.Join(h, "path", "termo"))
	if out, err := run("launcher", "fix", "--yes"); err != nil || !strings.Contains(out, "Termo removed") {
		t.Fatalf("fix stale: %v %s", err, out)
	}
	if rows := list(); len(rows) != 0 {
		t.Fatalf("after fix: %+v", rows)
	}
	if out, err := run("launcher", "create", "nope"); err == nil {
		t.Fatalf("unknown app accepted: %s", out)
	}
}
