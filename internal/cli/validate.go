package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/source"
)

type validateReport struct {
	Valid bool `json:"valid"`
	diagnostics
}

func runValidate(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("validate", flag.ContinueOnError)
	fset.SetOutput(stderr)
	asJSON := fset.Bool("json", false, "print the result as JSON")
	path, ok := parseArgs(fset, args, stderr)
	if !ok {
		return ExitUsage
	}
	repoPath, err := manifestPath(path)
	if err != nil {
		fmt.Fprintf(stderr, "ply validate: %v\n", err)
		return ExitFail
	}

	l := loadLayers(repoPath, &source.Cache{Online: true})
	report := validateReport{diagnostics: l.diagnostics}
	if len(l.Layers) > 0 {
		report.Problems = append(report.Problems, manifest.Validate(l.Layers, manifest.Merge(l.Layers))...)
	}
	report.Warnings = append(report.Warnings, l.unpinned()...)
	report.Valid = len(report.Problems) == 0

	if *asJSON {
		if err := writeJSON(stdout, report); err != nil {
			return ExitFail
		}
	} else {
		printWarnings(stderr, report.Warnings)
		for _, p := range report.Problems {
			fmt.Fprintln(stdout, short(p.String()))
		}
		if report.Valid {
			fmt.Fprintf(stdout, "%s: valid\n", short(repoPath))
		}
	}
	if !report.Valid {
		return ExitFail
	}
	return ExitOK
}

// unpinned warns about git sources with no @ref, which follow the default branch, in layers on disk; extends in the local layer aren't followed, so they're skipped.
func (r *loaded) unpinned() []string {
	var warnings []string
	for _, l := range r.Layers {
		if r.fromCache(l.Path) {
			continue
		}
		sources := l.Manifest.Skills
		for _, name := range slices.Sorted(maps.Keys(l.Manifest.Marketplaces)) {
			sources = append(sources, l.Manifest.Marketplaces[name].Source)
		}
		if l.Kind != manifest.Local {
			sources = slices.Concat(l.Manifest.Extends, sources)
		}
		for _, s := range sources {
			if src, err := source.Parse(s); err == nil && src.Ref == "" {
				warnings = append(warnings, fmt.Sprintf("%s: %q isn't pinned, so it follows the default branch; add @<tag> or @<commit>", l.Path, s))
			}
		}
	}
	return warnings
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
