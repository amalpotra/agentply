// Package source parses git sources and fetches them into ply's cache; see docs/decisions/0005.
package source

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrNotFetched means the source isn't in the cache and the network wasn't allowed.
var ErrNotFetched = errors.New("not fetched yet; run ply sync")

// Source is a folder in a git repo at a ref.
type Source struct {
	URL  string
	Path string
	Ref  string
}

// Name is the folder name a skill from this source gets: the last part of its path, or the repo name.
func (s Source) Name() string {
	if s.Path != "" {
		return path.Base(s.Path)
	}
	return strings.TrimSuffix(path.Base(strings.ReplaceAll(s.URL, ":", "/")), ".git")
}

// IsRemote reports whether s is written as a git source rather than a local path.
func IsRemote(s string) bool {
	return strings.HasPrefix(s, "github:") || strings.HasPrefix(s, "git:")
}

// Parse reads github:owner/repo//path@ref or git:<url>//path@ref.
func Parse(s string) (Source, error) {
	var src Source
	rest, github := strings.CutPrefix(s, "github:")
	if !github {
		var ok bool
		if rest, ok = strings.CutPrefix(s, "git:"); !ok {
			return src, fmt.Errorf("%q is not a git source", s)
		}
	}
	if at := strings.LastIndex(rest, "@"); at > strings.LastIndex(rest, "/") {
		rest, src.Ref = rest[:at], rest[at+1:]
	}
	start := 0
	if i := strings.Index(rest, "://"); i >= 0 {
		start = i + 3
	}
	if i := strings.Index(rest[start:], "//"); i >= 0 {
		rest, src.Path = rest[:start+i], strings.Trim(rest[start+i+2:], "/")
	}
	if github {
		owner, repo, ok := strings.Cut(rest, "/")
		if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
			return src, fmt.Errorf("%q: expected github:owner/repo", s)
		}
		rest = "https://github.com/" + owner + "/" + repo + ".git"
	}
	if rest == "" {
		return src, fmt.Errorf("%q: missing repository URL", s)
	}
	if strings.HasPrefix(rest, "-") {
		return src, fmt.Errorf("%q: a repository URL can't start with -", s)
	}
	for _, part := range strings.Split(src.Path, "/") {
		if part == "." || part == ".." || (part == "" && src.Path != "") {
			return src, fmt.Errorf("%q: path can't contain empty, . or .. parts", s)
		}
	}
	src.URL = rest
	return src, nil
}

// ErrUnreachable wraps a failed clone, when nothing for the source is cached yet.
var ErrUnreachable = errors.New("can't reach the repository")

// ErrUsingCache wraps a failed refresh when Fetch fell back to the copy already in the cache.
var ErrUsingCache = errors.New("using the cached copy")

// Cache fetches sources into a folder on disk.
type Cache struct {
	// Dir is the cache folder; when empty, Fetch fills it in from DefaultDir.
	Dir string
	// Online allows network access; without it only what's already cached is used.
	Online  bool
	fetched map[string]bool
}

// DefaultDir is $PLY_CACHE_DIR, or ply under the user cache folder.
func DefaultDir() (string, error) {
	if dir := os.Getenv("PLY_CACHE_DIR"); dir != "" {
		return dir, nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ply"), nil
}

var hexCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Fetch returns the local folder holding src at its ref, fetching it if the cache allows. When a refresh fails but the cache can still serve the ref, it returns that folder together with an error wrapping ErrUsingCache.
func (c *Cache) Fetch(src Source) (string, error) {
	if c.Dir == "" {
		dir, err := DefaultDir()
		if err != nil {
			return "", err
		}
		c.Dir = dir
	}
	key := repoKey(src.URL)
	bare := filepath.Join(c.Dir, "repos", key+".git")
	if _, err := os.Stat(bare); err != nil {
		if !c.Online {
			return "", ErrNotFetched
		}
		if err := os.MkdirAll(filepath.Dir(bare), 0o755); err != nil {
			return "", err
		}
		if _, err := git("", "clone", "--bare", "--filter=blob:none", "--quiet", "--", src.URL, bare); err != nil {
			return "", fmt.Errorf("%w: %v", ErrUnreachable, err)
		}
		c.markFetched(bare)
	}

	var fetchErr error
	commit, fixed := c.resolve(bare, src.Ref)
	if !fixed && c.Online && !c.fetched[bare] {
		if _, fetchErr = git(bare, "fetch", "--quiet", "--force", "--tags", "origin", "+refs/heads/*:refs/heads/*"); fetchErr == nil {
			c.markFetched(bare)
		}
		commit, _ = c.resolve(bare, src.Ref)
	}
	if commit == "" {
		switch {
		case fetchErr != nil:
			return "", fmt.Errorf("%w: %v", ErrUnreachable, fetchErr)
		case !c.Online:
			return "", ErrNotFetched
		default:
			return "", fmt.Errorf("%s has no branch, tag or commit %q", src.URL, src.Ref)
		}
	}

	tree := filepath.Join(c.Dir, "trees", key, commit)
	if _, err := os.Stat(tree); err != nil {
		if !c.Online {
			return "", ErrNotFetched
		}
		if err := extract(bare, commit, tree); err != nil {
			if fetchErr != nil {
				return "", fmt.Errorf("%w: %v", ErrUnreachable, err)
			}
			return "", err
		}
	}
	dir := filepath.Join(tree, filepath.FromSlash(src.Path))
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s has no folder %q at %s", src.URL, src.Path, short(commit))
	}
	if fetchErr != nil {
		return dir, fmt.Errorf("%w: %v", ErrUsingCache, fetchErr)
	}
	return dir, nil
}

func (c *Cache) markFetched(bare string) {
	if c.fetched == nil {
		c.fetched = map[string]bool{}
	}
	c.fetched[bare] = true
}

// resolve finds the commit for ref in the bare clone; fixed is true for a cached commit or tag, which never needs fetching again.
func (c *Cache) resolve(bare, ref string) (commit string, fixed bool) {
	if hexCommit.MatchString(ref) {
		if _, err := git(bare, "cat-file", "-e", ref+"^{commit}"); err == nil {
			return ref, true
		}
		return "", false
	}
	if ref != "" {
		if out, err := git(bare, "rev-parse", "--verify", "--quiet", "refs/tags/"+ref+"^{commit}"); err == nil {
			return out, true
		}
	}
	name := "HEAD"
	if ref != "" {
		name = "refs/heads/" + ref
	}
	if out, err := git(bare, "rev-parse", "--verify", "--quiet", name+"^{commit}"); err == nil {
		return out, false
	}
	return "", false
}

// extract unpacks the whole commit into tree, even when one folder is needed; archiving only the folders in use would help with large repos.
func extract(bare, commit, tree string) error {
	if err := os.MkdirAll(filepath.Dir(tree), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(tree), "extract-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cmd := gitCmd(bare, "archive", "--format=tar", commit)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	untarErr := untar(out, tmp)
	io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("git archive: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	if untarErr != nil {
		return untarErr
	}
	if err := os.Rename(tmp, tree); err != nil {
		if _, statErr := os.Stat(tree); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

// untar writes folders, regular files, and links that stay inside dir; anything that would escape dir, or sits under a link, is skipped.
func untar(r io.Reader, dir string) error {
	tr := tar.NewReader(r)
	links := map[string]bool{}
	underLink := func(name string) bool {
		for p := filepath.Dir(name); p != "."; p = filepath.Dir(p) {
			if links[p] {
				return true
			}
		}
		return false
	}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.FromSlash(path.Clean(h.Name))
		if !filepath.IsLocal(name) || underLink(name) || links[name] {
			continue
		}
		target := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			err = writeFile(target, tr, fileMode(h.Mode))
		case tar.TypeSymlink:
			link := filepath.FromSlash(h.Linkname)
			rooted := strings.HasPrefix(h.Linkname, "/") || strings.ContainsAny(h.Linkname, `\:`)
			if !rooted && filepath.IsLocal(filepath.Join(filepath.Dir(name), link)) {
				if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil && os.Symlink(link, target) == nil {
					links[name] = true
				}
			}
		}
		if err != nil {
			return err
		}
	}
}

func fileMode(mode int64) os.FileMode {
	if mode&0o111 != 0 {
		return 0o755
	}
	return 0o644
}

func writeFile(path string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// repoKey turns a URL into a stable relative folder, such as github.com/acme/skills.
func repoKey(url string) string {
	key := url
	if i := strings.Index(key, "://"); i >= 0 {
		key = key[i+3:]
	}
	if at := strings.Index(key, "@"); at >= 0 && at < strings.IndexAny(key+"/", ":/") {
		key = key[at+1:]
	}
	key = strings.TrimSuffix(strings.ReplaceAll(key, ":", "/"), ".git")
	var parts []string
	for _, p := range strings.Split(key, "/") {
		if p != "" && p != "." && p != ".." {
			parts = append(parts, p)
		}
	}
	return filepath.Join(parts...)
}

// gitCmd builds a git command that never prompts and only uses safe transports.
func gitCmd(dir string, args ...string) *exec.Cmd {
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	cmd := exec.Command("git", append([]string{"-c", "core.longpaths=true"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=file:git:http:https:ssh")
	return cmd
}

func git(dir string, args ...string) (string, error) {
	cmd := gitCmd(dir, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", args[0], msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}
