package tui

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
)

// run executes a szmelc command line with captured output.
func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out bytes.Buffer
	a := &cli.App{Out: &out, Err: &out, In: strings.NewReader("")}
	root := cli.NewRoot(a)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func TestDaemonsAndPsCommands(t *testing.T) {
	for _, args := range [][]string{{"daemons", "--help"}, {"daemons", "logs", "--help"}, {"daemons", "restart", "--help"},
		{"ps", "--help"}, {"ps", "kill", "--help"}} {
		if out, err := run(t, args...); err != nil || !strings.Contains(out, "Usage") {
			t.Errorf("%v: %v\n%s", args, err, out)
		}
	}
	if _, err := run(t, "ps", "--sort", "nope"); err == nil {
		t.Error("bad --sort accepted")
	}
	if runtime.GOOS != "linux" {
		return
	}
	// Dry run only: the plan is shown, nothing is sent.
	out, err := run(t, "ps", "kill", "--dry-run", "1")
	if err != nil || !strings.Contains(out, "SIGTERM to 1") || !strings.Contains(out, "dry run") {
		t.Fatalf("kill dry run: %v\n%s", err, out)
	}
}
