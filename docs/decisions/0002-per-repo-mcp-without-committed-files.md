# 0002: Per-repo MCP servers never go into committed files

**Status:** replaced by [0004](0004-repo-mcp-only-through-ply-run.md), December 2026

## Context

A repo's `ply.json` can ask for MCP servers. Each agent has a project config file for them (`.mcp.json`, `.codex/config.toml`, `.gemini/settings.json`), but those files are committed: writing to them would change the repo for everyone.

Only Claude Code has a per-repo scope stored outside the repo (`claude mcp add --scope local`). The others can take servers for a single session: Codex with `-c`, Copilot CLI with `--additional-mcp-config`, and Gemini CLI can limit a session to named servers with `--allowed-mcp-server-names`.

## Decision

- Claude Code: `ply` uses the local scope.
- Codex, Copilot CLI and Gemini CLI: per-repo servers apply only to sessions started with `ply run`.
- `ply` never writes an agent's committed project config.

## Consequences

- A repo can't change other people's agent setup just by being cloned, and `git status` stays clean.
- Starting Codex, Copilot CLI or Gemini CLI directly gives you the user layer only. `ply status` lists the repo's servers as not applied, so the gap is visible.
- For Gemini CLI, catalogue servers are registered at user scope, which makes them available in every session unless started through `ply run`.
- If an agent adds an uncommitted per-repo scope, `ply` should switch to it.
