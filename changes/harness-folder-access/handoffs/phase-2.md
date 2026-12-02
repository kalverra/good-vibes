# Phase 2: Phase 2: Grant OpenCode read access through injected config

## Done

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

## Deviations

### Task 5

The worktree `edit` allow is emitted for both the given absolute path and its symlink-resolved form, matching the two
forms `mainTree` already returns for the main tree. On macOS a worktree under `/var` may be seen as `/private/var`, and
the deny for the resolved main path would otherwise win for the unresolved worktree path. The design's intent holds; the
JSON carries one extra allow rule when the two spellings differ.

## Open issues

### Task 4

None. No adapter sets `Env` yet; the OpenCode grant is the next task and is the first caller.

### Task 5

This machine's managed config at `/Library/Application Support/opencode/opencode.json` is loaded after
`OPENCODE_CONFIG_CONTENT` and has `external_directory: * ask`. For a path OpenCode classifies as external, that ask
outranks the injected allow. A real run worktree is inside the main tree, which OpenCode treats as the project root, so
the main-tree reads are not external and the by-hand check passed. A repository reached through a symlinked path (a temp
folder under `/var`, for example) can still prompt on a main-tree read. This is the design's "harness ignores the rule"
risk, not damage.

`good-vibes check harness-folder-access` still reports `names-flags` errors for `--settings` and `--add-dir` in
`docs/concepts/implement-sessions.md`, left by the phase 1 docs task. The gate's `docs lint` check passes, so this task
did not touch it. The docs task should reword those spans or extend the flags vocabulary.

### Task 6

The docs still do not mention that a managed OpenCode config loaded after `OPENCODE_CONFIG_CONTENT` can outrank the
injected `external_directory` allow for a path OpenCode deems external. Task 5 recorded this as the design's "harness
ignores the rule" risk, which is a prompt rather than damage. Worth a line if a real user hits it.

## Next-phase notes

### Task 4

- Build the OpenCode grant as `Command{Env: []string{"OPENCODE_CONFIG_CONTENT=" + document}}` in `Start` and the same
  in the `invocation` passed to `run`; the env plumbing reaches both paths already.
- The spare spec compares `Env` with `slices.Equal`, so a document that differs only in path order still counts as a
  mismatch. Keep the document deterministic to avoid needless spare discards.

### Task 5

- The docs task should add OpenCode's `--standalone` plus `OPENCODE_CONFIG_CONTENT` form to the "Folder access" table,
  and mention that a standalone session starts a private server.
- Keep the rule order: every main-tree edit deny must come before the worktree edit allow, because OpenCode takes the
  last matching rule.
- `opencodeGrant` reuses `opencodePathForms`, which returns the given and resolved worktree paths; keep the document
  deterministic so the warm spare's `Env` comparison does not discard spares needlessly.

### Task 6

- The section now lists all four adapters, so a later harness grant only adds a row and a note.
- Keep flag spans from starting with `--` alone; the `flags` vocabulary only knows good-vibes CLI flags, so write
  `claude --settings` or plain prose instead.

## Files touched

- `docs/concepts/implement-sessions.md`
- `internal/harness/exec.go`
- `internal/harness/exec_test.go`
- `internal/harness/harness.go`
- `internal/harness/harness_test.go`
- `internal/harness/opencode.go`
- `internal/runner/core.go`
- `internal/runner/core_test.go`
- `internal/runner/runner_test.go`
- `internal/runner/warm.go`
- `internal/runner/warm_test.go`
- `internal/tui/dashboard.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: markdown 0s, docs 200ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
