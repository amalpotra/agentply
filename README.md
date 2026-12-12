<div align="center">

# agentply

**One config for every coding agent your team uses, in layers.**

[![CI](https://github.com/amalpotra/agentply/actions/workflows/ci.yml/badge.svg)](https://github.com/amalpotra/agentply/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/amalpotra/agentply)](https://github.com/amalpotra/agentply/releases) [![Go](https://img.shields.io/github/go-mod/go-version/amalpotra/agentply)](go.mod) [![Licence](https://img.shields.io/github/license/amalpotra/agentply)](LICENSE)

</div>

Your org, your team, each repo and you all have opinions about which skills, MCP servers and plugins an agent should have. `ply` reads them as layers, merges them, and hands the result to whichever agent you start. Declare things once; every agent gets them; `ply` tells you where each one came from.

```console
$ ply status
skills
  github:acme/skills//frontend-baseline@v1.4.0  org
  ./skills/release-notes                        repo
mcp
  github  org
  sentry  repo  not approved
plugins
  lint@acme-marketplace  org
```

`ply` is early: the command is `ply`, the project is `agentply`, and [Status](#status) lists what's planned. Issues and comments are welcome.

## Quick start

**1. Install.** With Go:

```bash
go install github.com/amalpotra/agentply/cmd/ply@latest
```

Or download a binary for macOS, Linux or Windows from the [releases page](https://github.com/amalpotra/agentply/releases).

**2. Define your MCP servers once**, in your user layer. `ply init --user` creates it at `~/.config/ply/ply.json`; fill in the catalogue. Repos can only name servers from it, never define their own:

```json
{
  "version": 1,
  "catalogue": {
    "github": { "url": "https://api.githubcopilot.com/mcp/", "auth": "oauth" }
  }
}
```

**3. Say what a repo needs**, in a `ply.json` you commit so everyone gets the same setup:

```bash
ply init
ply add skill github:anthropics/skills//skills/pdf@main
ply add mcp github
```

`ply add` refuses anything that would make the config invalid, such as a server your catalogue doesn't define, and leaves the file untouched.

**4. Sync and start your agent:**

```console
$ ply sync
link .agents/skills/pdf -> ~/Library/Caches/ply/trees/github.com/anthropics/skills/c82f95b…/skills/pdf
link .claude/skills/pdf -> ~/Library/Caches/ply/trees/github.com/anthropics/skills/c82f95b…/skills/pdf
update git exclude .git/info/exclude
update record .git/ply/state.json

$ ply run <agent>
ply.json asks for these:
  MCP servers: github
Allow them in this repo? [y/N] y
```

Your agent starts with the skill and the GitHub server for this session. The links are kept out of git, `ply status` shows where everything came from, and `ply clean` removes it all. When a team wants to share the catalogue, it moves into an org layer that each repo's `ply.json` names in `extends`.

## Why

Coding agents each read their own files: `.claude/`, `.codex/`, `.github/`, `.cursor/` and more. Teams that use more than one agent end up with:

- **Copies that drift.** The same skill is pasted into several repos, and every copy is a little different.
- **Setup that lives in people's heads.** A repo can't say "work here needs these skills and this MCP server", so two people in the same repo run different setups.
- **No safe default for shared repos.** A config file committed to a repo can point your agent at any server. Cloning a fork shouldn't do that.
- **No answer to "why do I have this?"** When something shows up in your agent, nothing tells you where it came from.

Tools exist that sync one person's config across agents. `ply` is for teams. Config comes in layers that different people own, gets checked in CI, and is safe to use on a repo you don't control.

## How it works

### Layers

| Layer | Where it lives | Who owns it |
|---|---|---|
| **org** | a git repo, referenced by `extends` | platform or DevEx team |
| **team** | a folder in that repo, or another repo | each team |
| **repo** | `ply.json` at the repo root, committed | the repo's maintainers |
| **user** | `~/.config/ply/ply.json` | you, applies everywhere |
| **local** | `ply.local.json` at the repo root, never committed | you, this repo only |

```mermaid
flowchart LR
  org["org<br/>github:acme/agent-config"] --> team["team<br/>…//teams/payments"] --> repo["repo<br/>ply.json"] --> user["user<br/>~/.config/ply/ply.json"] --> local["local<br/>ply.local.json"]
  local --> ply(("ply"))
  ply --> claude["Claude Code"]
  ply --> codex["Codex"]
  ply --> copilot["Copilot CLI"]
  ply --> gemini["Gemini CLI"]
  ply --> more["…"]
```

Layers merge from top to bottom with two rules:

- **Lists only grow.** A lower layer can add skills, MCP servers or plugins, but can't remove what a higher layer requires.
- **Single values: the last layer wins.** That covers defaults such as an agent's model.

### Manifest

```json
{
  "$schema": "https://raw.githubusercontent.com/amalpotra/agentply/main/schema/ply.schema.json",
  "version": 1,
  "extends": ["github:acme/agent-config@v3", "github:acme/agent-config//teams/payments@v3"],
  "skills": [
    "github:acme/skills//frontend-baseline@v1.4.0",
    "./skills/release-notes"
  ],
  "mcp": ["github", "sentry"],
  "plugins": ["acme@acme-marketplace"],
  "agents": ["./agents/reviewer.md"],
  "defaults": {
    "claude": { "model": "sonnet" },
    "codex": { "model": "gpt-5-codex" }
  }
}
```

- **`extends`** names the org and team layers above this one, as git sources or local paths such as `../agent-config/teams/payments`. A local path must point outside the repo, so a repo can't grant itself a catalogue. The user layer can use `extends` too.
- **`skills`** are local folders or git sources. Pin a git source with `@ref` to control when changes reach you; leave it unpinned to track the default branch.
- **`mcp`** names servers from the **catalogue** (see Trust). A repo can't define a server inline.
- **`plugins`** are `name@marketplace` plugins from a marketplace your org or user layer defines. They reach agents that can load plugins for one session, through `ply run`.
- **`agents`** are sub-agent definitions written once. Converting each one into every agent's own format is planned; today `ply` merges and shows them.
- **`defaults`** are set per agent, because model names and settings differ between agents. Passing them to agents is planned; today `ply status` shows them and where each came from.
- **`version`** lets the format grow. An older `ply` warns about keys it doesn't know instead of failing, and skips a layer with a newer version with a hint to upgrade.

With `$schema` set, which `ply init` does for you, editors offer autocomplete, show what each key means, and flag typos as you type. `ply` itself warns about misspelled keys too, and suggests the likely one, such as `skils` for `skills`.

### Trust

A committed manifest is input from whoever wrote the repo, and that could be anyone with a fork. So:

1. **MCP servers come from a catalogue**, never from a repo. The org or user layer defines each server once (URL and auth), and repos refer to it by name only.
2. **Plugins come only from marketplaces the org or user layer defines**, each with a git source.
3. **A remote layer a repo extends needs your OK**, once per source, because it can add catalogue servers and marketplaces. Without a terminal, such as in CI, run `ply trust <source>` first. Layers your own user layer extends are trusted.
4. **`ply` asks once per clone** before an agent gets the MCP servers or plugins the repo asks for, and again only when it asks for more. See [0006](docs/decisions/0006-approve-repo-requests.md).

```json
{
  "catalogue": {
    "github": { "url": "https://api.githubcopilot.com/mcp/", "auth": "oauth" },
    "sentry": { "url": "https://mcp.sentry.dev/mcp", "auth": "oauth" }
  },
  "marketplaces": { "acme-marketplace": { "source": "github:acme/agent-plugins@v2" } }
}
```

`ply` never stores secrets. Servers are passed without credentials, and signing in stays with each agent.

### Where it writes

`ply` writes only to places that are **not committed**. It records every file it writes, so `ply clean` can remove exactly those and nothing else.

Each shared skill is linked into both `.claude/skills/` and `.agents/skills/`, and both paths go into git's exclude file. MCP servers and plugins from every layer reach an agent only when you start it with `ply run`, which passes them for that session. Plugins are fetched into `ply`'s cache, never installed into an agent. The cache is shared by every repo on the machine: `ply cache clean` removes commits unused for 30 days, and a repo whose skills it removed gets them back at its next `ply sync` or `ply run`. [Supported agents](docs/agents.md) says what each agent gets and how, including how to check and undo each change; [decisions](docs/decisions/) explains why.

## Commands

| Command | What it does |
|---|---|
| `ply add skill\|mcp\|plugin <name>...` | Add to the repo's `ply.json`, keeping its formatting. `--user` adds to your user layer. Refuses anything that would make the config invalid. |
| `ply init [path]` | Create a starter `ply.json` at the repo root, or in the folder you name. `--user` creates your user layer instead. Never overwrites a file. |
| `ply sync` | Link shared skills into this repo and fetch plugins into the cache. `--dry-run` lists what would change; `--check` changes nothing and exits 1 on drift. |
| `ply status` | Show the merged config and the layer each item came from. `--explain <item>` answers "why do I have this?" |
| `ply validate [path]` | Check a manifest's keys and sources against the catalogue and the defined marketplaces. Exits 1 if invalid. |
| `ply run <agent> [args]` | Sync, then start the agent with the repo's MCP servers and plugins, and your arguments. |
| `ply approve [path]` | Approve the MCP servers and plugins this repo asks for. `--yes` skips the question. |
| `ply trust <source>` | Trust a remote layer that repos extend, so CI isn't asked. |
| `ply cache clean` | Remove cached commits no repo has used for 30 days. `--all` empties the cache; `--dry-run` only lists. |
| `ply clean` | Remove everything `ply` wrote in this repo. `--dry-run` only lists. |

Exit codes: `0` OK, `1` drift or invalid, `2` usage error. `status`, `validate`, `sync` and `clean` take `--json`.

## In CI

```yaml
- uses: actions/checkout@v7
- uses: amalpotra/agentply@v0
  with:
    trust: github:acme/agent-config
```

This fails the pull request when `ply.json` is invalid, names an MCP server outside the catalogue, or uses a marketplace that isn't defined. Problems and warnings show as annotations on the pull request.

- **`trust`** lists remote layers the repo extends, one per line. CI can't answer the trust prompt.
- **`token`** fetches private layers, skills and marketplaces. The job's own token only reaches the repo being checked.
- **`path`** is the `ply.json` to check, and **`version`** picks a `ply` release; by default it's the release the action is pinned to.

CI has no user layer, so anything defined only in someone's own `ply.json` is missing there. The action downloads the release binary and checks it against the release's checksums. See [0008](docs/decisions/0008-releases-and-the-action.md).

## Staying in sync

Most people start their agent directly, not through `ply run`. Today, `ply sync --check` tells you when a repo has drifted. Planned: for agents with a session-start hook, `ply` installs one that runs that check and prints one line when the repo has drifted. It won't block your session or use the network.

## Status

Early. Each tagged version is published on the [releases page](https://github.com/amalpotra/agentply/releases), with checksums and a build attestation you can check with `gh attestation verify <file> --repo amalpotra/agentply`. With Go installed, `go install github.com/amalpotra/agentply/cmd/ply@latest` also works.

**Works now:** the manifest, layered merge (including `extends` to local paths and git, with the trust prompt and `ply trust`), approving a repo's MCP servers and plugins, `ply status`, `ply validate`, `ply sync` and `ply clean` for skills from local folders and git, `ply run` with MCP servers and plugins from git marketplaces for agents that can take them per session, `ply cache clean`, and the GitHub Action.

**Planned:**

- `clean --all`; plugins from npm or zip sources or defined only in `marketplace.json`, and plugin options and secrets.
- Sub-agent conversion, passing `defaults` to agents, and the drift hook.
- Later: Cursor, OpenCode and other agents; optional OpenTelemetry setup for usage and cost.

## Non-goals

- **Not a package registry.** Skills come from git; `ply` doesn't host anything.
- **Not a secrets manager.** Tokens stay in each agent's own sign-in flow.
- **Not a replacement for each agent's files.** A repo's own skills can stay in `.claude/skills`; `ply` adds to it and never rewrites committed files.
- **No instruction-file merging in v1.** `AGENTS.md` already works across most agents.

## Similar tools

[agentsync](https://docs.rs/crate/agentsync), [agsync](https://github.com/yiftahb/agsync), [gaal](https://github.com/getgaal/gaal) and vsync sync one person's skills and MCP config across agents. Use them if that's all you need. `ply` adds layers with owners, a trust model for repo config, CI validation and drift checks.

## Building

Written in Go, released as a single binary for macOS, Linux and Windows, built by GoReleaser when a version tag is pushed. CI runs the tests on all three operating systems.

## Licence

Apache-2.0. See [LICENSE](LICENSE).
