package cli

import (
	"errors"
	"flag"
	"fmt"
	"github.com/amalpotra/agentply/internal/plugin"
	"io"
	"path/filepath"
	"strings"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/source"
	"github.com/amalpotra/agentply/internal/workspace"
)

type syncReport struct {
	Actions []workspace.Action `json:"actions"`
	// Plugins lists the plugins ready in the cache for ply run, as name@marketplace.
	Plugins []string `json:"plugins,omitempty"`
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
	merged    manifest.Result
	repo      workspace.Repo
	requested map[string]bool
	// plugins maps each fetched plugin, as name@marketplace, to its folder in the cache.
	plugins map[string]string
}

// syncRepo validates the layers for repoPath and plans the skill sync; with apply it also carries it out, and with online it may fetch skills from git.
func syncRepo(repoPath string, apply, online bool) synced {
	cache := &source.Cache{Online: online}
	l := loadLayers(repoPath, cache)
	s := synced{syncReport: syncReport{Actions: []workspace.Action{}, diagnostics: l.diagnostics}, requested: l.requested}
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
	changes, problems, warnings := workspace.Plan(s.repo, s.merged.Skills, cache.Fetch)
	s.Problems = append(s.Problems, problems...)
	s.Warnings = append(s.Warnings, warnings...)
	s.fetchPlugins(cache)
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

// fetchPlugins finds each plugin's folder, using the same rules as git skills when a fetch fails.
func (s *synced) fetchPlugins(cache *source.Cache) {
	s.plugins = map[string]string{}
	for _, it := range s.merged.Plugins {
		name, mk, _ := strings.Cut(it.Name, "@")
		dir, err := plugin.Resolve(cache.Fetch, s.merged.Marketplaces[mk].Marketplace.Source, name)
		listedIn := it.From[0].Path
		switch {
		case errors.Is(err, source.ErrUnreachable):
			s.Warnings = append(s.Warnings, fmt.Sprintf("%s: plugin %q skipped: %v", listedIn, it.Name, err))
			continue
		case errors.Is(err, source.ErrUsingCache):
			s.Warnings = append(s.Warnings, fmt.Sprintf("%s: plugin %q: %v", listedIn, it.Name, err))
		case err != nil:
			s.Problems = append(s.Problems, manifest.Problem{Path: listedIn, Message: fmt.Sprintf("plugin %q: %v", it.Name, err)})
			continue
		}
		s.plugins[it.Name] = dir
		s.Plugins = append(s.Plugins, it.Name)
	}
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
		if len(r.Plugins) > 0 {
			fmt.Fprintf(stdout, "plugins ready for ply run: %s\n", strings.Join(r.Plugins, ", "))
		}
	}
	if len(r.Problems) > 0 || (check && len(r.Actions) > 0) {
		return ExitFail
	}
	return ExitOK
}
