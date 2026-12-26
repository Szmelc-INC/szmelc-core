package cli

// mcp.go — `szmelc mcp`: the MCP server registry of the Szmelc agent world.
//
// The file is ~/.agents/mcp.json, the Agent Skills standard location that
// the szmelc code engine (and other harnesses) read at startup, so one
// registration is live in the next session of every harness that looks
// there. WrAPI connects itself with `wrapi harness add szmelc-code`.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/szmelc-core/internal/ui"
)

// mcpKey is the servers object of the registry file.
const mcpKey = "mcpServers"

// mcpFile is the registry path, under the user's home.
func mcpFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".agents", "mcp.json"), nil
}

// readMcp loads the registry; a missing file is an empty one.
func readMcp(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return doc, nil
}

// writeMcp stores the registry, creating ~/.agents when it is new.
func writeMcp(path string, doc map[string]any) error {
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// mcpServers returns the servers object of a registry document, adding an
// empty one when the file has none. A servers field that is not an object
// returns nil: the caller treats that as a broken file.
func mcpServers(doc map[string]any) map[string]any {
	if doc[mcpKey] == nil {
		servers := map[string]any{}
		doc[mcpKey] = servers
		return servers
	}
	if servers, ok := doc[mcpKey].(map[string]any); ok {
		return servers
	}
	return nil
}

func (a *App) mcpCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "mcp [verb] […]",
		Short: "MCP servers of the Szmelc harnesses: list | add | remove",
		Long: "The registry of MCP (Model Context Protocol) servers that Szmelc harnesses read at\n" +
			"startup. The file is ~/.agents/mcp.json, the Agent Skills standard location, so one\n" +
			"registration is live in the next session of every harness that looks there.\n\n" +
			"  szmelc mcp                       list the registered servers\n" +
			"  szmelc mcp add NAME -- CMD ARGS…  register a stdio server\n" +
			"  szmelc mcp remove NAME            forget one\n\n" +
			"WrAPI connects itself with: wrapi harness add szmelc-code",
		Example: "szmelc mcp\nszmelc mcp add wrapi -- wrapi mcp\nszmelc mcp remove wrapi",
		Args:    cobra.ArbitraryArgs,
		RunE: func(_ *cobra.Command, args []string) error {
			verb := "list"
			if len(args) > 0 {
				verb, args = args[0], args[1:]
			}
			path, err := mcpFile()
			if err != nil {
				return err
			}
			switch verb {
			case "list":
				return a.mcpList(path)
			case "add":
				return a.mcpAdd(path, args)
			case "remove":
				return a.mcpRemove(path, args)
			}
			return errors.New("usage: szmelc mcp [list|add|remove] …")
		},
	}
	return c
}

// mcpList prints the registry, or the way to fill it.
func (a *App) mcpList(path string) error {
	doc, err := readMcp(path)
	if err != nil {
		return err
	}
	servers := mcpServers(doc)
	if servers == nil {
		return fmt.Errorf("%s: %q is not an object", path, mcpKey)
	}
	if a.JSON {
		return a.printJSON(servers)
	}
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(names) == 0 {
		a.say("no MCP servers registered yet")
		a.say("%s", ui.Muted.Render("add one: szmelc mcp add NAME -- CMD ARGS…   wrapi: wrapi harness add szmelc-code"))
		return nil
	}
	a.title("MCP servers")
	rows := [][]string{}
	for _, name := range names {
		rows = append(rows, []string{ui.Accent.Render(name), ui.Muted.Render(mcpCommand(servers[name]))})
	}
	ui.Table(a.Out, rows)
	fmt.Fprintf(a.Out, "\n  %s\n", ui.Muted.Render(tilde(path)))
	return nil
}

// mcpAdd registers a stdio server: `mcp add NAME -- CMD ARGS…`. The `--`
// is welcome but optional: the flag parser already took it out.
func (a *App) mcpAdd(path string, args []string) error {
	if len(args) < 2 {
		return errors.New("usage: szmelc mcp add NAME -- CMD ARGS…")
	}
	name, cmd := args[0], args[1:]
	doc, err := readMcp(path)
	if err != nil {
		return err
	}
	servers := mcpServers(doc)
	if servers == nil {
		return fmt.Errorf("%s: %q is not an object", path, mcpKey)
	}
	if _, ok := servers[name]; ok {
		return fmt.Errorf("%q is already registered — szmelc mcp remove %s first", name, name)
	}
	entry := map[string]any{"command": cmd[0]}
	if len(cmd) > 1 {
		entry["args"] = cmd[1:]
	}
	if a.DryRun {
		a.say("%s %s -- %s", "add", name, shellLine(cmd))
		return nil
	}
	servers[name] = entry
	if err := writeMcp(path, doc); err != nil {
		return err
	}
	a.ok("%s registered (%s)", name, tilde(path))
	return nil
}

// mcpRemove forgets a server.
func (a *App) mcpRemove(path string, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: szmelc mcp remove NAME")
	}
	name := args[0]
	doc, err := readMcp(path)
	if err != nil {
		return err
	}
	servers := mcpServers(doc)
	if servers == nil {
		return fmt.Errorf("%s: %q is not an object", path, mcpKey)
	}
	if _, ok := servers[name]; !ok {
		return fmt.Errorf("%q is not registered", name)
	}
	if a.DryRun {
		a.say("%s %s", "remove", name)
		return nil
	}
	delete(servers, name)
	if err := writeMcp(path, doc); err != nil {
		return err
	}
	a.ok("%s removed", name)
	return nil
}

// mcpCommand turns a registry entry into the line a shell would run.
func mcpCommand(entry any) string {
	m, ok := entry.(map[string]any)
	if !ok {
		return "?"
	}
	cmd, _ := m["command"].(string)
	argv := []string{cmd}
	if list, ok := m["args"].([]any); ok {
		for _, v := range list {
			if s, ok := v.(string); ok {
				argv = append(argv, s)
			}
		}
	}
	return shellLine(argv)
}
