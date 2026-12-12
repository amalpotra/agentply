package cli

import (
	"bytes"
	"encoding/json"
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
	"github.com/amalpotra/agentply/internal/workspace"
)

var addKinds = map[string]string{"skill": "skills", "mcp": "mcp", "plugin": "plugins"}

func runAdd(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("add", flag.ContinueOnError)
	fset.SetOutput(stderr)
	user := fset.Bool("user", false, "add to your user layer instead of this repo's ply.json")
	var words []string
	for rest := args; ; rest = fset.Args()[1:] {
		if fset.Parse(rest) != nil {
			return ExitUsage
		}
		if fset.NArg() == 0 {
			break
		}
		words = append(words, fset.Arg(0))
	}
	if len(words) < 2 || addKinds[words[0]] == "" {
		fmt.Fprintln(stderr, "ply add: say what to add: ply add skill|mcp|plugin <name>... [--user]")
		return ExitUsage
	}
	kind, key, names := words[0], addKinds[words[0]], words[1:]

	repoPath := "ply.json"
	if repo, err := workspace.Locate("."); err == nil {
		repoPath = filepath.Join(repo.TopLevel, "ply.json")
	}
	target, initHint := repoPath, "ply init"
	if *user {
		target, initHint = userManifestPath(), "ply init --user"
	}
	before, err := os.ReadFile(target)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(stderr, "ply add: %s doesn't exist; create it with %s\n", target, initHint)
		return ExitFail
	}
	if err != nil {
		fmt.Fprintf(stderr, "ply add: %v\n", err)
		return ExitFail
	}
	if kind == "skill" {
		for i, n := range names {
			if strings.HasPrefix(n, "./") || strings.HasPrefix(n, "../") {
				if names[i], err = relativeTo(filepath.Dir(target), n); err != nil {
					fmt.Fprintf(stderr, "ply add: %v\n", err)
					return ExitFail
				}
			}
		}
	}
	after, added, err := addToList(before, key, names)
	if err != nil {
		fmt.Fprintf(stderr, "ply add: %s: %v\n", target, err)
		return ExitFail
	}
	for _, n := range names {
		if !slices.Contains(added, n) {
			fmt.Fprintf(stdout, "%s %s is already in %s\n", kind, n, target)
		}
	}
	if len(added) == 0 {
		return ExitOK
	}

	check := func() []manifest.Problem { return addProblems(repoPath, target) }
	old := check()
	if err := os.WriteFile(target, after, 0o644); err != nil {
		fmt.Fprintf(stderr, "ply add: %v\n", err)
		return ExitFail
	}
	if introduced := slices.DeleteFunc(check(), func(p manifest.Problem) bool { return slices.Contains(old, p) }); len(introduced) > 0 {
		if err := os.WriteFile(target, before, 0o644); err != nil {
			fmt.Fprintf(stderr, "ply add: couldn't put %s back: %v\n", target, err)
		}
		for _, p := range introduced {
			fmt.Fprintln(stderr, short(p.String()))
		}
		fmt.Fprintf(stderr, "ply add: nothing added, because of the problems above\n")
		return ExitFail
	}
	for _, n := range added {
		fmt.Fprintf(stdout, "added %s %s to %s\n", kind, n, target)
	}
	return ExitOK
}

// addProblems validates the layers as ply validate does, or the user layer alone when there's no repo ply.json to merge it with.
func addProblems(repoPath, target string) []manifest.Problem {
	if _, err := os.Stat(repoPath); err != nil {
		l, _, err := manifest.Load(manifest.User, target)
		if err != nil {
			return []manifest.Problem{{Path: target, Message: err.Error()}}
		}
		layers := []manifest.Layer{l}
		return manifest.Validate(layers, manifest.Merge(layers))
	}
	l := loadLayers(repoPath, &source.Cache{Online: true})
	problems := l.Problems
	if len(l.Layers) > 0 {
		problems = append(problems, manifest.Validate(l.Layers, manifest.Merge(l.Layers))...)
	}
	return problems
}

// addToList adds names missing from the list under key in a JSON object, changing only that list's bytes so the rest of the file keeps its formatting.
func addToList(data []byte, key string, names []string) ([]byte, []string, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, errors.New("not a JSON object")
	}
	var list []string
	at, end := -1, 0
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, nil, err
		}
		if t == key {
			if err := json.Unmarshal(raw, &list); err != nil {
				return nil, nil, fmt.Errorf("%q isn't a list of strings", key)
			}
			end = int(dec.InputOffset())
			at = end - len(raw)
		}
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return nil, nil, errors.New("not a JSON object")
	}
	var added []string
	for _, n := range names {
		if !slices.Contains(list, n) && !slices.Contains(added, n) {
			added = append(added, n)
		}
	}
	if len(added) == 0 {
		return data, nil, nil
	}
	if at >= 0 {
		raw := data[at:end]
		indent := lineIndent(data, at)
		inner := indent + "  "
		if i := bytes.IndexByte(raw, '"'); i >= 0 {
			inner = lineIndent(data, at+i)
		}
		return slices.Concat(data[:at], renderList(slices.Concat(list, added), bytes.Contains(raw, []byte("\n")), indent, inner), data[end:]), added, nil
	}
	closing := int(dec.InputOffset()) - 1
	last := len(bytes.TrimRight(data[:closing], " \t\r\n"))
	sep := ","
	if data[last-1] == '{' {
		sep = ""
	}
	entry := fmt.Sprintf("%s\n  %q: %s", sep, key, renderList(added, false, "", ""))
	return slices.Concat(data[:last], []byte(entry), []byte("\n"), data[closing:]), added, nil
}

// relativeTo rewrites a path given from the current folder as a ./ or ../ path from dir, which is how a layer's local skills are read.
func relativeTo(dir, p string) (string, error) {
	resolved := func(d string) string {
		d, _ = filepath.Abs(d)
		if r, err := filepath.EvalSymlinks(d); err == nil {
			return r
		}
		return d
	}
	rel, err := filepath.Rel(resolved(dir), filepath.Join(resolved("."), p))
	if err != nil {
		return "", err
	}
	if rel = filepath.ToSlash(rel); !strings.HasPrefix(rel, "../") {
		rel = "./" + rel
	}
	return rel, nil
}

func lineIndent(data []byte, at int) string {
	line := data[bytes.LastIndexByte(data[:at], '\n')+1 : at]
	return string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
}

func renderList(items []string, multiline bool, indent, inner string) []byte {
	quoted := make([]string, len(items))
	for i, it := range items {
		b, _ := json.Marshal(it)
		quoted[i] = string(b)
	}
	if !multiline {
		return []byte("[" + strings.Join(quoted, ", ") + "]")
	}
	return []byte("[\n" + inner + strings.Join(quoted, ",\n"+inner) + "\n" + indent + "]")
}
