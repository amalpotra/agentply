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
	"github.com/amalpotra/agentply/internal/source"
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
	cache *source.Cache
	// requested holds the paths of layers the repo chose: its ply.json and what it extends by local path, unless your own layers or a trusted remote layer also reach them. Their MCP servers and plugins need approval; see docs/decisions/0006.
	requested map[string]bool
}

// diagnostics are the problems and warnings every command reports.
type diagnostics struct {
	Problems []manifest.Problem `json:"problems"`
	Warnings []string           `json:"warnings"`
}

func newDiagnostics() diagnostics {
	return diagnostics{Problems: []manifest.Problem{}, Warnings: []string{}}
}

// loadLayers reads the repo manifest, then the user and local layers if they exist, fetching remote parents through cache.
func loadLayers(repoPath string, cache *source.Cache) loaded {
	r := loaded{diagnostics: newDiagnostics(), cache: cache}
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
	r.requested = map[string]bool{repo.Path: true}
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

// ancestors returns the layers that l extends, deepest first. Local paths must point outside the repo, since a file inside it could otherwise grant itself a catalogue; remote sources a repo extends must be trusted.
func (r *loaded) ancestors(l manifest.Layer, repoDir string, chain []string) []manifest.Layer {
	var out []manifest.Layer
	problem := func(format string, args ...any) {
		r.Problems = append(r.Problems, manifest.Problem{Path: l.Path, Message: fmt.Sprintf(format, args...)})
	}
	for _, ref := range l.Manifest.Extends {
		var path string
		var err error
		switch {
		case source.IsRemote(ref):
			path, err = r.fetchLayer(l, ref)
		case isLocalRef(ref):
			path, err = resolveExtends(filepath.Dir(l.Path), ref)
			switch {
			case err != nil:
			case r.fromCache(l.Path) && !r.fromCache(path):
				err = errors.New("a remote layer can only extend remote sources or files in the same source")
			case !r.fromCache(l.Path) && r.fromCache(path):
				err = errors.New("points into ply's cache; extend the remote source instead")
			}
		default:
			err = errors.New("expected a ./relative path, an absolute path, or a github: or git: source")
		}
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
		fromRepo := r.requested[l.Path] && !source.IsRemote(ref)
		if _, seen := r.requested[path]; !fromRepo || !seen {
			r.requested[path] = fromRepo
		}
		out = append(out, r.ancestors(parent, repoDir, append(chain, path))...)
		out = append(out, parent)
	}
	return out
}

// fetchLayer checks trust for a remote source that l extends and returns the path of its ply.json in the cache.
func (r *loaded) fetchLayer(l manifest.Layer, ref string) (string, error) {
	src, err := source.Parse(ref)
	if err != nil {
		return "", err
	}
	if l.Kind == manifest.Repo {
		if err := checkTrust(l.Path, ref); err != nil {
			return "", err
		}
	}
	dir, err := r.cache.Fetch(src)
	if errors.Is(err, source.ErrUsingCache) {
		r.Warnings = append(r.Warnings, fmt.Sprintf("%s: extends %q: %v", l.Path, ref, err))
		err = nil
	}
	if err != nil {
		return "", err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return "", err
	}
	return filepath.Join(dir, "ply.json"), nil
}

func (r *loaded) fromCache(path string) bool {
	dir := r.cache.Dir
	if dir == "" {
		var err error
		if dir, err = source.DefaultDir(); err != nil {
			return false
		}
	}
	return within(dir, path)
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
