package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCacheClean(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PLY_CACHE_DIR", dir)
	tree := filepath.Join(dir, "trees", "github.com", "a", "b", strings.Repeat("1", 40))
	writeFile(t, filepath.Join(tree, "f"), "x")
	writeFile(t, filepath.Join(dir, "keep.txt"), "not ply's")

	if code, out := ply(t, "cache", "clean"); code != ExitOK || !strings.Contains(out, "nothing to remove") {
		t.Errorf("recent commit: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "cache", "clean", "--all", "--dry-run"); code != ExitOK || !strings.Contains(out, "would remove trees/github.com/a/b/") {
		t.Errorf("dry run: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(tree); err != nil {
		t.Fatal("dry run removed the commit")
	}
	if code, out := ply(t, "cache", "clean", "--all"); code != ExitOK || !strings.Contains(out, "need ply sync") {
		t.Errorf("all: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "trees")); !os.IsNotExist(err) {
		t.Error("--all left trees behind")
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Error("--all removed a file ply didn't write")
	}
	if code, _ := ply(t, "cache"); code != ExitUsage {
		t.Errorf("no subcommand: exit %d, want usage", code)
	}
}
