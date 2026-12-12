package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amalpotra/agentply/internal/manifest"
)

func statusFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	writeFile(t, filepath.Join(dir, "config", "ply", "ply.json"), `{"version":1,
		"skills":["./mine"],
		"catalogue":{"github":{"url":"https://gh.example/mcp"}},
		"defaults":{"claude":{"effort":"high"}}}`)
	writeFile(t, filepath.Join(dir, "repo", "ply.json"), `{"version":1,
		"skills":["./skills/release","./mine"],
		"mcp":["github"],
		"defaults":{"claude":{"model":"opus","effort":"low"}}}`)
	return filepath.Join(dir, "repo")
}

func TestStatusText(t *testing.T) {
	repo := statusFixture(t)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"status", repo}, "test", &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	want := `skills
  ./skills/release      repo
  ./mine                repo, user
mcp
  github                repo
defaults
  claude.effort = high  user
  claude.model = opus   repo
`
	if stdout.String() != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", stdout.String(), want)
	}
}

func TestStatusExplain(t *testing.T) {
	repo := statusFixture(t)
	tests := []struct {
		item     string
		wantCode int
		want     []string
	}{
		{"./mine", ExitOK, []string{"skill ./mine: listed in repo layer", "skill ./mine: listed in user layer"}},
		{"github", ExitOK, []string{"mcp github: listed in repo layer", "catalogue github: defined in user layer"}},
		{"claude.effort", ExitOK, []string{"default claude.effort = high: set by user layer"}},
		{"nothing", ExitFail, nil},
	}
	for _, tt := range tests {
		t.Run(tt.item, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run([]string{"status", repo, "--explain", tt.item}, "test", &stdout, &stderr)
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d; stderr: %s", code, tt.wantCode, stderr.String())
			}
			for _, w := range tt.want {
				if !strings.Contains(stdout.String(), w) {
					t.Errorf("stdout %q doesn't contain %q", stdout.String(), w)
				}
			}
		})
	}
}

func TestStatusJSONAndProblems(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	writeFile(t, filepath.Join(dir, "ply.json"), `{"version":1,"mcp":["github"]}`)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"status", "--json", dir}, "test", &stdout, &stderr)
	if code != ExitFail {
		t.Fatalf("exit code = %d, want %d for an invalid config", code, ExitFail)
	}
	var got statusReport
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, stdout.String())
	}
	if len(got.Config.MCP) != 1 || got.Config.MCP[0].From[0].Kind != manifest.Repo {
		t.Errorf("config.mcp = %+v", got.Config.MCP)
	}
	if len(got.Problems) != 1 {
		t.Errorf("problems = %+v, want one", got.Problems)
	}
}
