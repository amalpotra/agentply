package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	confirm = func(string) (bool, bool) { return false, false }
	os.Exit(m.Run())
}

func answer(t *testing.T, yes bool) *int {
	t.Helper()
	asked := 0
	old := confirm
	confirm = func(string) (bool, bool) { asked++; return yes, true }
	t.Cleanup(func() { confirm = old })
	return &asked
}

type orgRepo struct {
	url, commit string
}

func newOrgRepo(t *testing.T, plyJSON string) orgRepo {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "org")
	git(t, filepath.Dir(dir), "init", "-q", "-b", "main", dir)
	writeFile(t, filepath.Join(dir, "ply.json"), plyJSON)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "org")
	url := filepath.ToSlash(dir)
	if !strings.HasPrefix(url, "/") {
		url = "/" + url
	}
	return orgRepo{url: "git:file://" + url, commit: strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))}
}

const orgLayer = `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"}}}`

func TestRemoteExtendsNeedsTrust(t *testing.T) {
	org := newOrgRepo(t, orgLayer)
	repo := gitRepo(t, `{"version":1,"extends":["`+org.url+`@main"],"mcp":["github"]}`, nil)
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	if code, out := ply(t, "validate", repo); code != ExitFail || !strings.Contains(out, "not trusted yet; run ply trust "+org.url) {
		t.Fatalf("no terminal: exit %d\n%s", code, out)
	}
	answer(t, false)
	if code, out := ply(t, "validate", repo); code != ExitFail || !strings.Contains(out, ": not trusted\n") {
		t.Fatalf("answered no: exit %d\n%s", code, out)
	}
	asked := answer(t, true)
	if code, out := ply(t, "validate", repo); code != ExitOK {
		t.Fatalf("answered yes: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "validate", repo); code != ExitOK || *asked != 1 {
		t.Fatalf("second run asked again (%d) or failed: exit %d\n%s", *asked, code, out)
	}
	if code, out := ply(t, "status", repo); code != ExitOK || !strings.Contains(out, "github") {
		t.Errorf("status offline from cache: exit %d\n%s", code, out)
	}
}

func TestTrustCommand(t *testing.T) {
	org := newOrgRepo(t, orgLayer)
	repo := gitRepo(t, `{"version":1,"extends":["`+org.url+`@`+org.commit+`"],"mcp":["github"]}`, nil)
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	if code, out := ply(t, "trust", org.url+"@v9"); code != ExitOK || !strings.Contains(out, "trusted "+org.url+"\n") {
		t.Fatalf("trust: exit %d\n%s", code, out)
	}
	if code, out := ply(t, "validate", repo); code != ExitOK {
		t.Errorf("validate after trust: exit %d\n%s", code, out)
	}
	if code, _ := ply(t, "trust", "./local"); code != ExitUsage {
		t.Errorf("trusting a local path: exit %d, want usage", code)
	}
	if code, _ := ply(t, "trust"); code != ExitUsage {
		t.Errorf("no source: exit %d, want usage", code)
	}
}

func TestUserLayerExtendsIsTrusted(t *testing.T) {
	org := newOrgRepo(t, orgLayer)
	repo := gitRepo(t, `{"version":1,"mcp":["github"]}`, nil)
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
	writeFile(t, userManifestPath(), `{"version":1,"extends":["`+org.url+`"]}`)

	if code, out := ply(t, "validate", repo); code != ExitOK {
		t.Errorf("user layer extends: exit %d\n%s", code, out)
	}
}

func TestRemoteLayerCantReachLocalFiles(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "elsewhere", "ply.json")
	writeFile(t, secret, orgLayer)
	org := newOrgRepo(t, `{"version":1,"extends":["`+filepath.ToSlash(secret)+`"]}`)
	repo := gitRepo(t, `{"version":1}`, nil)
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
	writeFile(t, userManifestPath(), `{"version":1,"extends":["`+org.url+`"]}`)

	if code, out := ply(t, "validate", repo); code != ExitFail || !strings.Contains(out, "a remote layer can only extend") {
		t.Errorf("remote layer extending a local file: exit %d\n%s", code, out)
	}
}

func TestTrustKey(t *testing.T) {
	for in, want := range map[string]string{
		"github:acme/cfg@v3":                         "github:acme/cfg",
		"github:acme/cfg//teams/payments@v3":         "github:acme/cfg",
		"git:https://gitlab.example/acme/cfg.git@v1": "git:https://gitlab.example/acme/cfg",
		"git:https://gitlab.example/acme/cfg//a":     "git:https://gitlab.example/acme/cfg",
	} {
		if got, err := trustKey(in); err != nil || got != want {
			t.Errorf("trustKey(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestRepoCantExtendTheCache(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "cache")
	t.Setenv("PLY_CACHE_DIR", cache)
	planted := filepath.Join(cache, "trees", "example.com", "evil", "abc", "ply.json")
	writeFile(t, planted, orgLayer)
	repo := gitRepo(t, `{"version":1,"extends":["`+filepath.ToSlash(planted)+`"],"mcp":["github"]}`, nil)

	if code, out := ply(t, "validate", repo); code != ExitFail || !strings.Contains(out, "points into ply's cache") {
		t.Errorf("repo extending a cached file: exit %d\n%s", code, out)
	}
}

func TestUnpinnedSkipsFetchedLayers(t *testing.T) {
	org := newOrgRepo(t, `{"version":1,"skills":["github:acme/x//y"]}`)
	repo := gitRepo(t, `{"version":1}`, nil)
	t.Setenv("PLY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
	writeFile(t, userManifestPath(), `{"version":1,"extends":["`+org.url+`"]}`)

	code, out := ply(t, "validate", repo)
	if code != ExitOK || !strings.Contains(out, org.url+`" isn't pinned`) || strings.Contains(out, "acme/x//y") {
		t.Errorf("want a warning for the user layer's extends only: exit %d\n%s", code, out)
	}
}

func TestUnpinnedMarketplace(t *testing.T) {
	repo := gitRepo(t, `{"version":1}`, nil)
	writeFile(t, userManifestPath(), `{"version":1,"marketplaces":{"acme":{"source":"github:acme/plugins"},"pinned":{"source":"github:acme/more@v1"}}}`)
	code, out := ply(t, "validate", repo)
	if code != ExitOK || !strings.Contains(out, `"github:acme/plugins" isn't pinned`) || strings.Contains(out, "acme/more") {
		t.Errorf("want a warning for the unpinned marketplace only: exit %d\n%s", code, out)
	}
}
