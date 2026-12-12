package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInit(t *testing.T) {
	repo := gitRepo(t, "", nil)
	os.Remove(filepath.Join(repo, "ply.json"))
	t.Chdir(repo)

	if code, out := ply(t, "init"); code != ExitOK || !strings.Contains(out, "ply.json; add skills") {
		t.Fatalf("init: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "init", "--user"); code != ExitOK || !strings.Contains(out, userManifestPath()) {
		t.Fatalf("init --user: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "validate"); code != ExitOK || strings.Contains(out, "warning") {
		t.Errorf("starters aren't valid: exit %d\n%s", code, out)
	}

	writeFile(t, "ply.json", `{"version":1,"skills":["./mine"]}`)
	if code, out := ply(t, "init"); code != ExitFail || !strings.Contains(out, "already exists") {
		t.Errorf("second init: exit %d\n%s", code, out)
	}
	if data, _ := os.ReadFile("ply.json"); !strings.Contains(string(data), "./mine") {
		t.Error("init overwrote an existing ply.json")
	}
	os.Remove("ply.json")
	writeFile(t, filepath.Join("src", "x"), "")
	t.Chdir("src")
	if code, out := ply(t, "init"); code != ExitOK {
		t.Fatalf("init in a subfolder: exit %d\n%s", code, out)
	}
	if _, err := os.Stat("ply.json"); !os.IsNotExist(err) {
		t.Error("init in a subfolder wrote ply.json there, not at the repo root")
	}
	if _, err := os.Stat(filepath.Join(repo, "ply.json")); err != nil {
		t.Errorf("init in a subfolder didn't write the repo root's ply.json: %v", err)
	}
	if code, _ := ply(t, "init", "."); code != ExitOK {
		t.Error("init with an explicit folder should write there")
	}
	if code, _ := ply(t, "init", "--user", "elsewhere"); code != ExitUsage {
		t.Errorf("init --user with a path: exit %d, want usage", code)
	}
}
