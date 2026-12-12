package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestValidate(t *testing.T) {
	userLayer := `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"}},"marketplaces":{"acme":{"source":"github:acme/plugins@v1"}}}`
	tests := []struct {
		name       string
		repo       string
		local      string
		user       string
		args       []string
		wantCode   int
		wantStdout []string
		wantStderr []string
		notStderr  []string
	}{
		{name: "valid with user catalogue", repo: `{"version":1,"mcp":["github"],"plugins":["lint@acme"]}`, user: userLayer,
			wantCode: ExitOK, wantStdout: []string{"ply.json: valid"}},
		{name: "server not in catalogue", repo: `{"version":1,"mcp":["github"]}`,
			wantCode: ExitFail, wantStdout: []string{`MCP server "github" is not in the catalogue`}},
		{name: "local layer can't define servers", repo: `{"version":1}`, local: `{"version":1,"catalogue":{"x":{"url":"u"}}}`,
			wantCode: ExitFail, wantStdout: []string{`ply.local.json: catalogue server "x": a local layer can't define MCP servers`}},
		{name: "broken repo manifest", repo: `{"version":1,`, wantCode: ExitFail, wantStdout: []string{"ply.json: unexpected end of JSON input"}},
		{name: "unknown key warns", repo: `{"version":1,"hooks":1}`,
			wantCode: ExitOK, wantStderr: []string{`unknown key "hooks" ignored`}},
		{name: "unpinned git skill warns", repo: `{"version":1,"skills":["github:acme/skills//a","github:acme/skills//b@v1","./local"]}`,
			wantCode: ExitOK, wantStderr: []string{`"github:acme/skills//a" isn't pinned`}, notStderr: []string{"skills//b@v1", "./local"}},
		{name: "local layer extends isn't checked for pins", repo: `{"version":1}`, local: `{"version":1,"extends":["github:acme/cfg"]}`,
			wantCode: ExitOK, wantStderr: []string{"only followed in ply.json"}, notStderr: []string{"isn't pinned"}},
		{name: "untrusted remote extends", repo: `{"version":1,"extends":["github:acme/ply@v1"]}`,
			wantCode: ExitFail, wantStdout: []string{`extends "github:acme/ply@v1": not trusted yet; run ply trust github:acme/ply`}},
		{name: "newer user layer is skipped", repo: `{"version":1}`, user: `{"version":9}`,
			wantCode: ExitOK, wantStderr: []string{"layer skipped"}},
		{name: "two paths", repo: `{"version":1}`, args: []string{"a", "b"}, wantCode: ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
			writeFile(t, filepath.Join(dir, "repo", "ply.json"), tt.repo)
			if tt.local != "" {
				writeFile(t, filepath.Join(dir, "repo", "ply.local.json"), tt.local)
			}
			if tt.user != "" {
				writeFile(t, filepath.Join(dir, "config", "ply", "ply.json"), tt.user)
			}
			args := tt.args
			if args == nil {
				args = []string{filepath.Join(dir, "repo")}
			}
			var stdout, stderr bytes.Buffer
			code := Run(append([]string{"validate"}, args...), "test", &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\nstdout: %s\nstderr: %s", code, tt.wantCode, stdout.String(), stderr.String())
			}
			for _, want := range tt.wantStdout {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("stdout %q doesn't contain %q", stdout.String(), want)
				}
			}
			for _, want := range tt.wantStderr {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr %q doesn't contain %q", stderr.String(), want)
				}
			}
			for _, not := range tt.notStderr {
				if strings.Contains(stderr.String(), not) {
					t.Errorf("stderr %q contains %q", stderr.String(), not)
				}
			}
		})
	}
}

func TestValidateJSON(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	writeFile(t, filepath.Join(dir, "ply.json"), `{"version":1,"mcp":["github"]}`)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"validate", filepath.Join(dir, "ply.json"), "--json"}, "test", &stdout, &stderr)
	if code != ExitFail {
		t.Fatalf("exit code = %d, want %d", code, ExitFail)
	}
	var got validateReport
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, stdout.String())
	}
	if got.Valid || len(got.Problems) != 1 || got.Problems[0].Message != `MCP server "github" is not in the catalogue` {
		t.Errorf("report = %+v", got)
	}
	if stderr.Len() > 0 {
		t.Errorf("stderr = %q, want nothing in JSON mode", stderr.String())
	}
}
