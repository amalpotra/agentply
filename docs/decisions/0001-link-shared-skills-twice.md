# 0001: Link shared skills into both `.claude/skills` and `.agents/skills`

**Status:** accepted, December 2026

## Context

Agents read project skills from different folders. Claude Code reads `.claude/skills`. Codex and Gemini CLI read `.agents/skills` and ignore `.claude/skills`. Copilot CLI reads both. No single folder reaches all four.

All four follow a skill folder that is a symbolic link.

## Decision

`ply` links each shared skill into both folders, and adds both paths to git's exclude file.

## Consequences

- Every supported agent sees the same shared skills, with no copies to drift.
- Copilot CLI finds each skill twice and keeps the first; the links are identical, so the result is the same.
- Nothing appears in `git status`. Because the exclude file lives in the shared git directory, one entry covers every linked worktree.
- On Windows without developer mode, symbolic links need a fallback such as directory junctions.
- If agents converge on one folder, `ply` can drop the other link.
