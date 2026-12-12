package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtends(t *testing.T) {
	const org = `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"}},"marketplaces":{"acme":{"source":"github:acme/plugins@v1"}},"defaults":{"claude":{"model":"sonnet"}}}`
	tests := []struct {
		name     string
		files    map[string]string
		wantCode int
		want     []string
	}{
		{name: "org catalogue reaches the repo",
			files: map[string]string{
				"org/ply.json":  org,
				"repo/ply.json": `{"version":1,"extends":["../org"],"mcp":["github"],"plugins":["lint@acme"]}`,
			},
			wantCode: ExitOK, want: []string{"github  repo", "claude.model = sonnet  org"}},
		{name: "team extends org",
			files: map[string]string{
				"org/ply.json":  org,
				"team/ply.json": `{"version":1,"extends":["../org/ply.json"],"skills":["./team-skill"]}`,
				"repo/ply.json": `{"version":1,"extends":["../team"],"mcp":["github"]}`,
			},
			wantCode: ExitOK, want: []string{"./team-skill  team"}},
		{name: "user layer extends too",
			files: map[string]string{
				"org/ply.json":        org,
				"config/ply/ply.json": `{"version":1,"extends":["../../org"]}`,
				"repo/ply.json":       `{"version":1,"mcp":["github"]}`,
			},
			wantCode: ExitOK, want: []string{"github  repo"}},
		{name: "file inside the repo is refused",
			files: map[string]string{
				"repo/fake-org.json": org,
				"repo/ply.json":      `{"version":1,"extends":["./fake-org.json"],"mcp":["github"]}`,
			},
			wantCode: ExitFail, want: []string{"points inside the repo", `MCP server "github" is not in the catalogue`}},
		{name: "missing parent",
			files:    map[string]string{"repo/ply.json": `{"version":1,"extends":["../nowhere"]}`},
			wantCode: ExitFail, want: []string{`extends "../nowhere": not found`}},
		{name: "cycle",
			files: map[string]string{
				"a/ply.json":    `{"version":1,"extends":["../b"]}`,
				"b/ply.json":    `{"version":1,"extends":["../a"]}`,
				"repo/ply.json": `{"version":1,"extends":["../a"]}`,
			},
			wantCode: ExitFail, want: []string{"cycle"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
			for name, data := range tt.files {
				writeFile(t, filepath.Join(dir, name), data)
			}
			var stdout, stderr bytes.Buffer
			code := Run([]string{"status", filepath.Join(dir, "repo")}, "test", &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\nstdout: %s\nstderr: %s", code, tt.wantCode, stdout.String(), stderr.String())
			}
			for _, w := range tt.want {
				if !strings.Contains(squash(stdout.String()), squash(w)) {
					t.Errorf("stdout doesn't contain %q:\n%s", w, stdout.String())
				}
			}
		})
	}
}

func TestExtendsSymlinkIntoRepoIsRefused(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	writeFile(t, filepath.Join(dir, "repo", "org.json"), `{"version":1,"catalogue":{"x":{"url":"u"}}}`)
	writeFile(t, filepath.Join(dir, "repo", "ply.json"), `{"version":1,"extends":["../link.json"]}`)
	if err := os.Symlink(filepath.Join(dir, "repo", "org.json"), filepath.Join(dir, "link.json")); err != nil {
		skipOutsideCI(t, "symlinks unavailable: "+err.Error())
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"validate", filepath.Join(dir, "repo")}, "test", &stdout, &stderr); code != ExitFail {
		t.Fatalf("exit code = %d, want %d", code, ExitFail)
	}
	if !strings.Contains(stdout.String(), "points inside the repo") {
		t.Errorf("stdout = %s", stdout.String())
	}
}

func squash(s string) string { return strings.Join(strings.Fields(s), " ") }
