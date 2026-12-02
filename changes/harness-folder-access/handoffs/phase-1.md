# Phase 1: Phase 1: Grant Claude Code and agy read access to the main tree

## Done

### Task 1: Add `mainTree` in `internal/harness/access.go` and the Claude grant: `claudeArgs` appends `--settings` with a `Read(//<main>/**)` allow rule for each path when `Dir` is a linked worktree. Test `mainTree` against real worktrees and the Claude argv for worktree and main-tree dirs in `Run` and `Start`.

- Added `mainTree` in `internal/harness/access.go`: it reads a worktree's `.git` file, resolves `gitdir` and
  `commondir`, and returns the main tree plus its symlink-resolved form when they differ. A main tree, a bare
  repository, a missing file, or a common dir not named `.git` returns nil.
- Added `claudeSettings`, called from `claudeArgs`, so `Run` and `Start` append
  `--settings {"permissions":{"allow":["Read(//<main>/**)"]}}` for every main-tree path only when `Dir` is a linked
  worktree.
- Tested `mainTree` against a real `git worktree add` layout, a main tree, a plain folder, a handcrafted bare
  repository, a relative `gitdir`, a symlinked main path, and an unreadable common dir.
- Tested Claude's argv in both `Run` and `Start`: the grant appears for a worktree dir and is absent for a main-tree
  dir, and the decoded allow rules are all `Read` rules that resolve to the main tree.

### Task 2: Add the agy grant: `agySettings` puts `read_file(<main>)` allow rules beside `trustedWorkspaces`. Test both launch paths. Run one agy batch turn by hand in a worktree, and note in the handoff whether the read rule alone held or the `trustedWorkspaces` fallback was needed.

- `agySettings` now adds `"permissions":{"allow":["read_file(<main>)"]}` for every main-tree path beside
  `trustedWorkspaces`, only when `Dir` is a linked worktree.
- Tested agy in both launch paths: `Run` and `Start` carry the read grant for a worktree dir, and a main-tree dir keeps
  the old `trustedWorkspaces`-only payload.
- Ran one agy batch turn by hand in a real `git worktree add` folder: with the main tree named only by the `read_file`
  rule and not in `trustedWorkspaces`, agy read `<main>/changes/marker.txt` and returned its contents with no
  permission step. The read rule alone held; the `trustedWorkspaces` fallback was not needed.

### Task 3: Docs: in `docs/concepts/implement-sessions.md`, say that a session in a worktree gets read access to the main tree and show each harness's form; in `ARCHITECTURE.md`'s Harness adapters section, add folder access to what an adapter hides and that it is derived from the request's folder.

- `docs/concepts/implement-sessions.md` gains a "Folder access" section: a session in a linked worktree can read the
  main tree but not edit it, the grant comes from the request's directory rather than a request field, and a table shows
  each harness's form (Claude's `Read(//<main>/**)`, agy's `read_file(<main>)` beside `trustedWorkspaces`, and
  `generic`'s unchanged template).
- `ARCHITECTURE.md`'s Harness adapters section now lists folder access among what an adapter hides and says it is
  derived from the request's directory by reading the worktree's git metadata.

## Deviations

### Task 1

None. The design's two-form return holds for the paths the helper derives; when git writes an already-resolved
`gitdir` (as it does under macOS `/var`), only that one form exists, and the tests assert resolution rather than a
fixed pair.

## Open issues

### Task 1

The Claude grant is unproven against the installed CLI. The by-hand check that a real Claude session reads the main
tree without a prompt, refuses a main-tree edit, and still edits the worktree belongs to this phase and has not run
yet.

### Task 2

The by-hand run used agy's default edit mode (`--mode accept-edits`). It proves reads work, but nothing has yet shown
that a main-tree edit is refused.

## Next-phase notes

### Task 1

- `agySettings` still takes only `dir`; that task will need `mainTree` in the same payload as `trustedWorkspaces`.
- `claudeSettings` appends the flag after `claudePermissionArgs` and before the prompt. Keep the argv order pinned
  when adding rules for other harnesses.

### Task 2

- `mainTree` already returns both the given and symlink-resolved main paths, so the OpenCode task can reuse it as is.
- If an agy upgrade starts prompting on main-tree reads again, add the main tree to `trustedWorkspaces` as the design
  says; the read rule alone worked on agy 1.5.22.
- `agySettings` emits `permissions` only when `mainTree` returns paths, so plain-folder and main-tree argv are unchanged.

### Task 3

- Phase 2's docs task should add OpenCode's form and `--standalone` cost to the same "Folder access" table and section.
- The section avoids naming OpenCode as having no grant, so the phase 2 edit only adds a row and a note.

## Files touched

- `ARCHITECTURE.md`
- `docs/concepts/implement-sessions.md`
- `docs/decisions/start-plan-inputs.md`
- `internal/harness/access.go`
- `internal/harness/access_test.go`
- `internal/harness/agy.go`
- `internal/harness/claude.go`
- `internal/harness/harness_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: markdown 100ms, docs 200ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
