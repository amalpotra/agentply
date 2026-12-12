package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/amalpotra/agentply/internal/manifest"
)

// parseArgs parses flags on either side of an optional path and returns that path.
func parseArgs(fset *flag.FlagSet, args []string, stderr io.Writer) (string, bool) {
	var paths []string
	for {
		if err := fset.Parse(args); err != nil {
			return "", false
		}
		if fset.NArg() == 0 {
			break
		}
		paths = append(paths, fset.Arg(0))
		args = fset.Args()[1:]
	}
	if len(paths) > 1 {
		fmt.Fprintf(stderr, "ply %s: at most one path\n", fset.Name())
		return "", false
	}
	if len(paths) == 1 {
		return paths[0], true
	}
	return "", true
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

// loaded is every layer that could be read, with what went wrong on the way.
type loaded struct {
	Layers   []manifest.Layer
	Warnings []string
	Problems []manifest.Problem
}

// loadLayers reads the repo manifest, then the user and local layers if they exist.
func loadLayers(repoPath string) loaded {
	r := loaded{Warnings: []string{}, Problems: []manifest.Problem{}}
	fail := func(path string, err error) {
		r.Problems = append(r.Problems, manifest.Problem{Path: path, Message: err.Error()})
	}

	repo, warnings, err := manifest.Load(manifest.Repo, repoPath)
	r.Warnings = append(r.Warnings, warnings...)
	if errors.Is(err, fs.ErrNotExist) {
		err = errors.New("not found")
	}
	if err != nil {
		fail(repoPath, err)
		return r
	}
	r.Layers = []manifest.Layer{repo}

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
			r.Layers = append(r.Layers, l)
		}
	}

	for _, l := range r.Layers {
		if len(l.Manifest.Extends) > 0 {
			r.Warnings = append(r.Warnings, l.Path+": \"extends\" is not followed yet, so servers and marketplaces from those layers are unknown")
		}
	}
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

func printWarnings(stderr io.Writer, warnings []string) {
	for _, w := range warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
}
