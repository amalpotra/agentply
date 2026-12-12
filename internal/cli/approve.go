package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/source"
	"github.com/amalpotra/agentply/internal/workspace"
)

// approval lists MCP servers and plugins by name; it's both the record of what was approved and what still needs approving.
type approval struct {
	MCP     []string `json:"mcp"`
	Plugins []string `json:"plugins"`
}

func (a approval) empty() bool { return len(a.MCP) == 0 && len(a.Plugins) == 0 }

func (a approval) String() string {
	var parts []string
	if len(a.MCP) > 0 {
		parts = append(parts, "  MCP servers: "+strings.Join(a.MCP, ", "))
	}
	if len(a.Plugins) > 0 {
		parts = append(parts, "  plugins: "+strings.Join(a.Plugins, ", "))
	}
	return strings.Join(parts, "\n")
}

type approvedFile struct {
	Version int `json:"version"`
	approval
}

func readApproved(path string) (approval, error) {
	var f approvedFile
	if err := loadJSON(path, &f); err != nil {
		return approval{}, err
	}
	return f.approval, nil
}

func writeApproved(path string, a approval) error {
	slices.Sort(a.MCP)
	slices.Sort(a.Plugins)
	return saveJSON(path, approvedFile{Version: 1, approval: a})
}

// loadJSON reads the JSON file at path into v, leaving v alone when the file doesn't exist.
func loadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(data, v)
	}
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	return nil
}

// saveJSON writes v to path as indented JSON that only the user can read, creating its folder.
func saveJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// pending returns the MCP servers and plugins listed only by layers the repo chose that aren't approved yet.
func pending(r manifest.Result, requested map[string]bool, approved approval) approval {
	pick := func(items []manifest.Item, done []string) []string {
		var out []string
		for _, it := range items {
			repoOnly := !slices.ContainsFunc(it.From, func(s manifest.Source) bool { return !requested[s.Path] })
			if repoOnly && !slices.Contains(done, it.Name) {
				out = append(out, it.Name)
			}
		}
		return out
	}
	return approval{MCP: pick(r.MCP, approved.MCP), Plugins: pick(r.Plugins, approved.Plugins)}
}

// approve records p on top of what's already approved for the repo.
func approve(repo workspace.Repo, p approval) error {
	a, err := readApproved(repo.Approved)
	if err != nil {
		return err
	}
	a.MCP = append(a.MCP, p.MCP...)
	a.Plugins = append(a.Plugins, p.Plugins...)
	return writeApproved(repo.Approved, a)
}

func approvalQuestion(p approval) string {
	return "ply.json asks for these:\n" + p.String() + "\nAllow them in this repo?"
}

func runApprove(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("approve", flag.ContinueOnError)
	fset.SetOutput(stderr)
	yes := fset.Bool("yes", false, "approve without asking")
	path, ok := parseArgs(fset, args, stderr)
	if !ok {
		return ExitUsage
	}
	repoPath, err := manifestPath(path)
	if err != nil {
		fmt.Fprintf(stderr, "ply approve: %v\n", err)
		return ExitFail
	}

	l := loadLayers(repoPath, &source.Cache{Online: true})
	printWarnings(stderr, l.Warnings)
	merged := manifest.Merge(l.Layers)
	problems := l.Problems
	if len(l.Layers) > 0 {
		problems = append(problems, manifest.Validate(l.Layers, merged)...)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(stderr, short(p.String()))
		}
		return ExitFail
	}
	repo, err := workspace.Locate(filepath.Dir(repoPath))
	if err != nil {
		fmt.Fprintf(stderr, "ply approve: %v\n", err)
		return ExitFail
	}
	approved, err := readApproved(repo.Approved)
	if err != nil {
		fmt.Fprintf(stderr, "ply approve: %v\n", err)
		return ExitFail
	}
	p := pending(merged, l.requested, approved)
	if p.empty() {
		fmt.Fprintln(stdout, "nothing to approve")
		return ExitOK
	}
	if !*yes {
		answer, asked := confirm(approvalQuestion(p))
		switch {
		case !asked:
			fmt.Fprintln(stderr, "ply approve: no terminal to ask on; use --yes to approve:\n"+p.String())
			return ExitFail
		case !answer:
			fmt.Fprintln(stderr, "not approved")
			return ExitFail
		}
	}
	if err := approve(repo, p); err != nil {
		fmt.Fprintf(stderr, "ply approve: %v\n", err)
		return ExitFail
	}
	fmt.Fprintln(stdout, "approved:\n"+p.String())
	return ExitOK
}
