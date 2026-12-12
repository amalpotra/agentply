package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/amalpotra/agentply/internal/manifest"
)

type validateReport struct {
	Valid    bool               `json:"valid"`
	Problems []manifest.Problem `json:"problems"`
	Warnings []string           `json:"warnings"`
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

	l := loadLayers(repoPath)
	report := validateReport{Problems: l.Problems, Warnings: l.Warnings}
	if len(l.Layers) > 0 {
		report.Problems = append(report.Problems, manifest.Validate(l.Layers, manifest.Merge(l.Layers))...)
	}
	report.Valid = len(report.Problems) == 0

	if *asJSON {
		if err := writeJSON(stdout, report); err != nil {
			return ExitFail
		}
	} else {
		printWarnings(stderr, report.Warnings)
		for _, p := range report.Problems {
			fmt.Fprintln(stdout, p)
		}
		if report.Valid {
			fmt.Fprintf(stdout, "%s: valid\n", repoPath)
		}
	}
	if !report.Valid {
		return ExitFail
	}
	return ExitOK
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
