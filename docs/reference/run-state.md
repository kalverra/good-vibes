---
id: run-state
title: Run state
type: reference
summary: The saved run record, its blocker fields, and the one read model every run view uses.
tags: [orchestrate, runview, feed, blocker, resume, pair]
related: [orchestrated-runs, herdr, commands]
covers:
  - internal/orchestrate
  - internal/runview
  - internal/feed
  - internal/watch
  - internal/tui/dashboard.go
  - internal/tui/dashboard_events.go
  - internal/tui/dashboard_render.go
  - internal/tui/report.go
---

# Run state

An orchestrated run saves its position, conversations, budgets, checkpoints, and usage in
`.good-vibes/runs/<id>/state.json`. A resume reads that record, so a config edit never changes a run already in flight.
The [orchestrated runs](../concepts/orchestrated-runs.md) concept describes the loop; this page names the saved fields
the views read.

## The cursor

The sequential lane embeds one `Cursor` in the run record. A parallel group gives each lane its own cursor, with the
same fields plus the lane's branch, worktree, and status. The cursor holds:

- `phase`, `task`, and `task_text`, the position the lane will run next;
- `round`, `attempt`, `verify_fails`, `no_change`, and the other loop budgets;
- `step`, the turn in progress or the step a stop interrupted;
- `sessions`, the harness conversation for each role;
- `checks`, the last verify rows; and
- `checkpoints`, the hidden refs that hold approved work.

`no_change` counts fix turns in a row after a failed gate that changed nothing in the worktree. A changed turn or a
passing gate zeroes it; two in a row stop the run, and a resume starts it at zero.

## Commands

A hosted OpenCode turn reports the shell commands it ran. The run saves the slowest of them in a `commands` array on the
run record, so the summary and the views can show where command time went:

| Field | Meaning |
|---|---|
| `command` | The command after normalization: a leading `cd <dir> &&` is dropped, the text is cut at the first pipe, `2>&1`, or `;`, and space collapses. |
| `kind` | `test`, `build`, `lint`, or `other`, from the command's leading words. |
| `check` | The name of a configured gate check whose full `run` is exactly this command. Empty for a narrower run, including a check's `quick` form. |
| `count` | How many times the run executed this command. |
| `duration_ms` | Total tool run time across those executions. |

Equal normalized commands merge, and the array keeps at most the 30 slowest by total time. A harness without a command
log, a headless run, and a run saved before the field have no `commands` array, so an older record loads and renders
unchanged.

## Gate checks

Every gate the run runs tallies its per-check outcome in a `gate_checks` array on the run record. The summary uses it to
compare a turn's raw command with the gate's whole-run work, because the lane's `checks` rows keep only the last verify:

| Field | Meaning |
|---|---|
| `name` | The configured check's name. |
| `runs` | How many gates ran the check live. |
| `reused` | How many gates took a saved pass instead of running it. |
| `duration_ms` | Total live run time across those runs. |

A skipped check adds nothing. A run saved before the field has no `gate_checks` array, so an older record loads and
renders unchanged.

## Final review rounds

`final_reviews` counts the final review rounds a run has started. It numbers each round's verdicts, doc re-ask files,
logs, prompts, and diff packets as `final-review-r<k>-<n>`, where `k` is the count and `n` is the reviewer. Unlike the
gate's `round`, which a resume or a resync resets, the count only grows, so an earlier round's files stay on disk and
`runview` can pick the newest verdict. A run saved before the field has no `final_reviews` and starts at 0; its earlier
verdicts kept the legacy `final-review-<n>.md` name and still load.

## The pair

A new run can start from a **pair**: one worker and its reviewers for the whole run. The run saves the pair it used in a
`pair` record, so `status`, `--print`, and a resume report the same lineup even after config changes. The record holds:

| Field | Meaning |
|---|---|
| `name` | The configured pair name. Empty when a person edited the lineup on the start screen or a suggestion supplied it. |
| `worker` | The worker role. |
| `reviewers` | The reviewer roles. |
| `rating` | The change's pair rating, the higher of its effective complexity and risk. Empty when the change has no ratings. |
| `source` | Where the pair came from: `flag` (`--pair`), `profile` (the selected profile's `pair`), `config` (`implement.rating_pairs`), `history` (one of up to three used lineups from the newest 50 runs; the screen labels it `used`), `suggested` (ranked from installed models), or `edited` (a run-wide edit on the start screen). |

A run with no `pair` record used the plain `implement.worker` and `implement.reviewers`. Runs saved before pairs existed
have no record; a resume keeps their saved roster and final lineup. A run-wide edit on the start screen replaces the
record with the edited worker and reviewers and sets `source` to `edited`. Editing one phase leaves the record alone.

## Base and the sync stage

`base` is the commit the run's checkpoints and diffs build on. It starts at the commit that cut the worktree.
`base_branch` names the branch to compare with and land on; it is empty for a detached HEAD. A base sync moves `base`
forward, so final verify, final review, close prep, and the replayed branch all measure from the new base instead of the
one the run started on.

Before the final gate, the gate's first stage is `sync`. It compares `base` with the base branch's tip. When the ship
recipe has a `pr` step, it fetches the remote branch first and uses the remote-tracking tip; a failed fetch warns and
keeps the local ref. If the tip is already an ancestor of `base`, the stage does nothing and moves to `verify`.

Otherwise the runner merges the run tree with `git merge-tree`, which writes zdiff3 conflict markers. It rebases every
checkpoint tree with the same three-way merge, chains the copies from the new tip under new hidden refs, and leaves the
old refs for inspection. It then resets the worktree to the merged tree and moves `base`. A real-commit run replays the
rebased checkpoints from the new base, so the branch stays linear and no base change is reverted.

`sync` records one sync:

| Field | Meaning |
|---|---|
| `from` | The run base before the sync. |
| `to` | The base branch tip the run moved onto. |
| `at` | When the sync finished, in RFC 3339. |
| `folded` | Checkpoints from the first conflicting one onward. They fold into the `sync` checkpoint an integration round saves. |
| `problem` | The conflict the integration round must resolve. It names the hand-written files and saves the derived paths the worker leaves alone. A resume continues the round instead of repeating the merge. |
| `resolved` | Files the sync resolved. |

The final gate stages are `sync`, `verify`, `fix`, `review`, and `approved`. A resume re-enters the saved stage,
including `sync`. A conflict in a hand-written file writes the conflicted tree into the run worktree, saves the folded
checkpoints and the problem, and runs one integration round. A conflict only in derived files regenerates them and
spends no round. A stop inside that round keeps `problem`, so a resume continues it. An approved round rebases the clean
prefix, saves the `sync` checkpoint that holds the folded trees, records the resolved files, and moves `base`. A
checkpoint-only conflict whose run tree merged cleanly folds without a worker turn.

A finished run saves `resync` when the base moves again before it ships. The run reopens its worktree from the branch,
runs the same sync and integration round, runs the final verify on the synced tree, and then replays and removes the
worktree. A stop keeps the stage at `resync`, so a resume continues the sync or the verify. Ship retries the stage once
if the base moves again while it syncs, then falls back to the landing screen.

## Conflict forecast

After each checkpoint except a base sync, the runner compares the checkpoint's tree with the base branch's local tip
using `git merge-tree` in name-only mode. A re-snapshot, such as a phase handoff folding into the phase's last
checkpoint, makes a new newest tree, so it refreshes the forecast too. A base sync clears `forecast` instead of
refreshing it, because the run then sits on the new tip. The result is saved as `forecast`:

| Field | Meaning |
|---|---|
| `base_tip` | The base branch tip the checkpoint was compared with. |
| `conflicts` | The repo-relative files that would conflict. Derived files the binary regenerates are left out. Omitted when clean. |
| `at` | When the forecast ran, in RFC 3339. |

A clean forecast has no `conflicts` and every view draws nothing. A conflict forecast reads
`⚠ conflicts with main in 2 files: a.go, b.go` as a `forecast` line in `status` and `watch`, and on the panel's run card
in the warning tone. The feed carries the same saved value as `run.forecast`.

The forecast touches no worktree and fetches nothing, so it costs one local merge and never changes the run. It is a
warning, not the [base sync](#base-and-the-sync-stage): the sync is what really merges the base before the final gate.

## Pending and blocker

Two separate fields describe a turn that waits for a person:

| Field | Meaning |
|---|---|
| `pending` | The role whose prompt is already in flight. A resume settles that turn instead of sending the prompt again. |
| `blocker` | Who needs a person, where the agent is, and what the person must answer. |

A blocker holds `role`, the lane-local name such as `worker` or `reviewer-2`; `agent`, the hosted agent name when one
exists; `question`; and an optional `remedy`. Phase, task, step, lane, change, and run id stay on the cursor and run, so
a blocker does not duplicate them on disk.

Every turn's prompt includes an `## If you need a person` section and an absolute request path inside the lane's
worktree, such as `.good-vibes/runs/<id>/blockers/worker-p1-t1-a1.json`. A hosted turn also names a done file under
`.good-vibes/runs/<id>/turns/` for the agent to write when its work is finished. A valid request marks the turn blocked
even when a headless harness exited cleanly. The binary reads and consumes the file, so a resume cannot apply the same
request twice. A repeated hosted block without a new request keeps the saved question and remedy and refreshes the agent
name. A successful unblocked turn clears both markers; an unblocked turn that later fails a check or exits nonzero
clears the blocker but leaves `pending` alone. A phase boundary drops a stale `worker` pending marker and its blocker
left by a handoff turn an older binary stopped on, because the binary assembles the handoff itself now. A close-out turn
is the exception: its markers stay so a resume settles it instead of sending the prompt again.

## The one read model

`runview` resolves the blocker once for every reader:

- a sequential run uses its cursor's blocker;
- a parallel group uses the first blocked lane in design order and adds that lane's `-p<n>` suffix to the role; and
- a run with only `pending` and a stop reason keeps the old fallback and resolves no blocker.

`status`, the stopped-run report, `watch`, the dashboard, and the status feed render that answer. The Herdr multiplexer
adds `open: herdr agent focus <agent>`; the desktop app leaves opening to the panel's **Open** action. A view never
parses the stop reason to recover a role.

## The feed

The status feed carries the same blocker on the run and on each lane. The field is optional, and the feed `version` does
not change because an older panel ignores an unknown field:

```json
{
  "status": "stopped",
  "pending": "worker-p1",
  "blocker": {
    "role": "worker-p1",
    "agent": "herdr-panel-worker-phase1",
    "question": "Should this deploy to staging?",
    "remedy": "Answer, then resume.",
    "lane": 1,
    "phase": 1,
    "task": 1,
    "step": "task"
  }
}
```

`lane` is omitted for the sequential lane. `phase`, `task`, and `step` come from the blocking cursor. A run that saved
no blocker omits the field, so a reader keeps the `pending` and `stop_reason` fallback. See the
[command reference](commands.md) for the rest of the run record.
