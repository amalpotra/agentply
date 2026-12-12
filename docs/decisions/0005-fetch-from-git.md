# 0005: Fetch skills and layers from git

**Status:** accepted, December 2026

## Context

Today `skills` and `extends` only accept local paths. The team setup the README describes needs both to come from git:

```json
{
  "extends": ["github:acme/agent-config//teams/payments@v3"],
  "skills": ["github:acme/skills//release-notes@v1.4.0"]
}
```

That raises four questions: how a source is written, where fetched files live, how versions are pinned, and when a repo may pull in another repo's catalogue.

## Decision

### Source format

| Form | Example |
|---|---|
| GitHub shorthand | `github:acme/agent-config//teams/payments@v3` |
| Any git URL | `git:https://gitlab.example.com/acme/agent-config.git//teams/payments@v3` |

- `//path` picks a folder inside the repo; without it, the repo root. For `extends`, `ply.json` in that folder is the layer.
- `@ref` is a tag, a branch or a full commit hash. The last `@` after the last `/` starts the ref, so `git@host:…` URLs still work.
- No `@ref` means the default branch. `validate` warns about unpinned sources.

### Fetching

- `ply` runs your `git`, as `sync` already does. No git library, and private repos work with whatever credentials git already uses (SSH keys, credential helpers). `ply` never sees or stores a token.
- One partial clone per repo (`git clone --bare --filter=blob:none`) under the user cache folder, for example `~/.cache/ply/repos/github.com/acme/agent-config.git`.
- Each commit a layer or skill needs is extracted once, with `git archive`, into `~/.cache/ply/trees/<host>/<owner>/<repo>/<commit>/`. Those folders are never changed after extraction, so a skill link always points at exactly one version.

### Pinning and updates

| Ref | Fetched again | Changes reach you |
|---|---|---|
| commit hash | never | never |
| tag | never once cached | only when you change the pin |
| branch or none | on every `sync` | on the next `sync` |

- Each skill link points at the commit's folder in the cache, so the link itself shows which version is in use.
- `sync --check` stays offline, so it compares against the last fetch: it can't see that a branch moved on the remote. The next `sync` picks that up.
- Only `sync`, `run` and `validate` use the network. `status` and `sync --check` read the cache only, so the drift hook stays offline. A source that isn't cached yet is reported as "not fetched yet; run ply sync".
- When a refresh fails, a source that's already cached keeps its cached commit and `sync` warns, so an outage doesn't block anyone.
- A skill that was never fetched is skipped with a warning when git can't connect, so being offline doesn't block the other skills. Any other failure, such as a repo that doesn't exist or refused access, is a problem, so a misspelled source fails `sync` and CI.

### Trust

Remote `extends` is what can grant a repo a catalogue and allowed marketplaces, so it needs your consent. Remote skills don't: a repo can already put skills in its own folders.

- **Your own layer:** sources in the user layer's `extends` are trusted, because you wrote them.
- **A repo's layer:** the first time a repo extends a remote source you haven't trusted, `ply` asks once:

  ```
  ply.json extends github:acme/agent-config.
  That layer can add MCP servers and plugin marketplaces to this repo's agents.
  Trust github:acme/agent-config? [y/N]
  ```

- Trust is kept per git repo, without the folder or ref, in `~/.config/ply/trust.json`. Trusting `github:acme/agent-config` covers every repo that extends it, any folder in it, at any version.
- Trusting a layer also trusts what it extends: only the repo's own `extends` are checked.
- A repo's local `extends` can't point into `ply`'s cache, so a skill fetched without trust can't be used as a layer.
- Without a terminal (CI, scripts), an untrusted source is a problem, not a prompt. `ply trust <source>` records trust ahead of time, so a CI job runs `ply trust github:acme/agent-config` before `ply validate`.
- Local `extends` paths stay trusted as they are now: they're already on your disk, and they must still point outside the repo.

## Consequences

- No new dependencies; git 2.25 or newer is required for partial clones.
- The first `sync` in a repo needs the network. Later `status` and `--check` runs work offline.
- The cache grows with each pinned version. A `ply cache clean` command can come later; deleting the folder is always safe.
- `run` stays fast when everything is pinned, because nothing is fetched.

## Left out for now

- **A committed lock file** (`ply.lock`). Pinned tags give teammates the same versions; add a lock file if branch sources turn out to be common.
- **Shorthands for other hosts**, such as `gitlab:`. `git:` with a full URL covers every host.
- **Trusting a whole organisation** (`github:acme/*`). Each source is trusted on its own, so every grant is explicit.
- **Submodules and Git LFS** in fetched sources. `git archive` leaves them out, and so does `ply`.
