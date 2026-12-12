package plugin

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amalpotra/agentply/internal/source"
)

func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("git not installed")
		}
		t.Skip("git not installed")
	}
	dir := filepath.Join(t.TempDir(), "repo")
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "init"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=ply", "-c", "user.email=ply@example.invalid", "-c", "commit.gpgSign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	url := filepath.ToSlash(dir)
	if !strings.HasPrefix(url, "/") {
		url = "/" + url
	}
	return "file://" + url
}

func TestResolve(t *testing.T) {
	other := gitRepo(t, map[string]string{"plugins/far/.claude-plugin/plugin.json": `{"name":"far"}`, ".claude-plugin/plugin.json": `{"name":"byurl"}`})
	mk := gitRepo(t, map[string]string{
		".claude-plugin/marketplace.json": `{"metadata":{"pluginRoot":"./plugins"},"plugins":[
			{"name":"near","source":"./near"},
			{"name":"far","source":{"source":"git-subdir","url":"` + other + `","path":"plugins/far","ref":"main"}},
			{"name":"byurl","source":{"source":"url","url":"` + other + `","ref":"main"}},
			{"name":"loose","source":"./near","strict":false},
			{"name":"npm","source":{"source":"npm","package":"x"}},
			{"name":"short","source":{"source":"github","repo":"a/b","sha":"a1b2c3d"}},
			{"name":"escape","source":"../../.."},
			{"name":"missing","source":"./missing"}]}`,
		"plugins/near/.claude-plugin/plugin.json": `{"name":"near"}`,
	})
	cache := &source.Cache{Dir: filepath.Join(t.TempDir(), "cache"), Online: true}
	mkSource := "git:" + mk + "@main"

	for name, want := range map[string]string{"near": "plugins/near", "far": "plugins/far", "byurl": ""} {
		dir, err := Resolve(cache.Fetch, mkSource, name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.HasSuffix(filepath.ToSlash(dir), want) {
			t.Errorf("%s: dir %q, want it to end in %q", name, dir, want)
		}
		if _, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json")); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, want := range map[string]string{
		"npm":     `source type "npm" isn't supported yet`,
		"short":   "use the full 40-character commit",
		"loose":   `("strict": false) aren't supported yet`,
		"escape":  "points outside the marketplace",
		"missing": "isn't a folder in the marketplace",
		"nobody":  `has no plugin "nobody"`,
	} {
		if _, err := Resolve(cache.Fetch, mkSource, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
	}

	offline := &source.Cache{Dir: filepath.Join(t.TempDir(), "empty")}
	if _, err := Resolve(offline.Fetch, mkSource, "near"); !errors.Is(err, source.ErrNotFetched) {
		t.Errorf("offline, nothing cached: err = %v, want ErrNotFetched", err)
	}
	notMarketplace := gitRepo(t, map[string]string{"README.md": "hi"})
	if _, err := Resolve(cache.Fetch, "git:"+notMarketplace, "near"); err == nil || !strings.Contains(err.Error(), "has no .claude-plugin/marketplace.json") {
		t.Errorf("not a marketplace: err = %v", err)
	}
}
