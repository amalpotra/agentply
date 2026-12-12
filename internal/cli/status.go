package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/source"
	"github.com/amalpotra/agentply/internal/workspace"
)

type statusReport struct {
	Config      manifest.Result `json:"config"`
	NotApproved approval        `json:"not_approved"`
	diagnostics
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("status", flag.ContinueOnError)
	fset.SetOutput(stderr)
	asJSON := fset.Bool("json", false, "print the result as JSON")
	explain := fset.String("explain", "", "show every layer that sets `item`")
	path, ok := parseArgs(fset, args, stderr)
	if !ok {
		return ExitUsage
	}
	repoPath, err := manifestPath(path)
	if err != nil {
		fmt.Fprintf(stderr, "ply status: %v\n", err)
		return ExitFail
	}

	l := loadLayers(repoPath, &source.Cache{})
	report := statusReport{Config: manifest.Merge(l.Layers), diagnostics: l.diagnostics}
	if len(l.Layers) > 0 {
		report.Problems = append(report.Problems, manifest.Validate(l.Layers, report.Config)...)
	}
	report.NotApproved = pending(report.Config, l.requested, approval{})
	if repo, err := workspace.Locate(filepath.Dir(repoPath)); err == nil {
		if approved, err := readApproved(repo.Approved); err == nil {
			report.NotApproved = pending(report.Config, l.requested, approved)
		}
	}

	if *explain != "" {
		printWarnings(stderr, report.Warnings)
		lines := explainItem(report.Config, *explain)
		if len(lines) == 0 {
			fmt.Fprintf(stderr, "ply status: %q is not set by any layer\n", *explain)
			return ExitFail
		}
		for _, line := range lines {
			fmt.Fprintln(stdout, short(line))
		}
		return ExitOK
	}

	if *asJSON {
		if err := writeJSON(stdout, report); err != nil {
			return ExitFail
		}
	} else {
		printWarnings(stderr, report.Warnings)
		printStatus(stdout, report)
	}
	if len(report.Problems) > 0 {
		return ExitFail
	}
	return ExitOK
}

func printStatus(w io.Writer, r statusReport) {
	section := func(title string, rows []string) {
		if len(rows) == 0 {
			return
		}
		fmt.Fprintln(w, title)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, row := range rows {
			fmt.Fprintln(tw, "  "+row)
		}
		tw.Flush()
	}
	items := func(list []manifest.Item, notApproved []string) []string {
		var rows []string
		for _, it := range list {
			row := it.Name + "\t" + layerNames(it.From)
			if slices.Contains(notApproved, it.Name) {
				row += "\tnot approved"
			}
			rows = append(rows, row)
		}
		return rows
	}
	section("skills", items(r.Config.Skills, nil))
	section("mcp", items(r.Config.MCP, r.NotApproved.MCP))
	section("plugins", items(r.Config.Plugins, r.NotApproved.Plugins))
	section("agents", items(r.Config.Agents, nil))

	var defaults, problems []string
	for _, name := range defaultNames(r.Config.Defaults) {
		v, _ := lookupDefault(r.Config.Defaults, name)
		defaults = append(defaults, fmt.Sprintf("%s = %s\t%s", name, v.Value, v.From.Kind))
	}
	section("defaults", defaults)
	for _, p := range r.Problems {
		problems = append(problems, short(p.String()))
	}
	section("problems", problems)
}

func explainItem(r manifest.Result, name string) []string {
	var lines []string
	lists := []struct {
		kind  string
		items []manifest.Item
	}{
		{"skill", r.Skills}, {"mcp", r.MCP}, {"plugin", r.Plugins}, {"agent", r.Agents},
	}
	for _, l := range lists {
		for _, it := range l.items {
			if it.Name != name {
				continue
			}
			for _, s := range it.From {
				lines = append(lines, fmt.Sprintf("%s %s: listed in %s layer %s", l.kind, name, s.Kind, s.Path))
			}
		}
	}
	if e, ok := r.Catalogue[name]; ok {
		lines = append(lines, fmt.Sprintf("catalogue %s: defined in %s layer %s", name, e.From.Kind, e.From.Path))
	}
	if e, ok := r.Marketplaces[name]; ok {
		lines = append(lines, fmt.Sprintf("marketplace %s: defined in %s layer %s", name, e.From.Kind, e.From.Path))
	}
	if v, ok := lookupDefault(r.Defaults, name); ok {
		lines = append(lines, fmt.Sprintf("default %s = %s: set by %s layer %s", name, v.Value, v.From.Kind, v.From.Path))
	}
	return lines
}

func layerNames(from []manifest.Source) string {
	names := make([]string, len(from))
	for i, s := range from {
		names[i] = string(s.Kind)
	}
	return strings.Join(names, ", ")
}

func defaultNames(d map[string]map[string]manifest.Value) []string {
	var names []string
	for agent, settings := range d {
		for key := range settings {
			names = append(names, agent+"."+key)
		}
	}
	slices.Sort(names)
	return names
}

func lookupDefault(d map[string]map[string]manifest.Value, name string) (manifest.Value, bool) {
	agent, key, ok := strings.Cut(name, ".")
	if !ok {
		return manifest.Value{}, false
	}
	v, ok := d[agent][key]
	return v, ok
}
