package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// stubBin puts a program on PATH that prints its arguments, so the agent
// verbs can be tested without the real tools. It returns the script path.
func stubBin(t *testing.T, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("stub programs are shell scripts")
	}
	script := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'stub:%s\\n' \"$*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(script)+string(os.PathListSeparator)+os.Getenv("PATH"))
	return script
}

func TestAgentRunsWrapiVerbs(t *testing.T) {
	stubBin(t, "wrapi")
	for _, tc := range []struct {
		args, want string
	}{
		{"ask hello world", "ask hello world"},
		{"models", "drivers"},
		{"chain list", "chain list"},
		{"run ps", "agent ps"},
		{"run", "agent"},
	} {
		argv := append([]string{"agent"}, strings.Fields(tc.args)...)
		out, err := run(argv...)
		if err != nil {
			t.Fatalf("agent %s: %v", tc.args, err)
		}
		if !strings.Contains(out, "stub:"+tc.want) {
			t.Errorf("agent %s: got %q", tc.args, out)
		}
	}
}

func TestAgentRunsTheOthers(t *testing.T) {
	stubBin(t, "interlace")
	stubBin(t, "agentic")
	out, err := run("agent", "interlace", "explain", ".")
	if err != nil || !strings.Contains(out, "stub:explain .") {
		t.Errorf("interlace: %v %q", err, out)
	}
	out, err = run("agent", "tools", "status")
	if err != nil || !strings.Contains(out, "stub:status") {
		t.Errorf("tools: %v %q", err, out)
	}
}

func TestAgentMissingTool(t *testing.T) {
	dir := t.TempDir() // a PATH without wrapi on it
	t.Setenv("PATH", dir)
	_, err := run("agent", "chat")
	if err == nil || !strings.Contains(err.Error(), "wrapi is not installed") {
		t.Fatalf("got %v", err)
	}
}

func TestAgentExitCodePassesThrough(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stub programs are shell scripts")
	}
	script := filepath.Join(t.TempDir(), "wrapi")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 42\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(script)+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err := run("agent", "chat")
	var q quietExit
	if !errors.As(err, &q) || q.code != 42 {
		t.Fatalf("got %v, want exit code 42", err)
	}
}

// harnessBin finds the renamed szmelc-code launcher (new install name,
// pre-rename legacy name, PATH), and never mistakes the manager for it.
func TestHarnessBinLookup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("HOME override and shell stubs differ on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir()) // nothing on PATH

	if got := harnessBin(); got != "" {
		t.Fatalf("empty machine: got %q", got)
	}

	// A manager on PATH is not a harness.
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "szmelc"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if got := harnessBin(); got != "" {
		t.Fatalf("manager only: got %q", got)
	}

	// Legacy install name wins over PATH; the new name wins over both.
	legacy := filepath.Join(home, ".szmelc", "install", "bin")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "szmelc"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := harnessBin(); !strings.HasSuffix(got, filepath.Join(".szmelc", "install", "bin", "szmelc")) {
		t.Fatalf("legacy: got %q", got)
	}
	if err := os.WriteFile(filepath.Join(legacy, "szmelc-code"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := harnessBin(); !strings.HasSuffix(got, filepath.Join(".szmelc", "install", "bin", "szmelc-code")) {
		t.Fatalf("new name: got %q", got)
	}
}

func TestAgentCodeUsesWrapiPreset(t *testing.T) {
	script := stubBin(t, "harness")
	t.Setenv("SZMELC_CODE_BIN", script)
	t.Setenv("SZMELC_ROUTER_URL", "http://127.0.0.1:1") // no router: WrAPI directly
	for _, tc := range []struct{ args, want string }{
		{"", "stub:--preset wrapi"},
		{"--pi", "stub:--preset wrapi --pi"},
		{"--preset glm --pi", "stub:--preset glm --pi"},
	} {
		var argv []string
		if tc.args != "" {
			argv = strings.Fields(tc.args)
		}
		out, err := run(append([]string{"agent", "code"}, argv...)...)
		if err != nil {
			t.Fatalf("agent code %s: %v", tc.args, err)
		}
		if !strings.Contains(out, tc.want) {
			t.Errorf("agent code %s: got %q, want %q", tc.args, out, tc.want)
		}
	}
}

func TestAgentStatus(t *testing.T) {
	out, err := run("agent")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"Szmelc agent toolkit", "WrAPI", "Interlace", "szmelc code", "doctor"} {
		if !strings.Contains(out, w) {
			t.Errorf("status lacks %q", w)
		}
	}
}

func TestAgentUnknownVerb(t *testing.T) {
	_, err := run("agent", "bogus")
	if err == nil || !strings.Contains(err.Error(), "unknown agent verb") {
		t.Fatalf("got %v", err)
	}
}

func TestAgentDryRun(t *testing.T) {
	stubBin(t, "wrapi")
	var b bytes.Buffer
	r := NewRoot(&App{Out: &b, Err: &b, In: strings.NewReader("")})
	r.SetArgs([]string{"--no-color", "-n", "agent", "ask", "hello"})
	if err := r.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "ask hello") {
		t.Errorf("dry run lacks the command: %q", out)
	}
	if strings.Contains(out, "stub:") {
		t.Errorf("dry run ran the child: %q", out)
	}
}

func TestMcpLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("HOME override does not move the registry on Windows")
	}
	t.Setenv("HOME", t.TempDir())
	path, err := mcpFile()
	if err != nil {
		t.Fatal(err)
	}

	out, err := run("mcp") // empty registry
	if err != nil || !strings.Contains(out, "no MCP servers") {
		t.Fatalf("empty list: %v %q", err, out)
	}
	if _, err := run("mcp", "add", "wrapi", "--", "wrapi", "mcp"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), `"command": "wrapi"`) {
		t.Fatalf("registry: %v %s", err, b)
	}
	if _, err := run("mcp", "add", "wrapi", "--", "wrapi", "mcp"); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("double add: %v", err)
	}
	if out, err = run("mcp"); err != nil || !strings.Contains(out, "wrapi mcp") {
		t.Fatalf("list: %v %q", err, out)
	}
	if _, err := run("mcp", "remove", "wrapi"); err != nil {
		t.Fatal(err)
	}
	if _, err := run("mcp", "remove", "wrapi"); err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("double remove: %v", err)
	}
	if _, err := run("mcp", "add", "two", "--", "echo", "hi"); err != nil {
		t.Fatalf("add with --: %v", err)
	}
	if out, err = run("mcp"); err != nil || !strings.Contains(out, "echo hi") {
		t.Fatalf("list two: %v %q", err, out)
	}
	if _, err := run("mcp", "add", "x"); err == nil {
		t.Fatal("add without a command accepted")
	}
}

func TestAgentCodePrefersRouter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/route" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	t.Setenv("SZMELC_CODE_BIN", stubBin(t, "harness"))
	t.Setenv("SZMELC_ROUTER_URL", srv.URL+"/v1")
	for _, tc := range []struct{ args, want string }{
		{"", "stub:--preset router"},
		{"--preset=glm", "stub:--preset=glm"},
	} {
		out, err := run(append([]string{"agent", "code"}, strings.Fields(tc.args)...)...)
		if err != nil || !strings.Contains(out, tc.want) {
			t.Errorf("agent code %s: %q %v, want %q", tc.args, out, err, tc.want)
		}
	}
}

func TestAgentRouterVerb(t *testing.T) {
	stubBin(t, "szmelc-router")
	out, err := run("agent", "router", "env", "--shell", "json")
	if err != nil || !strings.Contains(out, "stub:env --shell json") {
		t.Fatalf("%q %v", out, err)
	}
}
