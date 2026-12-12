package source

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in      string
		want    Source
		name    string
		wantErr string
	}{
		{in: "github:acme/skills//release-notes@v1.4.0",
			want: Source{URL: "https://github.com/acme/skills.git", Path: "release-notes", Ref: "v1.4.0"}, name: "release-notes"},
		{in: "github:acme/agent-config",
			want: Source{URL: "https://github.com/acme/agent-config.git"}, name: "agent-config"},
		{in: "github:acme/agent-config//teams/payments@main",
			want: Source{URL: "https://github.com/acme/agent-config.git", Path: "teams/payments", Ref: "main"}, name: "payments"},
		{in: "git:https://gitlab.example.com/acme/cfg.git//teams/x@v3",
			want: Source{URL: "https://gitlab.example.com/acme/cfg.git", Path: "teams/x", Ref: "v3"}, name: "x"},
		{in: "git:git@gitlab.example.com:acme/cfg.git//skills/a",
			want: Source{URL: "git@gitlab.example.com:acme/cfg.git", Path: "skills/a"}, name: "a"},
		{in: "git:git@gitlab.example.com:acme/cfg.git",
			want: Source{URL: "git@gitlab.example.com:acme/cfg.git"}, name: "cfg"},
		{in: "github:acme", wantErr: "expected github:owner/repo"},
		{in: "github:acme/a/b", wantErr: "expected github:owner/repo"},
		{in: "git:", wantErr: "missing repository URL"},
		{in: "git:--upload-pack=touch /tmp/x//a", wantErr: "can't start with -"},
		{in: "github:acme/x//../../etc@v1", wantErr: "can't contain empty, . or .. parts"},
		{in: "github:acme/x//.@v1", wantErr: "can't contain empty, . or .. parts"},
		{in: "github:acme/x//a/./b", wantErr: "can't contain empty, . or .. parts"},
		{in: "./skills/x", wantErr: "not a git source"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := Parse(tt.in)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want || got.Name() != tt.name {
				t.Errorf("Parse = %+v (name %q), want %+v (name %q)", got, got.Name(), tt.want, tt.name)
			}
		})
	}
}

func TestRepoKey(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/acme/skills.git":  "github.com/acme/skills",
		"git@gitlab.example.com:acme/cfg.git": "gitlab.example.com/acme/cfg",
		"file:///tmp/../remote.git":           "tmp/remote",
	} {
		if got := filepath.ToSlash(repoKey(in)); got != want {
			t.Errorf("repoKey(%q) = %q, want %q", in, got, want)
		}
	}
}

type remote struct {
	t   *testing.T
	dir string
}

func newRemote(t *testing.T) *remote {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("git not installed")
		}
		t.Skip("git not installed")
	}
	r := &remote{t: t, dir: filepath.Join(t.TempDir(), "remote")}
	r.git("init", "-q", "-b", "main", r.dir)
	return r
}

func (r *remote) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=ply", "-c", "user.email=ply@example.invalid", "-c", "tag.gpgSign=false", "-c", "commit.gpgSign=false"}, args...)...)
	if args[0] != "init" {
		cmd.Dir = r.dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *remote) commit(skill, body string) string {
	r.t.Helper()
	path := filepath.Join(r.dir, "skills", skill, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", ".")
	r.git("commit", "-q", "-m", body)
	return r.git("rev-parse", "HEAD")
}

func (r *remote) url() string {
	p := filepath.ToSlash(r.dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

func read(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestFetch(t *testing.T) {
	r := newRemote(t)
	first := r.commit("a", "v1")
	r.git("tag", "v1")
	cache := Cache{Dir: filepath.Join(t.TempDir(), "cache"), Online: true}
	offline := Cache{Dir: cache.Dir}
	src := func(ref string) Source { return Source{URL: r.url(), Path: "skills/a", Ref: ref} }

	if _, err := offline.Fetch(src("v1")); !errors.Is(err, ErrNotFetched) {
		t.Fatalf("offline before any fetch: err = %v, want ErrNotFetched", err)
	}
	dir, err := cache.Fetch(src("v1"))
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir); got != "v1" {
		t.Errorf("tag v1 = %q", got)
	}

	r.commit("a", "v2")
	cache = Cache{Dir: cache.Dir, Online: true}
	if dir, err := offline.Fetch(src("v1")); err != nil || read(t, dir) != "v1" {
		t.Errorf("cached tag offline: %v", err)
	}
	if _, err := offline.Fetch(src("main")); err != nil {
		t.Errorf("branch offline uses the last fetch: %v", err)
	}
	dir, err = cache.Fetch(src("main"))
	if err != nil || read(t, dir) != "v2" {
		t.Errorf("branch online: %v", err)
	}
	dir, err = cache.Fetch(src(""))
	if err != nil || read(t, dir) != "v2" {
		t.Errorf("default branch: %v", err)
	}
	dir, err = offline.Fetch(src(first))
	if err != nil || read(t, dir) != "v1" {
		t.Errorf("commit hash: %v", err)
	}

	if _, err := cache.Fetch(Source{URL: r.url(), Path: "skills/missing", Ref: "v1"}); err == nil || !strings.Contains(err.Error(), `no folder "skills/missing"`) {
		t.Errorf("missing folder: err = %v", err)
	}
	if _, err := cache.Fetch(src("nope")); err == nil || !strings.Contains(err.Error(), `no branch, tag or commit "nope"`) {
		t.Errorf("unknown ref: err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache.Dir, "trees", repoKey(r.url()), first+".tmp")); err == nil {
		t.Error("temporary extract folder left behind")
	}
}

func TestFetchRefusesUnsafeTransports(t *testing.T) {
	newRemote(t)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "protocol.ext.allow")
	t.Setenv("GIT_CONFIG_VALUE_0", "always")
	marker := filepath.Join(t.TempDir(), "pwned")
	cache := Cache{Dir: filepath.Join(t.TempDir(), "cache"), Online: true}
	for _, url := range []string{"ext::sh -c touch% " + filepath.ToSlash(marker)} {
		if _, err := cache.Fetch(Source{URL: url}); err == nil {
			t.Errorf("Fetch(%q) succeeded", url)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a source URL ran a command")
	}
}

func TestFetchFallsBackToCache(t *testing.T) {
	r := newRemote(t)
	r.commit("a", "v1")
	cache := Cache{Dir: filepath.Join(t.TempDir(), "cache"), Online: true}
	src := Source{URL: r.url(), Path: "skills/a", Ref: "main"}
	if _, err := cache.Fetch(src); err != nil {
		t.Fatal(err)
	}
	closed := "git://127.0.0.1:9/skills.git"
	r.git("--git-dir", filepath.Join(cache.Dir, "repos", repoKey(r.url())+".git"), "remote", "set-url", "origin", closed)

	cache = Cache{Dir: cache.Dir, Online: true}
	dir, err := cache.Fetch(src)
	if !errors.Is(err, ErrUsingCache) || read(t, dir) != "v1" {
		t.Errorf("cached branch with remote gone: dir %q, err %v", dir, err)
	}
	bareDir := filepath.Join(cache.Dir, "repos", repoKey(r.url())+".git")
	r.git("--git-dir", bareDir, "remote", "set-url", "origin", r.url()+"-renamed")
	cache = Cache{Dir: cache.Dir, Online: true}
	if dir, err := cache.Fetch(src); !errors.Is(err, ErrUsingCache) || read(t, dir) != "v1" {
		t.Errorf("cached branch, refresh fails for another reason: dir %q, err %v", dir, err)
	}
	r.git("--git-dir", bareDir, "remote", "set-url", "origin", closed)
	if _, err := cache.Fetch(Source{URL: r.url(), Path: "skills/a", Ref: "other"}); !errors.Is(err, ErrUnreachable) {
		t.Errorf("uncached branch with remote gone: err = %v, want ErrUnreachable", err)
	}
	if _, err := cache.Fetch(Source{URL: closed, Path: "skills/a"}); !errors.Is(err, ErrUnreachable) {
		t.Errorf("never cloned, can't connect: err = %v, want ErrUnreachable", err)
	}
	if _, err := cache.Fetch(Source{URL: r.url() + "-missing", Path: "skills/a"}); err == nil || errors.Is(err, ErrUnreachable) {
		t.Errorf("repo doesn't exist: err = %v, want an error that isn't ErrUnreachable", err)
	}
}

func TestFetchOncePerRun(t *testing.T) {
	r := newRemote(t)
	r.commit("a", "v1")
	cache := Cache{Dir: filepath.Join(t.TempDir(), "cache"), Online: true}
	if _, err := cache.Fetch(Source{URL: r.url(), Path: "skills/a", Ref: "main"}); err != nil {
		t.Fatal(err)
	}
	r.commit("a", "v2")
	dir, err := cache.Fetch(Source{URL: r.url(), Path: "skills/a", Ref: "main"})
	if err != nil || read(t, dir) != "v1" {
		t.Errorf("second fetch in the same run should reuse the first: %v", err)
	}
}

func TestUntarKeepsLinksInsideOnly(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range []*tar.Header{
		{Name: "skill/shared.md", Typeflag: tar.TypeReg, Mode: 0o644},
		{Name: "skill/ref.md", Typeflag: tar.TypeSymlink, Linkname: "shared.md"},
		{Name: "skill/up.md", Typeflag: tar.TypeSymlink, Linkname: "../../outside"},
		{Name: "skill/abs.md", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
		{Name: "skill/drive.md", Typeflag: tar.TypeSymlink, Linkname: "C:/Windows"},
		{Name: "skill/back.md", Typeflag: tar.TypeSymlink, Linkname: `\Windows`},
		{Name: "skill/p/q", Typeflag: tar.TypeSymlink, Linkname: ".."},
		{Name: "skill/p/q/s.md", Typeflag: tar.TypeSymlink, Linkname: "../../outside"},
		{Name: "skill/ref.md", Typeflag: tar.TypeReg, Mode: 0o644},
	} {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	tw.Close()
	dir := t.TempDir()
	if err := untar(&buf, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "skill", "ref.md")); err != nil {
		if os.Getenv("CI") != "" || !errors.Is(err, os.ErrNotExist) {
			t.Errorf("link inside the tree: %v", err)
		}
	}
	for _, name := range []string{"up.md", "abs.md", "drive.md", "back.md", "s.md"} {
		if _, err := os.Lstat(filepath.Join(dir, "skill", name)); err == nil {
			t.Errorf("%s: link escaping the tree was written", name)
		}
	}
}

func TestFetchErrorMessage(t *testing.T) {
	src := Source{URL: "https://github.com/acme/skills.git"}
	for _, tt := range []struct {
		gitErr, want string
		network      bool
	}{
		{"git fetch: fatal: unable to access 'https://github.com/acme/skills.git/': Could not resolve host: github.com",
			"can't reach github.com/acme/skills: Could not resolve host: github.com", true},
		{"git clone: remote: Repository not found.\nfatal: repository 'https://github.com/acme/skills.git/' not found",
			"can't fetch github.com/acme/skills: repository 'https://github.com/acme/skills.git/' not found", false},
		{"git fetch: fatal: couldn't find remote ref main",
			"can't fetch github.com/acme/skills: couldn't find remote ref main", false},
		{"git clone: fatal: unable to connect to 127.0.0.1:\n127.0.0.1[0: 127.0.0.1]: errno=Connection refused",
			"can't reach github.com/acme/skills: unable to connect to 127.0.0.1: 127.0.0.1[0: 127.0.0.1]: errno=Connection refused", true},
		{"git clone: fatal: '/tmp/gone' does not appear to be a git repository\nfatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.",
			"can't fetch github.com/acme/skills: '/tmp/gone' does not appear to be a git repository", false},
	} {
		err := fetchError(src, errors.New(tt.gitErr))
		if err.Error() != tt.want || errors.Is(err, ErrUnreachable) != tt.network {
			t.Errorf("fetchError(%q) = %q (unreachable %v), want %q (%v)", tt.gitErr, err, errors.Is(err, ErrUnreachable), tt.want, tt.network)
		}
	}
}
