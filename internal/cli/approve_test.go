package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func approvalRepo(t *testing.T) string {
	t.Helper()
	repo := gitRepo(t, `{"version":1,"mcp":["github","sentry"]}`, nil)
	writeFile(t, userManifestPath(), `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"},"sentry":{"url":"https://sentry.example/mcp"}},"mcp":["sentry"]}`)
	t.Chdir(repo)
	return repo
}

func TestRunAsksOnceForRepoServers(t *testing.T) {
	approvalRepo(t)
	launched := fakeLaunch(t, ExitOK)

	if code, out := ply(t, "run", "codex"); code != ExitOK || !strings.Contains(out, "starting without github") {
		t.Fatalf("no terminal: exit %d\n%s", code, out)
	}
	if got := strings.Join(launched.args, " "); strings.Contains(got, "github") || !strings.Contains(got, "sentry") {
		t.Errorf("unapproved run launched %q, want sentry only", got)
	}

	answer(t, false)
	ply(t, "run", "codex")
	if got := strings.Join(launched.args, " "); strings.Contains(got, "github") {
		t.Errorf("answered no, launched %q", got)
	}

	asked := answer(t, true)
	ply(t, "run", "codex")
	ply(t, "run", "codex")
	if got := strings.Join(launched.args, " "); !strings.Contains(got, "mcp_servers.github.url") || *asked != 1 {
		t.Errorf("answered yes: launched %q, asked %d times, want github and one question", got, *asked)
	}
}

func TestApproveCommand(t *testing.T) {
	repo := approvalRepo(t)

	if code, out := ply(t, "approve"); code != ExitFail || !strings.Contains(out, "use --yes") {
		t.Fatalf("no terminal: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "status"); code != ExitOK || !strings.Contains(out, "github  repo  not approved") || strings.Contains(out, "sentry  repo, user  not approved") {
		t.Errorf("status before approving: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "approve", "--yes"); code != ExitOK || !strings.Contains(out, "MCP servers: github\n") {
		t.Fatalf("approve --yes: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "approve"); code != ExitOK || !strings.Contains(out, "nothing to approve") {
		t.Errorf("second approve: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "status"); strings.Contains(out, "not approved") {
		t.Errorf("status after approving: exit %d\n%s", code, out)
	}
	approved := filepath.Join(gitDir(t, repo), "ply", "approved.json")
	if _, err := os.Stat(approved); err != nil {
		t.Fatal(err)
	}
	if code, out := ply(t, "clean"); code != ExitOK {
		t.Fatalf("clean: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(approved); err == nil {
		t.Error("clean left the approval record")
	}
}

func TestApprovalSharedByWorktrees(t *testing.T) {
	repo := approvalRepo(t)
	other := filepath.Join(t.TempDir(), "wt")
	git(t, repo, "worktree", "add", "-q", other)

	if code, out := ply(t, "approve", "--yes"); code != ExitOK {
		t.Fatalf("approve: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "approve", other); code != ExitOK || !strings.Contains(out, "nothing to approve") {
		t.Errorf("other worktree: exit %d\n%s", code, out)
	}
}

func TestLocalExtendsFromRepoNeedsApproval(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "shared", "ply.json")
	writeFile(t, shared, `{"version":1,"mcp":["github"]}`)
	repo := gitRepo(t, `{"version":1,"extends":["`+filepath.ToSlash(shared)+`"]}`, nil)
	writeFile(t, userManifestPath(), `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"}}}`)
	t.Chdir(repo)

	if code, out := ply(t, "status"); code != ExitOK || !strings.Contains(out, "not approved") {
		t.Errorf("server from a layer the repo extends: exit %d\n%s", code, out)
	}
	writeFile(t, userManifestPath(), `{"version":1,"extends":["`+filepath.ToSlash(shared)+`"],"catalogue":{"github":{"url":"https://gh.example/mcp"}}}`)
	if code, out := ply(t, "status"); code != ExitOK || strings.Contains(out, "not approved") {
		t.Errorf("same layer extended by the user layer too: exit %d\n%s", code, out)
	}
}

func TestRunPassesApprovedPlugins(t *testing.T) {
	mkDir := filepath.Join(t.TempDir(), "market")
	git(t, filepath.Dir(mkDir), "init", "-q", "-b", "main", mkDir)
	writeFile(t, filepath.Join(mkDir, ".claude-plugin", "marketplace.json"), `{"plugins":[{"name":"lint","source":"./lint"}]}`)
	writeFile(t, filepath.Join(mkDir, "lint", ".claude-plugin", "plugin.json"), `{"name":"lint"}`)
	git(t, mkDir, "add", ".")
	git(t, mkDir, "commit", "-q", "-m", "market")
	url := filepath.ToSlash(mkDir)
	if !strings.HasPrefix(url, "/") {
		url = "/" + url
	}

	repo := gitRepo(t, `{"version":1,"plugins":["lint@acme"]}`, nil)
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
	writeFile(t, userManifestPath(), `{"version":1,"marketplaces":{"acme":{"source":"git:file://`+url+`@main"}}}`)
	t.Chdir(repo)
	launched := fakeLaunch(t, ExitOK)

	if code, out := ply(t, "sync"); code != ExitOK || !strings.Contains(out, "plugins ready for ply run: lint@acme") {
		t.Fatalf("sync: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "run", "claude"); code != ExitOK || !strings.Contains(out, "starting without lint@acme") {
		t.Fatalf("unapproved: exit %d\n%s", code, out)
	}
	if got := strings.Join(launched.args, " "); strings.Contains(got, "--plugin-dir") {
		t.Errorf("unapproved plugin passed: %q", got)
	}

	ply(t, "approve", "--yes")
	if code, out := ply(t, "run", "claude", "--resume"); code != ExitOK {
		t.Fatalf("approved: exit %d\n%s", code, out)
	}
	if len(launched.args) != 2 || !strings.HasPrefix(launched.args[0], "--plugin-dir=") || !strings.HasSuffix(filepath.ToSlash(launched.args[0]), "/lint") || launched.args[1] != "--resume" {
		t.Errorf("claude args = %q, want --plugin-dir=<cache>/lint then --resume", launched.args)
	}

	if code, out := ply(t, "run", "codex"); code != ExitOK || !strings.Contains(out, "codex can't take plugins") || len(launched.args) != 0 {
		t.Errorf("codex: exit %d, args %q\n%s", code, launched.args, out)
	}
}
