package source

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClean(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-2 * Unused)
	commit := func(n string) string { return strings.Repeat(n, 40) }
	mk := func(rel string, age time.Time) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "f"), []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, age, age); err != nil {
			t.Fatal(err)
		}
	}
	mk("trees/github.com/a/kept/"+commit("1"), old)
	mk("trees/github.com/a/kept/"+commit("2"), time.Now())
	mk("trees/github.com/a/kept/extract-123", time.Now())
	mk("repos/github.com/a/kept.git", old)
	mk("trees/github.com/a/gone/"+commit("3"), old)
	mk("trees/github.com/a/gone/extract-456", old)
	mk("repos/github.com/a/gone.git", time.Now())
	mk("repos/github.com/b/never.git", old)
	mk("repos/github.com/b/recent.git", time.Now())

	want := []string{
		"trees/github.com/a/kept/" + commit("1"),
		"trees/github.com/a/gone/" + commit("3"),
		"trees/github.com/a/gone/extract-456",
		"repos/github.com/a/gone.git",
		"repos/github.com/b/never.git",
	}
	before := time.Now().Add(-Unused)
	removed, size, err := Clean(dir, before, true)
	if err != nil || !sameSet(removed, want) || size != 25 {
		t.Fatalf("dry run: removed %q, size %d, err %v; want %q, 25", removed, size, err, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "repos/github.com/a/gone.git")); err != nil {
		t.Fatal("dry run removed something")
	}

	if removed, _, err = Clean(dir, before, false); err != nil || !sameSet(removed, want) {
		t.Fatalf("removed %q, err %v", removed, err)
	}
	for _, rel := range want {
		if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
			t.Errorf("%s still there", rel)
		}
	}
	for _, rel := range []string{"trees/github.com/a/gone", "repos/github.com/b/never.git"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
			t.Errorf("%s left behind", rel)
		}
	}
	for _, rel := range []string{"trees/github.com/a/kept/" + commit("2"), "trees/github.com/a/kept/extract-123", "repos/github.com/a/kept.git", "repos/github.com/b/recent.git", "trees", "repos"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("%s removed: %v", rel, err)
		}
	}
	if removed, _, err := Clean(t.TempDir(), before, false); err != nil || len(removed) != 0 {
		t.Errorf("empty cache: removed %q, err %v", removed, err)
	}
}

func TestFetchMarksCommitUsed(t *testing.T) {
	r := newRemote(t)
	sha := r.commit("x", "x")
	c := &Cache{Dir: t.TempDir(), Online: true}
	src, _ := Parse("git:" + r.url() + "//skills/x@" + sha)
	dir, err := c.Fetch(src)
	if err != nil {
		t.Fatal(err)
	}
	tree := filepath.Dir(filepath.Dir(dir))
	old := time.Now().Add(-2 * Unused)
	if err := os.Chtimes(tree, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Cache{Dir: c.Dir}).Fetch(src); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(tree); info.ModTime().Before(time.Now().Add(-time.Hour)) {
		t.Errorf("Fetch didn't mark %s used", tree)
	}
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}
