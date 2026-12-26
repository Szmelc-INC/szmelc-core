package cli

// agent.go — `szmelc agent`: the one door into the Szmelc agent world.
//
// Core finds and runs, it never reimplements: every verb looks up the
// Szmelc program that owns it on PATH and hands the arguments over, so each
// tool keeps its own flags, files, help and exit code. The registry the
// tools' harnesses read is `szmelc mcp` (mcp.go).

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// agentWrapi maps a verb of `szmelc agent` to the subcommand of `wrapi`
// that answers it.
var agentWrapi = map[string]string{
	"chat": "chat", "ask": "ask", "say": "say", "digest": "digest",
	"chain": "chain", "fn": "fn", "prompt": "prompt",
	"models": "drivers", "drivers": "drivers",
	"sessions": "sessions", "history": "history",
	"new": "new", "clear": "clear", "rm": "rm",
	"doctor": "doctor",
}

// agentParts is what the status screen shows: a part, the binary that owns
// it, the `szmelc install` name that brings it, and how it is reached.
var agentParts = []struct{ part, bin, install, verb string }{
	{"szmelc-router", "szmelc-router", "szmelc-router", "szmelc agent router …"},
	{"WrAPI", "wrapi", "wrapi", "szmelc agent chat"},
	{"Interlace", "interlace", "interlace", "szmelc agent interlace …"},
	{"agentic", "agentic", "agentic-101", "szmelc agent tools …"},
	{"claude-budget", "claude-budget", "agentic-101", "szmelc agent budget …"},
}

// agentGlobals are the manager's own boolean flags. In front of the verb
// they steer the manager; behind it every token belongs to the tool.
var agentGlobals = map[string]func(a *App){
	"--json":     func(a *App) { a.JSON = true },
	"--no-color": func(a *App) { a.NoColor = true },
	"-n":         func(a *App) { a.DryRun = true },
	"--dry-run":  func(a *App) { a.DryRun = true },
	"-y":         func(a *App) { a.Yes = true },
	"--yes":      func(a *App) { a.Yes = true },
	"--refresh":  func(a *App) { a.Refresh = true },
	"--elevated": func(a *App) { a.Elevated = true },
}

func (a *App) agentCmd() *cobra.Command {
	c := &cobra.Command{
		Use: "agent [verb] […]", Aliases: []string{"agents"},
		GroupID: "agent",
		Short:   "The Szmelc agent toolkit: web AIs, Interlace, agentic tools, the code harness",
		Long: "One door into the Szmelc agent world. Every verb finds the program that owns it and runs it\n" +
			"as-is, so each tool keeps its own flags, files and help; only the finding is done here.\n\n" +
			"  szmelc agent                what is installed, and how to reach each part\n" +
			"  szmelc agent chat           talk to the web AIs (wrapi chat)\n" +
			"  szmelc agent ask PROMPT…    one question, no context\n" +
			"  szmelc agent say PROMPT…     ask in the current conversation\n" +
			"  szmelc agent digest FILE…   answer a question (-q) about files of any size\n" +
			"  szmelc agent chain …        run operation chains\n" +
			"  szmelc agent fn …           functions agents call as @fn\n" +
			"  szmelc agent run […]         hand a task to a web AI worker (wrapi agent …)\n" +
			"  szmelc agent models          the web AIs and their state (wrapi drivers)\n" +
			"  szmelc agent interlace …     point an AI at anything and ask about it\n" +
			"  szmelc agent tools …          the agentic toolbox (agentic …)\n" +
			"  szmelc agent budget …        the usage budget (claude-budget …)\n" +
			"  szmelc agent router …        the one model endpoint, WrAPI's web AIs inside (szmelc-router …)\n" +
			"  szmelc agent code […]        the szmelc code harness on szmelc-router (WrAPI when it is down)\n" +
			"  szmelc agent doctor          check WRAPI from binary to live answer",
		Example: "szmelc agent\nszmelc agent ask summarize this repo in 5 bullets\n" +
			"szmelc agent run start refactor the parser\nszmelc agent interlace explain .\nszmelc agent code",
		Args: cobra.ArbitraryArgs,
		// Everything behind the verb belongs to the tool that answers it,
		// so the manager does not parse flags here at all; its own boolean
		// flags are picked out by hand, and only in front of the verb.
		DisableFlagParsing: true,
		RunE: func(c *cobra.Command, args []string) error {
			for len(args) > 0 {
				set, ok := agentGlobals[args[0]]
				if !ok {
					break
				}
				set(a)
				args = args[1:]
			}
			if len(args) == 0 || args[0] == "status" {
				rest := slices.DeleteFunc(slices.Clone(args), func(s string) bool {
					_, ok := agentGlobals[s]
					return ok
				})
				if len(rest) > 1 {
					return errors.New("usage: szmelc agent status")
				}
				return a.agentStatus()
			}
			verb, rest := args[0], args[1:]
			switch verb {
			case "--help", "-h", "help":
				return c.Help()
			}
			if sub, ok := agentWrapi[verb]; ok {
				return a.agentExec("wrapi", "wrapi", []string{sub}, rest)
			}
			switch verb {
			case "run":
				return a.agentExec("wrapi", "wrapi", []string{"agent"}, rest)
			case "router":
				return a.agentExec("szmelc-router", "szmelc-router", nil, rest)
			case "interlace":
				return a.agentExec("interlace", "interlace", nil, rest)
			case "tools":
				return a.agentExec("agentic", "agentic-101", nil, rest)
			case "budget":
				return a.agentExec("claude-budget", "agentic-101", nil, rest)
			case "code":
				return a.agentCode(rest)
			}
			return fmt.Errorf("unknown agent verb %q — see szmelc agent --help", verb)
		},
	}
	return c
}

// agentExec runs bin with prefix before the user's arguments. The child
// talks to the user directly and its exit code becomes ours; --dry-run
// only prints the command line.
func (a *App) agentExec(bin, install string, prefix, args []string) error {
	path, err := exec.LookPath(bin)
	if err != nil {
		return fmt.Errorf("%s is not installed (szmelc install %s)", bin, install)
	}
	argv := append(slices.Clone(prefix), args...)
	if a.DryRun {
		a.say("%s", shellLine(append([]string{path}, argv...)))
		return nil
	}
	return a.runTool(path, argv)
}

// agentCode runs the szmelc code harness on the stack's one endpoint:
// szmelc-router (`--preset router`: its routes plus WrAPI's web chats as
// wrapi/<driver>) when it answers, else WrAPI directly (`--preset wrapi`).
// A --preset of the user's own always wins.
func (a *App) agentCode(args []string) error {
	bin := harnessBin()
	if bin == "" {
		return errors.New("the szmelc code harness is not installed — github.com/Szmelc-INC/szmelc-code")
	}
	argv := args
	if !slices.ContainsFunc(args, func(s string) bool { return s == "--preset" || strings.HasPrefix(s, "--preset=") }) {
		preset := "wrapi"
		if routerUp() {
			preset = "router"
		}
		argv = append([]string{"--preset", preset}, args...)
	}
	if a.DryRun {
		a.say("%s", shellLine(append([]string{bin}, argv...)))
		return nil
	}
	return a.runTool(bin, argv)
}

// RouterURL is szmelc-router's address: $SZMELC_ROUTER_URL without /v1,
// else port 8788 on loopback (8787 is WrAPI's).
func RouterURL() string {
	u := strings.TrimRight(strings.TrimSpace(os.Getenv("SZMELC_ROUTER_URL")), "/")
	u = strings.TrimSuffix(u, "/v1")
	if u == "" {
		u = "http://127.0.0.1:8788"
	}
	return u
}

// routerUp asks something only the router answers (WrAPI serves /health
// too), within a second.
func routerUp() bool {
	c := http.Client{Timeout: time.Second}
	resp, err := c.Get(RouterURL() + "/v1/route")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// harnessBin finds the szmelc code launcher: an explicit override, the
// launcher its own `szmelc-code update` keeps (new and pre-rename name),
// or a binary named szmelc-code on PATH. `szmelc` on PATH is the Szmelc
// Core manager — this program — and never the harness.
func harnessBin() string {
	if p := os.Getenv("SZMELC_CODE_BIN"); p != "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		name := "szmelc-code"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if p := filepath.Join(home, ".szmelc", "install", "bin", name); agentIsFile(p) {
			return p
		}
		// Installs from before the szmelc-code rename.
		if p := filepath.Join(home, ".szmelc", "install", "bin", "szmelc"+exeSuffix()); agentIsFile(p) {
			return p
		}
	}
	if p, err := exec.LookPath("szmelc-code"); err == nil {
		return p
	}
	return ""
}

// exeSuffix is the executable file extension of the platform.
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// agentStatus shows the parts of the agent world and how to reach them.
func (a *App) agentStatus() error {
	type part struct {
		Part  string `json:"part"`
		State string `json:"state"`
		Runs  string `json:"runs"`
	}
	var parts []part
	rows := [][]string{}
	for _, p := range agentParts {
		state := "missing"
		if _, err := exec.LookPath(p.bin); err == nil {
			state = "ready"
		}
		parts = append(parts, part{p.part, state, p.verb})
		mark := ui.Muted.Render("missing")
		if state == "ready" {
			mark = ui.Accent.Render("✓ ready")
		}
		rows = append(rows, []string{ui.Silver.Render(p.part), mark, ui.Muted.Render(p.verb)})
	}
	state := "missing"
	if harnessBin() != "" {
		state = "ready"
	}
	parts = append(parts, part{"szmelc code", state, "szmelc agent code"})
	mark := ui.Muted.Render("missing")
	if state == "ready" {
		mark = ui.Accent.Render("✓ ready")
	}
	rows = append(rows, []string{ui.Silver.Render("szmelc code"), mark, ui.Muted.Render("szmelc agent code")})
	if a.JSON {
		return a.printJSON(parts)
	}
	a.title("Szmelc agent toolkit")
	ui.Table(a.Out, rows)
	fmt.Fprintf(a.Out, "\n  %s\n", ui.Muted.Render("live check: szmelc agent doctor   models: szmelc agent models"))
	return nil
}

// runTool runs a program with the user's streams; its exit code becomes
// ours and is reported by the child itself, so nothing is added here.
func (a *App) runTool(path string, argv []string) error {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, path, argv...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.In, a.Out, a.Err
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() > 0 {
			return quietExit{ee.ExitCode()}
		}
		return err
	}
	return nil
}

// quietExit is an exit code that the tool already reported with its own
// output; Main passes it on without adding a line of its own.
type quietExit struct{ code int }

func (e quietExit) Error() string { return fmt.Sprintf("exit %d", e.code) }

// shellLine quotes a command the way a shell would want to read it.
func shellLine(argv []string) string {
	out := make([]string, len(argv))
	for i, arg := range argv {
		if arg == "" || strings.ContainsAny(arg, " \t\n'\"\\$`{}[]()*?&|;<>~#!") {
			arg = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
		out[i] = arg
	}
	return strings.Join(out, " ")
}

// agentIsFile says whether path is a plain file.
func agentIsFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
