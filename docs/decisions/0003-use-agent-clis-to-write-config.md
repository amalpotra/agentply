# 0003: Write agent config through each agent's own CLI

**Status:** accepted, December 2026

## Context

Each agent stores config in its own format and location, and these change between releases. Some agents also do extra work when their own command writes config: for example, Claude Code adds its local settings file to your global git ignore when it creates it.

## Decision

Where an agent has a command for a change (`claude mcp add`, `codex mcp add`, `gemini mcp add`, `claude plugin install`), `ply` runs that command instead of editing the agent's files. `ply` writes files itself only for things no command covers, such as skill links and its own record of what it wrote.

## Consequences

- `ply` follows each agent's format changes without a release of its own.
- The agent's own behaviour, such as git-ignore entries and validation, comes along for free.
- Syncing is slower, because it runs one process per change, and needs the agent's CLI installed. `ply` skips agents that aren't installed.
- Tests fake the agent commands, and separate end-to-end checks run against real releases.
