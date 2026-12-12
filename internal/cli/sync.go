package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/source"
	"github.com/amalpotra/agentply/internal/workspace"
)

type syncReport struct {
	Actions []workspace.Action `json:"actions"`
	diagnostics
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

	s := syncRepo(repoPath, !*dryRun && !*check, !*check)
	return finish(stdout, stderr, *asJSON, s.syncReport, *dryRun || *check, *check)
}

// synced is the outcome of syncing a repo, with what ply run needs to start an agent.
type synced struct {
	syncReport
	merged manifest.Result
	repo   workspace.Repo
}

// syncRepo validates the layers for repoPath and plans the skill sync; with apply it also carries it out, and with online it may fetch skills from git.
func syncRepo(repoPath string, apply, online bool) synced {
	l := loadLayers(repoPath)
	s := synced{syncReport: syncReport{Actions: []workspace.Action{}, diagnostics: l.diagnostics}}
	fail := func(path string, err error) {
		s.Problems = append(s.Problems, manifest.Problem{Path: path, Message: err.Error()})
	}
	if len(l.Layers) == 0 {
		return s
	}
	s.merged = manifest.Merge(l.Layers)
	s.Problems = append(s.Problems, manifest.Validate(l.Layers, s.merged)...)
	if len(s.Problems) > 0 {
		return s
	}
	var err error
	if s.repo, err = workspace.Locate(filepath.Dir(repoPath)); err != nil {
		fail(repoPath, err)
		return s
	}
	cache := source.Cache{Online: online}
	fetch := func(src source.Source) (string, error) {
		if cache.Dir == "" {
			if cache.Dir, err = source.DefaultDir(); err != nil {
				return "", err
			}
		}
		return cache.Fetch(src)
	}
	changes, problems, warnings := workspace.Plan(s.repo, s.merged.Skills, fetch)
	s.Problems = append(s.Problems, problems...)
	s.Warnings = append(s.Warnings, warnings...)
	if len(s.Problems) > 0 || len(changes.Actions) == 0 {
		return s
	}
	s.Actions = changes.Actions
	if apply {
		if err := workspace.Apply(s.repo, changes); err != nil {
			fail(s.repo.Root, err)
		}
	}
	return s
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

	report := syncReport{Actions: []workspace.Action{}, diagnostics: newDiagnostics()}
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
			fmt.Fprintln(stdout, short(p.String()))
		}
		prefix := ""
		if preview {
			prefix = "would "
		}
		for _, a := range r.Actions {
			fmt.Fprintln(stdout, prefix+short(a.String()))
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
