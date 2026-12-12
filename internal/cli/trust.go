package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/amalpotra/agentply/internal/source"
)

// confirm asks a yes/no question on the terminal; asked is false when there's no terminal to ask on.
var confirm = func(question string) (yes, asked bool) {
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false, false
	}
	fmt.Fprint(os.Stderr, question+" [y/N] ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", true
}

type trustFile struct {
	Version int      `json:"version"`
	Sources []string `json:"sources"`
}

func trustPath() string {
	if p := userManifestPath(); p != "" {
		return filepath.Join(filepath.Dir(p), "trust.json")
	}
	return ""
}

// trustKey names the repo a source comes from, so trust covers every folder and version in it.
func trustKey(ref string) (string, error) {
	if !source.IsRemote(ref) {
		return "", fmt.Errorf("%q is not a github: or git: source", ref)
	}
	src, err := source.Parse(ref)
	if err != nil {
		return "", err
	}
	url := strings.TrimSuffix(src.URL, ".git")
	if repo, ok := strings.CutPrefix(url, "https://github.com/"); ok && strings.HasPrefix(ref, "github:") {
		return "github:" + repo, nil
	}
	return "git:" + url, nil
}

func readTrust() (trustFile, error) {
	t := trustFile{Version: 1}
	path := trustPath()
	if path == "" {
		return t, errors.New("can't find your config folder")
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(data, &t); err != nil {
		return t, fmt.Errorf("%s: %v", path, err)
	}
	return t, nil
}

func trusted(key string) (bool, error) {
	t, err := readTrust()
	return slices.Contains(t.Sources, key), err
}

func addTrust(keys ...string) error {
	t, err := readTrust()
	if err != nil {
		return err
	}
	for _, k := range keys {
		if !slices.Contains(t.Sources, k) {
			t.Sources = append(t.Sources, k)
		}
	}
	slices.Sort(t.Sources)
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	path := trustPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// checkTrust makes sure the user trusts a remote layer that a repo extends, asking once on a terminal.
func checkTrust(layerPath, ref string) error {
	key, err := trustKey(ref)
	if err != nil {
		return err
	}
	ok, err := trusted(key)
	if err != nil || ok {
		return err
	}
	question := fmt.Sprintf("%s extends %s.\nThat layer can add MCP servers and plugin marketplaces to this repo's agents.\nTrust %s?", short(layerPath), key, key)
	yes, asked := confirm(question)
	switch {
	case !asked:
		return fmt.Errorf("not trusted yet; run ply trust %s", key)
	case !yes:
		return errors.New("not trusted")
	}
	return addTrust(key)
}

func runTrust(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: ply trust <source>...")
		return ExitUsage
	}
	var keys []string
	for _, a := range args {
		key, err := trustKey(a)
		if err != nil {
			fmt.Fprintf(stderr, "ply trust: %v\n", err)
			return ExitUsage
		}
		keys = append(keys, key)
	}
	if err := addTrust(keys...); err != nil {
		fmt.Fprintf(stderr, "ply trust: %v\n", err)
		return ExitFail
	}
	for _, k := range keys {
		fmt.Fprintf(stdout, "trusted %s\n", k)
	}
	return ExitOK
}
