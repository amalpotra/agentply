// Package workspace plans and applies what ply writes into a repo: skill links, git exclude entries and its own record.
package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/source"
)

// SkillDirs are the folders each shared skill is linked into; see docs/decisions/0001.
var SkillDirs = []string{".claude/skills", ".agents/skills"}

const (
	blockStart = "# >>> ply: managed entries, do not edit"
	blockEnd   = "# <<< ply"
)

// Repo is a checkout ply writes into.
type Repo struct {
	Root     string
	TopLevel string
	Exclude  string
	State    string
	// Approved records the repo's MCP servers and plugins the user approved, shared by all worktrees; see docs/decisions/0006.
	Approved string
}

// State is ply's record of what it wrote in one worktree.
type State struct {
	Links []string `json:"links"`
}

// Op is the kind of change an Action makes.
type Op string

const (
	Link    Op = "link"
	Unlink  Op = "unlink"
	Exclude Op = "exclude"
	Record  Op = "record"
)

// Changes is what a sync or clean would do: the actions in order, and the links ply owns afterwards.
type Changes struct {
	Actions []Action `json:"actions"`
	Links   []string `json:"-"`
}

// Action is one change to the repo.
type Action struct {
	Op     Op     `json:"op"`
	Path   string `json:"path"`
	Target string `json:"target,omitempty"`
}

func (a Action) String() string {
	switch a.Op {
	case Link:
		return fmt.Sprintf("link %s -> %s", a.Path, a.Target)
	case Unlink:
		return "remove " + a.Path
	case Exclude:
		return "update git exclude " + a.Path
	default:
		return "update record " + a.Path
	}
}

// Locate finds the git paths for the checkout that contains root.
func Locate(root string) (Repo, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Repo{}, err
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	out, err := exec.Command("git", "-C", root, "rev-parse", "--show-toplevel", "--git-path", "info/exclude", "--git-path", "ply/state.json", "--git-common-dir").Output()
	if err != nil {
		return Repo{}, fmt.Errorf("%s is not in a git repository", root)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 4 {
		return Repo{}, fmt.Errorf("unexpected output from git rev-parse: %q", out)
	}
	abs := func(p string) string {
		p = filepath.FromSlash(strings.TrimSpace(p))
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(root, p)
	}
	top := abs(lines[0])
	if real, err := filepath.EvalSymlinks(top); err == nil {
		top = real
	}
	return Repo{Root: root, TopLevel: top, Exclude: abs(lines[1]), State: abs(lines[2]), Approved: filepath.Join(abs(lines[3]), "ply", "approved.json")}, nil
}

// Plan works out the actions that bring the repo in line with skills, using fetch for skills from git. A git skill that can't be reached is skipped with a warning, and one that can't be refreshed uses its cached copy.
func Plan(r Repo, skills []manifest.Item, fetch func(source.Source) (string, error)) (Changes, []manifest.Problem, []string) {
	var problems []manifest.Problem
	var warnings []string
	want := map[string]string{}
	owner := map[string]string{}

	for _, it := range skills {
		listedIn := it.From[0].Path
		src, name, err := skillDir(it.Name, listedIn, fetch)
		switch {
		case errors.Is(err, source.ErrUsingCache):
			warnings = append(warnings, fmt.Sprintf("%s: skill %q: %v", listedIn, it.Name, err))
		case errors.Is(err, source.ErrUnreachable):
			warnings = append(warnings, fmt.Sprintf("%s: skill %q skipped: %v", listedIn, it.Name, err))
			continue
		case err != nil:
			problems = append(problems, manifest.Problem{Path: listedIn, Message: fmt.Sprintf("skill %q: %v", it.Name, err)})
			continue
		}
		if prev, ok := owner[name]; ok {
			problems = append(problems, manifest.Problem{Path: listedIn, Message: fmt.Sprintf("skill %q: name %q is already used by %q", it.Name, name, prev)})
			continue
		}
		owner[name] = it.Name
		for _, dir := range SkillDirs {
			path := filepath.Join(r.Root, filepath.FromSlash(dir), name)
			if path != src {
				want[path] = src
			}
		}
	}

	state, err := readState(r.State)
	if err != nil {
		problems = append(problems, manifest.Problem{Path: r.State, Message: err.Error()})
		return Changes{}, problems, warnings
	}
	recorded := map[string]bool{}
	for _, rel := range state.Links {
		recorded[filepath.Join(r.Root, filepath.FromSlash(rel))] = true
	}

	var actions []Action
	for _, path := range slices.Sorted(maps.Keys(recorded)) {
		if _, ok := want[path]; !ok && isSymlink(path) {
			actions = append(actions, Action{Op: Unlink, Path: path})
		}
	}
	for _, path := range slices.Sorted(maps.Keys(want)) {
		target := want[path]
		current, err := os.Readlink(path)
		switch {
		case err == nil && current == target:
		case errors.Is(err, fs.ErrNotExist):
			actions = append(actions, Action{Op: Link, Path: path, Target: target})
		case recorded[path] && isSymlink(path):
			actions = append(actions, Action{Op: Unlink, Path: path}, Action{Op: Link, Path: path, Target: target})
		default:
			problems = append(problems, manifest.Problem{Path: path, Message: "already exists and wasn't written by ply; move it or remove the skill"})
			delete(want, path)
		}
	}

	links := slices.Sorted(maps.Keys(want))
	block, err := excludeBlock(r, links)
	if err != nil {
		problems = append(problems, manifest.Problem{Path: r.Root, Message: err.Error()})
		return Changes{}, problems, warnings
	}
	if current, _ := os.ReadFile(r.Exclude); !bytes.Equal(withBlock(current, block), current) {
		actions = append(actions, Action{Op: Exclude, Path: r.Exclude})
	}
	if !slices.Equal(state.Links, relLinks(r, links)) {
		actions = append(actions, Action{Op: Record, Path: r.State})
	}
	return Changes{Actions: actions, Links: links}, problems, warnings
}

// skillDir returns the folder a skill links to and the name it's linked under.
func skillDir(skill, listedIn string, fetch func(source.Source) (string, error)) (string, string, error) {
	if source.IsRemote(skill) {
		src, err := source.Parse(skill)
		if err != nil {
			return "", "", err
		}
		name := src.Name()
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:`) {
			return "", "", fmt.Errorf("can't use %q as a skill folder name", name)
		}
		dir, err := fetch(src)
		return dir, name, err
	}
	dir, err := filepath.Abs(filepath.Join(filepath.Dir(listedIn), filepath.FromSlash(skill)))
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = errors.New("folder not found")
	}
	return dir, filepath.Base(dir), err
}

// CleanPlan works out the actions that remove everything ply wrote: recorded links, session MCP files, its exclude block and its record.
func CleanPlan(r Repo) (Changes, error) {
	state, err := readState(r.State)
	if err != nil {
		return Changes{}, err
	}
	var actions []Action
	for _, rel := range state.Links {
		if path := filepath.Join(r.Root, filepath.FromSlash(rel)); isSymlink(path) {
			actions = append(actions, Action{Op: Unlink, Path: path})
		}
	}
	sessionFiles, _ := filepath.Glob(filepath.Join(filepath.Dir(r.State), "mcp-*.json"))
	for _, path := range sessionFiles {
		actions = append(actions, Action{Op: Unlink, Path: path})
	}
	if _, err := os.Stat(r.Approved); err == nil {
		actions = append(actions, Action{Op: Unlink, Path: r.Approved})
	}
	if current, _ := os.ReadFile(r.Exclude); !bytes.Equal(withBlock(current, nil), current) {
		actions = append(actions, Action{Op: Exclude, Path: r.Exclude})
	}
	if _, err := os.Stat(r.State); err == nil {
		actions = append(actions, Action{Op: Record, Path: r.State})
	}
	return Changes{Actions: actions}, nil
}

// Apply carries out the changes in order.
func Apply(r Repo, c Changes) error {
	for _, a := range c.Actions {
		var err error
		switch a.Op {
		case Unlink:
			if err = os.Remove(a.Path); err == nil {
				removeEmptyParents(r, a.Path)
			}
		case Link:
			if err = os.MkdirAll(filepath.Dir(a.Path), 0o755); err == nil {
				err = os.Symlink(a.Target, a.Path)
			}
			if err != nil && isPrivilegeError(err) {
				err = fmt.Errorf("%w (on Windows, turn on developer mode to let ply create links)", err)
			}
		case Exclude:
			err = writeExclude(r, c.Links)
		case Record:
			err = writeState(r, c.Links)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", a, err)
		}
	}
	return nil
}

func excludeBlock(r Repo, links []string) ([]byte, error) {
	if len(links) == 0 {
		return nil, nil
	}
	var b bytes.Buffer
	b.WriteString(blockStart + "\n")
	for _, path := range links {
		rel, err := filepath.Rel(r.TopLevel, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil, fmt.Errorf("%s is outside the git checkout %s", path, r.TopLevel)
		}
		b.WriteString("/" + filepath.ToSlash(rel) + "\n")
	}
	b.WriteString(blockEnd + "\n")
	return b.Bytes(), nil
}

// withBlock returns content with ply's block replaced by block, or removed when block is nil.
func withBlock(content, block []byte) []byte {
	start := bytes.Index(content, []byte(blockStart))
	end := bytes.Index(content, []byte(blockEnd+"\n"))
	if start >= 0 && end > start {
		content = append(append([]byte{}, content[:start]...), content[end+len(blockEnd)+1:]...)
	}
	if block == nil {
		return content
	}
	if len(content) > 0 && !bytes.HasSuffix(content, []byte("\n")) {
		content = append(content, '\n')
	}
	return append(append([]byte{}, content...), block...)
}

// The exclude file is shared by all worktrees, so the block holds the last synced worktree's links; key it per worktree if people sync different skill sets side by side.
func writeExclude(r Repo, links []string) error {
	block, err := excludeBlock(r, links)
	if err != nil {
		return err
	}
	current, err := os.ReadFile(r.Exclude)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(r.Exclude), 0o755); err != nil {
		return err
	}
	return os.WriteFile(r.Exclude, withBlock(current, block), 0o644)
}

func readState(path string) (State, error) {
	var s State
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("can't read ply's record: %w", err)
	}
	return s, nil
}

func writeState(r Repo, links []string) error {
	if len(links) == 0 {
		err := os.Remove(r.State)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil {
			removeEmptyParents(r, r.State)
		}
		return err
	}
	data, err := json.MarshalIndent(State{Links: relLinks(r, links)}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(r.State), 0o755); err != nil {
		return err
	}
	return os.WriteFile(r.State, append(data, '\n'), 0o644)
}

func relLinks(r Repo, links []string) []string {
	rels := make([]string, 0, len(links))
	for _, path := range links {
		rel, err := filepath.Rel(r.Root, path)
		if err != nil {
			rel = path
		}
		rels = append(rels, filepath.ToSlash(rel))
	}
	slices.Sort(rels)
	return rels
}

// removeEmptyParents removes the folders above path that are now empty, stopping at the repo root.
func removeEmptyParents(r Repo, path string) {
	for dir := filepath.Dir(path); dir != r.Root && strings.HasPrefix(dir, r.Root+string(filepath.Separator)); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			return
		}
	}
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

func isPrivilegeError(err error) bool {
	return errors.Is(err, fs.ErrPermission) || strings.Contains(err.Error(), "privilege")
}
