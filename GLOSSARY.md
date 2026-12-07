---
id: glossary
title: Glossary
type: glossary
summary: The words good-vibes uses for its own domain, and the words to avoid.
tags: [glossary]
---

# Glossary

The words good-vibes uses for its own domain. Code, docs, and change folders should use these names. Add a term when the
work coins it; never reword or remove one without a change that amends this doc.

## Change

One unit of work, kept in `changes/<slug>/` while it is active. It moves through proposed, accepted, designed,
implementing, and closed, then leaves an ADR.

_Avoid:_ ticket, issue, item

## Proposal

`proposal.md`. Says why a change is worth making, its goals and non-goals, and the chosen direction.

## Design

`design.md`. Says how the change works. Its `## TODO` section is the plan a run follows.

## Key decisions

The first section of `design.md`, holding the choices a person makes before an agent plans the work: the approach and
what it ruled out, the parts of the system it touches and what must not change, and how we will know it works beyond the
tests. People write it; an agent fills it only when it is empty, and says so. `check` reports an empty one as an
`unfilled` error like any other required section.

_Avoid:_ assumptions, design notes

## Planner

The person or agent that writes a proposal or design. A planner reads the high-level docs, concepts, reference docs, and
ADRs, and distills what a worker needs into the design.

_Avoid:_ architect, designer

## Consult

One bounded planning question asked of a strong model in an interactive session, started by `good-vibes consult`. The
answer lands under `changes/<slug>/consults/`. A critique is a consult with the critic role that lists gaps as questions
instead of rewriting the proposal. See the [consult command](docs/reference/commands.md#good-vibes-consult) for the
brief, the permissions, and the stray-edit warning.

_Avoid:_ review, agent turn

## Unfilled section

A core proposal or design section that holds only its HTML guidance comment, or a design TODO that still holds the
scaffold's starter phase or task text. `good-vibes check` reports it as an `unfilled` error, and `accept`, `design`, and
`implement` refuse to advance past it. A missing section is a separate finding.

_Avoid:_ empty section, blank section

## Managed copy

A file or block good-vibes writes into a repo: a repo skill under `.agents/skills/gv-*/SKILL.md`, a copied harness
skill, or the block between `<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->` in `AGENTS.md` or `CLAUDE.md`.
Each copy carries an inline stamp, an HTML comment naming the version that last changed its text, so it can be compared
with the running binary without a separate record file. `good-vibes check` reports a repo skill or the `AGENTS.md` block
as older, newer, missing, differing, or edited. It does not inspect the `CLAUDE.md` block, which `init` and
`update --harness claude` refresh. `good-vibes update` rewrites stale copies.

_Avoid:_ generated file, template copy

## Managed block

The text between `<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->` that `init` and `update` own. `AGENTS.md`
holds the instructions. With `--harness claude`, `CLAUDE.md` holds a block whose body is only `@AGENTS.md`, Claude
Code's import line, so Claude reads the same instructions without a second copy. Text outside either block is never
rewritten; a missing block is appended or the file is created, a matching block is left alone, and half a block is an
error.

_Avoid:_ marker section, injected text

## Digest

`good-vibes analyze` turns finished run folders into one deterministic summary, and its JSON is the digest. It holds
coverage of the runs it could read, clustered review findings, the timetable of verify and task time, the speed levers
the history supports, and an inventory of the repo's existing checks, lenses, and guard files. The `gv-analyze` skill
reads it; the command's text view shows the same facts in a short table.

## Lens

A repo-owned section and guidance block that the flow adds to proposals and designs, and hands to reviewers. Config
declares it under `[lenses.<name>]` with a title, a guidance file, and the stages it applies to. Adding one is free;
removing or redefining one needs a change that amends this doc.

## Handoff

`changes/<slug>/handoffs/phase-<n>.md`, the Markdown note written at the end of a phase for whoever picks up the next
one. Later prompts, checkpoints, and close-out read this note.

## Pre-check

A named, read-only readiness command that must pass before `implement` starts an agent, and again before each worker
turn when its config sets `each_turn`. Config declares it under `[implement.pre_checks.<name>]` with the `run` command
and a `remedy` for a failure. Checks merge by name across config layers, and a project can suppress an inherited check
with `disabled = true`.

## Close-out

`closeout.md`. Written when every phase is done, either by an orchestrated run after the final gate approves or by the
`gv-close` skill. `good-vibes done` folds it into an ADR.

## Close state

The saved outcome of an automatic close: `pending`, `closed`, `skipped`, or `failed`, with the ADR path when closed. A
run keeps it as `close` in `state.json`, and `status` and the run summary report it. A closed state also carries the
task counts read before the change folder was deleted, and lets a landing print `closed: <ADRPath>` after the folder is
gone. It is not the [close-out](#close-out), the file the close reads.

## Follow-up

A finding the final gate approved with but did not fix. Once a review round passes `implement.final.blocking_after`,
only categories in `implement.final.late_blocking` keep the gate open; the rest move to the gate's `FollowUps`. A person
can also accept a spent gate's open findings with `good-vibes implement <slug> --accept-findings`. The close-out lists
every follow-up under `## Follow-ups`, and the run summary names them. A follow-up is not an unfixed blocking finding:
the gate kept that round open until the budget or the person's acceptance intervened.

_Avoid:_ nit, backlog item, tech debt

## ADR

A decision record in `docs/decisions/`. The lasting record of a closed change. The change folder is deleted. An ADR
lives in its area's folder under `docs/decisions/`, or in `unsorted/` when it has no declared area.

_Avoid:_ decision doc

## ADR map

The generated map of history. `docs/decisions/llms.txt` lists one line per [area](#area), and each
`docs/decisions/areas/<area>.txt` lists that area's ADRs, live first and replaced after. The main docs map links the top
map instead of listing history. A project with no declared areas keeps one flat `docs/decisions/llms.txt`. A doc type
gets its own map by setting `own_map = true`, which places it at `<dir>/llms.txt`.

## Breaking change

A change users must act on by hand to upgrade. A [proposal](#proposal) sets `breaking:` to one sentence naming what
broke and the fix, and `good-vibes done` copies it into the [ADR](#adr). The release notes list every breaking ADR under
Breaking changes; an ADR without the field is not breaking.

## Release notes

The Markdown `good-vibes release notes` prints for a tag range: every [ADR](#adr) whose slug is present at `--to` and
absent at `--from`, grouped under [Breaking changes](#breaking-change) or its [area](#area), with a link pinned to the
tag. A moved ADR is not new, because the range compares slugs, not added paths.

_Avoid:_ changelog

## Upgrade notice

The once-a-day line a clean release build prints to stderr when a newer release exists:

```text
good-vibes v0.5.0 is out (you have v0.4.2). Upgrade, then run good-vibes update in each repo.
```

The check reads the latest GitHub release and caches it under the user cache directory for a day. It runs only on a
terminal, outside CI, and only for a clean release build. `upgrade_notice = false` or `GOOD_VIBES_UPGRADE_NOTICE=false`
turns it off.

_Avoid:_ update nudge, version warning

## Area

A declared topic that groups ADRs. A decision doc carries one in its `area` front matter, and a proposal picks it from
the list in `good-vibes.toml` under `[docs.areas.<name>]`, where each area has a one-line summary. An ADR with no
declared area is unsorted, and lint flags it. An area is also a folder: `docs area set`, `rename`, and `sync` file each
ADR under `docs/decisions/<area>/`.

## Living docs

`docs/`. They describe the system as it is now, not its history. `README.md`, `ARCHITECTURE.md`, and `GLOSSARY.md` sit
outside the tree but are living docs too.

## Starter doc

A high-level doc whose committed copy is missing or still matches the template its `[docs.high_level.<name>]` table
names. The guard skips a starter doc, so `init` can write `ARCHITECTURE.md` and the first real fill needs no accepted
change that amends it. Whitespace is ignored, so a reflow or CRLF does not end the exemption. Once a filled copy is
committed, the doc is guarded like any other.

_Avoid:_ template doc, placeholder doc

## Doc budget

A doc type's limits on a doc's written lines, inline code spans per 100 written lines, and fence languages. Zero and an
empty list mean no cap. A doc over a limit gets a `budget-*` finding.

## Budget override

A `budget` block in a doc's front matter that loosens its type's [doc budget](#doc-budget) for that doc alone. It needs
a reason, and lint reports one the doc no longer needs.

## Coverage

The code a doc names in its `covers` front matter: plain project-relative files or directories, where a directory covers
every path under it. A change reads coverage to find the docs it must re-check, and the coverage report lists code
directories that no doc covers.

_Avoid:_ mapping, sources

## Impact list

The docs a diff must re-check: docs whose `covers` entries hold a changed path and that the diff did not edit. Decision
docs never appear. `good-vibes docs impact` prints the list in a session, and a run's docs pass judges every doc on it.

_Avoid:_ affected docs, touched docs

## Doc verdict

The docs pass's line for one doc on the impact list: `still true: <why>` or `stale: <what is wrong and the fix>`.
Verdicts live under `## Docs checked`. A stale verdict becomes a `[Docs]` issue. A missing one is the pass's gap: the
binary asks the docs pass again once, then raises one `[Docs]` issue naming the docs it still skipped. A custom final
reviewer template that renders `.ImpactDocs` is held to the same verdicts.

_Avoid:_ doc check, doc finding

## Generated region

A span of a doc between `<!-- good-vibes:generated <name> -->` and `<!-- good-vibes:end <name> -->` whose body comes
from the `docs.generated.<name>` command. `good-vibes docs generate` rewrites it, and `check` fails when it drifts.
Markers inside a code fence or an indented block are examples, not regions.

_Avoid:_ generated block, magic block

## Derived file

A whole file the docs index writes from the docs tree: `<docs root>/llms.txt`, any `llms.txt` under it, any
`areas/*.txt` under it, and the path in `docs.nav`. `good-vibes fix` regenerates one, so a merge conflict in it costs no
integration round.

_Avoid:_ generated doc, index file

## Generated file

A changed file whose content a tool produces instead of a person: a lockfile, a vendored or build artifact, or a file
whose header says a generator wrote it. A reviewer sees it marked with its reason in the [diff packet](#diff-packet)
index and reads its patch from `generated.diff`. A different thing from a [Generated region](#generated-region), which
is a marked span inside a living doc.

_Avoid:_ generated code, vendored file

## Fence check

The command a `docs.fences.<lang>` table names for one fence language. A full `check` sends each doc fence in that
language to the command on stdin and fails the sample on a non-zero exit. A `line N:` stderr line names the file line of
sample line N; other stderr becomes one finding on the opening fence. Identical samples run once, and a fence in a
generated region, an ADR, or under a `good-vibes:unchecked` marker is skipped.

_Avoid:_ sample test, snippet test

## Run

One orchestrated pass of `good-vibes implement` over a change. Its record is `state.json` in the run folder.

_Avoid:_ job, session

## Phase

A `### Phase N` heading in the TODO. Runs in order unless it shares a parallel group.

## Task

One checkbox in a phase. The worker does one task per turn loop, and reviewers approve it.

## Parallel group

Next-door phases marked with the same `Parallel:` name. Their phases can run at the same time.

## Team count

How many phases of a parallel group run at once (`implement.teams`).

## Lane

Where one phase runs. The run lane runs sequential phases, integration, and the final gate in the run's worktree. A
group lane runs one grouped phase in its own worktree and saves its progress in its own lane record.

## Lane recorder

The per-lane object that owns a lane's events, display updates, usage window, saves, and stop under one lock rule. Only
it takes the run lock to save a lane's record. It reads the lane's own cursor and budgets when it sends, so a run save,
a group lane save, and a report all carry that lane's phase, task, round, and verify counts instead of the run's.

## Landing

Merging a finished group lane back into the run's tree, in design order. The landing screen also finishes a run that
keeps its branch by hand.

## Ship recipe

The ordered steps an approved run follows to leave its branch: `ask`, `sign`, `merge`, `checkout`, `push`, or `pr`,
configured as `implement.final.ship`. Steps run in order; a recipe picks at most one of `merge`, `checkout`, and `pr`.
`ask` opens the landing screen and must be alone, and an empty recipe keeps the branch. A saved run keeps its recipe,
and an older saved `land` mode reads as a one-step recipe.

## Integration

The round that fixes a merge conflict or a failed verify after lanes land, and the same round fixes a run tree that
conflicts with its base before the final gate. A group round ends in an `integrate-<group>` checkpoint; a base sync
round ends in a `sync` checkpoint that folds the checkpoints which could not rebase.

## Base sync

The step before the final gate that moves the run's base to the base branch's tip. The binary three-way merges the run
tree with the new base, rebases each checkpoint tree the same way, and moves `base`. A clean sync adds no checkpoint; a
conflict goes through an integration round and folds the checkpoints that could not rebase into one `sync` checkpoint.
The base's changes are already reviewed, so the round keeps both sides' intent and the final reviewers see the result.

## Conflict forecast

The files a checkpoint would conflict in if the run landed on the base branch's current local tip. After each checkpoint
the runner three-way merges the checkpoint tree with that tip and saves `forecast` in `state.json`. A derived file that
would conflict is left out, because the binary regenerates it without a worker turn, so a forecast that finds only
derived paths stays clean. A clean forecast says nothing; a conflict forecast reads
`⚠ conflicts with main in 2 files: a.go, b.go` in `status`, `watch`, the feed, and the panel's run card. The forecast
reads local refs and writes no worktree; the base sync does the real merge before the final gate.

_Avoid:_ merge warning, conflict predictor

## Turn

One harness agent invocation: a prompt in, a transcript and a result out. A task's worker conversation spans several
turns when fix rounds continue it.

## Done file

The file a hosted turn writes last, at `<run folder>/turns/<turn>.done`, once all its work has finished. The desktop-app
runner clears it before a prompt and treats the turn as finished when the file exists and one more poll still shows the
agent idle on the same turn. Its contents are not parsed. A turn that needs a person writes the
[Block request](#blocker) instead.

## Turn guard

The check that runs after every role turn, on success, block, or failure. It reads the lane worktree before the call and
then undoes whatever the turn's may-touch policy forbids: reverted TODO ticks, a rewound branch, a reviewer's edit, or a
close-out's stray files. A guard stop ends the run, while a repaired turn continues with a warning.

## May-touch policy

What one turn may leave changed in its lane worktree. A worker may change anything but TODO ticks and the branch; a
reviewer may change nothing; the close-out may write its own file and nothing else. The Turn guard enforces the policy
on every outcome.

## Hold

A lane waiting in place for a person or a pause, saved on its cursor as a `kind`, `since`, and `until`. A hosted agent
blocked on a dialog in its pane holds the run in `running` status instead of stopping it; the blocker and pending
markers save as usual, and the lane re-runs the same turn through `pending` once the agent clears. The hold's deadline,
the run's time limit, or another lane's stop ends it as today's stop, with the same blocker and pending markers. A
resume clears a stale hold because the process that waited is gone. `implement.wait.timeout = "0s"` turns every hold
back into a stop.

## Blocker

The saved reason a turn waits for a person: the role, the Herdr agent when one exists, the question, and an optional
remedy. Every turn's prompt names an absolute request file inside its lane worktree; a valid request marks the turn
blocked even when a headless harness exits cleanly. A repeated hosted block keeps the saved question, and a successful
unblocked turn clears it. `pending` is separate: it says the prompt is already in flight, so a resume must settle that
turn instead of sending the prompt again.

_Avoid:_ nit, issue (those are reviewer findings)

## Round

One pass of a worker fix and the review or verify that follows it, bounded by `max_rounds`. A reviewer rejection or a
failed gate spends a round; a repair that precedes the first review does not.

_Avoid:_ attempt

## Verify

The configured commands a gate runs, such as lint, test, and docs lint. A pass is reused when the files it covers have
not changed.

## Gate

One verify run: one ordered set of named checks, with every check marked `fix = true` first, then the reading checks,
and the changed-file guard around them. A fixing check's writes count as changed files for the checks after it. The
binary may prepend a built-in fixing check, `gv-fix`, that runs `good-vibes fix` before the project's checks; the final
gate runs its full form. A project check named `gv-fix` keeps its own. The gate feeds its log to the worker and the
reviewers.

## Whole-run test

A test that drives a whole orchestrated run, or a whole `implement`, `ship`, or `pr` flow, through a real repository. It
calls `testkit.WholeRun`, which skips it under `-short`; the scoped `test-runs` check runs those tests again when a
change touches the run loop.

## Failure fingerprint

A hash of the failing check names and their normalized output. Each check's lines are trimmed, deduplicated, and sorted,
and timing and `(cached)` markers are dropped, so a tool that reorders output or prints the same failure twice hashes
the same. The run uses it to count identical gate failures and to tell the worker a failure matches its last attempt.

## Fixing check

A check configured with `fix = true`. The gate runs it before the reading checks, one at a time in config order. It may
rewrite files, and its exit status still passes or fails the gate. Its `paths` must cover every file it reads and
writes, because its pass is recorded against the tree it leaves.

## Fix

`good-vibes fix`, and the step of the same name. It rewrites the drift that has one right answer: ADR folders, ADR
summaries, closed dates, generated doc regions, and the docs index. It is idempotent, and it is the one command that
writes these files; `check` only reports them.

_Avoid:_ autoformat, repair

## Final gate

The optional last step after every phase: verify commands plus final reviewers, and the high-level doc guards. A gate
that runs a fix round and passes writes the `final` checkpoint.

## Checkpoint

A saved record of one finished task or handoff, with its commit and usage. The binary writes it.

## Checkpoint kind

The reason a checkpoint is written: `task`, `phase-fix`, `handoff`, `landing`, `integration`, `sync`, `final`, `close`,
or `summary`. The kind decides the record's name, ref, message, usage source, forecast refresh, and whether it commits
at once.

## Provenance trailers

The keyed lines at the end of a run commit that tie it back to its change: `Change`, `ADR`, `Phase`, `Task`, and
`Ticket`. A task commit carries one `Task: <N> (<first sentence>)` line; a phase commit carries one per task it folds
in, and a squash commit carries every task. The text is the approved task text, shortened and capped so the task
survives after the design is deleted. `internal/provenance` owns the keys and the shared writer and reader.

_Avoid:_ commit metadata, git notes

## Materialize

The one operation that writes a run's checkpoints to its branch: it groups the checkpoints, replays them, and saves the
grouping and new branch tip on the run. `commit`, `sign`, landing, and the run loop all materialize.

## Transcript

The complete terminal output of one harness turn, saved under `.good-vibes/runs/<id>/`, for diagnosing that turn. The
phase handoff has no transcript: the binary assembles it into the Markdown note from the task notes.

## In-flight

Usage from turns that have run but are not yet in a checkpoint.

## Worktree

The git worktree a run or lane works in. The main tree holds the main copy of the change.

## Complexity

An author's rating of a change or phase (`low`, `medium`, or `high`) by how hard it is for an agent to implement
correctly. The change's maximum complexity sets the run-wide round budget through `implement.complexity`.

## Risk

An author's rating of a change or phase (`low`, `medium`, or `high`) by blast radius and verification coverage. The
higher of a change's complexity and risk selects its pair, and the maximum risk sets review cadence and final-gate
overrides through `implement.risk`.

## Role

A slot in a run: the worker, or reviewer N. Each role runs one harness agent.

## Worker

The role that writes code for a task.

## Working set

The files a run has changed through its last checkpoint, with added and removed line counts. A fresh worker session
lists them under `## Working set`, with files changed in the current phase first and marked `this phase`. The list
leaves out the change folder and caps at 40 files, naming the rest in a `… and N more` line. A failed git read reports a
warning and leaves the section out.

## Review standards

The text every reviewer applies to its findings: the built-in coding-standards document, or the files
`implement.review_context` names in its place, followed by the review-stage lenses. `@default` in `review_context` names
the built-in document; an empty list turns the standards off. A task, phase, or handoff reviewer sees them on its first
prompt, and a final reviewer in its run-constant system text.

## Reviewer

A role that reviews a task or phase and writes a verdict.

## Diff packet

The folder an orchestrated run writes for one reviewer turn. `index.md` lists every changed file, `source.diff` holds
the source patches, `generated.diff` holds the generated ones, and `files/<repo path>.patch` holds one whole patch per
source file. A reviewer reads the packet instead of receiving the diff in its prompt.

_Avoid:_ diff bundle, patch folder

## Lineup

The worker, reviewers, and round budget for one phase.

## Roster

The saved lineup for every phase of a run. Phase boundaries follow it.

## Review cadence

When a phase's reviewers run: `change` defers the phase to the final gate, `phase` reviews after the phase, and `task`
reviews after every task.

## Review plan

Where a run reviews, from the roster and the final gate: which phases review per phase or per task, and whether the
final gate reviews. The Phase Customizer's `REVIEW` cell and the `Cadence` row say when review happens, and `status` and
the feed use `final review`, `review per phase`, `review per task`, or `no review`.

## Suggested cadence

The review cadence a new run proposes from a phase's ratings. A phase starts from its risk's entry in
`implement.suggest.cadence`, high complexity raises it one step, and `implement.suggest.defer_limit` moves the
highest-rated phases off `change` until only that many defer to the final gate. The Launchpad, `--print`, and `status`
mark it `suggested · <reason>`. A person's edit, a risk entry, and an explicit `implement.review_cadence` all win over
it.

## Reviews checklist

The optional `## Reviews` section in `design.md`. The binary seeds, ticks, and resets its `Phase <N> review:` and
`Final review:` checkboxes; `done`, `check`, and `implement` enforce them.

## Profile

A saved set of run settings that `--profile` starts from. It changes values, not the order of steps.

## Pair

A named worker-and-reviewer lineup from `[implement.pairs.<name>]`, applied to a whole run. `implement.rating_pairs`
maps a change's rating to a pair, and a profile may name one. The pair replaces per-level workers and reviewers, so
every phase uses its worker and reviewers. The Launchpad also offers the lineups that past runs used, labeled `used`,
most used first.

_Avoid:_ team, combo

## Tier

An abstract model slot such as `top` or `mid`, mapped to a concrete model per harness in `[harness.<name>.tiers]`. A
role can also name a harness or an exact model id instead.

_Avoid:_ model class

## Harness

An agent CLI good-vibes drives, such as Claude, OpenCode, or agy, through a harness adapter.

## Machine

What this computer can run: the harnesses discovery probed, each role's exact model, and the ranked candidates. The
start plan and pair warnings read it through one port, so a test fake can stand in for the catalog.

## Step

What a harness turn is for: a task, a fix, a handoff, an integration, or a final turn. It travels on the harness request
next to the role.

## Usage

The spend of one or more turns: active time, cost (and whether cost is known), and input, output, and cached tokens,
with a per-role split.

## Time ledger

Where a run's active time went: model streaming, tool commands, gate checks, review, and other. It rides on `Usage` as
`model_ms`, `command_ms`, and `verify_ms`, and a role entry keeps its own model and command time. A harness that reports
no split leaves the model and command parts zero.

## Usage rollup

The one function that totals usage for a run, phase, lane, or task scope. It holds the rules for unknown cost, in-flight
turns, and lanes that have or have not landed.

## Run policy

The one effective set of limits and choices a run uses: the saved run settings, with config filling any field the run
saved before it existed. Round budgets, verify-failure budgets, review cadence, ship recipe, and team count come from
it, so the loop, a resume, and every view agree after a config edit.

## Run view

The one read-only answer to "what is this run doing": run record, which copy of the change to show, task and phase
progress including lane ticks, phase state, lane rows, latest reviews, and usage. Status, watch, the status feed, and
the TUI dashboard all render it.

## Hosted dashboard

The status-only dashboard a desktop Herdr run draws when the Herdr runner puts each agent in its own native pane. It
shows the plan, lanes, the `COMPONENTS` table (agent and verify rows), any open `REVIEW ISSUES`, and the Cost & Stats
band, with no Live Inspector. The full Event Log sits behind the `l` toggle.

## Phase state

Done, active, or queued. Decided by the run view.

## Status feed

The JSON from `good-vibes status --json`. A wire shape over the run view for the Herdr panel.

## Start plan

What a new run can start with: single session, each resolved pair (flag, profile, rating config, used, or suggested),
the current config, and each named profile, plus the initial choice and the `--no-pick` and `--print` default.

## Resume plan

What a resume will run: roles, roster, final gate lineup, and team count. The saved run sets its defaults. The preview
shows it, the person can change any of it, and the run starts from it.

## Round loop

The shared `work -> verify -> review -> approve` cycle used by tasks, phase reviews, group integration, and the final
gate. Each round loop tracks its own round counter, attempt and verify-failure budgets, stage store, and feedback sink.

## Publish

Pushing a finished run branch safely (checking that the remote tip matches the last pushed commit before any
force-with-lease update) and opening or updating its pull request with the ADR or proposal title and rendered `pr-body`.

## Stack

A chain of dependent pull requests whose base branches follow each change's base branch or dependency order, published
bottom-to-top and linked when the provider supports stacks.
