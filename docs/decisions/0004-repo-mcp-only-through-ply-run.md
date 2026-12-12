# 0004: The repo's MCP servers reach every agent only through `ply run`

**Status:** accepted, December 2026. Replaces [0002](0002-per-repo-mcp-without-committed-files.md).

## Context

[0002](0002-per-repo-mcp-without-committed-files.md) kept per-repo MCP servers out of committed files, using Claude Code's local scope and `ply run` for the other agents. That meant two mechanisms, one for Claude Code and one for everyone else, and Claude Code's local scope writes into Claude Code's own config file.

Claude Code can also take servers for a single session, with `--mcp-config`. With that, every agent except Gemini CLI can get servers per session:

| Agent | Per-session flag |
|---|---|
| Claude Code | `--mcp-config=<file>` |
| Codex | `-c mcp_servers.<name>.url="<url>"` |
| Copilot CLI | `--additional-mcp-config=@<file>` |
| Gemini CLI | none; `--allowed-mcp-server-names` only narrows servers it already has |

Claude Code's `--mcp-config` accepts several values and would take a following prompt or subcommand as another file. The `=` form avoids that.

## Decision

- `ply run <agent>` syncs, then starts the agent with the repo's servers passed for that session only.
- The config files these flags need are written to `ply`'s folder inside the git directory, and `ply clean` removes them.
- `ply` doesn't write MCP servers into any agent's own config.
- Gemini CLI starts without the repo's servers, with a warning.

## Consequences

- One mechanism for all agents, and nothing for `clean` to unregister.
- Starting an agent directly gives you your own servers but not the repo's. The drift hook is the planned reminder to use `ply run`.
- Gemini CLI can't get the repo's servers until it offers a per-session way to add them.
- Servers are passed by URL only; signing in stays with each agent.
