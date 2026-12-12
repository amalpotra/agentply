# Decisions

Short records of design choices and why they were made. Each one is a page: context, decision, consequences. A new record replaces an old one rather than editing it.

| # | Decision | Status |
|---|---|---|
| [0001](0001-link-shared-skills-twice.md) | Link shared skills into both `.claude/skills` and `.agents/skills` | accepted |
| [0002](0002-per-repo-mcp-without-committed-files.md) | Per-repo MCP servers never go into committed files | replaced by 0004 |
| [0003](0003-use-agent-clis-to-write-config.md) | Write agent config through each agent's own CLI | replaced by 0004 and 0007 |
| [0004](0004-repo-mcp-only-through-ply-run.md) | The repo's MCP servers reach every agent only through `ply run` | accepted |
| [0005](0005-fetch-from-git.md) | Fetch skills and layers from git | accepted |
| [0006](0006-approve-repo-requests.md) | Approve a repo's MCP servers and plugins once per clone | accepted |
| [0007](0007-plugins-per-session.md) | Plugins reach agents per session through `ply run` | accepted |
| [0008](0008-releases-and-the-action.md) | Tagged releases, and a GitHub Action in this repo | accepted |
