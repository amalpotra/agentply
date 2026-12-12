package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=ply", "-c", "user.email=ply@example.invalid", "-c", "tag.gpgSign=false", "-c", "commit.gpgSign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// gitRepo makes a committed repo with ply.json and the given files, and a user layer that is empty.
func gitRepo(t *testing.T, plyJSON string, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		skipOutsideCI(t, "git not installed")
	}
	dir := t.TempDir()
	probe := filepath.Join(dir, "probe")
	if err := os.Symlink(dir, probe); err != nil {
		skipOutsideCI(t, "symlinks unavailable: "+err.Error())
	}
	os.Remove(probe)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))

	repo := filepath.Join(dir, "repo")
	writeFile(t, filepath.Join(repo, "ply.json"), plyJSON)
	for name, data := range files {
		writeFile(t, filepath.Join(repo, name), data)
	}
	git(t, repo, "init", "-q")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	return repo
}

// skipOutsideCI skips on a developer machine that lacks git or symlinks, but fails in CI so every platform's coverage is real.
func skipOutsideCI(t *testing.T, reason string) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Fatal(reason)
	}
	t.Skip(reason)
}

func ply(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, "test", &stdout, &stderr)
	return code, stdout.String() + stderr.String()
}

const skillFile = "---\nname: release\ndescription: test\n---\n"

func TestSyncLinksSkillsAndStaysOutOfGit(t *testing.T) {
	repo := gitRepo(t, `{"version":1,"skills":["./skills/release"]}`, map[string]string{"skills/release/SKILL.md": skillFile})

	if code, out := ply(t, "sync", repo, "--dry-run"); code != ExitOK || !strings.Contains(out, "would link") {
		t.Fatalf("dry run: exit %d\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".claude")); err == nil {
		t.Fatal("dry run wrote files")
	}
	if code, out := ply(t, "sync", repo, "--check"); code != ExitFail {
		t.Fatalf("check before sync: exit %d, want %d\n%s", code, ExitFail, out)
	}

	if code, out := ply(t, "sync", repo); code != ExitOK {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}
	for _, dir := range []string{".claude/skills", ".agents/skills"} {
		data, err := os.ReadFile(filepath.Join(repo, dir, "release", "SKILL.md"))
		if err != nil || string(data) != skillFile {
			t.Errorf("%s/release: %v", dir, err)
		}
	}
	if status := git(t, repo, "status", "--porcelain"); status != "" {
		t.Errorf("git status isn't clean:\n%s", status)
	}

	if code, out := ply(t, "sync", repo); code != ExitOK || !strings.Contains(out, "up to date") {
		t.Errorf("second sync: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "sync", repo, "--check"); code != ExitOK {
		t.Errorf("check after sync: exit %d\n%s", code, out)
	}
}

func TestSyncRemovesSkillsNoLongerListed(t *testing.T) {
	repo := gitRepo(t, `{"version":1,"skills":["./skills/release"]}`, map[string]string{"skills/release/SKILL.md": skillFile})
	if code, out := ply(t, "sync", repo); code != ExitOK {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}
	writeFile(t, filepath.Join(repo, "ply.json"), `{"version":1}`)

	if code, out := ply(t, "sync", repo, "--check"); code != ExitFail || !strings.Contains(out, "would remove") {
		t.Fatalf("check: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "sync", repo); code != ExitOK {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".claude", "skills", "release")); err == nil {
		t.Error("link still there")
	}
	exclude, _ := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if strings.Contains(string(exclude), "ply") {
		t.Errorf("exclude still has ply's block:\n%s", exclude)
	}
}

func TestSyncLeavesFilesItDidNotWrite(t *testing.T) {
	repo := gitRepo(t, `{"version":1,"skills":["./skills/release"]}`, map[string]string{
		"skills/release/SKILL.md":         skillFile,
		".claude/skills/release/SKILL.md": "mine",
	})
	code, out := ply(t, "sync", repo)
	if code != ExitFail || !strings.Contains(out, "wasn't written by ply") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	data, _ := os.ReadFile(filepath.Join(repo, ".claude", "skills", "release", "SKILL.md"))
	if string(data) != "mine" {
		t.Error("sync changed a file it didn't write")
	}
	if _, err := os.Lstat(filepath.Join(repo, ".agents")); err == nil {
		t.Error("sync wrote some links despite a problem")
	}
}

func TestSyncFetchesGitSkills(t *testing.T) {
	remote := filepath.Join(t.TempDir(), "remote")
	git(t, filepath.Dir(remote), "init", "-q", "-b", "main", remote)
	writeFile(t, filepath.Join(remote, "skills", "review", "SKILL.md"), "v1")
	git(t, remote, "add", ".")
	git(t, remote, "commit", "-q", "-m", "v1")
	git(t, remote, "tag", "v1")
	url := filepath.ToSlash(remote)
	if !strings.HasPrefix(url, "/") {
		url = "/" + url
	}
	skill := "git:file://" + url + "//skills/review@v1"

	repo := gitRepo(t, `{"version":1,"skills":["`+skill+`"]}`, nil)
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	if code, out := ply(t, "sync", repo, "--check"); code != ExitFail || !strings.Contains(out, "not fetched yet") {
		t.Fatalf("check before any fetch: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "sync", repo); code != ExitOK {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}
	for _, dir := range []string{".claude/skills", ".agents/skills"} {
		data, err := os.ReadFile(filepath.Join(repo, dir, "review", "SKILL.md"))
		if err != nil || string(data) != "v1" {
			t.Errorf("%s/review: %q, %v", dir, data, err)
		}
	}
	if code, out := ply(t, "sync", repo, "--check"); code != ExitOK {
		t.Errorf("check after sync works offline: exit %d\n%s", code, out)
	}
	if status := git(t, repo, "status", "--porcelain"); status != "" {
		t.Errorf("git status isn't clean:\n%s", status)
	}
}

func TestSyncOutsideGit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("GIT_CEILING_DIRECTORIES", dir)
	writeFile(t, filepath.Join(dir, "ply.json"), `{"version":1}`)
	if code, out := ply(t, "sync", dir); code != ExitFail || !strings.Contains(out, "not in a git repository") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestClean(t *testing.T) {
	repo := gitRepo(t, `{"version":1,"skills":["./skills/release"]}`, map[string]string{"skills/release/SKILL.md": skillFile})
	excludePath := filepath.Join(repo, ".git", "info", "exclude")
	writeFile(t, excludePath, "*.log\n")
	if code, out := ply(t, "sync", repo); code != ExitOK {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}

	if code, out := ply(t, "clean", repo, "--dry-run"); code != ExitOK || !strings.Contains(out, "would remove") {
		t.Fatalf("clean --dry-run: exit %d\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".claude", "skills", "release")); err != nil {
		t.Fatal("dry run removed a link")
	}

	if code, out := ply(t, "clean", repo); code != ExitOK {
		t.Fatalf("clean: exit %d\n%s", code, out)
	}
	for _, dir := range []string{".claude/skills", ".agents/skills"} {
		if _, err := os.Lstat(filepath.Join(repo, dir, "release")); err == nil {
			t.Errorf("%s/release still there", dir)
		}
	}
	if data, _ := os.ReadFile(excludePath); string(data) != "*.log\n" {
		t.Errorf("exclude = %q, want only the user's own line", data)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "ply", "state.json")); err == nil {
		t.Error("record still there")
	}
	for _, dir := range []string{".claude", ".agents", ".git/ply"} {
		if _, err := os.Stat(filepath.Join(repo, dir)); err == nil {
			t.Errorf("empty folder %s left behind", dir)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(repo, "skills", "release", "SKILL.md")); string(data) != skillFile {
		t.Error("clean touched the skill's source")
	}
	if code, out := ply(t, "clean", repo); code != ExitOK || !strings.Contains(out, "up to date") {
		t.Errorf("second clean: exit %d\n%s", code, out)
	}
}

func TestSyncSkipsUnreachableGitSkills(t *testing.T) {
	missing := "git:git://127.0.0.1:9/skills.git//x@main"
	repo := gitRepo(t, `{"version":1,"skills":["./skills/release","`+missing+`"]}`, map[string]string{"skills/release/SKILL.md": skillFile})
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	code, out := ply(t, "sync", repo)
	if code != ExitOK || !strings.Contains(out, "skipped") {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(repo, ".claude", "skills", "release", "SKILL.md")); err != nil {
		t.Errorf("local skill not linked: %v", err)
	}
}

func TestSyncLocalSkillsNeedNoCacheFolder(t *testing.T) {
	repo := gitRepo(t, `{"version":1,"skills":["./skills/release"]}`, map[string]string{"skills/release/SKILL.md": skillFile})
	for _, key := range []string{"PLY_CACHE_DIR", "XDG_CACHE_HOME", "HOME", "LocalAppData"} {
		t.Setenv(key, "")
	}
	if code, out := ply(t, "sync", repo); code != ExitOK {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}
}

func TestSyncFailsOnMissingGitRepo(t *testing.T) {
	gone := filepath.ToSlash(filepath.Join(t.TempDir(), "gone"))
	if !strings.HasPrefix(gone, "/") {
		gone = "/" + gone
	}
	repo := gitRepo(t, `{"version":1,"skills":["./skills/release","git:file://`+gone+`//x@main"]}`, map[string]string{"skills/release/SKILL.md": skillFile})
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	if code, out := ply(t, "sync", repo); code != ExitFail || !strings.Contains(out, "can't fetch") {
		t.Fatalf("sync with a missing repo: exit %d\n%s", code, out)
	}
}
