package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/amalpotra/agentply/internal/manifest"
	"github.com/amalpotra/agentply/internal/workspace"
)

const repoStarter = `{
  "$schema": "` + manifest.SchemaURL + `",
  "version": 1,
  "extends": [],
  "skills": [],
  "mcp": [],
  "plugins": []
}
`

const userStarter = `{
  "$schema": "` + manifest.SchemaURL + `",
  "version": 1,
  "catalogue": {},
  "marketplaces": {}
}
`

func runInit(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("init", flag.ContinueOnError)
	fset.SetOutput(stderr)
	user := fset.Bool("user", false, "create your user layer instead of this repo's ply.json")
	dir, ok := parseArgs(fset, args, stderr)
	if !ok || (*user && dir != "") {
		return ExitUsage
	}
	if dir == "" {
		dir = "."
		if repo, err := workspace.Locate(dir); err == nil {
			dir = repo.TopLevel
		}
	}
	path, body, next := filepath.Join(dir, "ply.json"), repoStarter, "add skills and MCP servers, then run ply sync at the repo root"
	if *user {
		if path = userManifestPath(); path == "" {
			fmt.Fprintln(stderr, "ply init: can't find your home folder")
			return ExitFail
		}
		body, next = userStarter, "define your MCP servers under \"catalogue\"; every repo can then name them"
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fmt.Fprintf(stderr, "ply init: %v\n", err)
			return ExitFail
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		fmt.Fprintf(stderr, "ply init: %s already exists\n", path)
		return ExitFail
	}
	if err == nil {
		_, err = io.WriteString(f, body)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		fmt.Fprintf(stderr, "ply init: %v\n", err)
		return ExitFail
	}
	fmt.Fprintf(stdout, "created %s; %s\n", path, next)
	return ExitOK
}
