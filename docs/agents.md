# Supported agents

This page says exactly what `ply` writes for each agent, where, and how to undo it. `ply` never edits a committed file. Everything it writes per repo is kept out of git with your repo's exclude file, and recorded so `ply clean` can remove it.

Shared skills, from local folders or git, work for all four agents today, because each one reads the linked folders. MCP servers work through `ply run` for Claude Code, Codex and Copilot CLI. Plugins work through `ply run` for Claude Code and Copilot CLI.

## What `ply` writes

### Shared skills

Each shared skill is linked into the repo twice, so every agent finds it:

| Path in your repo | Read by |
|---|---|
| `.claude/skills/<name>` | Claude Code, Copilot CLI |
| `.agents/skills/<name>` | Codex, Copilot CLI, Gemini CLI |

Both paths are added to git's exclude file (`git rev-parse --git-path info/exclude`), which also covers linked worktrees. The links point at `ply`'s cache, so a skill pinned to a version stays at that version until you change the pin.

Your repo's own skills, committed in either folder, are left alone.

### MCP servers

Servers from every layer are passed to the agent for one session, when you start it with `ply run`:

| Agent | How `ply run` passes them |
|---|---|
| Claude Code | `--mcp-config=<file>` |
| Codex | `-c mcp_servers.<name>.url=…` |
| Copilot CLI | `--additional-mcp-config=@<file>` |
| Gemini CLI | not possible yet; it starts without them, with a warning |

The files are written to `ply`'s folder inside the git directory, never into an agent's own config, and `ply clean` removes them. Start an agent directly and it has only the servers in its own config.

Servers that only the repo's `ply.json` lists need your approval once per clone ([0006](decisions/0006-approve-repo-requests.md)). Until then, `ply run` asks, or starts without them and prints a warning. `ply status` marks them "not approved".

`ply` passes servers without credentials. Signing in stays with each agent.

### Plugins

Plugins are fetched from the marketplace's git source into `ply`'s cache by `ply sync`, and passed to the agent for one session by `ply run` ([0007](decisions/0007-plugins-per-session.md)):

| Agent | How `ply run` passes them |
|---|---|
| Claude Code | `--plugin-dir=<folder>` for each plugin |
| Copilot CLI | `--plugin-dir=<folder>` for each plugin |
| Codex, Gemini CLI | not possible yet; they start without them, with a warning |

Nothing is installed into an agent, so `claude plugin list` and `copilot plugin list` show them only during a `ply run` session (Copilot lists them under "External Plugins"). Plugins only the repo asks for need approval, like MCP servers. Plugins defined only in `marketplace.json` (`"strict": false`) and plugin sources from npm, zip URLs or commands aren't supported yet, and `ply` doesn't set plugin options or secrets.

## Trust prompts

`ply` doesn't bypass any agent's own safety checks:

- **Claude Code** asks you to trust a folder before using its project settings.
- **Codex** skips a project's `.codex/` config until the project is trusted.
- **Gemini CLI** skips project skills, agents and hooks in folders you haven't trusted.
- **Copilot CLI** asks you to trust a folder on first launch.

On top of these, `ply` asks before following a remote layer that a repo's `ply.json` extends (see [Trust](../README.md#trust)).

## Checking what an agent sees

| Agent | Command |
|---|---|
| Claude Code | `/skills` and `/mcp` inside a session |
| Codex | `codex mcp list`; `codex debug prompt-input` shows the skills it loads |
| Copilot CLI | `copilot skill list`, `copilot mcp list` |
| Gemini CLI | `gemini skills list`, `gemini mcp list` |

`ply status` shows the same from `ply`'s side, with the layer each item came from.

## Removing everything

```console
$ ply clean          # this repo
$ ply cache clean    # cached commits no repo has used for 30 days; --all for every one
```

`ply clean` removes only what `ply` recorded writing, including its lines in the exclude file. Removing it from every repo at once, `ply clean --all`, is planned.

---

Agent behaviour changes between releases. CI doesn't check the agents themselves yet; the listing commands above are how to check by hand.
