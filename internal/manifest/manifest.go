// Package manifest loads ply.json layers, merges them and checks the result.
package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
)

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
	Schema    string                       `json:"$schema,omitempty"`
	Version   int                          `json:"version"`
	Extends   []string                     `json:"extends,omitempty"`
	Skills    []string                     `json:"skills,omitempty"`
	MCP       []string                     `json:"mcp,omitempty"`
	Plugins   []string                     `json:"plugins,omitempty"`
	Agents    []string                     `json:"agents,omitempty"`
	Defaults  map[string]map[string]string `json:"defaults,omitempty"`
	Catalogue map[string]Server            `json:"catalogue,omitempty"`
	Allow     Allow                        `json:"allow,omitempty"`
}

// Server is an MCP server defined in the catalogue.
type Server struct {
	URL  string `json:"url"`
	Auth string `json:"auth,omitempty"`
}

// Allow lists what repo layers may ask for beyond the catalogue.
type Allow struct {
	Marketplaces []string `json:"marketplaces,omitempty"`
}

// Layer is a manifest together with where it came from.
type Layer struct {
	Kind     Kind
	Path     string
	Manifest Manifest
}

var knownKeys = map[string]bool{
	"$schema": true, "version": true, "extends": true, "skills": true, "mcp": true,
	"plugins": true, "agents": true, "defaults": true, "catalogue": true, "allow": true,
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
		return Layer{}, nil, fmt.Errorf("%s: %w", path, err)
	}
	var warnings []string
	for _, key := range sortedKeys(raw) {
		if !knownKeys[key] {
			warnings = append(warnings, fmt.Sprintf("%s: unknown key %q ignored", path, key))
		}
	}
	var m Manifest
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&m); err != nil {
		return Layer{}, warnings, fmt.Errorf("%s: %w", path, err)
	}
	switch {
	case m.Version == 0:
		return Layer{}, warnings, fmt.Errorf("%s: missing \"version\"", path)
	case m.Version > SchemaVersion:
		return Layer{}, warnings, fmt.Errorf("%s: version %d: %w", path, m.Version, ErrNewerVersion)
	case m.Version < 0:
		return Layer{}, warnings, fmt.Errorf("%s: invalid version %d", path, m.Version)
	}
	return Layer{Kind: kind, Path: path, Manifest: m}, warnings, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
