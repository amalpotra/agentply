// Package plugin finds a marketplace plugin's folder through ply's git cache; see docs/decisions/0007.
package plugin

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/amalpotra/agentply/internal/source"
)

type marketplace struct {
	Metadata struct {
		PluginRoot string `json:"pluginRoot"`
	} `json:"metadata"`
	Plugins []struct {
		Name   string          `json:"name"`
		Source json.RawMessage `json:"source"`
		Strict *bool           `json:"strict"`
	} `json:"plugins"`
}

type remote struct {
	Source string `json:"source"`
	Repo   string `json:"repo"`
	URL    string `json:"url"`
	Path   string `json:"path"`
	Ref    string `json:"ref"`
	SHA    string `json:"sha"`
}

// Resolve returns the folder holding plugin name from the marketplace at mkSource, fetching both through fetch. An error wrapping source.ErrUsingCache comes with a usable folder.
func Resolve(fetch func(source.Source) (string, error), mkSource, name string) (string, error) {
	mkSrc, err := source.Parse(mkSource)
	if err != nil {
		return "", err
	}
	mkDir, stale := fetch(mkSrc)
	if stale != nil && !errors.Is(stale, source.ErrUsingCache) {
		return "", stale
	}
	data, err := os.ReadFile(filepath.Join(mkDir, ".claude-plugin", "marketplace.json"))
	if err != nil {
		return "", fmt.Errorf("marketplace %s has no .claude-plugin/marketplace.json", mkSource)
	}
	var mk marketplace
	if err := json.Unmarshal(data, &mk); err != nil {
		return "", fmt.Errorf("marketplace %s: .claude-plugin/marketplace.json: %v", mkSource, err)
	}
	for _, p := range mk.Plugins {
		if p.Name != name {
			continue
		}
		if p.Strict != nil && !*p.Strict {
			return "", errors.New("plugins defined in marketplace.json (\"strict\": false) aren't supported yet")
		}
		dir, err := pluginDir(fetch, mkDir, mk.Metadata.PluginRoot, p.Source)
		if err == nil || errors.Is(err, source.ErrUsingCache) {
			return dir, cmp.Or(stale, err)
		}
		return "", fmt.Errorf("plugin %s: %w", name, err)
	}
	return "", fmt.Errorf("marketplace %s has no plugin %q", mkSource, name)
}

func pluginDir(fetch func(source.Source) (string, error), mkDir, root string, raw json.RawMessage) (string, error) {
	var rel string
	if json.Unmarshal(raw, &rel) == nil {
		rel = path.Clean(path.Join(root, rel))
		if !filepath.IsLocal(filepath.FromSlash(rel)) {
			return "", fmt.Errorf("source %q points outside the marketplace", rel)
		}
		dir := filepath.Join(mkDir, filepath.FromSlash(rel))
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return "", fmt.Errorf("source %q isn't a folder in the marketplace", rel)
		}
		return dir, nil
	}
	var r remote
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", fmt.Errorf("unreadable source: %v", err)
	}
	if r.SHA != "" && !source.IsCommit(r.SHA) {
		return "", fmt.Errorf("sha %q: use the full 40-character commit", r.SHA)
	}
	ref := cmp.Or(r.SHA, r.Ref)
	var spec string
	switch r.Source {
	case "github":
		spec = "github:" + r.Repo
	case "url", "git-subdir":
		spec = "git:" + r.URL
	default:
		return "", fmt.Errorf("source type %q isn't supported yet", r.Source)
	}
	if p := strings.Trim(r.Path, "/"); p != "" {
		spec += "//" + p
	}
	if ref != "" {
		spec += "@" + ref
	}
	src, err := source.Parse(spec)
	if err != nil {
		return "", err
	}
	return fetch(src)
}
