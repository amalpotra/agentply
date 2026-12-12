// Package manifest loads ply.json layers, merges them and checks the result.
package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
)

// SchemaURL is where editors find the JSON Schema for ply.json, kept in schema/ply.schema.json.
const SchemaURL = "https://raw.githubusercontent.com/amalpotra/agentply/main/schema/ply.schema.json"

// SchemaVersion is the newest manifest version this build understands.
const SchemaVersion = 1

// ErrNewerVersion means a layer needs a newer ply and should be skipped.
var ErrNewerVersion = errors.New("manifest needs a newer ply")

// Kind names a layer's place in the merge order.
type Kind string

const (
	Org   Kind = "org"
	Team  Kind = "team"
	Repo  Kind = "repo"
	User  Kind = "user"
	Local Kind = "local"
)

// Manifest is one ply.json file.
type Manifest struct {
	Version      int                          `json:"version"`
	Extends      []string                     `json:"extends,omitempty"`
	Skills       []string                     `json:"skills,omitempty"`
	MCP          []string                     `json:"mcp,omitempty"`
	Plugins      []string                     `json:"plugins,omitempty"`
	Agents       []string                     `json:"agents,omitempty"`
	Defaults     map[string]map[string]string `json:"defaults,omitempty"`
	Catalogue    map[string]Server            `json:"catalogue,omitempty"`
	Marketplaces map[string]Marketplace       `json:"marketplaces,omitempty"`
}

// Server is an MCP server defined in the catalogue.
type Server struct {
	URL  string `json:"url"`
	Auth string `json:"auth,omitempty"`
}

// Marketplace is a plugin marketplace defined by an org or user layer; a defined marketplace is allowed. See docs/decisions/0007.
type Marketplace struct {
	Source string `json:"source"`
}

// Layer is a manifest together with where it came from.
type Layer struct {
	Kind     Kind
	Path     string
	Manifest Manifest
}

var knownKeys = map[string]bool{
	"$schema": true, "version": true, "extends": true, "skills": true, "mcp": true,
	"plugins": true, "agents": true, "defaults": true, "catalogue": true, "marketplaces": true,
}

// Load reads one layer; unknown keys come back as warnings, not errors.
func Load(kind Kind, path string) (Layer, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Layer{}, nil, err
	}
	return Parse(kind, path, data)
}

// Parse decodes one layer from data, using path only in messages.
func Parse(kind Kind, path string, data []byte) (Layer, []string, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return Layer{}, nil, err
	}
	var warnings []string
	for _, key := range slices.Sorted(maps.Keys(raw)) {
		if knownKeys[key] {
			continue
		}
		msg := fmt.Sprintf("%s: unknown key %q ignored", path, key)
		if hint := closestKey(key); hint != "" {
			msg += fmt.Sprintf("; did you mean %q?", hint)
		}
		warnings = append(warnings, msg)
	}
	var m Manifest
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&m); err != nil {
		return Layer{}, warnings, err
	}
	switch {
	case m.Version == 0:
		return Layer{}, warnings, errors.New(`missing "version"`)
	case m.Version > SchemaVersion:
		return Layer{}, warnings, fmt.Errorf("version %d: %w", m.Version, ErrNewerVersion)
	case m.Version < 0:
		return Layer{}, warnings, fmt.Errorf("invalid version %d", m.Version)
	}
	return Layer{Kind: kind, Path: path, Manifest: m}, warnings, nil
}

// closestKey returns the known key at most two edits away from key, if there is one.
func closestKey(key string) string {
	best, bestDist := "", 3
	for _, k := range slices.Sorted(maps.Keys(knownKeys)) {
		if d := editDistance(key, k); d < bestDist {
			best, bestDist = k, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := []int{i}
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur = append(cur, min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost))
		}
		prev = cur
	}
	return prev[len(b)]
}
