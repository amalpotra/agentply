package cli

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/amalpotra/agentply/internal/manifest"
)

type statusReport struct {
	Config   manifest.Result    `json:"config"`
	Problems []manifest.Problem `json:"problems"`
	Warnings []string           `json:"warnings"`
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

	l := loadLayers(repoPath)
	report := statusReport{Config: manifest.Merge(l.Layers), Problems: l.Problems, Warnings: l.Warnings}
	if len(l.Layers) > 0 {
		report.Problems = append(report.Problems, manifest.Validate(l.Layers, report.Config)...)
	}

	if *explain != "" {
		printWarnings(stderr, report.Warnings)
		lines := explainItem(report.Config, *explain)
		if len(lines) == 0 {
			fmt.Fprintf(stderr, "ply status: %q is not set by any layer\n", *explain)
			return ExitFail
		}
		for _, line := range lines {
			fmt.Fprintln(stdout, line)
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
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	section := func(title string, items []manifest.Item) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(tw, "%s\t\n", title)
		for _, it := range items {
			fmt.Fprintf(tw, "  %s\t%s\n", it.Name, layerNames(it.From))
		}
	}
	section("skills", r.Config.Skills)
	section("mcp", r.Config.MCP)
	section("plugins", r.Config.Plugins)
	section("agents", r.Config.Agents)

	if len(r.Config.Defaults) > 0 {
		fmt.Fprintln(tw, "defaults\t")
		for _, name := range defaultNames(r.Config.Defaults) {
			v, _ := lookupDefault(r.Config.Defaults, name)
			fmt.Fprintf(tw, "  %s = %s\t%s\n", name, v.Value, v.From.Kind)
		}
	}
	if len(r.Problems) > 0 {
		fmt.Fprintln(tw, "problems")
		for _, p := range r.Problems {
			fmt.Fprintf(tw, "  %s\n", p)
		}
	}
	tw.Flush()
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		if line != "" {
			fmt.Fprintln(w, strings.TrimRight(line, " "))
		}
	}
}

func explainItem(r manifest.Result, name string) []string {
	var lines []string
	lists := []struct {
		kind  string
		items []manifest.Item
	}{
		{"skill", r.Skills}, {"mcp", r.MCP}, {"plugin", r.Plugins}, {"agent", r.Agents}, {"marketplace", r.Marketplaces},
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
	sort.Strings(names)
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
