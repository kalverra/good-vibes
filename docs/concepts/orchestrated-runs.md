---
id: orchestrated-runs
title: Orchestrated runs
type: concept
summary: A style and optional profile run a worker and reviewers through a change in a worktree, while the binary owns verification, checkpoints, usage accounting, resume, landing parallel lanes, and the final gate.
tags: [implement, profiles, reviewers, checkpoints, worktree, dashboard, parallel, final-gate, herdr, telemetry]
related: [implement-sessions, change-lifecycle]
covers:
  - internal/orchestrate
  - internal/runner
  - internal/runview
  - internal/feed
  - internal/gate
  - internal/gitx
  - internal/herdr
  - internal/publish
  - internal/ship
  - internal/tui/dashboard.go
  - internal/tui/dashboard_events.go
  - internal/tui/dashboard_render.go
  - internal/tui/form.go
  - internal/tui/inline.go
  - internal/tui/land.go
  - internal/tui/preview.go
  - internal/tui/sparkline.go
  - internal/tui/styles.go
  - internal/watch
budget:
  max_lines: 1365
  max_spans_per_100_lines: 70
  extra_fences: [toml, sh, markdown]
  reason: The run loop has many knobs and no reference doc yet; the gv-fix gate step, the diff-packet layout, the saved prompt, the worker working set, the per-turn pre-check stop, recipe readiness checks, pair warnings, the checkpoint kinds, the command log, the time ledger buckets, the derived-file conflict handling for landing and sync, and the Conventional Commits header and breaking-footer rules need describing here until a run-loop reference exists.
---

# Orchestrated runs

`good-vibes implement <slug> --style orchestrated` runs a change without a person watching every step.
`--profile <name>` starts from a saved set of run settings. One worker does the tasks; one or more reviewers check the
work once at the final gate by default, or after every phase or task when the review cadence is `phase` or `task`; the
binary runs verify, ticks boxes, saves checkpoints, and keeps enough state to resume. Phases that share a parallel group
can run at the same time in separate lane worktrees when `implement.teams` is above `1`; the run lands them in design
order. The start screen can still choose a single interactive session instead.

## Overview

```mermaid
flowchart LR
  W[Worker implements a task] --> V[Verify gate]
  V -->|fails| W
  V -->|passes| R[Review by cadence]
  R -->|changes| W
  R -->|approves| K[Tick the box and checkpoint]
  K -->|next task| W
  K --> F[Final gate and run summary]
```

## Picking agents

On a terminal, `implement` opens a start screen first. It shows the plan and run style: one interactive session, each
resolved pair, the configured run, or a saved profile. The header's `Review:` line says where review happens:
`Review: once, at the final gate · claude · Claude Opus 4.5` for the default,
`Review: after every phase · opencode · GLM 5.3` when every phase reviews on its own,
`Review: phases 2–3 per phase · final gate reviews all` when the roster mixes cadences, and `Review: none · verify only`
in the warning tone when nothing reviews. Every phase the run will cover follows, in order, as a three-line block: the
phase and its rating, the task count, and labeled pills naming who builds it and when it reviews. A change-cadence phase
reads `build claude · Claude Sonnet 4.5 · final review`, a phase cadence reads
`build claude · Claude Sonnet 4.5 · review claude · Claude Opus 4.5 per phase`, and a task cadence reads
`build claude · Claude Sonnet 4.5 · review claude · Claude Opus 4.5 per task`. When the final gate is on, a `Final gate`
row follows the phases and reads `fix claude · Claude Opus 4.5 · review opencode · GLM 5.3`, with `reviewers from run`
beneath it when the gate inherits its reviewers.

Each pair is its own mode, labeled `Pair · deep · used` or `Pair · suggested`, cycled with `←/→`; a profile's own pair
rides on that profile's mode instead. A pair opens the header focused, where `enter` starts, and its `Pair:` line names
the source, worker, reviewers, and reason.

Pair warnings never block a run. The start screen draws them in the warning tone beneath its `Review:` line, `--print`
lists them after the pair, and a run without a terminal prints them as `warning:` lines before it starts. They are
derived again on every edit, so there is nothing to dismiss. The rules warn about a reviewer scoring more than five IQ
points below its worker, a reviewer tier below the worker's tier when neither has a score, a reviewer that is the
worker's own model, a reviewer from the same family, a high-risk change with no reviewer, a harness discovery did not
find, and a model missing from a harness's non-empty model list. A catalog with no quality or discovery data leaves the
rules it cannot judge out, so a missing cache never invents a warning.

For a multi-phase run, the screen opens on the **All phases** row with the agents pane focused and the worker under the
cursor, unless the initial choice is a pair. The right pane is **Run Assignment**: its worker and reviewers apply to
every phase. `tab` moves from the agent controls to the phase list, then the header, and back. In the phase list, `↑/↓`
select the All phases row, a phase, or the final gate, and `enter` moves to its lineup. Run scope has no cadence key
because it changes agents, not review timing. A confirmed run-wide edit copies its worker and reviewer list to every
phase, keeps each phase's cadence, clears any profile-prefill marker, and replans an inherited final gate. Like a
change-cadence phase, the All phases row hides its reviewers and names the final review. A one-phase run focuses the
same controls without the row; single sessions and boundary pickers keep their controls.

Individual phases and the final gate are the exceptions. Selecting a phase edits only that phase; `c` cycles its
cadence, and `A` copies its worker, reviewers, and cadence to every phase. Selecting the final gate row edits its worker
and reviewers independently. A run-wide edit leaves an explicitly configured final lineup alone. Each role can name a
harness, a configured tier, or an exact model id:

- `claude` uses the harness's default model and reads `claude · default`.
- `claude:top` uses the `top` model mapped in `[harness.claude.tiers]` and reads the concrete model name.
- `claude@claude-opus-5-5` uses that exact model id.

Role cards, phase and final rows, and the header's review summary all show that concrete identity. None prints a tier
alias or a generic `model` badge. A configured tier whose model cannot resolve reads `harness · model unavailable`
instead of showing the alias as a model. A change-cadence phase hides its own reviewers, because they never run there.
Selecting the phase shows no reviewer cards and does not offer `+ Add reviewer`; the detail pane says
`The final gate reviews this phase (claude · Claude Opus 4.5). Press c to review it on its own.` The saved reviewers
stay in the roster, so the first `c` brings them back. In a boundary picker, which has no phase pane, `c` works from the
agents pane.

An edited or resumed roster may already use different agents by phase. Run scope labels that worker or reviewer list
**mixed across phases** and snapshots the first available phase for editing. Opening the screen, moving between scopes,
refreshing model discovery, canceling, and starting unchanged all leave the saved roster, profile markers, and resume
plan alone. Editing from a mixed card replaces every phase's workers and reviewers after the editor warns that the
confirmation applies the run lineup to every phase; it starts from the first available phase role. Selecting a phase
still edits it alone. Changing styles rebuilds a fresh prefilled roster. On submit, the current roles come from the
roster entry for the phase about to run, not the run snapshot.

The model editor lists the configured favorites by concrete model name, then the discovered models, plus a
harness-default row and a custom field for any other model id. Use `--worker` and `--reviewer` to prefill every phase;
either flag also removes the single-session option. `--reviewer` replaces the whole reviewer list and `--no-reviewers`
runs verify only. `--no-pick` skips the start screen and the boundary pickers, including the final gate's, and keeps the
configured roles. `--print` shows the resolved plan, roster, final gate lineup, final verify commands, and landing
choice without starting a run.

When `implement.style = "orchestrated"`, the screen offers every pair it can resolve and starts on the first unless
`--profile` names one. Pairs resolve in this order: flag or profile, `implement.rating_pairs`, up to three used lineups,
then ranked suggestions. A used lineup comes from the newest 50 runs: equal lineups group and rank by use, then by a
saved pair matching the change's rating, then by the newest run. A lineup with an uninstalled harness or a model absent
from a non-empty list is dropped. A used lineup reads `Pair · <name> · used` and says `ran in 23 of the last 50 runs`;
only two suggestions follow it, and with none all three show. A profile's own `pair` rides on its mode. Each pair
applies its worker and reviewers to every phase, and each phase keeps its review cadence from `implement.risk`. A change
with no pair rating and no used or suggested pair keeps the base lineup. Each row's title ends with its rating tags
(`c:<badge> r:<badge>`), with `high` in the warning tone; the right detail pane shows the selected phase's `Complexity:`
and `Risk:` reasons above the task list. The change's maximum complexity sets `max_rounds` (unless `--max-rounds` is
passed) and its maximum risk overlays `final.*` onto `implement.final`. `--worker` and `--reviewer` still fill every
phase and replace the pair. `--no-pick` and `--print` resolve the same roster the screen shows.

The roster is saved with the run. Phase boundaries follow it silently, so a run can be left alone from the first task to
the last. `--pick-phases` keeps the older flow: the boundary picker opens, prefilled with that phase's roster entry, and
a change is written back to the roster. `--worker` and `--reviewer` turn that picker off.

The final gate is one more boundary the picker covers; see [Final gate](#final-gate) for its title, resume, and
dismissal behavior. The final gate row is saved on the run with the phase roster. A resume shows the saved final worker
and reviewers even when config changed, and edits to the row replace them. A picker answer writes back to the same saved
lineup. A run from before the gate saved a lineup inherits the last task phase's worker, not the phase it stopped in.
The preview and the run use the same plan, so the final worker the screen shows is the one the gate runs. `--print` and
`status` print the final lineup and the final verify commands beside the phase roster. `--print` also prints
`final.ship`.

When the design has a parallel group, the start screen shows a Teams section. For an orchestrated run it reads, for
example, `3 of 3 · phases of a parallel group run at once · +/- changes`. `+` (or `=`) raises the count and `-` lowers
it, from `1` to the widest group still ahead. Grouped phases carry their group in the roster, such as
`Phase 4: Panel  ∥ panel`, so it is clear which phases the count affects. On a single session the section explains that
parallel phases need an orchestrated run and points at `←/→`; pressing `+` or `-` shows the same reason. A design
without a group has no Teams section. Changing the run style loads that style's or profile's count and final gate
lineup.

A resume opens the screen with the run's plan, position, stop reason, saved roster, final gate lineup, and saved team
count. When a run stopped in the final gate or parallel-group integration, the screen opens even if every task box in
`design.md` is checked; it displays `final gate` or `integration` with its round instead of a phase and task, and opens
on the `Final gate` row when stopped in the final gate. The binary computes that plan once, so the screen and the run
use the same worker, reviewers, team count, and final lineup. It keeps the saved lineup and settings, with three rules:
a saved worker with no harness falls back to config, a roster entry for the current phase wins over the saved roles, and
an older run with no saved final worker inherits the last task phase's worker. A resume reads its saved settings through
the run policy, where a saved value wins and config fills any gap; the loop, the resume plan, and every view read it, so
cadence, budgets, ship recipe, and team count agree after a config edit. `+` and `-` can change the team count; the
resume always saves the count it runs. Changing an agent starts fresh conversations for the changed roles; keeping the
lineup resumes the pending turn. A resumed roster whose phases use different agents opens in run scope with
`mixed across phases` and keeps every saved lineup until a person confirms a run-wide edit; the phase about to run keeps
its own entry. A run from before rosters has no saved roster and keeps the old boundary picker. A phase the design adds
mid-run has no entry and keeps the current lineup. `--no-pick`, `--print`, and resumes without a terminal skip the
screen and run the same plan. `--print --resume` prints that plan, including the active `final gate` or `integration`
stage when stopped past the last task, `max rounds`, and `teams` (with `--teams` when set). `--print` and `status` both
show the roster and final gate lineup.

Changing a role starts fresh conversations for that phase, and changing one in the final gate starts fresh conversations
for the gate. Run settings own `max_rounds`; the roster and final row change agents only, and passing `--max-rounds`
(`>= 1`) with `--resume` or `--run` overrides and persists the round limit for both the run and the final gate.

## Readiness checks

A start and a resume run every enabled `[implement.pre_checks.<name>]` command in name order from the project root. They
run after the repository and dependency gates and before the run claim, so a failed check creates no run record or
worktree and no worker or reviewer turn starts. A failed resume leaves the saved run, its worktree, and its stop reason
unchanged. Both paths read the current merged user and project checks rather than the saved run settings, so fixing the
environment lets the same resume proceed. `--print` and `--print --resume` never run a check. The
[configuration reference](../reference/config.md#pre-checks) covers the fields, merges, and validation.

A run also repeats the checks opted into `each_turn` before every worker turn, including the note-fix turn, from the run
worktree rather than the project root. That is where the worker writes, so a host gate that lapsed mid-run is caught
before the turn spends anything. A failure stops the run before the turn: the cursor stays at the work step, no worker
turn starts, and the report carries the check's output and remedy. A plain resume runs the start checks, then the same
turn, which goes ahead once the cause is fixed.

After the configured checks, a run adds the built-in checks its ship recipe needs. A resume reads the recipe the run
saved, so an old run keeps the checks it started with. The same failure list reports both kinds, and a failed built-in
check also stops the run before the claim and the worktree.

| Recipe step | Built-in check | Remedy |
|---|---|---|
| `sign`, or `implement.commit = "sign"` | Signs a probe commit on the empty tree. It writes one dangling commit object and no ref. | Set `user.signingkey` and `gpg.format`, or load the key into the agent. |
| `pr` | The publish provider's `EnsureReady` passes, a remote exists, and a base branch resolves. | Run `gh auth login`, add a remote, or set `publish.base`. |
| `merge` | The base branch exists. | Check out the base branch. |
| `push` | The base branch exists and has an upstream. | Set an upstream for the base branch. |

The signing probe runs in one shot with a timeout. On a terminal it may ask for a passphrase, which also warms a GPG
agent for the end of the run. Without a terminal, a probe that needs a passphrase fails with the remedy instead of
hanging. The `pr` check uses the same local base resolution as `good-vibes pr`; the `push` check only looks at local
refs, so it needs no network.

## Styles, profiles, and tiers

`implement.style` is `session` or `orchestrated`. The plain `[implement]` settings are enough for an orchestrated run: a
`mid` worker, one `top` reviewer, two rounds, and one review after the last phase.

```toml
[implement]
style = "orchestrated"
worker = "mid"
reviewers = ["top"]
max_rounds = 2
review_cadence = "change"
```

A profile is a named set of run settings. It overlays the plain values and changes no step in the loop. good-vibes ships
no profiles; define your own under `implement.profiles`:

```toml
[implement]
profile = "careful"

[implement.profiles.careful]
worker = "claude:top"
reviewers = ["claude:top", "claude:mid"]
max_rounds = 5
reviewer_session = "phase"
review_cadence = "task"
review_context = ["docs/standards.md"]

[implement.profiles.careful.final]
reviewers = ["claude:top"]

[[implement.profiles.careful.final.verify.checks]]
name = "race"
run = "go test -race ./..."
```

A profile may set `worker`, `reviewers`, `pair`, `max_rounds`, `reviewer_session`, `review_cadence`, `teams`,
`review_context`, `prompts.*`, and `final.*`. Keys it omits keep their plain value. A profile in the user config is
available in every project, and a project file can tune one key without repeating the rest. `--profile <name>` selects
one for a run; `implement.profile` sets the default.

A **pair** names a worker and its reviewers for the whole run. Each phase can be rated `low`, `medium`, or `high` on two
axes: **complexity** (agent failure modes and reasoning depth) and **risk** (blast radius and automated verification
coverage). A change's pair rating is the higher of its effective complexity and risk, and `implement.rating_pairs` maps
that rating to a pair. The pair supplies every phase's worker and reviewers; `implement.complexity.<level>` still sets
`max_rounds`, and `implement.risk.<level>` still sets `review_cadence` and overlays `final.*` onto `implement.final`.
The final gate reviews with the pair's reviewers unless `implement.final.reviewers` is set. See
[complexity and risk ratings](../reference/change-files.md#complexity-and-risk-ratings) for the three levels on each
axis.

```toml
[implement.pairs.fast]
worker = "fast"
reviewers = ["top"]

[implement.pairs.deep]
worker = "claude:top"
reviewers = ["top", "codex:top"]

[implement.rating_pairs]
low = "fast"
medium = "fast"
high = "deep"
```

The pair roster saves the pair's lineup and final gate with the run, so a resume keeps them even if the ratings or
tables change later. The final gate records `reviewers from pair` for that saved provenance.

Tiers are abstract names. Map them to real models per harness:

```toml
[harness.claude.tiers]
fast = "haiku"
mid = "sonnet"
top = "opus"
```

An unmapped tier warns and leaves the model to the harness. A role with an exact model skips the tier map. A bare role
value that is not a known harness is a tier on the worker's harness. Reviewers inherit the worker's harness unless a
role names another, for example `reviewers = ["claude:top", "opencode:mid"]`.

`--profile`, `--worker`, `--reviewer`, `--no-reviewers`, and `--max-rounds` imply an orchestrated run. Combining them
with `--style session` is an error. `--max-rounds` (`>= 1`) overrides the setting for one run and can also be passed
with `--resume` or `--run` to update the saved round budget, while `--harness` overrides `default_harness`, which both a
single session and a bare worker tier use.

## The loop

A run works one task at a time:

1. It re-reads `design.md` and matches the current task by text. If the text changed, the run stops.
2. The binary repeats the pre-checks opted into `each_turn` from the worktree, then the worker implements the task. The
   first turn puts fixed sections first and per-task parts last. Its `## TODO` lists every phase and task, marks the
   current task with `>`, and keeps later tasks as context only. `## Current task` comes last with the task text and
   note path `changes/<slug>/handoffs/notes/task-<n>.md`, then the note sections (`Done`, `Deviations`, `Open issues`,
   `Next-phase notes`, optional `Commit`) rewritten on a fix round. Fix rounds omit the documents and the TODO, because
   the live conversation holds them, and point at `design.md` on disk. The task turn may correct the design's approach
   or risks in place; no turn may reword a task. It stops only when a task is wrong or the design cannot work. See
   [worker sessions and prompt context](#worker-sessions-and-prompt-context).
3. It checks the task note after every worker turn for that task. A missing note or an empty `Done` gets one short
   note-fix turn in the live session, saved as `NoteAsked` on the run. That turn sits outside `max_rounds` and
   `implement.verify.max_fails`: a forgotten note is not a broken tree. If the note is still missing, the binary writes
   a placeholder with the task text, reports a warning, and continues. The run never stops for a note.
4. The binary un-ticks boxes the worker ticked and moves back a branch the worker committed to.
5. It runs the `implement.verify` gate: the named checks whose `fix = true` run first, one at a time in config order,
   then every reading check that a changed file applies to. Fixing checks may rewrite files and their exit status gates
   like any other check. The gate reports every failing check, not just the first. A failure goes back to the worker as
   feedback with the command and the tail of each failing check, and counts against `implement.verify.max_fails`, not
   against `max_rounds`.
6. Review runs according to the phase's review cadence. With `task`, reviewers evaluate the task now, against the diff
   since the last checkpoint. With `phase`, the binary approves the task after verify and reviewers check the whole
   phase once, after the last task and before the handoff. With `change` (the default), the task is approved with no
   reviewer turn and the whole change is reviewed once after the last phase. Reviewers see the design, a one-line verify
   summary, and the diff packet described under [Reviewer prompts](#reviewer-prompts). They see the design and any
   configured review context or review-stage lens guidance on the first turn of their session only, then write a verdict
   file in the worktree. The prompt states that the diff packet and verify summary are authoritative, forbids re-running
   test suites, linters, or check commands, and tells the reviewer to stop once its verdict and any done file are
   written. The binary copies the verdict to `.good-vibes/runs/<id>/` in the project. Every finding under `## Bad` is
   mandatory and sends the work back; an approved review has no `## Bad` section. See
   [review verdicts](#review-verdicts).
7. When the task is approved, the binary ticks the box and writes a checkpoint.

The binary records every configured check as a row on the run while the gate runs. Fixing checks fill their rows first,
one at a time in config order; a parallel gate then shows several reading checks running at once. A check that runs
moves from `queued` to `running` with its start time, then to `passed` or `failed`; a check whose paths match no changed
file moves straight to `skipped`. Every row names the verify log, and a failed row also keeps up to 20 lines of its
output. The rows stay after the verify ends, so every view shows the last result until the next verify starts:
`lint ✓ 2s · test ● 12s · build ○`. Each running lane keeps its own rows, and the final gate keeps its own, so a line
never mixes one lane's checks with another's or with the last phase's.

The gate stores each pass it earns in the run's check folder, keyed on the check's name, command, pinned environment,
and the files its `paths` match. A later gate on the same inputs reuses that pass instead of running the command. The
row stays `passed`, with the original `duration_ms` and `reused: true`, and `reused_from` names where it came from, such
as `gate` or `agent p2 t3`. The check line prints `test ✓ reused` in place of the time, and the reviewer summary says
`test reused`. A fixing check passes on the tree it leaves, so its pass is stored under those post-run inputs and the
next gate on that tree does not run the same fixer again; a reused fixing check keeps the paths its original run
changed. An ordinary check is stored only when its covered inputs did not move while it ran. The binary's task notes
under `handoffs/notes/` are left out of the inputs and the changed-file filter, because no check reads them and every
task adds one. A failure is never stored, so a flaky failure always runs again; the final gate passes no store, so it
always runs fresh.

A `Docs: none (reason)` task needs no edits, so the binary approves it with a ticked box and checkpoint. After the last
phase's handoff, the [final gate](#final-gate) runs its verify and whole-change review once. Tasks, phase reviews,
integration rounds, and the final gate share one round loop with the same budget rules: a verify failure spends an
attempt and a failure against the fail limit (three identical failures stop the loop), while a review issue spends a
round and an attempt and resets the failure count. An unchanged fix turn skips the gate; two in a row stop the run.

### Review cadence

`implement.review_cadence` is the default cadence for each phase, and the roster can override it for any phase. `change`
(the default) reviews once after the last phase, against the whole change. `phase` reviews the integrated phase diff
once, after every task in the phase is approved and before the handoff. `task` reviews after every task. A phase set to
`phase` or `task` is reviewed on that schedule and then again inside the whole-change review. The final review always
runs when any phase uses `change`; if `implement.final.reviewers` is empty it falls back to the reviewers of the last
`change` phase, so the gate reviews with the agents the person picked for the roster. When no change phase and no final
config has a reviewer, the phase and the final gate report `no review` instead of a review that will not happen.

Every cadence runs the gate after every worker turn. The gate runs its fixing checks first, one at a time in config
order, then every reading check whose `paths` match a file changed since the review base. A fixing check's writes join
that changed list for the checks after it. The binary prepends one built-in fixing check, `gv-fix`, which runs
`good-vibes fix --fast --no-checks` before the project's checks; the final gate runs the same command without `--fast`.
It is skipped when no changed file matches its paths, when `implement.verify.auto_fix` is false, or when the project
defines its own `gv-fix`. Reading checks run at the same time by default, and a failing check does not stop the others,
so one run lists every problem. A check with no `paths` always runs; a skipped check shows as `–` in the check line and
is named in the reviewer summary. Under `task`, any `## Bad` finding sends the task back for another round. Under
`phase`, the binary seeds `Phase <N> review: <reviewer>` checkboxes under `## Reviews` in `design.md` and ticks each
approved reviewer's box. An issue starts a phase fix round: the binary resets that phase's review boxes to `[ ]`, the
worker gets the findings and the phase task list, the gate runs, and reviewers check the whole phase diff again. The fix
turn writes `handoffs/notes/phase-<n>-fix.md` beside the task notes. A fix turn that writes none gets a placeholder note
and a warning, so the handoff never shows an empty fix entry. An approved fix writes one more checkpoint on top of the
phase's last task. Reviewer rejections count against `max_rounds` in both cadences. Gate failures have their own budget:
`implement.verify.max_fails` counts failures in a row, and three matching fingerprints stop earlier, because a
fingerprint ignores output order, durations, and duplicate lines. A passing gate resets both the failure count and the
repeat count.

Phase and task cadences skip the reviewer turn when verify passes and the reviewed diff holds only tests and docs.
Change cadence never skips the final review, because the whole change is what its reviewers judge. A test file is one
ending in `_test.go` or living under `test/`; a doc lives under `docs.root` or the change folder. The binary logs
`review skipped: tests and docs only` and approves without reviewers, so a phase still reaches its handoff. The live
dashboard shows the skip as a review event and keeps a running count in the review chip. One code file in the diff keeps
the review.

`implement.reviewer_session` decides how long a reviewer conversation lives under task cadence. The default `task` gives
each task its own conversation, shared by that task's rounds and cleared when the task is approved. `phase` keeps one
conversation across every task in a phase, so a reviewer carries its earlier tool history into later reviews. Phase
cadence always keeps one conversation per phase, whatever `reviewer_session` says, because there is one review per
phase.

### The run environment

Every check command, fixing or reading, runs with one environment per lane. At run start the binary builds that profile
in this order: the binary's `PATH`, then `TMPDIR`, `TMP`, `TEMP`, and `GOTMPDIR` pointed at a temp folder beside the
lane's worktree (`.good-vibes/worktrees/<slug>.tmp/`), then `GIT_CEILING_DIRECTORIES` set to that folder, then any
`[implement.verify] env` pins. The folder is a sibling of the worktree, not a child, so it sits outside the module root.
Go's test cache re-checks files under the module root and ignores the rest, so a test that writes under `TMPDIR` does
not invalidate its own cache entry. The git ceiling still stops repository discovery from climbing out of the folder: a
test that treats its temp dir as a clean workspace does not find the project's repository above it. An inherited ceiling
is kept and the temp folder is appended. Every other variable is inherited from the process that runs the command, so
`HOME`, credentials, `GOCACHE`, and `GOFLAGS` keep working. A pin replaces an inherited value of the same name rather
than extending it, so `GOFLAGS = "-count=1"` drops the shell's `GOFLAGS` and the one value must carry every flag the
gate needs. `[implement.final.verify] env` adds pins for the final gate alone, applied after the profile, so it
overrides a `[implement.verify] env` pin of the same name.

Go's test cache is a second cache below the gate's own reuse. A task gate can report a pass that `go test` answered from
its cache, because the cache keys on the module's inputs and the environment a test read, not on a tool on `PATH`, a
file under `HOME`, or the clock. The final gate must not inherit that kind of pass. A Go project pins
`GOFLAGS = "-count=1"` in `[implement.final.verify] env`, which makes `go test` skip its cache and run every check.
Other toolchains need their own cache-busting flag in that table or in the check's command.

A harness sandbox that allows writes only under the worktree blocks the sibling temp folder, so `good-vibes verify` from
the agent's shell fails on temp with a permission error. The gate itself runs from the binary, outside any agent
sandbox, so it is not affected. Pin `TMPDIR` in `[implement.verify] env` to a folder the sandbox allows; if only the
worktree is writable, `TMPDIR = ".good-vibes/tmp"` works: a relative value resolves from the worktree, and the run
creates that folder along with the profile, at the cost of Go's cache reuse for tests that write there. Pin `TMP`,
`TEMP`, and `GOTMPDIR` the same way, because the profile sets all four.

A sequential run has one profile on the run worktree. Each parallel lane builds its own for its own worktree
(`<slug>-p<n>.tmp/`), so two lanes never share a temp folder. The run saves each profile in `state.json`, and a resumed
run keeps those saved values instead of rebuilding them from a different shell, so it sees the same `PATH`, temp paths,
and pins. A state file saved before the profile existed loads unchanged and builds one on its next start. The temp
folder is removed with its worktree, so a finished change and a cleaned lane leave none behind.

### Worker sessions and prompt context

A worker conversation lives for one task. Verify and review fix rounds for that task continue it, so the worker keeps
its earlier reads and edits. When the task is approved the session ends, and the next task and the first phase fix turn
each start a fresh conversation. The phase handoff runs no worker turn. Earlier tasks' tool output does not pile up in a
later task's context. This holds for every runner and harness.

The first turn of a session carries the static documents once:

- The design, without its `## TODO` section. The prompt carries the TODO in its own section, so the plan appears once.
- The proposal only when there is no design. The design is the technical contract. Final reviewers are the exception:
  they judge the change against the proposal's goals, so they always get it.
- Only the `Deviations`, `Open issues`, and `Next-phase notes` sections of inlined handoffs. `Done`, `Files touched`,
  and the run log are an audit trail the code already shows. A handoff with none of these sections is left out.
- The notes of earlier approved tasks in the current phase, under `## Earlier tasks in this phase`: each task's `Done`
  and forward sections. `Docs: none` tasks and placeholder notes are left out. The section is capped at 6 KB, dropping
  the oldest tasks' `Done` first and then the oldest tasks. A fix round that continues the live session leaves it out,
  because the conversation already holds it.
- The files the run has changed through its last checkpoint, under `## Working set`: each path with its added and
  removed line counts, or `bin` for a binary file. Files changed in the current phase come first and are marked
  `this phase`, so the worker picks up where the phase left off. The change folder stays out, because the prompt already
  carries the design and notes. The list caps at 40 files and names the rest in a `… and N more` line. Before the first
  checkpoint there is no section. A failed git read reports a warning and leaves the section out; it never stops the
  turn. A fix round that continues the live session leaves the section out, because the conversation already holds it.

The worker prompt carries a checks section built from `implement.verify`. It lists every configured check with its
`quick` form, marks the fixing checks, and says they run first, one at a time in config order, and may rewrite files. It
never names a command the config omits. The verify hint then pairs each check name with the exact command it runs, up to
eight checks and skipping one with no `run`, so a worker that reaches for the raw command sees its
`good-vibes verify <name>` form beside it. A pass recorded that way runs the check in the run's environment and lets the
next gate reuse it. One check's `quick` form follows as an example of `good-vibes verify --exec -- <command>`, which
shares that environment without recording, for a narrower run. A worker-run fixing check records its pass against the
tree it leaves, so the task gate can reuse it. The binary still runs the full list once for everyone. The feedback
section on a turn after a gate failure opens with the rule to re-run each failing check with `good-vibes verify <name>`
until it passes. A review-only finding leaves the rule out, because there is no failing check to run. The final worker
gets the same list pointed at `good-vibes verify --exec -- <command>` alone, because the final gate never reuses a pass
and its checks need not appear in `implement.verify`; its verify failure block opens with the same rule pointed at
`--exec`.

When the task's worker session is still live and the last attempt failed only the gate, the next turn is a short gate
fix prompt with the task, checks, and feedback; the phase list and documents stay out because the live conversation
already holds them. The feedback says it is the same failure as the last attempt only when the fingerprint matches. A
fresh session gets the full task prompt with the same feedback section. A missing task note also gets a short turn: it
names the task and note file and asks for the four sections. A failed phase review keeps the full phase fix prompt.

A headless resume continues the saved worker and reviewer sessions. A Herdr resume clears them, because the runner's
session tokens live in the old process. Each role's next turn starts a fresh agent with full documents. A turn that was
already running when the run stopped still settles in its live agent.

A task or phase review that reaches `max_rounds` stops the run with a reason. A gate that fails
`implement.verify.max_fails` times in a row, or three times identically under a larger budget, stops with the failing
check names. These budgets are separate: a task that fails twice and then passes with `max_rounds = 1` is still
approved, and a reviewer rejection resets the gate's failure count. The run saves `implement.verify.max_fails` at start
and reads it back over config, so a resume and every view keep the saved budget after a config edit. A resume resets the
gate-failure, repeat, and no-change counts, so a person who fixed the code or config gets a fresh count under the same
budget; a stopped phase review resumes at its fix turn with the saved findings, not at an approved task.

### Blocked turns

An agent that needs a person writes a request file and ends; the run stops with a short reason and resume follows the
existing rule. The [run state reference](../reference/run-state.md#pending-and-blocker) owns the request format and
saved fields.

### Reviewer prompts

Reviewers get the design, the diff packet, and a one-line verify summary that names each check's duration, skipped
checks, and any files a fixing check changed. `implement.review_context` adds your own standards to task, phase,
handoff, and final reviews; set it in the user config to use the same file everywhere. The files are read once at start,
front matter is dropped, and a missing file stops the run. A reviewer sees that context on the first turn of its
conversation only, like the design. Resumed turns carry the new task, diff packet, and verify summary without repeating
the documents or the standards. Review-stage lenses join that block after the files, one `### Lens: <title>` section
each. A lens with `review` in `stages`, or no `stages`, reaches every code reviewer; unusable guidance stops the run,
and a custom template must render it.

The default templates tell reviewers not to re-run test suites, linters, or check commands, and to stop immediately
after writing the verdict instead of reading the file back. Reviewers still read the worktree and may cite files.

The packet sits under `.good-vibes/runs/<id>/diffs/<stem>/`, where the stem is `review-t<task>-a<n>`,
`review-p<phase>-a<n>`, or `final-r<k>` for the kth final review round in the run. It holds `index.md`, `source.diff`,
`generated.diff` only when a file is generated, and one whole patch per source file under `files/`. Each prompt is saved
as `<stem>-<n>.prompt.md` beside its verdict and archived with it, so a cut prompt never blocks the verdict.

`implement.prompts.reviewer` and `implement.prompts.handoff_reviewer` replace the task and handoff prompt templates.
`implement.prompts.final_reviewer` replaces the whole-change review template, and `implement.prompts.final_worker`
replaces the final fix template. A custom final reviewer template also receives `.DocsMap`, `.TouchedDocs`, and
`.ImpactDocs`: the docs map scanned from the worktree, the docs paths the run diff changed, and the docs whose `covers`
entries the diff touched without editing the doc. `.DocsMap` is empty on a resumed reviewer conversation and when the
scan fails; `.TouchedDocs` and `.ImpactDocs` are set on every turn. The embedded default no longer renders them, because
the docs pass owns that judgment. A custom template that renders `.ImpactDocs` opts into doc verdicts: each listed doc
needs a `## Docs checked` line, and a `stale` one becomes a `[Docs]` issue. A template that never renders the list keeps
today's behavior, and its docs are not judged. The reviewer templates receive the prompt fields plus `.Context`; the
task-review template also receives `.Scope`, which is `task` or `phase`. An override must render `.Context` when review
context or a review-stage lens is set. Templates no longer receive `.Mode`: a custom template that still uses it fails
to render. An override that drops the verdict instructions makes reviewers write no usable verdict, which sends the work
back. See [configuration](../reference/config.md#reviewer-standards-and-prompts).

### Review verdicts

Every reviewer prompt asks for the same compact file: YAML front matter with `verdict: approve` or `verdict: changes`
and `reviewer:`, then short Markdown sections.

```markdown
---
verdict: changes
reviewer: claude:top
---

## Intent

One or two sentences on what the change does and whether execution matches the design.

## Good

- Patterns or decisions worth keeping.

## Bad

- [Correctness] internal/runview/review.go:42 — The view drops a finding. Fix: copy every issue.
```

`## Intent` and `## Good` appear on every verdict. `## Bad` appears only when something must change; the reviewer ranks
findings by Correctness, Architecture/Design, Tests, Docs, Performance, then Naming/Comments. There is no optional or
`nit` tier. Every bullet under `## Bad` is an issue the worker must fix, and a verdict is approved only when it says
`verdict: approve` and lists no issues. A `verdict: changes` file with no issues gets one placeholder issue so the work
still goes back. The worker sees the reviewer's `Intent` and `Good` bullets as context and every issue under
`### Issues to fix`.

A final review that names docs under `## Docs to check` also gets `## Docs checked`, one line per doc, as
`still true: <why>` or `stale: <what is wrong and the fix>`. The section records the check rather than a finding list. A
stale line becomes a `[Docs]` issue for the final worker; the prompt asks the reviewer not to repeat it under `## Bad`.
A listed doc the reviewer leaves out is re-asked once on the reviewer's own session; if it is still missing, one
`[Docs]` issue names every doc that reviewer skipped.

Older verdict files and custom prompts that still write `- blocker:` or `- nit:` bullets are read as issues, so both
labels send work back. The run summary and every view report one issue count, not separate blocker and nit totals.

## Parallel groups

A design marks adjacent phases with `Parallel: <name>` when they depend only on the work before the group, not on each
other. `implement.teams` says how many of them may run at once:

```toml
[implement]
teams = 2
```

The default is `1`, which runs every phase in order in the run worktree and ignores the `Parallel:` lines. `--teams <n>`
overrides `implement.teams` for one run. The count is saved with the run, and the run policy reads it back over config,
so a resume keeps it even when config changes; pass `--teams` on the resume or change the count in the preview. A resume
always saves the count it runs, so an older run with no saved count stops reading config after its first resume. On a
terminal, the start and resume screens show the count and let `+`/`-` change it within the widest group ahead. The group
grammar and its validation rules live in the
[change files reference](../reference/change-files.md#parallel-groups).

### Lanes

When the loop reaches a group's first phase, it picks a lineup for every phase up front. Each phase then gets a lane:
one worker and its reviewers, with its own worktree at `.good-vibes/worktrees/<slug>-p<n>` on branch
`<run-branch>-p<n>`. Every lane branches from the group's base: a snapshot of the run worktree taken when the group
starts, under `refs/good-vibes/<slug>/group-<name>-base`. The snapshot holds the change folder even when it is
uncommitted on the main tree. Lanes therefore never see each other's edits. Up to `implement.teams` lanes run at once,
and when one lane finishes the next pending phase in the group starts in the freed slot.

Lane workers follow the same loop as a sequential run. Their prompt marks the other phases in the group off-limits, the
same way it marks later tasks. With one team there are no lanes, so the prompt has no such rule. Transcripts, verify
logs, and feedback files use per-phase names, and Herdr agents carry the phase in their name (`<change>-worker-phase3`),
so two lanes never share a pane or a file. A lane's checkpoints are private to that lane and live under
`refs/good-vibes/<slug>/p<n>/`.

Every lane owns its worktree, lineup, adapters, and saved position. The run lane is the same kind of lane: it runs on
the run worktree, uses the run's lineup, and writes its progress to the run record. A group lane writes to its own
record in `Run.Group.Lanes`, the one place the two kinds differ.

If a lane stops, the halt refreshes every lane's open window into the record, then the other lanes finish their current
task, save, and halt. The run stops with the first lane's reason; a resume restarts each unfinished lane.

### Landing

After every lane in the group is done, the run lands them in design order in the run worktree. Each landing starts by
resetting the run worktree to the last landed tree, so a crash mid-landing replays that landing on a resume:

1. Untick the boxes the lane ticked since the group's checkpoint, so `design.md` ticks never conflict during the merge.
2. Three-way merge the lane's tree into the run worktree, with the group checkpoint as the merge base.
3. Re-tick the phase's tasks in the run worktree, write one checkpoint for the phase, and record the phase's summed
   duration, cost, tokens, and merged per-role breakdown.
4. Remove the lane's worktree and branch.

Each group phase lands as one checkpoint, not one per task. `commit --per task` therefore writes one commit per phase in
the group, and `--per phase` groups the same way it does for a sequential run.

A conflict only in derived files skips the integration round. When every conflicted path is a whole file the docs index
writes, the binary writes the merged tree, regenerates the index from the merged docs, and lands the phase as usual. The
generated files are correct by construction, so a worker turn would only confirm them. A mixed conflict saves only the
hand-written paths in the problem, and the integration prompt says the derived files are rewritten by the gate.

With `implement.commit = "unsigned"` or `"sign"`, the real commits are written after the whole group lands and verify
passes.

### Integration rounds

A merge conflict or a failed verify on the combined tree does not stop the run immediately. The binary writes the
conflicted tree into the run worktree and starts an integration round. The group's last phase lineup owns the turn: its
worker gets a prompt with the conflicted files or the failing checks' feedback, the group's phase names, the checks
section, and the forward-looking sections of their handoffs. The worker fixes the combination, verify runs on the run
worktree, and the reviewers check the diff since the last landed checkpoint, like a task. A reviewer issue or a failed
verify writes feedback and starts another round, so the next worker turn sees what still fails.

An approved round writes an `integrate-<group>` checkpoint and carries the round's duration, cost, and tokens. It is
filed under the group's last phase; a conflict on an earlier phase files it under that phase so checkpoint replay stays
in design order. The two budgets apply here too: a merge conflict or a reviewer rejection spends one of the group's
`max_rounds`, while a failed verify spends `implement.verify.max_fails`, and three identical verify failures stop the
integration early. Each problem in a group gets its own budget, so a conflict and a later combined verify failure do not
drain each other. When a budget runs out the run stops, the conflicted or failed combined tree stays in the run
worktree, and a resume continues the integration with a fresh budget, without restarting the group's lanes or landing
them again.

A base sync before the final gate uses the same round. When the run tree conflicts with the base branch's new tip, the
binary writes the conflicted tree and runs an integration round with the final gate's worker. The prompt names the base
branch, the old and new tips, and the conflicted files, and says the base's changes are already reviewed. Verify runs on
the run worktree, but the round skips review because the final reviewers see the whole diff next. An approved round
rebases the clean checkpoints, folds the rest into one `sync` checkpoint, moves the run base, and replays a real-commit
branch from it; the verification summary names the sync and the files it resolved. A resume continues the saved round.

A sync split derived files from hand-written ones the same way a landing does. When every conflicted path is a file the
docs index writes, the binary writes the merged tree, regenerates the index from the merged docs, moves the run base,
and spends no round. A mixed conflict saves only the hand-written paths in the problem, and the prompt says the gate
rewrites the derived files.

Each lane still lands as one checkpoint per phase. The integration checkpoint is additional only when the combination
needed a fix.

### Verify safety

With more than one team, the binary runs the `implement.verify` gate in several lane worktrees at the same time. Checks
must be safe to run in parallel across lanes: they must not bind a fixed port, write a fixed temporary path, or
otherwise share process-wide state. Within one gate, fixing checks run one at a time before the readers, so a fixer
never races a reader in the same lane. A flaky failure shows up as a lane that fails the gate and retries. After every
lane lands, the gate runs once more on the combined tree, checking paths changed since the group base.

## What the binary owns

Only the binary ticks `## TODO` and `## Reviews` checkboxes, writes commits, runs verify, and manages the worktree. An
agent that edits checkboxes or commits has its change reset and the run prints a warning. The binary undoes ticked boxes
and branch moves after every worker turn, blocked or not. The binary, not the worker, decides what is next.

Reviewers are told not to change the project. The binary enforces it after every reviewer batch, blocked or not: it
compares the tree with the one before the batch and resets any difference. A successful batch then stops; a blocked one
keeps its blocker's reason and prints a warning. Their only writes are the verdict file and, on a hosted turn, the done
file, inside the worktree's run folder so a harness sandbox allows them; the binary copies the verdict to the project's
`.good-vibes/runs/<id>/`.

## Runners

`implement.runner` chooses where a harness turn runs:

- `auto` (default) uses `herdr` inside the Herdr desktop app once the native setup is on (`herdr.app = "on"`), and
  `headless` everywhere else. The CLI resolves it before the run starts, so the loop and the saved run settings only
  ever see a concrete runner.
- `headless` spawns a child process per turn.
- `herdr` runs the worker and each reviewer as an interactive agent in the run worktree: a sub-agent of the run's
  terminal in the desktop app, or its own pane in the multiplexer. The loop, verify, verdicts, handoffs, and checkpoints
  are unchanged. A turn that starts a new session stops the role's live agent and starts a fresh one, so each session
  begins with an empty conversation.

The progress display is separate from the runner and works in both Herdr shapes: the desktop app, which reports through
herdr-core, and the multiplexer, which reports through pane metadata.

Inside the desktop app, `[herdr] app = "ask"` offers the native setup once before the start screen: it installs the
good-vibes panel and turns on the Herdr runner. Answering no is remembered; `good-vibes herdr setup` and `herdr remove`
change the choice later. `herdr.app = "on"` refreshes an outdated mod without asking, and an edited mod is only a
warning. See [run inside Herdr](../guides/herdr.md#set-up-the-desktop-app).

Agents started by the Herdr runner carry `gv.run`, `gv.change`, `gv.role`, and, on a lane, `gv.team=p<n>` labels. The
panel joins live app terminals to the run's roles through those labels. Agent names are readable:
`<change>-<role>-phase<n>`, with a numbered reviewer when the phase has more than one (`<change>-reviewer-1-phase2`),
and `final-worker` or `final-reviewer` at the final gate. In the desktop app, the runner opens the run's **wall** in the
run terminal's own tab: slot 0 splits the run pane to the right, and the remaining slots stack in that right-hand
region, up to 6 slots in at most two columns and three rows. Each slot holds a placeholder terminal that keeps the pane
open, and `herdr-app` shows each role's live agent in its slot. A two-slot lineup therefore stands as one column of two
rows. Finished lanes and dropped roles retire their agents and release their slots for reuse, while a stopped or
finished run leaves the slots as they are. The saved wall records `run_tab`, so a resume reuses that tab instead of
opening a second grid. An older run with no `run_tab` keeps its separate worktree space.

Before the next turn, the desktop-app runner settles the turn it just took. Every hosted turn's prompt names a done file
inside the lane worktree, such as `.good-vibes/runs/<id>/turns/worker-p1-t1-a1.done`, beside the block request. The
runner clears the done file before a prompt and treats the turn as finished when the agent writes it and one more poll
still shows the agent idle on the same turn. A turn that needs a person writes the block request instead; that also ends
the turn and the run stops as blocked.

An agent idle without either file for 3 minutes is nudged with a turn naming the done file. Each nudge warns once with
the agent and count; after five the turn fails with a no-done-file error naming the role, agent, and file.

The multiplexer does not read turn files.

After a worker turn settles and was not blocked, the desktop-app runner starts the agent the next fresh session will
use, so its start and ready overlap verify, review, and the checkpoint. Within a phase it uses the current lineup. At a
phase's last task it uses the next sequential phase's roster lineup and that phase's agent name. The worker warm covers
nothing for the final gate, the last phase, or the start of a parallel group; a group lane warms inside its own phase.
Under task cadence it warms reviewers the same way whenever the next review begins a new reviewer conversation, and a
fix round that reuses a live conversation warms nothing.

A spare starts under the role's alternate name labeled `gv.warm=1`, which marks it as a spare rather than the role's
live agent. The next turn that begins a new session takes the spare when its harness, model, permissions, and start
command match, and stops the old agent in the background. A mismatch discards the spare and starts fresh as before. A
spare that still reports `blocked` after the startup grace is still adopted, so the turn reports an unprompted block and
the run stops as it would for a fresh start. Every way a run ends stops its spares, and the next start sweeps any
`gv.warm=1` agent a crash left behind.

`implement.ui` chooses what the terminal shows around those turns:

- `auto` (default) shows the live dashboard on a terminal and plain output elsewhere.
- `dashboard` forces the live dashboard on a terminal.
- `plain` streams runner lines and the worker's harness output.

When running on a terminal, `auto` shows the live dashboard. Inside the Herdr desktop app with the Herdr runner, the
dashboard is status-only, because each agent's native pane already shows its own live output. Everywhere else, including
a headless run in the app and the multiplexer, it keeps the Live Inspector described below. `--ui` overrides the setting
for one run. The dashboard renders the HUD, phase state, task done state, and spend from the same run view as `status`
and `watch`, reloaded after each save, so its counts and totals agree with `status --json`. Before the first save
arrives it falls back to the latest event's position.

Outside hosted mode, the dashboard has two layouts. Overview Mode is the default. Its top line is a HUD: the change and,
when one is selected, the profile on the left, then the run's task count, total spend, and elapsed time on the right.
Below the HUD, the body uses a two-column Master-Detail split above a footer with keybinding badges: the left pane
(~55%) holds the run plan, active parallel lanes, the Roster & Gates card grid, and the Event Log (or Usage); the right
pane (~45%) gives the Live Inspector the full body height.

Finished phases fold to one line with their task count, spend, and time. The current phase opens into its tasks and
names its review cadence, and later phases stay one line each. Within a phase, completed and queued tasks stay on one
line; only the active task wraps its full text and shows its live pipeline underneath. When a final gate is active, its
row expands to show its stage, round (`Round X/Y`), active agent, and live check badges; once approved or idle, it stays
one line. Cost and duration sit in fixed-width right-aligned columns (`$0.00` for `$0.01` and up, `$0.0000` below, or
`$—` when no harness reported cost). A completed task keeps the time and spend saved with its checkpoint, so a resumed
run shows the same totals. A long phase or a long run shows a window around the current position instead of pushing the
rest of the frame away. On short terminals, Roster & Gates and Event Log keep reserved rows so they stay visible. In a
parallel group, one row per running lane sits under the plan, with that lane's phase, task, and round. When the gate has
failed in a row, the row also shows `verify N/M`, where `M` is the configured failure budget. Watch renders the same
count beside its round line. The verify chip shows the check line for the sequential run, each lane row shows its own,
and the Event Log prints `verify: <check line>` after each verify.

The worker → verify → reviewers → gate → approved pipeline sits under the active task, with its round in the label. When
a reviewer asks for changes, the connectors flip to `◀──`, the worker card names the fix round, and the gate shows
`↺ changes requested` until the next approval. In the Roster & Gates grid, each agent card keeps a fixed height, puts
its hotkey and pin star in the top border outside hosted mode, and shows its state, running token totals, a five-bar
throughput sparkline, and its recent task verdicts (the worker card also shows its current step and round context).
Beside the agent cards, `[V] Verify Gate` shows the live verify state, failure budget (`fails N/M`), and up to three
active check rows (`+N more` when more exist), and `[Σ] Gate Consensus` summarizes reviewer convergence with approval
and issue counts. Below the grid, the Event Log records lifecycle transitions (run, phase, task, verify, review,
handoff, gate, stop/done), runner diagnostics, and agent errors, keeping raw agent tool calls and prose out of the log.
Outside hosted mode, the right-hand Live Inspector decodes each harness's batch stream into a chronological list of tool
calls, errors, and coalesced assistant thoughts. Tool verbs get a fixed-width, colored badge and assistant prose is
softer and italic. Paths inside the run worktree lose their absolute prefix. While verification is running or any active
check is running or failed, a **Verification Gate** block lists each check's status, elapsed time, log filename, and
failure output tail: at the top of the Live Inspector, or between the roster and the Event Log in the hosted layout.
Each card keeps running totals for input plus output tokens, reported cost, and average output speed (output tokens over
time spent working). Input counts cached prompt tokens. Cost shows `$—` when a harness reports none, as Antigravity
does. A phase boundary keeps the totals when the lineup stays the same; changing an agent starts its totals fresh. The
full JSON stream stays in the turn transcript under `.good-vibes/runs/<id>/`.

In Overview Mode, and in the hosted wide layout, `u` swaps the Event Log for a usage table and back. It shows fresh,
cache read, cache write, and output tokens with the cache hit rate, then model rows sorted by spend, then a Time block,
then roles with their time, spend, and cost share. Time splits the run's active time into worker model, worker commands,
worker other, gate checks, review, and other, each with a duration, share, and ten-cell bar, and appears only when a
harness reported model, command, or gate time. A run with no model entries omits the model table and keeps the token and
role lines. The key and its footer hint are hidden in the compact layouts and Focus Mode, and leaving Focus Mode returns
the pane to the Event Log.

In the non-hosted layouts, the Live Inspector follows the newest working agent, falls back to a blocked agent and then
the worker, and marks the focused agent with `★` in its card and in the inspector header. Press `1` through `9` to pin
an agent by position in the Live Inspector (`[PINNED]`) without leaving Overview Mode. Press `v` to toggle Focus Mode,
where the active phase collapses to one summary line, a vertical Pipeline Minimap takes the left 30% of the frame, and
the Live Inspector fills the right 70% with the agent's full verdict breakdown (`Intent`, `Good` bullets, and `Bad`
items), wrapped tool history, and streaming thought prose. Press `f` to resume auto-follow and jump back to the live
tail, `j`/`k` or the arrow keys to scroll the inspector in either mode, and `esc` to return to Overview Mode and
auto-follow. Ctrl-C stops the run. When the run finishes or stops, the frame stays until a key is pressed.

Outside hosted mode, press `a` to open the agent that needs attention first (blocked, then working, then the worker).
`1` through `9` now pin the Live Inspector instead of attaching. The dashboard hands the terminal to that harness's own
UI on the same conversation and returns when it exits. The session id appears once the turn's stream starts; an agent
with no id yet says so instead of failing. Attach is off for the `generic` harness, which has no session contract, and
for the Herdr runner, where agents already have their own Herdr UI.

**Hosted dashboard.** With `implement.runner = "herdr"` in the desktop app, the dashboard drops the right-hand column.
At 80 columns and 20 lines or more it draws the header, the full-width plan and active lanes, the Roster & Gates grid,
the inline **Verification Gate** block while verification is running or a check is running or failed, and the Event Log
or Usage. Below that size it stacks the compact plan, lanes, one-line agent list, the same verification detail, and an
activity-only drawer. The Live Inspector, Focus Mode minimap, pin stars, and numeric hotkeys never appear; full
`Intent`/`Good`/`Bad` breakdowns stay in the panel's review document and the dashboard keeps the card summaries. At wide
sizes `u` still swaps Event Log and Usage, and `q` or Ctrl-C stops the run. The other dashboard keys do nothing, because
Herdr owns native agent navigation. This layout stays even when the wall fails to open: the agents remain available as
sub-agents in Herdr's own UI, so there is no empty inspector to fall back to.

The Herdr runner needs good-vibes to run inside Herdr. In the desktop app, the worker and reviewers are sub-agents of
the run's terminal, shown in slot panes in that terminal's own tab, with the status-only dashboard beside them. A wall
that cannot open warns once and leaves the agents as sub-agents in Herdr's own UI; it never stops the run. In the
multiplexer, agent panes split from the run pane and never take focus, and `implement.herdr_split` picks `right` or
`down`; the direction applies only to the multiplexer.

When an interactive agent waits for a permission or a question, the run stops and names the agent. Answer it (open it in
the app, or its pane), then resume: press **Resume** on the panel, or run `--resume`. A startup dialog, which blocks
before the prompt is sent, is answered the same way; the resume sends the prompt then. Multiplexer panes stay open after
the run so you can read the last turn; desktop-app agents end with the run's terminal.

The `generic` harness has no Herdr agent kind. Use `agy`, `claude`, or `opencode` when the Herdr runner is in use.

## Worktree and main tree

A run creates or reuses a worktree at `.good-vibes/worktrees/<slug>` on `<change.branch_prefix><slug>`. The default
prefix is empty, so the branch is `<slug>`. The change folder is copied from the main tree, so an uncommitted proposal
and design travel with the run. Runs for one change share that path and branch, so the run id, not a separate checkout,
is what tells them apart. Resuming an older run continues from its saved position against the worktree as it is now.

In the Herdr desktop app, a current run keeps its agents in the run terminal's own tab, so the panel owns no space for
it and never renames or closes the project space you started from. The **Worktree** button selects the run's own space
and tab; with no live wall it opens a space at the worktree folder. An older run may have opened a separate `gv <slug>`
worktree space under the repo, with Files and Changes panels showing its branch and diff live; the panel tracks that
space as before and closes it once good-vibes removes the worktree. Lane worktrees open only from their `Worktree p<n>`
button. Do not use Herdr's own Remove worktree on a live run's space: that deletes the worktree the run is using and the
run stops. End runs with good-vibes.

While the run is unfinished, the worktree is the truth:

- `good-vibes status <slug>` reads the worktree and shows the run position and stop reason.
- `design`, `done`, and plain `implement` refuse edits to the main copy.

The worktree is scratch space, not a second checkout you keep. `status`, `watch`, and `status --json` share one copy
rule: they read the worktree while the run is running or stopped, and for a done run only while the worktree copy still
ticks more tasks than the main tree. A finished run therefore keeps showing `N/N` until it lands, and reads the main
tree once the work has merged. `status <slug>` prints the command that lands the work:

```sh
good-vibes commit <slug> --merge
```

`commit` removes the worktree before replaying its checkpoints, which unlocks the branch for the main checkout. It
refuses to remove a worktree with edits the last checkpoint does not contain, so manual work is never discarded.
`--checkout` lands the branch by switching to it instead of merging it into the current checkout.

When `implement.commit` is `"unsigned"` or `"sign"`, the run writes real commits while it works and removes the worktree
when it finishes. The branch already holds every task, so no separate landing step is needed.

Start a run from a clean tree apart from the change folder. Only that folder is copied; other uncommitted files stay in
the main tree.

## Handoffs and commits

At a phase end the binary assembles `handoffs/phase-<n>.md`. That Markdown note is the handoff: later prompts,
checkpoints, and close-out read it. No worker turn runs. The task notes under `handoffs/notes/` supply it: each task's
`Done`, `Deviations`, `Open issues`, and `Next-phase notes` go under a heading with the task's number and text, and a
phase review fix note joins as `Phase review fix`. A `Docs: none` task appears under Done as "No worker turn.", and a
task with no note keeps its task line with an empty Done. A forward section lists only notes that have it with content
other than "None."; a section with no such note reads "None.". The binary writes `## Files touched` from the files
changed since the phase began, leaving the change folder out, and a run log with the profile label, checkpoints, verify
result, rounds, and verify failures. The design's approach and risks are corrected during the task turns, so no
phase-end turn rewrites them. Assembly is deterministic: a resume that stopped anywhere in the phase end builds the same
file again. A resumed run from before notes existed keeps a worker-written handoff when the phase has no notes, adding
only the sections it lacks. The binary's own assembled file is always rebuilt, so a resume never stacks a second run log
or reviewer check on it. The binary then re-snapshots the phase's last checkpoint, so the handoff, run log, notes, and
design corrections reach the branch when the run is replayed. With `implement.commit = "unsigned"` or `"sign"`, the last
phase's handoff also reaches the real commits the run writes.

Handoff reviews are conditional. A phase review, when cadence is `phase`, runs before the handoff and checks the code.
The handoff review then checks the assembled notes. With `implement.reviewer_session = "task"`, no handoff reviewer turn
runs at a phase boundary: the task reviews or the phase review already covered the work, so the handoff only needs the
worker's notes and the run log. With `implement.reviewer_session = "phase"`, reviewers keep one conversation across the
phase and check the handoff too. Each reviewer's `Intent`, `Good` bullets, and issues are appended under
`## Reviewer check`. A handoff that skips the review keeps the run log and the phase checkpoint, just without a reviewer
section.

Checkpoint kinds name why a checkpoint is written: a task approval, a phase review fix, a handoff, a parallel landing,
an integration fix, a base sync, the final gate, the close, and the run summary. Task, phase fix, handoff, final, close,
and summary commit at once; landing and integration leave their commits to the end of the group, and sync leaves its
commit to the replay in `finishSync`. A handoff and a summary re-snapshot the last checkpoint instead of appending one,
and only a close drops its record when its commit fails, because auto-close resets the worktree.

Each checkpoint records its task's phase and number, hidden ref, and write time. It also records active time, spend, and
tokens in a nested `usage` block: `duration_ms`, `cost_usd`, `has_cost`, `input_tokens`, `output_tokens`,
`cache_read_tokens`, `cache_write_tokens`, `model_ms`, `command_ms`, `verify_ms`, a `models` map, and a `roles` map.
`model_ms` is model streaming time, `command_ms` is tool run time, and `verify_ms` is gate wall time; a harness with no
split leaves the first two zero, and older runs load with all three zero. `has_cost` is false when no harness reported a
USD amount, but tokens are still saved, so a token-only harness still contributes. Cache reads and writes are parts of
`input_tokens` served by or written to the prompt cache, so fresh input is the rest. Only Claude Code reports cache
writes; every other harness reports zero, so its writes stay inside fresh input and a low cache hit rate there can be
that, not a bust. `models` splits the same tokens and spend by model, and the views read fresh input, the cache hit
rate, and the model order from these entries. A model with no price stays unpriced, so cost is a lower bound.

The `roles` map inside `usage` splits the same time, spend, and tokens by role: `worker`, `reviewer-1`, and so on, and
each entry keeps its own `model_ms` and `command_ms` for the summary and views to share out. The binary collects stream
usage even in plain mode, where no live dashboard is attached, by decoding each harness's output the same way. It also
records each turn's wall-clock time against its role, so a harness that reports no tokens still contributes accurate
active timing. A task's roles merge into the checkpoint when the task is approved. The phase handoff has no worker turn,
so assembly adds no time, spend, or tokens. When a parallel lane lands, its checkpoints' roles merge into the single
phase checkpoint, so the parent run keeps the per-role breakdown.

Under the Herdr runner a turn's usage comes from the harness's own session record instead of its stream. The runner pins
a new Claude Code session with a UUID and finds the newest OpenCode session or Antigravity conversation for the
worktree. After each prompted turn it reads that record, subtracts the session's earlier totals per model, and folds
only the delta into the same `usage` block, one entry per model in `models`. A cost the harness recorded is used as
given. A total without a recorded cost is priced from the models.dev catalog, with the launched model standing in for an
empty model key. `has_cost` is false only when no model in the delta was recorded or priced; if some were, their spend
sums and the turn's cost is a lower bound, while the token counts always count. A headless turn streams no model with
its notes, so it groups by the role's configured model, and a model switch inside a session lands in the configured row.
A fresh agent resets the baseline, and so does a store whose newest session changes, as after a `/clear` in an OpenCode
pane; Claude's pinned log keeps its id, so a `/clear` there stops the run's usage growing. A read error prints one
warning and the turn contributes only its active time. A turn that a resume settles in its live agent carries no usage,
because the session pin lives only in the process that started it.

OpenCode also times each message's model stream and each shell tool's run, so its turns split into `model_ms` and
`command_ms`; Claude Code and Antigravity leave both zero. The runner returns only each turn's new shell commands, and
the recorder normalizes them, labels each `test`, `build`, `lint`, or `other`, marks a full configured check it repeats,
and keeps the 30 slowest in the run's `commands` list.

While a task is still running, the cursor carries an `in_flight` window with the same nested `usage` block. Its
top-level `duration_ms` tracks the window's wall-clock duration since the task started, updated on each save and on
close, so the in-flight duration and the checkpoint duration mean the same thing. Role entries keep turn time. The run's
own cursor holds the window for a sequential run, and each lane cursor holds it for a parallel one. The window is
cleared when the work checkpoints, so a live number never counts a turn twice. A verify attempt adds its wall-clock time
to the window's `verify_ms`, so check time stays separate from turns. A stop refreshes every lane's open window at the
stop and keeps it, so a person can see what each unfinished task already spent before resuming.

Worker, phase-fix, integration, and final-fix notes may include an optional `## Commit` section: a single-line
imperative, capitalized subject (target <=50 chars, max 72, no trailing period, no backticks), a blank line, and 1–3
sentences explaining *why* the change was made. When the worker knows the type, the subject may carry a Conventional
Commits header, `type(scope): description`, from `feat`, `fix`, `perf`, `refactor`, `revert`, `build`, `ci`, `test`,
`docs`, and `chore`; scope is optional. A worker adds `!` before the colon and a `BREAKING CHANGE: <what breaks>`
paragraph only when users must change something. The guidance asks, never requires: an unsure worker writes a plain
imperative subject, and that stays prose. The section is optional—omitting it never triggers a note-fix turn—and is
excluded from assembled phase handoffs. Parallel lane landing has no worker turn of its own, so it sets the phase
checkpoint subject to the cleaned phase name and its body to a bullet list of the lane's task subjects and why lines.

Commit replay normalizes every subject: one line, no backticks or trailing `.;:`, and at most 72 runes. A recognized
header keeps the worker's scope and description case, and its type is lowercased (`Feat:` becomes `feat:`); an unknown
prefix is prose (`wip: x` becomes `Wip: x`). The cap cuts only the description, never the type or scope. Replay wraps
body prose and lists at 72 columns, leaving fenced or indented code and long tokens intact. A `BREAKING CHANGE:` or
`BREAKING-CHANGE:` paragraph moves out of the body into one deduped footer line directly above the provenance trailers
in the same final block, and a phase or squash collects every constituent's footers; a footer sets `!`, while a `!` with
no footer stays a `!` only.

A commit's type comes from its changed paths first, then its note: a diff of only tests, only CI files, only build
files, or only docs types the commit as `test`, `ci`, `build`, or `docs`, and a note's `revert` always wins because no
path can show intent. A phase or squash aggregates its constituents' types only when every one is typed: it takes the
most significant type (`feat`, `fix`, `perf`, `refactor`, `revert`, `build`, `ci`, `test`, `docs`, then `chore`), keeps
a scope only when every constituent shares it, and sets `!` when any constituent breaks. One untyped task leaves the
aggregate untyped, because it could be the feature the rest hide. A squash aggregates its tasks and final gate but not
the close, which is always docs. A phase whose tasks are all `feat(storage)` therefore reads
`feat(storage): <phase name>`.

Without a `## Commit` note, each grouping falls back: `--per task` takes the task's first sentence (extra or truncated
text moves into the body), `--per phase` uses the cleaned phase name (stripping repeated `Phase <N>:` prefixes, or
`Phase <N> of <slug>`) with a bullet per task, and `--per squash` uses the proposal H1 title (or `Complete <slug>`) with
per-phase task sections. `final` and `close` are not tasks: `--per task` and `--per phase` write each as its own commit
(the `close` default is `docs: close <slug> into ADR`, leaving earlier commits with `proposal.md` and `design.md` for
`pr-body` permalinks), and `--per squash` folds them into the single commit. A run that stopped inside the gate still
replays, warning that the gate did not approve it.

Every commit ends with a trailer block after a blank line: `Change: <slug>`, `ADR: <path>` when a decision doc type is
set, `Phase: <N> (<name>)` (or `Phase: <N>` when unnamed; omitted on `--per squash`, `final`, and `close`), one
`Task: <N> (<first sentence>)` per task, capped at 60 (none on `final`, `close`, or old checkpoints), and one
`Ticket: <ticket>` per ticket in the proposal front matter. A breaking-change footer shares that block, above the
provenance lines. `pr-body` ends with the change-level block (`Change`, `ADR`, `Ticket`), never `Phase` or `Task`; a
`PR_BODY` squash keeps it; see [commands](../reference/commands.md).

Checkpoints are hidden refs, so a walk-away run never needs a signing key. After the run:

```sh
good-vibes commit <slug> --per task|phase|squash   # write the branch
good-vibes commit <slug> --merge                   # write the branch, then merge it into the current checkout
good-vibes commit <slug> --checkout                # write the branch, then check it out
good-vibes sign <slug>                             # redo the branch signed
```

`--merge` and `--checkout` are mutually exclusive. `--merge` fast-forwards when it can and otherwise merges. A replay is
deterministic: the same grouping produces the same history. Committing a finished run removes its worktree before
replaying, which keeps it from going stale and unlocks the branch for the main checkout. A stopped run keeps its
worktree, and the replay saves the new tip on the run so a resume starts from it. A parallel group must be fully landed
and verified before `commit` runs; while any group is in flight the command refuses and prints the resume command.

### Shipping when a run ends

`implement.final.ship` is the ordered recipe an approved run follows to leave its branch. The default is `["ask"]`,
which opens the landing screen, and `[]` keeps the branch.

| Step | Does |
|---|---|
| `ask` | Opens the landing screen. Must be the only step. |
| `sign` | Replays the branch signed. Must come first. |
| `merge` | Fast-forwards the base branch in the main checkout. |
| `checkout` | Switches the main checkout to the run branch. |
| `push` | Pushes the base branch after `merge`. |
| `pr` | Pushes the run branch and opens or updates its pull request. |

At most one of `merge`, `checkout`, and `pr` may appear, and `push` follows `merge`. Steps run in order. A step that
needs a person, such as a dirty main checkout, a merge conflict, a failed signature, or a push rejection, opens the
landing screen there with its action preselected, then the remaining steps continue. Without a terminal the run stops,
keeps the branch, and prints the commands that finish the recipe, so a stopped run never ships by itself.

A run under `implement.commit = "unsigned"` or `"sign"` already has real commits, so shipping skips the replay. A
checkpoint run replays first, after the summary folds into the last checkpoint. A saved run keeps its recipe, and an
older saved run's legacy `land` value reads as a one-step recipe (`none` as empty).

#### The landing screen

The screen names the change, the run id, the branch, and the current checkout. Its branch line reads
`branch  ·  N commit(s)  ·  per task  ·  unsigned`: commit count, active grouping, and signature status, so a run under
`implement.commit = "sign"` or a branch signed here reads `signed`. A preflight line follows:

- `✓ Ready to fast-forward into <current>`, or `✓ Ready to merge into <current>` when the branch has diverged.
- `ℹ N matching change file(s) will be backed up to .good-vibes/runs/<id>/main-backup/`.
- `⚠ N file(s) in <current> have local edits that overlap with <branch>`, with the paths listed, when the tree blocks
  the landing mode.
- `ℹ N unrelated dirty file(s) will be left alone`.
- `⚠ Switching to <branch> would need recovery for N file(s) that <current> changed after the branch point`. A switch
  replaces the whole tree, so it also blocks on files that only the current checkout changed since the branch point,
  even though a merge would leave them alone.

`↑`/`↓` move and `enter` chooses, and each option has a hotkey:

| Key | Action |
|---|---|
| `m` | Merge `<branch>` into `<current>` and stay on `<current>` |
| `c` | Switch to `<branch>`, making it the main checkout |
| `s` | Sign every commit on `<branch>`, when the branch is unsigned and has checkpoints to replay |
| `o` | Push `<branch>` and open or update a pull request against `<base>` |
| `b` / `esc` | Keep the work on `<branch>` without switching and print the `commit` command |
| `p` | Cycle commit grouping `task` → `phase` → `squash` and replay the branch |

`p` re-runs the replay with the new grouping, saves it on the run, and updates the commit count in the header. It is off
for a real-commit run, because a replay would rewrite the commits the run already signed or wrote. A finished landing
prints what happened (`merged <branch> into <current>` or `checked out <branch>`) and the next step: for an auto-closed
run, it cleans up checkpoint refs and the merged branch and prints `closed: <ADRPath>`; otherwise it reads the close-out
in the main tree and points at `good-vibes done <slug>` or the close skill.

`o` runs `git push` and `gh` with the terminal released, exiting with the PR URL on success or returning errors to the
screen. After `m` the screen stays open for a second `o`: a PR for the feature branch the merge landed on, with
`pr <slug> --current` as the follow-up. Options run in flow order: sign, merge, switch, PR, keep.

`s` opens a confirmation screen naming the branch, commit count, and grouping, then replays signed commits with the
terminal released so a GPG pinentry or SSH passphrase prompt can read the keyboard. Success returns with `signed` in the
header and the option gone; a later `p` keeps the signatures. An error keeps the screen up, ready to retry or leave with
`b`. A run that already signs its commits opens `signed` without the option, and a run without checkpoints has no trees
to replay and no `s`.

#### Recovery view

If a merge or a switch would overwrite a person's edits, or a three-way merge conflicts, the screen shows each blocking
file and why it blocks instead of exiting. Each recovery action retries the landing; a second blocker reopens the view.
A person can also fix the tree in another shell and press `r`.

| Key | Action |
|---|---|
| `o` | Back up stale files in `changes/<slug>/` to `main-backup` and retry |
| `s` | Stash the conflicting local files, land the branch, and pop the stash |
| `c` | Switch to `<branch>` instead, after a merge conflict |
| `r` | Re-check the working tree and clear the pending choices, when a stale or conflicting file blocks |
| `b` / `esc` | Keep the branch and leave the main tree untouched |

The recovery view keeps `s` for the stash, so signing is not offered while a blocker is on screen.

A failed stash pop does not undo the landing: the warning says the stash entry stays in `git stash list` for a later
manual `git stash pop`. Declining the stale-change overwrite stops the landing instead of falling back to a stash, so
those edits stay in place.

#### What landing protects

Landing also protects the main checkout, for both `merge` and `checkout`. When the main tree has an untracked change
folder the branch adds (or an auto-closed branch deleted), or a modified tracked file the branch changes, landing
compares each file's hash with the run's start copy (`ChangeCopy`) and the branch's blob:

- A file that matches either one is the run's own copy. Landing moves it to `.good-vibes/runs/<id>/main-backup/`, prunes
  empty `changes/<slug>/` directories, and restores any tracked path to HEAD before merging or checking out.
- A changed file inside `changes/<slug>/` that matches neither is a stale change file. Landing backs it up and
  overwrites it only after the overwrite choice.
- A conflicting edit outside the change folder is never touched without the stash choice.
- Dirty files outside the landing's range are counted and left alone. A merge compares `HEAD...<branch>`, so it leaves
  files only the main checkout changed. A checkout compares `HEAD..<branch>`, so a file the main checkout changed after
  the branch point blocks it too, and the ready view names it under `Switching to ...`.

A merge that conflicts aborts and leaves the main tree clean; the recovery view offers the switch to `<branch>` instead.
A landing without a terminal stops, names the blocking files, and suggests landing on a terminal to back up or stash
them. A non-interactive merge conflict names the files and suggests `commit --checkout`.

`good-vibes done` finishes the cleanup when the change closes: it removes any leftover run worktree and lane worktrees,
deletes their `<slug>-p<n>` branches, deletes the `refs/good-vibes/<slug>/*` checkpoint refs, and deletes the local
change branch when it is already merged into `HEAD`.

## Final gate

After the last phase's handoff, a run checks the finished change once. The gate lives in `[implement.final]` and is on
when `final.verify` or `final.reviewers` is non-empty, or when any phase uses `change` cadence. With no
`final.reviewers`, a `change` run uses the last `change` phase's reviewers, and the start screen and `--print` say they
came from the run:

```toml
[implement.final]
worker = "top"
reviewers = ["claude:top"]
max_rounds = 2

[implement.final.verify]
parallel = true

[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
paths = ["**/*.go", "go.mod"]

[[implement.final.verify.checks]]
name = "lint"
run = "golangci-lint run ./..."
paths = ["**/*.go", "go.mod", ".golangci.yaml"]
```

Before it verifies, the gate syncs the run with its base. Its first stage is `sync`: compare the run base with the base
branch's tip, fetching the remote branch first when the ship recipe opens a pull request. A moved tip is three-way
merged into the run tree with `git merge-tree` zdiff3 markers, and each checkpoint tree is rebased the same way, so a
real-commit branch stays linear. A clean merge resets the worktree and moves `base` without a worker turn; a conflict
runs the [integration round](#integration-rounds) below and folds the checkpoints that could not rebase into a `sync`
checkpoint. Final verify and the final review then measure from the new base, and their verify summary names the sync
and the files it resolved.

With the boundary picker on, the gate asks for its lineup before it runs. The form is titled `Final Gate Assignment`,
says `Reviews the whole change after the last phase.`, and edits the worker and the `Final reviewers` list; it has no
cadence key. A confirmed answer replaces the saved worker and reviewers, and a changed reviewer list is recorded as the
gate's own choice instead of coming from the run. A dismissed or unchanged answer writes nothing, so the gate runs with
the saved lineup. The request comes after the gate saves its position, so a crash resumes into the gate and asks again.
A resume that stopped inside the gate asks once too, keeps the saved stage and feedback, and starts fresh conversations
only for changed agents. It does not ask between fix rounds. The round budget and the final verify commands stay run
settings, because the picker changes agents only. `--no-pick`, a non-terminal run, and `--worker`, `--reviewer`, or
`--no-reviewers` keep the saved lineup. If the picker clears every final reviewer and there are no final verify
commands, the form warns `none · the gate has nothing to run` and the run finishes after the last phase.

`implement.verify` runs after every worker turn, so it has to stay fast. `final.verify` runs once, on the whole change,
in the run worktree and with the same shape as `implement.verify`: named `checks`, `max_fails`, and `parallel`, with
`fix = true` marking a check that runs first and may rewrite files. It keeps no store, so every check runs fresh. With
empty `final.verify`, the run skips straight to the final review. A `final.worker` without final verify commands or
final reviewers does nothing, because there is no failure to send it.

A failed final verify goes to the final worker with every failing check's trimmed output, the checks section, and the
forward-looking sections of every phase handoff. The first turn of its conversation also carries the design without its
TODO. The final worker follows the same rules as any worker: it fixes the change, ticks no boxes, and writes no commits.
The gate runs again after each fix. An empty `final.worker` inherits the last phase's worker. `final.max_rounds` bounds
review rejections, and `0` inherits `implement.max_rounds`; a failed final verify spends `final.verify.max_fails`
instead, and three identical failures stop early. When a budget runs out the run stops with
`max rounds (N) reached in the final gate` or `verify failed N times in a row for the final gate`.
`final.verify.max_fails = 0` inherits `implement.verify.max_fails`.

When verify passes, each final reviewer reviews the entire change: the diff since the run base, every phase handoff's
forward-looking sections, the proposal, the design without its TODO, the verify summary, and any review context or
review-stage lens guidance. Their prompt asks whether the change meets the proposal's goals and calls out problems that
cross phases, such as duplicated helpers, a seam added in one phase and bypassed later, or a result that drifts from the
proposal. The final review is not skipped for a diff that only touches tests and docs, because the whole change is what
these reviewers judge.

After the code reviewers, the round runs one docs pass when the impact list or the touched docs are non-empty. It uses
the first final reviewer's role in its own session keyed `docs-final`, so its context never mixes with the code review.
Its prompt (`prompts/final-docs.md`) carries the docs map, the docs paths the run diff touched, the impact list, the doc
rules, and the diff packet. The map and impact list come from a fresh scan of the run worktree, so a run that forgot
`docs index` still shows the true map; a scan that fails drops both and logs the reason instead of stopping the run. The
impact list is every doc whose `covers` entries hold a path the run diff changed and that the diff did not edit. Each
listed doc gets one line under `## Docs checked`, either `still true: <why>` or `stale: <what is wrong and the fix>`. A
stale doc becomes a `[Docs]` finding and starts a fix round; once the worker edits the doc, it is in the diff and drops
off the next list. A docs pass that leaves a listed doc without a readable line is asked again once in the same
`docs-final` session against the same round's packet; that mechanical turn writes `final-docs-r<k>-docs.md` with only
`## Docs checked`, and the binary merges its doc verdicts in before it decides the gate. A doc still missing after the
re-ask is `not judged` and becomes one `[Docs]` issue, so the gate cannot approve on silence. The docs pass writes
`final-docs-r<k>.md` and `final-docs-r<k>.log`. Its verdict joins the round with the label `docs:<spec>`, so the run
summary and the ADR record it exactly as they record a code reviewer's doc verdicts.

`implement.final.docs_pass` defaults to `true`. Set it to `false` to leave doc verdicts to a custom final reviewer
template that renders `.ImpactDocs`; that template's verdicts merge beside the docs pass when both run, and a template
that does not render the list is not held to doc verdicts. The map's summaries remain the fallback for docs the impact
list does not name. The docs pass tells its reviewer to skip internal refactors with no visible behavior change and
never to ask for edits to an ADR. When `final.reviewers` is empty and every phase reviews early, the run approves after
verify. `--no-reviewers` clears both the run's reviewers and the final reviewers, so a run can turn every reviewer off.

Before the reviewers run, and before a run with no final reviewers approves, the gate applies the high-level doc guards
to the run diff. Each configured `[docs.high_level.<name>]` doc the diff touches is compared with its copy at the run
base. An edit to a `file`-guarded doc, or a changed or removed term in an `entries`-guarded doc, is an issue unless this
run's own change lists the doc in `amends` and is accepted. An edit an earlier phase made is caught too, because the
diff runs from the run base. Adding a glossary term is free. A violation joins the reviewer issues first, worded like
the `check` finding, as
`[Docs] GLOSSARY.md terms Run changed or removed; an accepted change must list glossary in amends`, and spends a review
round like any other issue. A verify-only run therefore cannot approve a guarded edit, and a worker that cannot revert
one stops the run when the round budget runs out.

Any `## Bad` issue sends the change to the final worker like a failed verify. The worker gets the reviewers' `Intent`,
`Good` bullets, and every issue, plus every handoff; verify runs again, and the final reviewers check the new
whole-change diff. Before each final review round, the binary syncs `Final review: <reviewer>` checkboxes under
`## Reviews` in `design.md`, resets them to `[ ]` across fix rounds, and ticks each approved reviewer's box `[x]`. A
reviewer that edits the worktree has its changes reset after every reviewer batch, blocked or not; an unblocked batch
stops the run. A gate that runs any fix round and then passes writes a `final` checkpoint under the last phase, with
task `0`, and folds the ticked `design.md` into the checkpoint; a clean first-pass approval folds `design.md` into the
branch checkpoint without adding a new checkpoint, so its checkpoints match a run without a gate. Real-commit runs
include the final checkpoint in the branch.

Each final review round writes its own packet under `.good-vibes/runs/<id>/diffs/final-r<k>/`, with the layout in
[Reviewer prompts](#reviewer-prompts). `k` counts final review rounds across the whole run and survives a resume and a
resync, so a later round never reuses an earlier round's packet. A reviewer that finds its prompt cut reads the saved
copy beside its verdict.

The run saves the final worker, the final reviewers, the final gate config, and the gate's stage. A resume keeps them
even when config changed, continues at the saved stage with the failed output or issues, and gets a fresh fix budget. It
does not repeat the last handoff or any phase. Passing `--max-rounds <n>` (`>= 1`) with `--resume` or `--run` updates
and saves that round budget for both the run and the final gate. With the picker on, a resume into the gate asks for the
lineup once, as above. When the run has no saved final lineup, the resume plan inherits the last task phase's worker and
the current config's final reviewers and verify commands, falling back to the run's reviewers when any phase uses
`change`. This works when the last phase is a parallel group too: the gate starts after the group lands and its combined
verify passes.

A final gate run writes `verify-final-r<round>.log`, its worker turn writes `worker-final-r<round>.log`, and its
reviewers write `final-review-r<k>-<n>.log`, all under `.good-vibes/runs/<id>/`. A doc re-ask adds
`final-review-r<k>-<n>-docs.log` and its file `final-review-r<k>-<n>-docs.md`. Its check rows stay on the run's final
gate, so every view shows the gate's checks rather than the last phase's. The archive step copies each verdict and its
saved prompt into the project's `.good-vibes/runs/<id>/`, so both survive the worktree and earlier rounds stay on disk.

## Close-out

After the final gate approves, and before the summary is written, a run writes `changes/<slug>/closeout.md`. The step is
on by default. Its fresh one-worker conversation uses `implement.closeout.worker`, the final gate's worker when that is
empty, and it reads the proposal, the design without its TODO, every phase handoff, and the final reviewers' `Intent`
and `Good` notes. `implement.prompts.closeout` replaces the template. The run saves the role and that setting, so a
resume keeps them.

An existing `closeout.md` is kept without starting a turn, so a file written by a person or an earlier step is left
alone.

The turn's **May-touch policy** lets it write only `closeout.md`. Its **Turn guard** resets any other edit and warns,
including on a blocked turn, so a resume keeps only the file. The file folds into the last checkpoint, so it lands with
the branch like `summary.md`; a run with no checkpoint has nothing to fold into.

A bad close-out never fails the run. A turn error, a timeout, a missing file, or a file still invalid after one repair
turn marks the step `failed` with a saved reason and lets the run finish `done`; an invalid file gets one repair turn in
the same conversation, with every problem named. The summary and `status` print `close-out: not written (<reason>)`, and
the `gv-close` skill still works. A hosted turn that blocks stops the run, and the resume continues the same turn.

The step is saved at run start. A stop during the turn leaves it `pending`, so the next pass writes again from a fresh
conversation, while `written` and `failed` are never retried. When `implement.closeout.auto_close` is `true` (default),
a written close-out triggers auto-close after `summary.md` is written: it folds it into the decision ADR at
`docs/decisions/<slug>.md`, or `<area>/<slug>.md` once areas are declared, and moves each replaced ADR into
`<area>/replaced/`. It then refreshes existing docs indexes, deletes `changes/<slug>/`, snapshots a `close` checkpoint
(and materializes it in real-commit modes), and updates `.good-vibes/runs/<id>/summary.md`. Auto-close failures are
soft: the worktree resets to the pre-close tree so `good-vibes done` still works, and a settled close never repeats on
resume. The close-out turn's spend joins the run totals and per-model rows.

## Run summary

When the run ends, the binary writes `changes/<slug>/summary.md` from data it already has: the run state, checkpoints,
handoff run logs, and gate verdicts. No agent writes it, so the same run always produces the same file. Its front matter
records the slug, run id, outcome (`done` or `stopped`), and generation time.

The summary covers:

- **Outcome**: done or stopped, the branch, each final reviewer's verdict and issue count, any open issues, a
  `Close-out` line (`written`, `pending`, or `not written (<reason>)`), and a `Close` line (`closed (<ADRPath>)`,
  `skipped`, `failed`, or `pending`) when enabled.
- **Totals**: tasks, phases, checkpoints, duration, cost (`$—` when no harness reported any), fresh input, cache-read,
  cache-write, and output tokens, and a per-model table when the run recorded one. The usage rollup counts unlanded
  lanes, in-flight windows, and the close-out turn alongside checkpoints.
- **Where the time went**: when a hosted harness recorded model, command, or gate time, a bucket table splits the run
  into worker model, worker commands, worker other, gate checks, review, and other, each with its share of the duration.
  A run whose harness reported no split shows one `Worker (split unknown)` row. Parallel lanes that overlap add an
  `Overlap` row naming the excess. After the table come up to five slowest commands, then one bullet per command that
  repeated a full configured check, beside every gate run of that check the run tallied. The section is absent for a run
  that recorded none of these fields, so older summaries keep their shape.
- **Phases**: each phase's tasks, totals, checkpoint names, review-fix and integration counts, and its handoff's `Done`
  text as written. A missing handoff or section says so; totals list input, output, cache-read, and cache-write tokens.
- **Final gate**: review rounds and verify failures used, the final verify result, and the issues still open.
- **Ship**: the base sync (`main a1b2c3 → d4e5f6`, resolved files, folded checkpoints), the branch's commit count and
  signature state, and what the recipe did: merged base tip, checked-out or kept branch, pushed base, or the PR link.
- **Docs checked**: each doc whose coverage the diff touched, with `updated` when the final diff edits it, or
  `still true:` and the reasons the docs pass or a custom reviewer gave, or `not judged` when none settled it. The
  section is absent when the gate had no docs on its list.

The summary is folded into the last checkpoint, so it lands with the branch when the run is replayed. A copy stays in
`.good-vibes/runs/<id>/summary.md`. A run that stops inside the gate also writes a summary, to the run folder only, with
outcome `stopped` and the open issues.

`good-vibes done` appends the `Docs checked` section to the ADR, so the doc verdicts outlive the change folder.

`implement` prints one short colored report after the ship recipe finishes, not the summary: stats, where the time went
when a hosted harness recorded a split, the final review, the base sync, commits and signature state, spend per model,
open issues, what the recipe did, the summary path, and the resume, `land:`, or `pr:` commands. A pipe or `NO_COLOR`
gets plain text. `status <slug>` prints the gate stage, the close-out state, and the summary path.

## Stopping and observing

A run stops on `max_rounds`, `implement.verify.max_fails`, three identical verify failures, two unchanged fix turns, a
failed per-turn pre-check, a harness error, a per-call timeout (`implement.call_timeout`), or a whole-run limit
(`implement.max_run_duration`). `--resume` continues the newest run, and `--run <id>` continues a named one. Every
worker and reviewer turn leaves a transcript under `.good-vibes/runs/<id>/`: `worker-p<n>-t<n>-a<n>.log` for a task,
`worker-note-p<n>-t<n>.log` for a note-fix turn, `worker-p<n>-review-a<n>.log` for a phase review fix,
`review-p<n>-t<n>-a<n>-<i>.log` for a task reviewer, and `handoff-review-p<n>-<i>.log` for a handoff reviewer. No
transcript exists for the phase handoff, because the binary assembles it from the notes into
`changes/<slug>/handoffs/phase-<n>.md`.

In a parallel group, a stop in one lane halts its siblings after their current task, and the run stops with the first
lane's reason. A resume restarts every lane that is not done from its saved position in its own worktree.
`status <slug>` adds the approved tasks of unlanded lanes to the design counts and lists each lane's phase, task, and
round.

Each gate run writes its own log there, named by step and attempt: `verify-p<phase>-t<task>-a<attempt>.log` for a task
turn and `verify-p<phase>-review-a<attempt>.log` for a phase review fix round. Attempts count every worker turn since
the phase started. For example, the first task of phase 2 (global task 3) on its first attempt writes
`verify-p2-t3-a1.log`, and a phase 1 fix turn after one task attempt writes `verify-p1-review-a2.log`. An integration
attempt writes `verify-integrate-<group>-a<attempt>.log`, and the final gate writes `verify-final-a<attempt>.log`. The
log holds every check with its status, output, duration, and any files it changed. A reused pass names its source,
finish time, and original duration in the heading, such as `### test (passed, reused from gate at 19:18:03, ran 1m50s)`,
then prints the stored tail of its output. Lanes use their own phase number, so two teams never write the same verify
file. No step overwrites another step's log.

Only one process drives a change at a time. A run holds a claim beside the run records, and a second start or resume
fails with the pid, host, and start time of the process that holds it. The claim ends when that process exits, including
Ctrl-C, so a crash never leaves it stale.

`good-vibes watch <slug>` draws a separate, read-only dashboard from that state and those files: phase, task, round,
review cadence, the check line, checkpoints, latest review, the final gate and its verdict, issues, stop reason, and the
tail of the newest transcript. The check line shows each configured check's glyph and time, with `○` queued, `●`
running, `✓` passed, `✗` failed, and `–` skipped. A reused pass keeps `✓` and prints `reused` in place of its time. A
running check counts up from its saved start, and a failed check also prints its name, log path, and up to eight lines
of its output. A running lane and the final gate block get their own check line. Rows stay after a verify, so the last
result is still there until the next one starts. A `●` row on a run that is not running can never finish, so
`status --json` and the panel read it as `canceled` and the watch line draws it as `○` instead of counting up. It loads
the same run view as `status` and the panel, so it follows the shared copy rule, counts lane ticks, and reports the same
phase states. In a parallel group it adds one row per running lane with that lane's phase, task, and round. With no slug
it follows the only unfinished run. Ctrl-C quits; `--once` prints one frame for a script or a quick look. The dashboard
exits when the run is done and never starts, stops, or resumes anything.

Inside Herdr the run also reports its position. In the desktop app (`HC_TERMINAL_ID`), the terminal shows `working` with
`gv <slug>` and a message naming the phase and task, `p<phase> <name> · t<task> <text> · r<round>/<max>`. It carries
`gv.change`, `gv.run`, and `gv.project` labels and marks the terminal blocked with the reason on a stop; the app raises
its own note and sound. The good-vibes panel draws one unified change-and-run card: run-wide active time, tokens, and
spend, an ordered phase stream with folded completed and queued ranges, per-lane verdicts and worktrees, and agent pills
with their own timing and spend. It keeps the run's saved status after the terminal record clears and selects the run's
own tab to reach its agents; only an older separate-space wall is claimed as a worktree space. In the multiplexer
(`HERDR_ENV=1`), `herdr pane report-metadata` sets the pane title and sidebar, a stop marks the pane blocked and sends a
`herdr notification show` toast, and a finish marks it done. A failed report only prints a warning and never changes the
run. See [run inside Herdr](../guides/herdr.md).

`good-vibes status --json` carries the same telemetry for the panel. The run has a `usage` block with active seconds,
cost, input, output, cache-read, and cache-write tokens, fresh input, the cache hit rate, and one row per model, summed
over checkpointed work plus any open `in_flight` window. The run and each phase also carry `cost_per_task` when spend
and finished tasks are known. Each phase, lane, and lineup role also carries its own scoped `usage`, each phase carries
its newest `review`, and each parallel lane carries its newest `review`. A role carries its `cost_share` and
`time_share` of the summed role totals. Every phase carries its `cadence` and a `review_label` worded for display
(`final review`, `review per phase`, `review per task`, or `no review`), and a run with a saved final lineup carries
`final` with the stage, reviewers, `reviewers_from`, and newest final review. The run cursor, each lane, and the final
gate carry `checks`: one row per configured check with its name, state, duration, the last lines of a failed check's
output, the absolute verify log, and `reused` with `reused_from` when the gate took a stored pass. Run-wide role usage
repeats across lanes by role name, so the panel reads phase or lane roles when it needs one agent's numbers. A run saved
before roles and in-flight windows still reports its checkpoint totals; a missing role split is simply absent.

`good-vibes implement <slug> --style orchestrated --print` resolves the roles and settings and prints them, the UI,
rounds, and next task without creating a run.

## Limits

- The claim that stops a second run is advisory: it stops other good-vibes processes on the same project copy, not other
  tools or another checkout.
- A reviewer prompt lists at most 250 changed files; a larger change shows the rest only in `index.md`.
- The Herdr runner keeps each turn's pane output as a tail in the transcript, not as a byte-for-byte log.
- `watch` shows the last saved check rows, so a line can lag the running gate by one save. It cannot control a run.
