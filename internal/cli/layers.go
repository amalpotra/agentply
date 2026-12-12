package cli

import (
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
	Layers []manifest.Layer
	diagnostics
}

// diagnostics are the problems and warnings every command reports.
type diagnostics struct {
	Problems []manifest.Problem `json:"problems"`
	Warnings []string           `json:"warnings"`
}

func newDiagnostics() diagnostics {
	return diagnostics{Problems: []manifest.Problem{}, Warnings: []string{}}
}

// loadLayers reads the repo manifest, then the user and local layers if they exist.
func loadLayers(repoPath string) loaded {
	r := loaded{diagnostics: newDiagnostics()}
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
	repoDir, err := filepath.Abs(filepath.Dir(repoPath))
	if err != nil {
		fail(repoPath, err)
		return r
	}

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
		if l, ok := r.load(o.kind, o.path, true); ok {
			r.Layers = append(r.Layers, l)
		}
	}

	var parents []manifest.Layer
	for _, l := range r.Layers {
		if l.Kind == manifest.Local {
			if len(l.Manifest.Extends) > 0 {
				r.Warnings = append(r.Warnings, l.Path+": \"extends\" is only followed in ply.json and the user layer")
			}
			continue
		}
		parents = append(parents, r.ancestors(l, repoDir, nil)...)
	}
	r.Layers = append(parents, r.Layers...)
	return r
}

// load reads one layer; a missing file is skipped when optional, and a newer version is always skipped with a warning.
func (r *loaded) load(kind manifest.Kind, path string, optional bool) (manifest.Layer, bool) {
	l, warnings, err := manifest.Load(kind, path)
	r.Warnings = append(r.Warnings, warnings...)
	switch {
	case err == nil:
		return l, true
	case errors.Is(err, fs.ErrNotExist) && optional:
	case errors.Is(err, fs.ErrNotExist):
		r.Problems = append(r.Problems, manifest.Problem{Path: path, Message: "not found"})
	case errors.Is(err, manifest.ErrNewerVersion):
		r.Warnings = append(r.Warnings, path+": "+err.Error()+"; layer skipped")
	default:
		r.Problems = append(r.Problems, manifest.Problem{Path: path, Message: err.Error()})
	}
	return manifest.Layer{}, false
}

// ancestors returns the layers that l extends, deepest first. Only local paths outside the repo are followed: a file inside the repo could otherwise grant itself a catalogue.
func (r *loaded) ancestors(l manifest.Layer, repoDir string, chain []string) []manifest.Layer {
	var out []manifest.Layer
	problem := func(format string, args ...any) {
		r.Problems = append(r.Problems, manifest.Problem{Path: l.Path, Message: fmt.Sprintf(format, args...)})
	}
	for _, ref := range l.Manifest.Extends {
		if !isLocalRef(ref) {
			r.Warnings = append(r.Warnings, fmt.Sprintf("%s: extends %q: remote layers are not followed yet", l.Path, ref))
			continue
		}
		path, err := resolveExtends(filepath.Dir(l.Path), ref)
		if err != nil {
			problem("extends %q: %v", ref, err)
			continue
		}
		if within(repoDir, path) {
			problem("extends %q: points inside the repo; org and team layers must live outside it", ref)
			continue
		}
		if slices.Contains(chain, path) {
			problem("extends %q: cycle", ref)
			continue
		}
		parent, ok := r.load(manifest.Org, path, false)
		if !ok {
			continue
		}
		if len(parent.Manifest.Extends) > 0 {
			parent.Kind = manifest.Team
		}
		out = append(out, r.ancestors(parent, repoDir, append(chain, path))...)
		out = append(out, parent)
	}
	return out
}

func isLocalRef(ref string) bool {
	return strings.HasPrefix(ref, "./") || strings.HasPrefix(ref, "../") || filepath.IsAbs(ref)
}

// resolveExtends turns ref into an absolute file path with symlinks resolved, adding ply.json for a folder.
func resolveExtends(base, ref string) (string, error) {
	if !filepath.IsAbs(ref) {
		ref = filepath.Join(base, ref)
	}
	path, err := filepath.EvalSymlinks(ref)
	if errors.Is(err, fs.ErrNotExist) {
		return "", errors.New("not found")
	}
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, "ply.json")
	}
	return filepath.Abs(path)
}

func within(dir, path string) bool {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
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
		fmt.Fprintf(stderr, "warning: %s\n", short(w))
	}
}

// short makes absolute paths in text output relative to the working folder or its parent, or starts them with ~ under the home folder.
func short(s string) string {
	sep := string(filepath.Separator)
	var replace []string
	if wd, err := os.Getwd(); err == nil {
		dirs := []string{wd}
		if real, err := filepath.EvalSymlinks(wd); err == nil && real != wd {
			dirs = append(dirs, real)
		}
		for _, d := range dirs {
			replace = append(replace, d+sep, "")
		}
		for _, d := range dirs {
			replace = append(replace, filepath.Dir(d)+sep, ".."+sep)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		replace = append(replace, home+sep, "~"+sep)
	}
	for i := 0; i < len(replace); i += 2 {
		s = strings.ReplaceAll(s, replace[i], replace[i+1])
	}
	return s
}
