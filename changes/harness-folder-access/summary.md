---
slug: harness-folder-access
run: 20261202-161947-harness-folder-access
outcome: done
generated: 2026-12-02T17:28:03Z
---

# Run summary: harness-folder-access

## Outcome

- Status: done
- Branch: harness-folder-access
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 2
- Checkpoints: 7
- Duration: 23m12s
- Cost: $0.66
- Fresh input tokens: 387607
- Cache read tokens: 8128288
- Cache write tokens: 116693
- Output tokens: 70886

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 826575 | $0.42 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 7876899 | $0.24 |

## Phases

### Phase 1: Grant Claude Code and agy read access to the main tree

Tasks:

- [x] Add `mainTree` in `internal/harness/access.go` and the Claude grant: `claudeArgs` appends `--settings` with a `Read(//<main>/**)` allow rule for each path when `Dir` is a linked worktree. Test `mainTree` against real worktrees and the Claude argv for worktree and main-tree dirs in `Run` and `Start`.
- [x] Add the agy grant: `agySettings` puts `read_file(<main>)` allow rules beside `trustedWorkspaces`. Test both launch paths. Run one agy batch turn by hand in a worktree, and note in the handoff whether the read rule alone held or the `trustedWorkspaces` fallback was needed.
- [x] Docs: in `docs/concepts/implement-sessions.md`, say that a session in a worktree gets read access to the main tree and show each harness's form; in `ARCHITECTURE.md`'s Harness adapters section, add folder access to what an adapter hides and that it is derived from the request's folder.

Phase totals: 3 checkpoints, 5m15s, $0.02, 406788 input / 4338 output / 365334 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Grant OpenCode read access through injected config

Tasks:

- [x] Add `Env` to `harness.Command` and the headless invocation; `run` appends it to the inherited environment, `runner/core.go` prefixes it as `env KEY=value`, the dashboard attach sets `cmd.Env`, and the spare spec compares it. Test the headless env, the `hc run` argv, and that a spare with another `Env` is not adopted.
- [x] Add the OpenCode grant: for a worktree `Dir`, both launch paths add `--standalone` and set `OPENCODE_CONFIG_CONTENT` to the external-directory allow, the main-tree edit deny, and the worktree edit allow. Test the argv and the JSON for both paths and the unchanged main-tree argv. Run one OpenCode batch turn by hand in a worktree, confirm the read works, a main-tree edit is refused, and `opencode_ledger` reports the turn's usage.
- [x] Docs: add OpenCode's form and its `--standalone` cost to `docs/concepts/implement-sessions.md`.

Phase totals: 4 checkpoints, 17m10s, $0.61, 7930688 input / 61372 output / 7519928 cache read / 116693 cache write tokens

Checkpoints: task-4, task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `Env` to `harness.Command` and the headless invocation; `run` appends it to the inherited environment, `runner/core.go` prefixes it as `env KEY=value`, the dashboard attach sets `cmd.Env`, and the spare spec compares it. Test the headless env, the `hc run` argv, and that a spare with another `Env` is not adopted.

- `harness.Command` gains `Env []string`, and the headless `invocation` carries the same field; `run` appends it to
  `os.Environ()` so a headless session still inherits the caller's environment.
- `runner/core.go` starts a command with `Env` as `hc run ... -- env KEY=value bin args`; a command without `Env`
  keeps today's `-- bin args` form.
- The dashboard's attach sets `cmd.Env` the same way as `run`.
- `runner/warm.go`'s spare spec copies and compares `Env`, so a spare built for one environment is never adopted for a
  turn that builds another.
- Tests cover the headless environment (added and inherited-only), the exact `hc run` argv with an `env` prefix, and a
  warm spare whose `Env` differs being discarded instead of adopted.

### Task 5: Add the OpenCode grant: for a worktree `Dir`, both launch paths add `--standalone` and set `OPENCODE_CONFIG_CONTENT` to the external-directory allow, the main-tree edit deny, and the worktree edit allow. Test the argv and the JSON for both paths and the unchanged main-tree argv. Run one OpenCode batch turn by hand in a worktree, confirm the read works, a main-tree edit is refused, and `opencode_ledger` reports the turn's usage.

- `opencodeGrant` builds the inline `OPENCODE_CONFIG_CONTENT` document from `mainTree(Dir)`: an `external_directory`
  allow and an `edit` deny for each main-tree path, then an `edit` allow for the worktree.
- `opencodeAdapter.args` returns the extra environment alongside the argv, and both `Run` and `Start` carry it; a
  worktree session also gets `--standalone`. A main-tree session keeps today's argv and environment.
- Tests pin the batch argv, the start argv, the decoded JSON rules and their order (the worktree allow comes after the
  main-tree deny), and the unchanged main-tree argv for both launch paths.
- By hand in the run worktree, a real OpenCode batch turn read `<main>/.good-vibes/runs/<id>` and
  `<main>/changes/harness-folder-access/design.md`, was refused a write to `<main>/.good-vibes/opencode-probe-main.txt`
  with `Permission denied: edit`, and wrote `opencode-probe-worktree.txt` inside the worktree.
- By hand in a fresh linked worktree, a standalone turn's session was the newest in `opencode session list`, and the
  OpenCode ledger returned its per-model usage and cost.

### Task 6: Docs: add OpenCode's form and its `--standalone` cost to `docs/concepts/implement-sessions.md`.

- The "Folder access" table in `docs/concepts/implement-sessions.md` gains OpenCode's form: `opencode --standalone` with
  its rules in `OPENCODE_CONFIG_CONTENT`.
- A paragraph explains the rule order (external-directory allow, main-tree edit deny, worktree edit allow) and why the
  last matching rule wins.
- The same paragraph names the `--standalone` cost: a private server starts per session because the shared service never
  sees the client's environment, while the turn's usage still reaches `opencode_ledger`.
- The table's Claude and agy rows now start their code span with the binary, and the `--add-dir` mention is plain prose,
  clearing the phase 1 `names-flags` errors that `good-vibes check harness-folder-access` reported.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: the spare is adopted when its "start command" matches, and `Env` is now part of that command. The dashboard attach text is unchanged. (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: it covers Herdr setup, telemetry, and warm spares. The `env` prefix is internal to the runner's `hc run` call, and OpenCode's newest-session usage lookup still holds with `--standalone`. (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — still true: the saved run record and read model are unchanged. The dashboard edit only passes `Env` to the attach command. (claude@claude-sonnet-5-5)
