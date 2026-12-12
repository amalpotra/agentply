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
