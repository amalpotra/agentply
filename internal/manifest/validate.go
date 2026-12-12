package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Problem is one reason a merged config is invalid.
type Problem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (p Problem) String() string { return p.Path + ": " + p.Message }

// Validate checks the trust rules: repo-side layers may not define servers or marketplaces, MCP servers must come from the catalogue, and plugins from allowed marketplaces.
func Validate(layers []Layer, r Result) []Problem {
	var problems []Problem
	add := func(path, format string, args ...any) {
		problems = append(problems, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
	}
	for _, l := range layers {
		if repoSide(l.Kind) {
			for _, name := range slices.Sorted(maps.Keys(l.Manifest.Catalogue)) {
				add(l.Path, "catalogue server %q: a %s layer can't define MCP servers, only name them in \"mcp\"", name, l.Kind)
			}
			for _, mk := range l.Manifest.Allow.Marketplaces {
				add(l.Path, "marketplace %q: a %s layer can't allow marketplaces", mk, l.Kind)
			}
			if l.Kind == Repo && (len(l.Manifest.Catalogue) > 0 || len(l.Manifest.Allow.Marketplaces) > 0) {
				add(l.Path, "if this is an org or team layer, repos should use it through \"extends\" instead of running ply in its folder")
			}
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(l.Manifest.Catalogue)) {
			if !validServerName(name) {
				add(l.Path, "catalogue server %q: use only letters, digits, - and _", name)
			}
			first := r.Catalogue[name]
			if first.From.Path != l.Path && first.Server != l.Manifest.Catalogue[name] {
				add(l.Path, "catalogue server %q is already defined differently in %s", name, first.From.Path)
			}
		}
	}
	allowed := map[string]bool{}
	for _, it := range r.Marketplaces {
		allowed[it.Name] = true
	}
	for _, it := range r.MCP {
		if _, ok := r.Catalogue[it.Name]; !ok {
			add(firstPath(it), "MCP server %q is not in the catalogue", it.Name)
		}
	}
	for _, it := range r.Plugins {
		_, mk, ok := strings.Cut(it.Name, "@")
		switch {
		case !ok || mk == "":
			add(firstPath(it), "plugin %q: expected name@marketplace", it.Name)
		case !allowed[mk]:
			add(firstPath(it), "plugin %q: marketplace %q is not allowed", it.Name, mk)
		}
	}
	for _, it := range r.Skills {
		if !validSkillSource(it.Name) {
			add(firstPath(it), "skill %q: expected a ./relative path or a github: source", it.Name)
		}
	}
	return problems
}

func validServerName(name string) bool {
	return name != "" && strings.Trim(name, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") == ""
}

func repoSide(k Kind) bool { return k == Repo || k == Local }

func firstPath(it Item) string { return it.From[0].Path }

func validSkillSource(s string) bool {
	if rest, ok := strings.CutPrefix(s, "github:"); ok {
		owner, repo, _ := strings.Cut(strings.SplitN(rest, "//", 2)[0], "/")
		return owner != "" && repo != ""
	}
	return strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../")
}
