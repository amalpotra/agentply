package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddToList(t *testing.T) {
	tests := []struct {
		name, in, key string
		add           []string
		want          string
		added         int
	}{
		{name: "multi-line list keeps its style and the rest of the file",
			in: "{\n    \"version\": 1,\n    \"skills\": [\n        \"./a\"\n    ],\n    \"mcp\": [\"x\"]\n}\n", key: "skills", add: []string{"./b"},
			want: "{\n    \"version\": 1,\n    \"skills\": [\n        \"./a\",\n        \"./b\"\n    ],\n    \"mcp\": [\"x\"]\n}\n", added: 1},
		{name: "one-line list stays on one line",
			in: `{"version":1,"mcp":[]}`, key: "mcp", add: []string{"github", "sentry", "github"},
			want: `{"version":1,"mcp":["github", "sentry"]}`, added: 2},
		{name: "missing list is added at the end",
			in: "{\n  \"version\": 1\n}\n", key: "plugins", add: []string{"lint@acme"},
			want: "{\n  \"version\": 1,\n  \"plugins\": [\"lint@acme\"]\n}\n", added: 1},
		{name: "empty object",
			in: "{}", key: "mcp", add: []string{"github"},
			want: "{\n  \"mcp\": [\"github\"]\n}", added: 1},
		{name: "repeated key edits the last one, which is the one ply reads",
			in: `{"mcp":["a"],"mcp":["b"]}`, key: "mcp", add: []string{"c"},
			want: `{"mcp":["a"],"mcp":["b", "c"]}`, added: 1},
		{name: "already there",
			in: `{"version":1,"mcp":["github"]}`, key: "mcp", add: []string{"github"},
			want: `{"version":1,"mcp":["github"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, added, err := addToList([]byte(tt.in), tt.key, tt.add)
			if err != nil || string(got) != tt.want || len(added) != tt.added {
				t.Errorf("got %q, added %q, err %v\nwant %q, %d added", got, added, err, tt.want, tt.added)
			}
		})
	}
	if _, _, err := addToList([]byte(`{"mcp":"github"}`), "mcp", []string{"x"}); err == nil {
		t.Error("a key that isn't a list should be an error")
	}
}

func TestAdd(t *testing.T) {
	repo := gitRepo(t, "{\n  \"version\": 1,\n  \"mcp\": []\n}\n", nil)
	writeFile(t, filepath.Join(repo, "src", "x"), "")
	t.Chdir(filepath.Join(repo, "src"))
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	plyJSON := filepath.Join(repo, "ply.json")

	before := read(plyJSON)
	if code, out := ply(t, "add", "mcp", "github"); code != ExitFail || !strings.Contains(out, `MCP server "github" is not in the catalogue`) || !strings.Contains(out, "nothing added") {
		t.Errorf("server outside the catalogue: exit %d\n%s", code, out)
	}
	if read(plyJSON) != before {
		t.Error("a refused add changed ply.json")
	}

	if code, out := ply(t, "add", "mcp", "github", "--user"); code != ExitFail || !strings.Contains(out, "ply init --user") {
		t.Errorf("no user layer: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "init", "--user"); code != ExitOK {
		t.Fatalf("init --user: exit %d\n%s", code, out)
	}
	writeFile(t, userManifestPath(), `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"}}}`)

	if code, out := ply(t, "add", "mcp", "github"); code != ExitOK || !strings.Contains(out, "added mcp github to") {
		t.Fatalf("add mcp: exit %d\n%s", code, out)
	}
	if !strings.Contains(read(plyJSON), `"mcp": ["github"]`) {
		t.Errorf("ply.json:\n%s", read(plyJSON))
	}
	if code, out := ply(t, "add", "mcp", "github"); code != ExitOK || !strings.Contains(out, "already in") {
		t.Errorf("second add: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "add", "skill", "./skills/notes"); code != ExitOK || !strings.Contains(read(plyJSON), `"skills": ["./src/skills/notes"]`) {
		t.Errorf("local skill from a subfolder: exit %d\n%s\n%s", code, out, read(plyJSON))
	}
	if code, out := ply(t, "add", "--user", "skill", "github:acme/skills//notes@v1"); code != ExitOK || !strings.Contains(read(userManifestPath()), `"skills": ["github:acme/skills//notes@v1"]`) {
		t.Errorf("add --user: exit %d\n%s\n%s", code, out, read(userManifestPath()))
	}
	if code, _ := ply(t, "add", "server", "x"); code != ExitUsage {
		t.Errorf("unknown kind: exit %d, want usage", code)
	}
	if code, _ := ply(t, "add", "mcp"); code != ExitUsage {
		t.Errorf("no names: exit %d, want usage", code)
	}
}
