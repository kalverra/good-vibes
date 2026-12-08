---
id: run-state
title: Run state
type: reference
summary: The saved run record, its blocker fields, and the one read model every run view uses.
tags: [orchestrate, runview, feed, blocker, hold, resume, pair]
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
generated: true
---

# Run state

<!-- good-vibes:generated run-state -->
An orchestrated run saves its position, conversations, budgets, checkpoints, and usage in
`.good-vibes/runs/<id>/state.json`. A resume reads that record, so a config edit never changes a run already in flight.
The [orchestrated runs](../concepts/orchestrated-runs.md) concept describes the loop; this page names the saved fields
the views read.

## The cursor

The sequential lane embeds one `Cursor` in the run record. A parallel group gives each lane its own cursor, with the
same fields plus the lane's branch, worktree, and status. The cursor holds:

| Field | Meaning |
|---|---|
| `phase` | Phase is the 1-based phase the lane will run next. |
| `task` | Task is the 1-based task the lane will run next. |
| `task_text` | TaskText is the normalized text the task had when the lane started it. A changed text stops the run instead of ticking a moving target. |
| `round` | Round counts reviewer rejections at the current task or phase review, starting at 1. A gate failure does not spend a round. |
| `attempt` | Attempt is the worker turn at the current task or phase review. It names the logs, so no step overwrites another step's transcript. |
| `verify_fails` | VerifyFails is how many gate failures in a row the loop has seen. A passing gate resets it. |
| `verify_total` | VerifyTotal counts gate failures in this phase, including ones a later turn fixed. The handoff run log reports it. |
| `last_failure` | LastFailure is the fingerprint of the last failed gate run. |
| `repeats` | Repeats counts failures in a row with the same fingerprint. The first failure in a series sets it to 1. |
| `no_change` | NoChange counts fix turns in a row that changed nothing in the worktree. A changed turn or a passing gate resets it. |
| `phase_review` | PhaseReview is true while a phase review issue waits for its fix turn. A resume starts at that fix turn instead of repeating a task. |
| `note_asked` | NoteAsked is true once the binary has spent this task's one note-fix turn. It is cleared on approval and does not count against the round or gate budgets. |
| `verify` | Verify is the last recorded verify result: "passed" or "failed: <reason>". |
| `checks` | Checks are the last verify's rows, one per configured check. They stay after the verify ends, so the last result shows until the next one starts. |
| `step` | Step is the kind of turn this lane is running now, or the stop point when the run stopped mid-turn. Checkpointing the task or phase clears it. It lets a board show live work without reading the harness prompt. |
| `sessions` | Sessions holds the worker and reviewer session ids by role. |
| `pending` | Pending is the role whose turn was blocked when the lane stopped. A resume settles that turn instead of sending its prompt again. |
| `blocker` | Blocker says who needs a person and what they must answer. It is saved for prompted and unprompted blocks, and cleared by an unblocked turn. |
| `hold` | Hold says the lane is waiting in place instead of stopping. It is nil outside a hold and cleared when the hold ends. |
| `checkpoints` | Checkpoints are the lane's hidden refs. For a group lane they are private and carry p<n> in each ref path. |
| `in_flight` | InFlight is the usage a task has gathered since it started. It is cleared when the work checkpoints, so state.json shows live turns before approval and role totals after. |
| `nits` | Nits is kept so an older state file still loads its saved notes. New runs write nothing here; reviewer findings live in Issue lists or summaries. |
| `hand_runs` | HandRuns are the slow configured-check commands the last worker turn ran by hand. The next worker prompt names them and clears the field, so a resume between turns still nudges and a parallel lane nudges only its own worker. |
| `review` | Review is the active task or phase review's cumulative history. It is nil at the first round, outside a review, and after approval. A resume keeps it, so a fresh reviewer session still starts in follow-up mode. |
| `follow_ups` | FollowUps are the task and phase review findings this lane deferred past its late-round cutoff. The close-out and summary list them. They stay for the whole lane, so a phase boundary does not clear them. |

`no_change` counts fix turns in a row after a failed gate that changed nothing in the worktree. A changed turn or a
passing gate zeroes it; two in a row stop the run, and a resume starts it at zero.

## Commands

A hosted OpenCode turn reports the shell commands it ran. The run saves the slowest of them in a `commands` array on the
run record, so the summary and the views can show where command time went:

| Field | Meaning |
|---|---|
| `command` | Command is the normalized command text: a leading `cd <dir> &&` is dropped, the text is cut at the first pipe, `2>&1`, or `;`, and space collapses. |
| `kind` | Kind is `test`, `build`, `lint`, or `other`, from the command's leading words. |
| `check` | Check names the configured gate check whose full `run` is exactly this command. It is empty for a narrower run, including a check's `quick` form. |
| `count` | Count is how many times the run executed this command. |
| `duration_ms` | DurationMS is the total tool run time across those executions. |

Equal normalized commands merge, and the array keeps at most the 30 slowest by total time. A harness without a command
log, a headless run, and a run saved before the field have no `commands` array, so an older record loads and renders
unchanged.

## Gate checks

Every gate the run runs tallies its per-check outcome in a `gate_checks` array on the run record. The summary uses it to
compare a turn's raw command with the gate's whole-run work, because the lane's `checks` rows keep only the last verify:

| Field | Meaning |
|---|---|
| `name` | Name is the configured check's name. |
| `runs` | Runs is how many gates ran the check live. |
| `reused` | Reused is how many gates took a saved pass instead of running it. |
| `duration_ms` | DurationMS is the total live run time across those runs. |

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
| `name` | Name is the configured pair name. It is empty when a person edited the lineup on the start screen or a suggestion supplied it. |
| `worker` | Worker is the worker role. |
| `reviewers` | Reviewers are the reviewer roles. |
| `rating` | Rating is the change's pair rating, the higher of its effective complexity and risk. It is empty when the change has no ratings. |
| `source` | Source is where the pair came from: `flag` (`--pair`), `profile` (the selected profile's `pair`), `config` (`implement.rating_pairs`), `history` (one of up to three used lineups from the newest 50 runs; the screen labels it `used`), `suggested` (ranked from installed models), or `edited` (a run-wide edit on the start screen). |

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
| `from` | From is the run base before the sync. |
| `to` | To is the base branch tip the run moved onto. |
| `at` | At is when the sync finished, in RFC 3339. |
| `folded` | Folded names the checkpoints from the first conflicting one onward, in run order. They fold into the `sync` checkpoint an integration round saves. |
| `problem` | Problem is the conflict the integration round must resolve. It names the hand-written files and saves the derived paths the worker leaves alone. A resume continues the round instead of repeating the merge. |
| `resolved` | Resolved lists the files an integration round resolved. |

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
| `base_tip` | BaseTip is the base branch tip the checkpoint was compared with. |
| `conflicts` | Conflicts lists the repo-relative files that would conflict. |
| `at` | At is when the forecast ran, in RFC 3339. |

A clean forecast has no `conflicts` and every view draws nothing. A conflict forecast reads
`⚠ conflicts with main in 2 files: a.go, b.go` as a `forecast` line in `status` and `watch`, and on the panel's run card
in the warning tone. The feed carries the same saved value as `run.forecast`.

The forecast touches no worktree and fetches nothing, so it costs one local merge and never changes the run. It is a
warning, not the [base sync](#base-and-the-sync-stage): the sync is what really merges the base before the final gate.

## Pending and blocker

Two separate fields describe a turn that waits for a person:

`pending` names the role whose prompt is already in flight. A resume settles that turn instead of sending the prompt
again. `blocker` says who needs a person, where the agent is, and what the person must answer:

| Field | Meaning |
|---|---|
| `role` | Role is the lane-local role, such as worker or reviewer-2. |
| `agent` | Agent names the hosted agent or pane, when one exists. |
| `question` | Question is the decision or missing information the agent named. |
| `remedy` | Remedy is an optional concrete next action. |

A failed `each_turn` pre-check also saves a `worker` blocker before its turn, with the readiness report as the
`question` and the configured remedy as the `remedy`; no `pending` is set because the prompt never started.

Every turn's prompt includes an `## If you need a person` section and an absolute request path inside the lane's
worktree, such as `.good-vibes/runs/<id>/blockers/worker-p1-t1-a1.json`. A hosted turn also names a done file under
`.good-vibes/runs/<id>/turns/` for the agent to write when its work is finished. A valid request marks the turn blocked
even when a headless harness exited cleanly. A hosted request is a `question` hold: the person answers in the pane, the
new turn settles, and the request path is read again, so a second question keeps the hold. A headless request still
stops at once, because no live session can take an answer. The binary reads and consumes the file, so a resume cannot
apply the same request twice. A repeated hosted block without a new request keeps the saved question and remedy and
refreshes the agent name. A successful unblocked turn clears both markers; an unblocked turn that later fails a check or
exits nonzero clears the blocker but leaves `pending` alone. A phase boundary drops a stale `worker` pending marker and
its blocker left by a handoff turn an older binary stopped on, because the binary assembles the handoff itself now. A
close-out turn is the exception: its markers stay so a resume settles it instead of sending the prompt again.

## Holding in place

A hosted turn blocked in its pane or a failed `each_turn` pre-check does not stop the run; the lane holds. The cursor
saves `hold` beside `pending` and `blocker`, so a view can tell a running wait from a stop. `kind` is `blocked`,
`question`, `pre-check`, or `retry`; `since` and `until` bound the wait; `try` and `of` name a retry's place in its
budget; `check` names the failing check a pre-check hold re-runs.

Run status stays `running` while a lane holds. The lane waits until the agent clears or the pre-check passes, the hold
deadline passes, the run deadline passes, or another lane stops the run. A pre-check hold re-runs its checks every
`implement.wait.poll`. Then the lane runs the same turn again through `pending`, so a prompted turn settles instead of
sending its prompt twice. A `question` hold instead settles the new turn the person's answer started. A turn that blocks
again stays in the same hold under the first deadline. A hold that ends in a stop leaves the `blocker` and `pending` a
stop saves today and clears `hold`; a resume clears a stale `hold` on load, because the process that waited is gone.
`implement.wait.timeout = "0s"` turns every hold back into that stop.

## The one read model

`runview` resolves the blocker once for every reader:

- a sequential run uses its cursor's blocker;
- a parallel group uses the first blocked lane in design order and adds that lane's `-p<n>` suffix to the role; and
- a run with only `pending` and a stop reason keeps the old fallback and resolves no blocker.

`status`, the stopped-run report, `watch`, the dashboard, and the status feed render that answer. The Herdr multiplexer
adds `open: herdr agent focus <agent>`; the desktop app leaves opening to the panel's **Open** action. A view never
parses the stop reason to recover a role.

A live lane hold is resolved beside the blocker, and the view words its heading and recovery by kind:

| Kind | Heading | Recovery |
|---|---|---|
| `blocked` or `question` | `<role> needs you · waiting 2m, gives up at 16:40` | Open the agent; the run continues by itself. |
| `pre-check` | `pre-check <name> failed · rechecking, gives up at 16:40` | the blocker's remedy |
| `retry` | `transient failure · retry 2/3 at 16:21` | none |

`runview` carries the hold on the blocker that shares its cursor and as the view's `Hold`, which is set while a lane
waits. A retry saves no blocker, so its heading comes from the hold alone. A hold past its `until` reads as a stop:
every view falls back to the saved blocker's stopped wording and offers resume, because the process that waited is gone.

## The feed

The status feed carries the same blocker on the run and on each lane, the first live blocked, question, or pre-check
hold in lane order, or the first live retry when no lane needs a person, and `hold_expired` when a saved hold outlived
its deadline. The fields are optional, and the feed `version` does not change because an older panel ignores an unknown
field:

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

`lane` is omitted for the sequential lane. `phase`, `task`, and `step` come from the blocking cursor. A live blocker
carries `hold` while the lane waits in place:

```json
{"hold": {"kind": "blocked", "since": "2026-11-02T15:10:00Z", "until": "2026-11-02T15:40:00Z"}}
```

`hold` names the kind, the wait's bounds, a retry's try and budget, and a pre-check's failing check. A run-level `hold`
also names the `lane` and `role` that own it when a blocker exists, so a reader never pairs it with another lane's
blocker. A retry saves no blocker, so a run-level retry carries only its wait and try budget. An older panel ignores the
unknown fields. A run that saved no blocker omits the field, so a reader keeps the `pending` and `stop_reason` fallback.
See the [command reference](commands.md) for the rest of the run record.

## Status feed

`status --json` prints the machine-readable feed the Herdr panel reads, and `status <slug> --json` prints one change.
The document has a schema `version`, the absolute `project` path, and a `changes` list. Each change carries its title,
status, `accepted`, task progress overall and per phase, absolute paths for the proposal, design, and latest handoff,
`depends_on` (`slug`, `state`, `met` from the main tree), `waiting`, and its newest run including parallel lanes. A
change also carries `complexity` and `risk` (max across phases, else proposal), omitting unrated axes; phases and
uniform segments carry `complexity`, `complexity_reason`, `risk`, and `risk_reason` (levels `low`, `medium`, `high`). A
stopped run in a spent final review also carries `accept_findings`, the exact command that accepts its open findings as
follow-ups. Unreadable changes carry an `error` string without failing the command. `version` bumps on breaking changes
and a reader must refuse an unknown version.

```json
{
  "version": 9,
  "project": "/abs/project",
  "changes": [{
    "slug": "herdr-panel", "title": "A good-vibes panel", "status": "implementing",
    "accepted": true, "tasks_done": 5, "tasks_total": 12,
    "complexity": "medium", "risk": "low",
    "depends_on": [{ "slug": "status-feed", "state": "done", "met": true }], "waiting": false,
    "phases": [{
      "number": 1, "name": "Phase 1: Feed", "tasks_done": 2, "tasks_total": 2,
      "state": "done",
      "complexity": "medium", "complexity_reason": "(the store and the handler share one model)",
      "risk": "low", "risk_reason": "(unit-tested feed serializer)",
      "usage": {"duration_seconds": 600, "cost_usd": 0.18, "has_cost": true,
                "input_tokens": 240000, "fresh_input_tokens": 150000, "output_tokens": 18000,
                "cache_read_tokens": 90000, "cache_write_tokens": 0, "cache_hit_rate": 0.375},
      "cost_per_task": 0.09,
      "tasks": [
        {"number": 1, "text": "Add the feed", "state": "done",
         "usage": {"duration_seconds": 300, "cost_usd": 0.09, "has_cost": true,
                   "input_tokens": 120000, "fresh_input_tokens": 75000, "output_tokens": 9000,
                   "cache_read_tokens": 45000, "cache_write_tokens": 0, "cache_hit_rate": 0.375}},
        {"number": 2, "text": "Docs: update the status JSON", "state": "working",
         "lane": 1, "round": 2, "blocked": false}
      ],
      "activity": null,
      "roles": [{
        "role": "worker", "harness": "claude", "model": "sonnet", "team": "p1",
        "usage": {"duration_seconds": 360, "cost_usd": 0.12, "has_cost": true,
                  "input_tokens": 160000, "fresh_input_tokens": 100000, "output_tokens": 12000,
                  "cache_read_tokens": 60000, "cache_write_tokens": 0, "cache_hit_rate": 0.375},
        "cost_share": 1.0, "time_share": 1.0
      }]
    }],
    "segments": [{
      "state": "done", "first": 1, "last": 1, "tasks_done": 2, "tasks_total": 2,
      "unlanded": 0,
      "complexity": "medium", "complexity_reason": "(the store and the handler share one model)",
      "risk": "low", "risk_reason": "(unit-tested feed serializer)",
      "usage": {"duration_seconds": 600, "cost_usd": 0.18, "has_cost": true,
                "input_tokens": 240000, "fresh_input_tokens": 150000, "output_tokens": 18000,
                "cache_read_tokens": 90000, "cache_write_tokens": 0, "cache_hit_rate": 0.375}
    }],
    "files": {"proposal": "/abs/proposal.md", "design": "/abs/design.md", "handoff": null},
    "run": {
      "id": "20261102-150405-herdr-panel", "project": "/abs/project",
      "status": "stopped",
      "stop_reason": "worker needs you: should this deploy to staging?", "pending": "worker-p1",
      "phase": 1, "phase_name": "Phase 1: Feed", "task": 1,
      "task_text": "Add the feed", "round": 1, "max_rounds": 2, "attempt": 1,
      "verify_fails": 0, "max_verify_fails": 5, "verify": "passed",
      "checks": [
        {"name": "lint", "state": "passed", "duration_seconds": 2,
         "log": "/abs/runs/20261102-150405-herdr-panel/verify-p1-t1-a1.log"},
        {"name": "test", "state": "failed", "duration_seconds": 12,
         "tail": "--- FAIL: TestFeed\n    feed_test.go:42: want 3 rows, got 2",
         "log": "/abs/runs/20261102-150405-herdr-panel/verify-p1-t1-a1.log"},
        {"name": "build", "state": "queued", "duration_seconds": 0,
         "log": "/abs/runs/20261102-150405-herdr-panel/verify-p1-t1-a1.log"}
      ],
      "review": {"reviewer": "claude:top", "verdict": "approve",
                 "intent": "Adds the feed and keeps the display seam clean.",
                 "good": ["One loader feeds every view."], "issues": 0,
                 "file": "/abs/review.md"},
      "started": "2026-11-02T15:04:05Z", "updated": "2026-11-02T15:20:00Z",
      "elapsed_seconds": 955,
      "usage": {"duration_seconds": 955, "cost_usd": 0.42, "has_cost": true,
                "input_tokens": 400000, "fresh_input_tokens": 250000, "output_tokens": 30000,
                "cache_read_tokens": 150000, "cache_write_tokens": 0, "cache_hit_rate": 0.375,
                "models": [{"model": "claude-sonnet-4-5", "input_tokens": 300000,
                            "fresh_input_tokens": 190000, "cache_read_tokens": 110000,
                            "cache_write_tokens": 0, "output_tokens": 24000,
                            "cost_usd": 0.3, "has_cost": true},
                           {"model": "gpt-5", "input_tokens": 100000,
                            "fresh_input_tokens": 60000, "cache_read_tokens": 40000,
                            "cache_write_tokens": 0, "output_tokens": 6000,
                            "cost_usd": 0.12, "has_cost": true}]},
      "cost_per_task": 0.084,
      "worktree": "/abs/worktree", "branch": "gv/herdr-panel", "terminal": "t16",
      "wall": {"space": "sp-1", "tab": "tb-1", "run_tab": true},
      "resume": "good-vibes implement herdr-panel --run 20261102-150405-herdr-panel",
      "roles": [{"role": "worker", "harness": "claude", "model": "sonnet", "team": "p1",
                 "usage": {"duration_seconds": 720, "cost_usd": 0.3, "has_cost": true,
                           "input_tokens": 300000, "fresh_input_tokens": 180000,
                           "output_tokens": 24000, "cache_read_tokens": 120000,
                           "cache_write_tokens": 0, "cache_hit_rate": 0.4},
                 "cost_share": 1.0, "time_share": 1.0}],
      "lanes": [{
        "number": 1, "team": "p1", "phase": 1, "phase_name": "Phase 1: Feed",
        "task": 1, "tasks_done": 1, "tasks_total": 2, "task_text": "Add the feed",
        "round": 1, "max_rounds": 2, "attempt": 1,
        "verify_fails": 0, "max_verify_fails": 5,
        "status": "stopped", "verify": "passed",
        "checks": [
          {"name": "lint", "state": "passed", "duration_seconds": 2,
           "log": "/abs/runs/20261102-150405-herdr-panel/verify-p1-t1-a1.log"}
        ],
        "pending": "worker", "worktree": "/abs/worktree-p1", "landed": false,
        "usage": {"duration_seconds": 600, "cost_usd": 0.18, "has_cost": true,
                  "input_tokens": 240000, "fresh_input_tokens": 150000, "output_tokens": 18000,
                  "cache_read_tokens": 90000, "cache_write_tokens": 0, "cache_hit_rate": 0.375},
        "review": {"reviewer": "claude:top", "verdict": "approve",
                   "intent": "Adds the feed and keeps the display seam clean.",
                   "good": ["One loader feeds every view."], "issues": 0,
                   "file": "/abs/review-p1.md"},
        "roles": [{"role": "worker", "harness": "claude", "model": "sonnet", "team": "p1",
                   "usage": {"duration_seconds": 360, "cost_usd": 0.12, "has_cost": true,
                             "input_tokens": 160000, "fresh_input_tokens": 100000,
                             "output_tokens": 12000, "cache_read_tokens": 60000,
                             "cache_write_tokens": 0, "cache_hit_rate": 0.375},
                   "cost_share": 1.0, "time_share": 1.0}]
      }]
    }
  }]
}
```

A run's `review` is null until a reviewer writes a verdict, and `terminal` is null outside the Herdr desktop app. `wall`
holds the Herdr space and tab that show the run's agents, or is null outside the app and when the wall could not be
opened. `run_tab` marks a wall that shares the run terminal's tab; it is absent on an older separate-space wall. Run
spend lives in `usage.cost_usd` as one live total, covering checkpointed work and open in-flight turns.

Each phase carries `state`: `done`, `active`, or `queued`. The binary decides that state and the folding, so every
reader shows the same phase marks. `segments` groups adjacent phases in one state: `done` and `queued` runs become one
segment each, and every `active` phase is its own. A segment holds its `state`, `first` and `last` phase numbers, summed
`tasks_done` and `tasks_total`, the count of `unlanded` lanes, and the summed `usage`.

Each phase also carries `tasks` in design order and `activity`, the phase-level work no single task owns. A task has a
`number`, `text`, and `state`: `done`, `working`, `review`, or `queued`. The task a run or lane cursor points at also
carries its `lane`, `round`, and `blocked` when its pending role waits on a person, and any `usage` it recorded.
`activity` is null unless the run is doing phase-level work; then it carries the `kind` (the saved step: `phase-review`,
`phase-fix`, `handoff`, `handoff-review`, or `integrate`), its `state` (`working` or `review`), `round`, and `blocked`.
The binary decides both from the run's saved step, so a finished run marks no task. The final gate carries its `state`
too: `queued`, `working`, `review`, or `done`. A run also carries `project`, the absolute project folder that owns it,
so a panel can read that project whatever space is active.

`usage` is always present on the run. On a phase, lane, or role it is omitted when every field is zero. It carries
`duration_seconds` of active time, `cost_usd`, `has_cost`, `input_tokens`, `output_tokens`, `cache_read_tokens`, and
`cache_write_tokens`. `fresh_input_tokens` is `input_tokens` minus both cache kinds, floored at zero, and
`cache_hit_rate` is the cache-read fraction of input, or null when input is zero. Input includes cache-read and
cache-write tokens; both are subsets, not extra totals. Only Claude Code reports cache writes; every other harness
reports zero and its writes stay inside fresh input. A Claude 1-hour cache write is priced at its own rate; a 5-minute
write uses the catalog's cache-write rate. `models` lists one row per model with that model's tokens, `cost_usd`, and
`has_cost`, in spend order, and is omitted when the usage records no model. A scope with an unpriced model keeps the
priced models' spend, so its cost is a lower bound. Run usage sums checkpointed work, unlanded lane checkpoints, any
open in-flight window, and the final gate's spend that no checkpoint holds yet. Phase and lane usage stay scoped to that
phase, and a landed lane's source checkpoints are already folded into the run. `cost_per_task` on the run and each phase
is spend per finished task, or null when spend or finished tasks are unknown.

In a parallel group `roles` holds one entry per agent slot per lane: `role` is always the base role (`worker`,
`reviewer-1`) and `team` is the lane's phase marker (`p3`). Each role also carries `cost_share` and `time_share`, that
role's fraction of the summed role spend and time, or zero when its cost or time is unknown. A role entry carries
`effort` (`low` through `max`) only when the role names one; it is absent for the harness default. Run-wide role usage
repeats a role name across lanes, so read a lane's or phase's `roles` when you need one agent's numbers. `lanes` holds
one entry per phase in design order and is `[]` outside a group. Each lane carries its phase number, name, and `team`
marker, the next `task` and its text, the phase's done and total tasks, the round and limit, a status (`pending`,
`running`, `done`, or `stopped`), its own `verify` and `pending` role, its worktree, whether it has `landed`, a `usage`
block, its newest `review`, and the phase's `roles` with per-role usage. A landed lane's worktree is already removed, so
its `worktree` is empty. When a lane waits on an agent, `run.pending` adds the lane suffix (`reviewer-1-p3`) to the base
role so a reader can tell two lanes apart. `resume` is the exact command that continues the run. Older runs without
`roles` or in-flight windows still report checkpoint totals; a missing role split is simply absent.

A run and each lane also carry an optional `blocker` when the turn waits for a person, and that blocker carries a `hold`
while the lane waits in place. See [Run state](#pending-and-blocker) for its fields and the old-run fallback.

`checks` holds one row per configured verify check on the run cursor, each lane, and the final gate. A row carries its
`name`, `state` (`queued`, `running`, `passed`, `failed`, `skipped`, or `canceled`), `duration_seconds`, the last lines
of a failed check's output in `tail`, and the absolute path of the verify log in `log`. A running row's seconds are the
time it has spent so far. A reused pass adds `reused: true` and `reused_from`, the source that recorded it, such as
`gate` or `agent p2 t3`, and keeps the original `duration_seconds`. `canceled` is a running row read while the run is
not running, so a crash mid-check does not show a check running forever; it is never saved.
<!-- good-vibes:end run-state -->
