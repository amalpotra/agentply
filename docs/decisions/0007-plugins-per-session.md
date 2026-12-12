# 0007: Plugins reach agents per session through `ply run`

**Status:** accepted, December 2026

## Context

`plugins` is the last part of `ply.json` that's checked but has no effect. Each entry is `name@marketplace`, and the marketplace must be allowed by the org or user layer.

The agents handle plugins differently:

| Agent | Install | For one session only |
|---|---|---|
| Claude Code | `claude plugin install` at user, project or local scope. Local scope writes `.claude/settings.local.json` in the repo, and the marketplace goes into user settings. | `--plugin-dir <folder>` |
| Copilot CLI | `copilot plugin install`, user-wide only. Reads the same marketplace format as Claude Code. | `--plugin-dir <folder>` |
| Codex | `codex plugin`, switched on in `config.toml` | none; config can switch on an installed plugin but can't name a folder |
| Gemini CLI | `gemini extensions install`, its own format, user-wide | none; `-e` only narrows installed extensions |

Installing through the agents' CLIs would make Copilot's plugins user-wide, so one repo's plugins would show up in every repo. Uninstalling also leaves settings behind in both agents.

`ply` also only knows marketplace names today, not where they live.

## Decision

### Marketplaces are defined, like servers

A new top-level key, `marketplaces`, defines each marketplace by name and git source. It replaces `allow.marketplaces`: a marketplace that's defined is allowed.

```json
{
  "marketplaces": {
    "acme": { "source": "github:acme/agent-plugins@v2" }
  }
}
```

- Only the org and user layers can define marketplaces, as with the catalogue. Repo-side layers get the same error as today.
- `ply` isn't released, so `allow` is removed rather than kept alongside. Manifests stay at version 1.

### Fetching

- The marketplace source is fetched through the cache from [0005](0005-fetch-from-git.md), and `ply` reads `.claude-plugin/marketplace.json` from it.
- A plugin entry's `source` may be:
  - a relative path inside the marketplace repo;
  - `{"source": "github", "repo": "owner/repo"}`, with an optional `ref` and `path`;
  - `{"source": "url", "url": "<git url>"}`, with an optional `ref`.

  Other source types, such as npm, a zip URL or a command, are a problem: "isn't supported yet".
- `sync` fetches the plugins, so `ply run` and `--check` work offline afterwards. A plugin that isn't fetched yet is "not fetched yet; run ply sync", as for skills.

### Passing them to agents

- `ply run claude` and `ply run copilot` add `--plugin-dir <folder>` for each plugin.
- Codex and Gemini CLI start without the repo's plugins, with a warning, as Gemini does for MCP servers.
- Plugins the repo asks for need approval first ([0006](0006-approve-repo-requests.md)). The prompt and the record already cover plugins.
- Nothing is installed into any agent, so `clean` has nothing extra to undo.

## Before building

Check in a signed-in session that a `--plugin-dir` plugin's skills, commands and MCP servers load in Claude Code and Copilot CLI. Also check what happens when the same plugin is installed too. If either agent doesn't load them fully, this decision needs another look.

## Consequences

- Plugins work the same way as MCP servers: per session, through `ply run`, nothing left behind.
- Starting an agent directly gives you only the plugins you installed yourself.
- Codex and Gemini CLI can't get the repo's plugins until they offer a per-session way to load one.
- Plugins whose options or secrets are set at install time (`userConfig`) won't be fully set up. `ply` doesn't ask for those values.
- `allow.marketplaces` in existing test manifests and docs moves to `marketplaces`.

## Left out for now

- npm, zip-URL and command plugin sources.
- Plugin options and secrets.
- Gemini CLI extensions, which use a different format.
