# 0008: Tagged releases, and a GitHub Action in this repo

**Status:** accepted, December 2026. The repo went public the same month, so the private-repo limits below no longer apply.

## Context

`ply` can only be built from source today. `ply version` prints `dev` unless the build sets it, and nothing builds binaries.

The README promises a GitHub Action that fails a pull request when `ply.json` is invalid, and names it `agentply/validate-action`, a repo that doesn't exist. CI is where a bad `ply.json` should be caught, because nobody runs `ply validate` by hand.

Running `ply` in CI is different from running it on a laptop:

- There's no user layer, so marketplaces or servers defined only there don't exist.
- There's no terminal, so a remote layer the repo extends can't be trusted by answering a prompt ([0005](0005-fetch-from-git.md)).
- Fetching a private org layer needs a token. The token `actions/checkout` sets up only covers the repo being checked.

The repo is private for now, which limits who can use either releases or the Action until it's public.

## Decision

### Releases

- Releases are built by [GoReleaser](https://goreleaser.com), the open-source edition, from a `.goreleaser.yaml` in this repo. Pushing a tag such as `v0.1.0` runs a release workflow that calls it through `goreleaser/goreleaser-action`, pinned to a commit like the actions in `ci.yml`.
- It builds `ply` for Linux, macOS and Windows on amd64 and arm64, with `CGO_ENABLED=0`, `-trimpath`, and the version set through `-X main.version`.
- The release has one archive per platform (`.tar.gz`, or `.zip` for Windows), a `checksums.txt` with SHA-256 sums, and release notes from the commits since the last tag.
- After GoReleaser, `actions/attest` attests every file in `checksums.txt`, so anyone can check a binary came from this repo's workflow with `gh attestation verify`.
- `ci.yml` runs `goreleaser check` and a snapshot build on every pull request, so a broken release config shows up before a tag is pushed.
- When built without the flag, as `go install` does, `ply version` reads the module version from the build info instead of printing `dev`.
- Versions follow semver. Before `v1.0.0`, a minor version may change the manifest; after it, only a major version may.

### The Action

- `action.yml` lives at the root of this repo, so it's used as `uses: amalpotra/agentply@v0` and always matches the release with the same tag. There's no separate action repo.
- It's a composite action. It downloads that release's binary for the runner, checks it against `checksums.txt`, and runs `ply validate`. It needs no Go toolchain and builds nothing.
- Inputs:
  - `trust`: remote sources to trust, one per line, passed to `ply trust` before validating. This is how CI accepts the org layer.
  - `token`: used to fetch private layers, skills and marketplaces. It defaults to the job's token, which only reaches this repo, so a private org layer needs a token with access to it.
  - `path`: the `ply.json` to check; the default is the repo root.
- It validates only. It doesn't sync, run agents, or write anything but `ply`'s cache.
- Problems fail the step, and warnings, such as unpinned sources, show as annotations without failing it.

### While the repo is private

Releases and the Action work only for the owner's own repos: downloading a private release needs a token, and the repo's Actions settings must allow access from the owner's other repos. Going public is a separate choice, not part of this decision.

## Consequences

- People can install `ply` without Go, and check what they installed.
- A repo can catch a bad `ply.json`, an unknown server or an undefined marketplace before it's merged.
- In CI, anything defined only in someone's user layer is missing. That's intended: a repo that depends on it will fail CI until the org layer defines it.
- Every release is a tag, so the Action and the binary can't drift apart.
- Homebrew, Scoop or Linux packages, if wanted later, are a block in `.goreleaser.yaml` rather than new workflow code.
- Releases depend on GoReleaser and its action; both are pinned, and updated on purpose.
- The README's `agentply/validate-action@v1` example changes to `amalpotra/agentply@v0`.

## Options not taken

- **A hand-written release workflow** using only `go build`. One less tool to trust, but the archives, checksums, release notes and any later packaging would all be code to keep up.
- **A separate action repo.** Its versions would have to be kept in step with `ply`'s.
- **Building `ply` from source in the Action.** Slower, and it needs Go on every runner.
- **Homebrew, Scoop or other package managers, now.** Worth adding once the repo is public and people ask.

## Open

- Whether to also sign `checksums.txt` with cosign, which GoReleaser supports, as well as attesting the build.
