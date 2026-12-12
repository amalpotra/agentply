// Package cli parses ply's command line and dispatches to its commands.
package cli

import (
	"fmt"
	"io"
)

// Exit codes shared by every command.
const (
	ExitOK    = 0
	ExitFail  = 1
	ExitUsage = 2
)

const usage = `ply: one config for every coding agent your team uses, in layers.

Usage:
  ply <command> [arguments]

Commands:
  init      Create this repo's ply.json, or your user layer with --user [path]
  add       Add to this repo's ply.json, or your user layer with --user: ply add skill|mcp|plugin <name>...
  run       Sync, then start an agent with the repo's MCP servers and plugins: ply run <claude|codex|copilot|gemini> [args]
  sync      Link shared skills into this repo and fetch plugins [--dry-run] [--check] [--json] [path]
  clean     Remove everything ply wrote in this repo [--dry-run] [--json] [path]
  status    Show the merged config and where each item came from [--json] [--explain item] [path]
  validate  Check ply.json, plus your user and local layers [--json] [path]
  approve   Approve the MCP servers and plugins this repo asks for [--yes] [path]
  trust     Trust a remote layer that repos extend, without being asked: ply trust <source>...
  cache     Remove cached commits no repo has used for 30 days: ply cache clean [--all] [--dry-run]
  version   Print the ply version
  help      Show this help
`

// Run executes the command named by args and returns the process exit code.
func Run(args []string, version string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitUsage
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return ExitOK
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "add":
		return runAdd(args[1:], stdout, stderr)
	case "run":
		return runRun(args[1:], stdout, stderr)
	case "sync":
		return runSync(args[1:], stdout, stderr)
	case "clean":
		return runClean(args[1:], stdout, stderr)
	case "status":
		return runStatus(args[1:], stdout, stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "approve":
		return runApprove(args[1:], stdout, stderr)
	case "trust":
		return runTrust(args[1:], stdout, stderr)
	case "cache":
		return runCache(args[1:], stdout, stderr)
	case "version", "--version":
		fmt.Fprintf(stdout, "ply %s\n", version)
		return ExitOK
	default:
		fmt.Fprintf(stderr, "ply: unknown command %q\n\n%s", args[0], usage)
		return ExitUsage
	}
}
