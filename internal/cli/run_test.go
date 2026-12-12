package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type launched struct {
	bin  string
	args []string
}

func fakeLaunch(t *testing.T, code int) *launched {
	t.Helper()
	got := &launched{}
	orig := launch
	launch = func(bin string, args []string, _, _ io.Writer) int {
		got.bin, got.args = bin, args
		return code
	}
	t.Cleanup(func() { launch = orig })
	return got
}

const catalogueUser = `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"}}}`

func runRepo(t *testing.T, plyJSON string) string {
	t.Helper()
	repo := gitRepo(t, plyJSON, map[string]string{"skills/release/SKILL.md": skillFile})
	writeFile(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ply", "ply.json"), catalogueUser)
	t.Chdir(repo)
	ply(t, "approve", "--yes")
	return repo
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRunPassesRepoServersPerAgent(t *testing.T) {
	const plyJSON = `{"version":1,"skills":["./skills/release"],"mcp":["github"]}`
	tests := []struct {
		agent    string
		wantArgs func(stateDir string) []string
		wantFile map[string]any
	}{
		{"claude", func(d string) []string {
			return []string{"--mcp-config=" + filepath.Join(d, "mcp-claude.json"), "--resume"}
		},
			map[string]any{"type": "http", "url": "https://gh.example/mcp"}},
		{"copilot", func(d string) []string {
			return []string{"--additional-mcp-config=@" + filepath.Join(d, "mcp-copilot.json"), "--resume"}
		},
			map[string]any{"type": "http", "url": "https://gh.example/mcp", "tools": []any{"*"}}},
		{"codex", func(string) []string {
			return []string{"-c", `mcp_servers.github.url="https://gh.example/mcp"`, "--resume"}
		}, nil},
		{"gemini", func(string) []string { return []string{"--resume"} }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.agent, func(t *testing.T) {
			repo := runRepo(t, plyJSON)
			got := fakeLaunch(t, ExitOK)

			code, out := ply(t, "run", tt.agent, "--resume")
			if code != ExitOK {
				t.Fatalf("exit %d\n%s", code, out)
			}
			stateDir := filepath.Join(gitDir(t, repo), "ply")
			if got.bin != tt.agent || !slices.Equal(got.args, tt.wantArgs(stateDir)) {
				t.Errorf("launched %s %q, want %s %q", got.bin, got.args, tt.agent, tt.wantArgs(stateDir))
			}
			if _, err := os.Stat(filepath.Join(repo, ".claude", "skills", "release", "SKILL.md")); err != nil {
				t.Error("run didn't sync skills first")
			}
			if tt.wantFile != nil {
				servers := readJSON(t, filepath.Join(stateDir, "mcp-"+tt.agent+".json"))["mcpServers"].(map[string]any)
				if gotServer, _ := json.Marshal(servers["github"]); string(gotServer) != mustJSON(t, tt.wantFile) {
					t.Errorf("server entry = %s, want %s", gotServer, mustJSON(t, tt.wantFile))
				}
			}
			if tt.agent == "gemini" && !strings.Contains(out, "won't have the repo's servers") {
				t.Errorf("no warning for gemini:\n%s", out)
			}
		})
	}
}

func TestRunWithoutServersPassesOnlyUserArgs(t *testing.T) {
	runRepo(t, `{"version":1}`)
	got := fakeLaunch(t, 7)
	code, out := ply(t, "run", "claude", "-p", "hi")
	if code != 7 {
		t.Errorf("exit %d, want the agent's 7\n%s", code, out)
	}
	if !slices.Equal(got.args, []string{"-p", "hi"}) {
		t.Errorf("args = %q", got.args)
	}
}

func TestRunRefusesInvalidConfig(t *testing.T) {
	runRepo(t, `{"version":1,"mcp":["nope"]}`)
	got := fakeLaunch(t, ExitOK)
	code, out := ply(t, "run", "claude")
	if code != ExitFail || got.bin != "" || !strings.Contains(out, "not starting claude") {
		t.Errorf("exit %d, launched %q\n%s", code, got.bin, out)
	}
}

func TestRunUsage(t *testing.T) {
	for _, args := range [][]string{{"run"}, {"run", "vim"}} {
		if code, out := ply(t, args...); code != ExitUsage {
			t.Errorf("%v: exit %d\n%s", args, code, out)
		}
	}
}

func TestCleanRemovesSessionFiles(t *testing.T) {
	repo := runRepo(t, `{"version":1,"mcp":["github"]}`)
	fakeLaunch(t, ExitOK)
	if code, out := ply(t, "run", "claude"); code != ExitOK {
		t.Fatalf("run: exit %d\n%s", code, out)
	}
	file := filepath.Join(gitDir(t, repo), "ply", "mcp-claude.json")
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	if code, out := ply(t, "clean"); code != ExitOK {
		t.Fatalf("clean: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("clean left the session file")
	}
}

func gitDir(t *testing.T, repo string) string {
	t.Helper()
	dir := strings.TrimSpace(git(t, repo, "rev-parse", "--absolute-git-dir"))
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLaunchNamesMissingAgent(t *testing.T) {
	var stderr strings.Builder
	if code := launch("ply-no-such-agent", nil, io.Discard, &stderr); code != ExitFail {
		t.Errorf("exit %d, want %d", code, ExitFail)
	}
	if !strings.Contains(stderr.String(), "ply-no-such-agent isn't installed") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestShortPaths(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("USERPROFILE", filepath.Join(dir, "home"))
	sep := string(filepath.Separator)
	in := "link " + filepath.Join(repo, ".claude", "x") + " -> " + filepath.Join(dir, "org", "x")
	want := "link " + ".claude" + sep + "x" + " -> " + ".." + sep + "org" + sep + "x"
	if got := short(in); got != want {
		t.Errorf("short(%q) = %q, want %q", in, got, want)
	}
}
