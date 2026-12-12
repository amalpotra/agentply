# Supported agents

This page says exactly what `ply` writes for each agent, where, and how to undo it. `ply` never edits a committed file. Everything it writes per repo is kept out of git with your repo's exclude file, and recorded so `ply clean` can remove it.

Shared skills from local folders work for all four agents today, because each one reads the linked folders. MCP servers and plugins are planned, for Claude Code and Codex first, then Copilot CLI and Gemini CLI.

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

| Agent | User layer | Repo layer |
|---|---|---|
| Claude Code | `claude mcp add --scope user` | `claude mcp add --scope local`, stored in Claude Code's own config outside the repo |
| Codex | `codex mcp add` | only in sessions started with `ply run codex`, passed with `-c` |
| Copilot CLI | `copilot mcp add` | only in sessions started with `ply run copilot`, passed with `--additional-mcp-config` |
| Gemini CLI | `gemini mcp add --scope user` | only in sessions started with `ply run gemini`, limited with `--allowed-mcp-server-names` |

Codex, Copilot CLI and Gemini CLI have no place outside the repo for per-repo servers. If you start them directly, they get your user-layer servers but not the repo's, and `ply status` shows those servers as not applied.

`ply` registers servers without credentials. When a server needs a token, `ply` prints the command to add it yourself.

### Plugins

| Agent | How |
|---|---|
| Claude Code | `claude plugin install --scope local` for the repo layer, `--scope user` for the user layer |
| Others | not yet supported |

## Trust prompts

`ply` doesn't bypass any agent's own safety checks:

- **Claude Code** asks you to trust a folder before using its project settings.
- **Codex** skips a project's `.codex/` config until the project is trusted.
- **Gemini CLI** skips project skills, agents and hooks in folders you haven't trusted.
- **Copilot CLI** asks you to trust a folder on first launch.

On top of these, `ply` asks once per repo before writing anything a repo's `ply.json` asks for (see [Trust](../README.md#trust)).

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
$ ply clean --all    # every repo, then the user layer
```

`ply clean` removes only what `ply` recorded writing, including its lines in the exclude file.

---

Agent behaviour changes between releases. Once the code exists, CI will check each agent's current release with the listing commands above.
