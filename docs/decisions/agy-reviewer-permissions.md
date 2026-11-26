---
id: adr-agy-reviewer-permissions
title: Fix Antigravity reviewer permission blocks and Herdr blocked sends
type: decision
summary: Map `edit` permissions in the Antigravity harness adapter to `--mode accept-edits`, matching Claude Code's `acceptEdits` behavior while keeping `read-only` on `--mode plan` and `yolo` on `--dangerously-skip-permissions`.
area: agents
replaces: [adr-herdr-app]
closed: "2026-11-03"
---

# Fix Antigravity reviewer permission blocks and Herdr blocked sends

## Context

Orchestrated runs that use Antigravity (`agy`) for reviewers repeatedly stop with a nested error chain:

```text
good-vibes: run stopped: reviewer 1: reviewer-1: prompt reviewer-1-p8 in gv-r1-p8-a0c6cd:
agent gv-r1-p8-a0c6cd is blocked; answer it, then resume: blocked: t5v is blocked (permission);
transcript: .good-vibes/runs/20261102-210447-fix-security-audit-2/review-p8-r1-1.log
```

In parallel phase groups, this also prevents reviewers across lanes from running in parallel: as soon as the first lane
finishes its tasks and starts its `agy` reviewer, that reviewer immediately blocks on a permission prompt and halts the
entire group before other lanes can review.

Three bugs cause this failure:

1. **Antigravity sessions omit `--mode accept-edits` under `edit` permissions.** Unlike the Claude adapter (which passes
   `--permission-mode acceptEdits`), the Antigravity adapter passes no mode flag when `permissions = "edit"`. Every
   orchestrated `agy` worker or reviewer starts in default interactive confirmation mode and blocks on a permission
   prompt when trusting a new lane worktree or writing its verdict file in `.good-vibes/runs/<id>/`.
2. **Reviewer turns ignore `implement.permissions = "yolo"`.** Worker turns check `implement.permissions` and pass
   `yolo` when configured, but reviewer turns hardcode `edit` permissions. Even opting into `permissions = "yolo"`
   leaves reviewers without `--dangerously-skip-permissions`.
3. **A `blocked` refusal from `hc send` fails as a raw error instead of a resumable block.** When `hc run --bg` starts
   an agent, the immediate `hc get` check can run before the agent finishes booting and reports its startup or
   permission dialog. Milliseconds later, `hc send --wait` sees the dialog and exits with `error.kind = "blocked"`. The
   Herdr core runner treats that refusal as a hard error instead of an unprompted block
   (`Blocked: true, Prompted: false`), producing a six-layer wrapped error string and skipping the normal blocked-agent
   state tracking.

## Goals and non-goals

**Goals:**

- Pass `--mode accept-edits` to `agy` when `permissions = "edit"` so orchestrated Antigravity workers and reviewers can
  write files in the worktree (including review verdict files) without blocking on file-edit permission prompts.
- Honor `implement.permissions = "yolo"` on reviewer turns the same way worker turns do.
- Treat `hc send` `blocked` refusals and pre-prompt `blocked` agent states in the Herdr runner as clean
  `Blocked: true, Prompted: false` results so the run records a clean stop reason and sends the prompt on resume once
  the dialog is answered.

**Success looks like:** Antigravity reviewers in sequential and parallel runs write their verdict files and finish
without permission blocks, `permissions = "yolo"` applies to both workers and reviewers, and any genuine startup or
permission dialog before a prompt is sent stops the run cleanly as a resumable blocked turn.

**Non-goals:**

- Changing the read-only worktree check that resets and stops a run if a reviewer modifies tracked project files.
- Changing `review_cadence` defaults (`phase` vs `task`).
- Redesigning the Herdr panel UI (covered by `herdr-panel-redesign`).

## Decision

Map `edit` permissions in the Antigravity harness adapter to `--mode accept-edits`, matching Claude Code's `acceptEdits`
behavior while keeping `read-only` on `--mode plan` and `yolo` on `--dangerously-skip-permissions`. Share the lane's
permission helper between worker and reviewer turns so `implement.permissions = "yolo"` reaches reviewers as well, while
the post-review git tree check continues to enforce that reviewers only write their untracked verdict file.

In the Herdr runner, treat an agent that is already `blocked` before a prompt or refuses `hc send` with
`kind = "blocked"` as a normal unprompted block (`Blocked: true, Prompted: false`) rather than a fatal error. That gives
every blocked dialog one consistent stop message and ensures resuming after answering the dialog submits the turn's
prompt.

## Consequences

- `agy` workers and reviewers now start with `--mode accept-edits` under the default `edit` permissions, so they no
  longer block on file-edit prompts while writing worktree files or review verdicts. Read-only reviewers stay on
  `--mode plan`; yolo stays on `--dangerously-skip-permissions`.
- `implement.permissions = "yolo"` reaches reviewers as well as the worker, and the startup warning names both. The
  post-review tree check still resets any reviewer edit outside `.good-vibes/`, so the wider permission flags do not
  weaken the read-only enforcement.
- Pre-prompt blocks in the Herdr desktop runner are ordinary `Blocked: true, Prompted: false` results. A run stopped by
  a startup or permission dialog records a clean stop reason, and after a person answers, the resume sends the prompt
  once instead of failing with a deeply wrapped error.
- Harder: blocked-versus-prompted now depends on whether `hc send` refused the prompt or accepted it. A sentinel carries
  that distinction, so any future runner host must preserve it rather than collapse both cases into one error.

## Alternatives considered

- Passing `--mode accept-edits` only to interactive sessions was rejected. Both the batch `agy prompt` path and the
  Herdr interactive path build their flags through `agyPermissionArgs`, and both need the mode.
- Hardcoding reviewer permissions to `Edit` was rejected. It silently ignored the project's `yolo` opt-in; sharing the
  worker permission helper keeps one source of truth.
- Treating an `hc send` blocked refusal as a fatal error, or returning a blocked agent without a prompted flag, was
  rejected. Both lose whether the prompt reached the agent, which is exactly what resume uses to decide whether to send
  it again.
- Treating a dialog that appears while an earlier turn is settling as a resumable unprompted block was rejected. The
  Herdr guide says that case stops the run, and the change kept that rule.

## Implementation notes

- The design named a `TestAGYCommand` that does not exist; batch coverage lives in `TestAgy` and the added
  `TestAgyBatchEdit`. The design's `agyPermissionArgs(mode, permissions)` sketch also did not match the code, where
  `ReadOnly` is a permission and the helper takes only permissions.
- A blocked agent found before prompting is handled in the shared role adapter, so the legacy multiplexer gets the same
  unprompted-block result as the desktop runner. Only the `hc send` refusal needed runner-core-specific handling.
- A dialog that appears while an earlier turn settles still produces an error and stops the run. Only blocks seen before
  the turn's prompt become resumable unprompted blocks.
- `docs/decisions/herdr-app.md` still records the old decision that a blocked `hc send` refusal is an error. That ADR
  describes past behavior and was left in place; this change supersedes that point.

## Follow-ups

None.
