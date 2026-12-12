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
	var paths []string
	for {
		if err := fset.Parse(args); err != nil {
			return ExitUsage
		}
		if fset.NArg() == 0 {
			break
		}
		paths = append(paths, fset.Arg(0))
		args = fset.Args()[1:]
	}
	if len(paths) > 1 {
		fmt.Fprintln(stderr, "ply validate: at most one path")
		return ExitUsage
	}

	var path string
	if len(paths) == 1 {
		path = paths[0]
	}
	repoPath, err := manifestPath(path)
	if err != nil {
		fmt.Fprintf(stderr, "ply validate: %v\n", err)
		return ExitFail
	}
	report := validate(repoPath)

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return ExitFail
		}
	} else {
		for _, w := range report.Warnings {
			fmt.Fprintf(stderr, "warning: %s\n", w)
		}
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

func manifestPath(arg string) (string, error) {
	if arg == "" {
		arg = "."
	}
	info, err := os.Stat(arg)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return filepath.Join(arg, "ply.json"), nil
	}
	return arg, nil
}

func validate(repoPath string) validateReport {
	r := validateReport{Problems: []manifest.Problem{}, Warnings: []string{}}
	fail := func(path string, err error) {
		r.Problems = append(r.Problems, manifest.Problem{Path: path, Message: err.Error()})
	}

	repo, warnings, err := manifest.Load(manifest.Repo, repoPath)
	r.Warnings = append(r.Warnings, warnings...)
	if err != nil {
		fail(repoPath, err)
		return r
	}
	layers := []manifest.Layer{repo}

	optional := []struct {
		kind manifest.Kind
		path string
	}{
		{manifest.User, userManifestPath()},
		{manifest.Local, filepath.Join(filepath.Dir(repoPath), "ply.local.json")},
	}
	for _, o := range optional {
		if o.path == "" {
			continue
		}
		l, warnings, err := manifest.Load(o.kind, o.path)
		r.Warnings = append(r.Warnings, warnings...)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case errors.Is(err, manifest.ErrNewerVersion):
			r.Warnings = append(r.Warnings, err.Error()+"; layer skipped")
		case err != nil:
			fail(o.path, err)
		default:
			layers = append(layers, l)
		}
	}

	for _, l := range layers {
		if len(l.Manifest.Extends) > 0 {
			r.Warnings = append(r.Warnings, l.Path+": \"extends\" is not followed yet, so servers and marketplaces from those layers are unknown")
		}
	}
	r.Problems = append(r.Problems, manifest.Validate(layers, manifest.Merge(layers))...)
	r.Valid = len(r.Problems) == 0
	return r
}

func userManifestPath() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "ply", "ply.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "ply", "ply.json")
}
