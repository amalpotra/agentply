package manifest

import (
	"fmt"
	"github.com/amalpotra/agentply/internal/source"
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

// Validate checks the trust rules: repo-side layers may not define servers or marketplaces, MCP servers must come from the catalogue, and plugins from defined marketplaces.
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
			for _, name := range slices.Sorted(maps.Keys(l.Manifest.Marketplaces)) {
				add(l.Path, "marketplace %q: a %s layer can't define marketplaces", name, l.Kind)
			}
			if l.Kind == Repo && (len(l.Manifest.Catalogue) > 0 || len(l.Manifest.Marketplaces) > 0) {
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
		for _, name := range slices.Sorted(maps.Keys(l.Manifest.Marketplaces)) {
			mk := l.Manifest.Marketplaces[name]
			if !validServerName(name) {
				add(l.Path, "marketplace %q: use only letters, digits, - and _", name)
			}
			if _, err := source.Parse(mk.Source); err != nil {
				add(l.Path, "marketplace %q: source: expected a github: or git: source", name)
			}
			first := r.Marketplaces[name]
			if first.From.Path != l.Path && first.Marketplace != mk {
				add(l.Path, "marketplace %q is already defined differently in %s", name, first.From.Path)
			}
		}
	}
	for _, it := range r.MCP {
		if _, ok := r.Catalogue[it.Name]; !ok {
			add(firstPath(it), "MCP server %q is not in the catalogue", it.Name)
		}
	}
	byName := map[string]string{}
	for _, it := range r.Plugins {
		name, mk, ok := strings.Cut(it.Name, "@")
		switch {
		case !ok || name == "" || mk == "":
			add(firstPath(it), "plugin %q: expected name@marketplace", it.Name)
		default:
			if other, dup := byName[name]; dup {
				add(firstPath(it), "plugin %q: %q has the same name, and an agent can load only one plugin called %q", it.Name, other, name)
			}
			byName[name] = it.Name
			if _, defined := r.Marketplaces[mk]; !defined {
				add(firstPath(it), "plugin %q: marketplace %q isn't defined by your org or user layer", it.Name, mk)
			}
		}
	}
	for _, it := range r.Skills {
		if !validSkillSource(it.Name) {
			add(firstPath(it), "skill %q: expected a ./relative path, or a github: or git: source", it.Name)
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
	if source.IsRemote(s) {
		_, err := source.Parse(s)
		return err == nil
	}
	return strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../")
}
