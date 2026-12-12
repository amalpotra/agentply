# 0006: Approve a repo's MCP servers and plugins once per clone

**Status:** accepted, December 2026

## Context

A repo's `ply.json` can only name MCP servers from your catalogue and plugins from marketplaces your org or user layer allows. It can't define either. What it still decides is which of them its agents get. Your catalogue may hold a server with write access to GitHub or production, and any repo you clone, including a fork, can ask for it.

`ply run` passes servers per session ([0004](0004-repo-mcp-only-through-ply-run.md)). Agents don't ask about servers given that way: Claude Code's prompt for a project's `.mcp.json` doesn't apply to `--mcp-config`. So the only place left to ask is `ply`.

Skills are left out, as in [0005](0005-fetch-from-git.md): a repo can already put skills in its own folders.

## Decision

### What needs approval

- The MCP servers and plugins that the repo's own `ply.json` lists, or that a layer it extends by local path lists. That layer could be any file on your disk, so it counts as the repo's choice.
- Not what your user layer, `ply.local.json`, or a trusted org or team layer lists: you already chose those.

### When ply asks

- `ply run` asks before starting the agent if the repo lists anything you haven't approved:

  ```
  ply.json asks for these from your catalogue:
    MCP servers: github, sentry
  Allow them in this repo? [y/N]
  ```

- It asks only about new items. Removing an item, or a catalogue change to a server's URL, doesn't ask again.
- Answering no starts the agent without the unapproved items, with a warning. Without a terminal, the agent starts the same way.
- `sync` will ask about plugins the same way once plugins are built. Today `sync` only links skills, so it never asks.
- `status` marks items that aren't approved yet. `validate` and `sync --check` don't treat them as problems, so CI isn't affected.
- `ply approve [path]` shows what the repo asks for and records the answer, so you can approve before starting an agent. `--yes` approves without asking, for scripts.

### Where approvals live

- In the clone's git folder, shared by its worktrees: `.git/ply/approved.json`, found with `git rev-parse --git-common-dir`.
- A committed file can't write there, deleting the clone deletes the approval, and a fresh clone or fork asks again.
- The record lists each approved item by name, so it's easy to read. `ply clean` removes it with everything else `ply` wrote.

## Options not taken

- **No prompt, trusting the catalogue.** The catalogue says which servers are safe to define, not which repos should get them.
- **One approvals file in `~/.config/ply`, keyed by the repo's remote URL.** It would outlive the clone, and a clone with an edited remote URL could pick up another repo's approval.
- **An allow-list per server in the user layer.** That's one switch for all repos, which is what the catalogue already is.

## Consequences

- The first `ply run` in a repo that asks for servers needs one answer. After that it's silent until the repo asks for more.
- A repo can't get a server from your catalogue into an agent without you seeing its name first.
- Each clone and worktree group asks separately, which is a little repetitive for people with many clones of one repo.
- CI never prompts, and `validate` and `--check` results don't change.

## Left out for now

- **Approving one item and refusing another** in the same prompt. It's all the new items or none.
- **Forgetting one approval** without `ply clean`, which forgets them all.
