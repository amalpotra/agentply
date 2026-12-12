package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/workspace"
)

type syncReport struct {
	Actions  []workspace.Action `json:"actions"`
	Problems []manifest.Problem `json:"problems"`
	Warnings []string           `json:"warnings"`
}

func runSync(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("sync", flag.ContinueOnError)
	fset.SetOutput(stderr)
	asJSON := fset.Bool("json", false, "print the result as JSON")
	dryRun := fset.Bool("dry-run", false, "show what would change without changing it")
	check := fset.Bool("check", false, "exit 1 if anything would change; change nothing")
	path, ok := parseArgs(fset, args, stderr)
	if !ok {
		return ExitUsage
	}
	repoPath, err := manifestPath(path)
	if err != nil {
		fmt.Fprintf(stderr, "ply sync: %v\n", err)
		return ExitFail
	}

	l := loadLayers(repoPath)
	report := syncReport{Actions: []workspace.Action{}, Problems: l.Problems, Warnings: l.Warnings}
	var changes workspace.Changes
	var repo workspace.Repo
	if len(l.Layers) > 0 {
		merged := manifest.Merge(l.Layers)
		report.Problems = append(report.Problems, manifest.Validate(l.Layers, merged)...)
		if len(report.Problems) == 0 {
			repo, err = workspace.Locate(filepath.Dir(repoPath))
			if err != nil {
				report.Problems = append(report.Problems, manifest.Problem{Path: repoPath, Message: err.Error()})
			} else {
				var problems []manifest.Problem
				var warnings []string
				changes, problems, warnings = workspace.Plan(repo, merged.Skills)
				report.Problems = append(report.Problems, problems...)
				report.Warnings = append(report.Warnings, warnings...)
			}
		}
	}

	if len(report.Problems) == 0 && len(changes.Actions) > 0 {
		report.Actions = changes.Actions
		if !*dryRun && !*check {
			if err := workspace.Apply(repo, changes); err != nil {
				report.Problems = append(report.Problems, manifest.Problem{Path: repo.Root, Message: err.Error()})
			}
		}
	}
	return finish(stdout, stderr, *asJSON, report, *dryRun || *check, *check)
}

func runClean(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("clean", flag.ContinueOnError)
	fset.SetOutput(stderr)
	asJSON := fset.Bool("json", false, "print the result as JSON")
	dryRun := fset.Bool("dry-run", false, "show what would be removed without removing it")
	path, ok := parseArgs(fset, args, stderr)
	if !ok {
		return ExitUsage
	}
	if path == "" {
		path = "."
	}

	report := syncReport{Actions: []workspace.Action{}, Problems: []manifest.Problem{}, Warnings: []string{}}
	repo, err := workspace.Locate(path)
	if err == nil {
		var changes workspace.Changes
		changes, err = workspace.CleanPlan(repo)
		if err == nil && len(changes.Actions) > 0 {
			report.Actions = changes.Actions
			if !*dryRun {
				err = workspace.Apply(repo, changes)
			}
		}
	}
	if err != nil {
		report.Problems = append(report.Problems, manifest.Problem{Path: path, Message: err.Error()})
	}
	return finish(stdout, stderr, *asJSON, report, *dryRun, false)
}

// finish prints the report; with check, pending actions count as drift and exit 1.
func finish(stdout, stderr io.Writer, asJSON bool, r syncReport, preview, check bool) int {
	if asJSON {
		if err := writeJSON(stdout, r); err != nil {
			return ExitFail
		}
	} else {
		printWarnings(stderr, r.Warnings)
		for _, p := range r.Problems {
			fmt.Fprintln(stdout, p)
		}
		prefix := ""
		if preview {
			prefix = "would "
		}
		for _, a := range r.Actions {
			fmt.Fprintln(stdout, prefix+a.String())
		}
		if len(r.Problems) == 0 && len(r.Actions) == 0 {
			fmt.Fprintln(stdout, "up to date")
		}
	}
	if len(r.Problems) > 0 || (check && len(r.Actions) > 0) {
		return ExitFail
	}
	return ExitOK
}
