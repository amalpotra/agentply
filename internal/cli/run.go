package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/workspace"
)

// launch starts an agent and returns its exit code; tests replace it.
var launch = func(bin string, args []string, stdout, stderr io.Writer) int {
	cmd := exec.Command(bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &exit):
		return exit.ExitCode()
	case errors.Is(err, exec.ErrNotFound):
		fmt.Fprintf(stderr, "ply run: %s isn't installed, or isn't on your PATH\n", bin)
		return ExitFail
	default:
		fmt.Fprintf(stderr, "ply run: %v\n", err)
		return ExitFail
	}
}

var agents = []string{"claude", "codex", "copilot", "gemini"}

type namedServer struct {
	Name string
	manifest.Server
}

func runRun(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(stderr, "ply run: name an agent: %v\n", agents)
		return ExitUsage
	}
	agent, agentArgs := args[0], args[1:]
	if !slices.Contains(agents, agent) {
		fmt.Fprintf(stderr, "ply run: unknown agent %q; one of %v\n", agent, agents)
		return ExitUsage
	}

	report := syncRepo("ply.json", true, true)
	var servers []namedServer
	for _, it := range report.merged.MCP {
		servers = append(servers, namedServer{Name: it.Name, Server: report.merged.Catalogue[it.Name].Server})
	}

	printWarnings(stderr, report.Warnings)
	for _, a := range report.Actions {
		fmt.Fprintln(stderr, "ply: "+short(a.String()))
	}
	if len(report.Problems) > 0 {
		for _, p := range report.Problems {
			fmt.Fprintln(stderr, short(p.String()))
		}
		fmt.Fprintf(stderr, "ply run: not starting %s until these are fixed\n", agent)
		return ExitFail
	}

	notApproved := unapproved(report.repo, report.merged, report.requested, stderr)
	servers = slices.DeleteFunc(servers, func(s namedServer) bool { return slices.Contains(notApproved.MCP, s.Name) })
	var pluginArgs []string
	for _, name := range slices.Sorted(maps.Keys(report.plugins)) {
		if !slices.Contains(notApproved.Plugins, name) {
			pluginArgs = append(pluginArgs, "--plugin-dir="+report.plugins[name])
		}
	}
	if (agent == "codex" || agent == "gemini") && len(pluginArgs) > 0 {
		fmt.Fprintf(stderr, "warning: %s can't take plugins for one session, so this session won't have the repo's plugins\n", agent)
		pluginArgs = nil
	}
	if agent == "gemini" && len(servers) > 0 {
		fmt.Fprintln(stderr, "warning: Gemini CLI can't take MCP servers for one session, so this session won't have the repo's servers")
		servers = nil
	}
	mcpArgs, err := mcpArgs(agent, filepath.Dir(report.repo.State), servers)
	if err != nil {
		fmt.Fprintf(stderr, "ply run: %v\n", err)
		return ExitFail
	}
	return launch(agent, slices.Concat(mcpArgs, pluginArgs, agentArgs), stdout, stderr)
}

// unapproved asks about MCP servers and plugins the repo asks for that aren't approved yet, and returns the ones that stay unapproved.
func unapproved(repo workspace.Repo, merged manifest.Result, requested map[string]bool, stderr io.Writer) approval {
	approved, err := readApproved(repo.Approved)
	if err != nil {
		fmt.Fprintf(stderr, "warning: %v; asking again\n", short(err.Error()))
	}
	p := pending(merged, requested, approved)
	if p.empty() {
		return p
	}
	if yes, asked := confirm(approvalQuestion(p)); yes && asked {
		if err := approve(repo, p); err != nil {
			fmt.Fprintf(stderr, "warning: approval not saved: %v\n", err)
		}
		return approval{}
	}
	fmt.Fprintf(stderr, "warning: starting without %s, which this repo asks for but you haven't approved; run ply approve\n", strings.Join(slices.Concat(p.MCP, p.Plugins), ", "))
	return p
}

// mcpArgs returns the flags that give one session the repo's MCP servers; see docs/decisions/0004.
func mcpArgs(agent, dir string, servers []namedServer) ([]string, error) {
	if len(servers) == 0 {
		return nil, nil
	}
	switch agent {
	case "codex":
		var args []string
		for _, s := range servers {
			args = append(args, "-c", fmt.Sprintf("mcp_servers.%s.url=%s", s.Name, strconv.Quote(s.URL)))
		}
		return args, nil
	case "claude", "copilot":
		config := map[string]map[string]any{}
		for _, s := range servers {
			entry := map[string]any{"type": "http", "url": s.URL}
			if agent == "copilot" {
				entry["tools"] = []string{"*"}
			}
			config[s.Name] = entry
		}
		path := filepath.Join(dir, "mcp-"+agent+".json")
		data, err := json.MarshalIndent(map[string]any{"mcpServers": config}, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
			return nil, err
		}
		if agent == "claude" {
			return []string{"--mcp-config=" + path}, nil
		}
		return []string{"--additional-mcp-config=@" + path}, nil
	default:
		return nil, nil
	}
}
