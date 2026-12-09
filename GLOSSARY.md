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

The first `design.md` section, holding the choices a person makes before an agent plans the work. People write it; an
agent fills it only when empty, and says so.

_Avoid:_ assumptions, design notes

## Planner

The person or agent that writes a proposal or design, distilling what a worker needs from the high-level docs, concepts,
reference docs, and ADRs.

_Avoid:_ architect, designer

## Consult

One bounded planning question asked of a strong model by `good-vibes consult`, answered under
`changes/<slug>/consults/`. A critique is a consult with the critic role, listing gaps as questions instead of rewriting
the proposal.

_Avoid:_ review, agent turn

## Unfilled section

A core proposal or design section holding only its HTML guidance comment, or a TODO that still holds scaffold text.
`check` reports it as an `unfilled` error; a missing section is separate.

_Avoid:_ empty section, blank section

## Managed copy

A file or block good-vibes writes into a repo, such as a repo skill or the [managed block](#managed-block) in
`AGENTS.md`. Each carries an inline stamp naming its last version, so `check` compares it with the binary and `update`
rewrites stale copies.

_Avoid:_ generated file, template copy

## Managed block

The text between `<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->` that `init` and `update` own. Text outside it
is never rewritten; a missing block is added, and half a block is an error.

_Avoid:_ marker section, injected text

## Digest

The deterministic JSON summary `good-vibes analyze` writes from finished runs: coverage, clustered review findings, the
timetable, the speed levers, and the repo's checks, lenses, and guard files. The `gv-analyze` skill reads it.

## Lens

A repo-owned section and guidance block that the flow adds to proposals and designs, and gives reviewers. Adding one is
free; removing or redefining one needs a change that amends this doc.

## Handoff

`changes/<slug>/handoffs/phase-<n>.md`, the note written at the end of a phase for whoever picks up the next one. Later
prompts, checkpoints, and close-out read it.

## Pre-check

A named, read-only readiness command that must pass before `implement` starts, and before each worker turn when
configured. Its `[implement.pre_checks.<name>]` table gives the `run` command and a `remedy`.

## Close-out

`closeout.md`. Written when every phase is done, by the run after the final gate approves or by the `gv-close` skill.
`good-vibes done` folds it into an ADR.

## Close state

The saved outcome of an automatic close: `pending`, `closed`, `skipped`, or `failed`, with the ADR path when closed. A
run keeps it as `close` in `state.json`, and `status` reports it. It is not the [close-out](#close-out) file.

## Follow-up

A finding a task, phase, or final review approved with but did not fix. Past its `blocking_after` budget a round keeps
open only late-blocking categories; the rest move to the lane's `FollowUps`, and the close-out lists them.

_Avoid:_ nit, backlog item, tech debt

## ADR

A decision record in `docs/decisions/`. The lasting record of a closed change, whose folder is deleted.

_Avoid:_ decision doc

## ADR map

The generated map of history. `docs/decisions/llms.txt` lists one line per [area](#area), and each area file lists its
ADRs, live first and replaced after.

## Breaking change

A change users must act on by hand to upgrade. A [proposal](#proposal) sets `breaking:` to one sentence naming what
broke and the fix, which `good-vibes done` copies into the [ADR](#adr).

## Release notes

The Markdown `good-vibes release notes` prints for a tag range: every [ADR](#adr) present at `--to` and absent at
`--from`, grouped under [Breaking changes](#breaking-change) or its [area](#area). A moved ADR is not new.

_Avoid:_ changelog

## Upgrade notice

The once-a-day line a clean release build prints to stderr when a newer release exists. See
[Upgrade](docs/guides/install.md#upgrade) for when it runs and how to turn it off.

_Avoid:_ update nudge, version warning

## Area

A declared topic that groups ADRs, listed under `[docs.areas.<name>]` in `good-vibes.toml` and filed under
`docs/decisions/<area>/`. A decision doc carries one in its `area` front matter; an ADR without one is unsorted.

## Living docs

`docs/`. They describe the system as it is now, not its history. `README.md`, `ARCHITECTURE.md`, and `GLOSSARY.md` sit
outside the tree but are living docs too.

## Starter doc

A high-level doc whose committed copy is missing or still matches its template. The guard skips it, so `init` can write
`ARCHITECTURE.md` without an accepted change; once a filled copy is committed, it is guarded like any other.

_Avoid:_ template doc, placeholder doc

## Doc budget

A doc type's limits on written lines, inline code spans per 100 lines, and fence languages. Zero and an empty list mean
no cap; a doc over a limit gets a `budget-*` finding.

## Budget override

A `budget` block in a doc's front matter that loosens its type's [doc budget](#doc-budget) for that doc alone. It needs
a reason, and lint reports one the doc no longer needs.

## Coverage

The code a doc names in its `covers` front matter: project-relative files or directories, where a directory covers every
path under it. A change reads coverage to find the docs it must re-check.

_Avoid:_ mapping, sources

## Impact list

The docs a diff must re-check: docs whose `covers` entries hold a changed path and that the diff did not edit. Decision
docs never appear. `good-vibes docs impact` prints it.

_Avoid:_ affected docs, touched docs

## Doc verdict

The docs pass's line for one doc on the impact list: `still true: <why>` or `stale: <what is wrong and the fix>`. A
stale verdict becomes a `[Docs]` issue, and a missing one raises an issue naming the skipped doc.

_Avoid:_ doc check, doc finding

## Generated region

A span of a doc between `<!-- good-vibes:generated <name> -->` and `<!-- good-vibes:end <name> -->` whose body comes
from the `docs.generated.<name>` command. `check` fails when it drifts.

_Avoid:_ generated block, magic block

## Derived file

A whole file the docs index writes from the docs tree, such as `<docs root>/llms.txt` or the path in `docs.nav`.
`good-vibes fix` regenerates one, so a merge conflict in it costs no integration round.

_Avoid:_ generated doc, index file

## Generated file

A changed file a tool produces instead of a person: a lockfile, a build artifact, or a file whose header names a
generator. A reviewer sees it marked with its reason in the [diff packet](#diff-packet) index and reads its patch from
`generated.diff`.

_Avoid:_ generated code, vendored file

## Fence check

The command a `docs.fences.<lang>` table names for one fence language; a full `check` sends each such fence to it on
stdin and fails on a non-zero exit. Identical samples run once, and generated, ADR, and unchecked fences are skipped.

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

Where one phase runs. The run lane runs sequential phases, integration, and the final gate in the run's worktree; a
group lane runs one grouped phase in its own worktree.

## Lane recorder

The per-lane object that owns a lane's events, display updates, usage window, saves, and stop under one lock rule. Only
it takes the run lock to save a lane's record, so a save or report carries that lane's counts, not the run's.

## Landing

Merging a finished group lane back into the run's tree, in design order. The landing screen also finishes a run that
keeps its branch by hand.

## Ship recipe

The ordered steps an approved run follows to leave its branch: `ask`, `sign`, `merge`, `checkout`, `push`, or `pr`.
Steps run in order, and a recipe picks at most one of `merge`, `checkout`, and `pr`; an empty recipe keeps the branch.

## Integration

The round that fixes a merge conflict or failed verify after lanes land, or a run tree conflicting with its base before
the final gate. A group round ends in an `integrate-<group>` checkpoint; a base sync round ends in `sync`.

## Base sync

The step before the final gate that moves the run's base to the base branch's tip, merging the run tree and rebasing
each checkpoint. A clean sync adds no checkpoint; a conflict goes through integration and folds the unrebasable
checkpoints into one `sync` checkpoint.

## Conflict forecast

The files a checkpoint would conflict in if the run landed on the base branch's tip. The runner merges each checkpoint
tree with that tip and saves `forecast` in `state.json`. A conflict shows `⚠ conflicts with main in 2 files` in `status`
and the panel.

_Avoid:_ merge warning, conflict predictor

## Turn

One harness agent invocation: a prompt in, a transcript and a result out. A task's worker conversation spans several
turns when fix rounds continue it.

## Done file

The file a hosted turn writes last at `<run folder>/turns/<turn>.done`, once its work is finished. The runner clears it
before a prompt and treats the turn as done once it exists and a further poll shows the agent idle.

## Hold

A lane waiting in place for a person or a pause, saved with a kind and a deadline. A hosted agent blocked on a dialog
holds the run in `running` instead of stopping it. The deadline, the time limit, or another lane's stop ends it as a
stop.

## Blocker

The saved reason a turn waits for a person: the role, the question, and an optional remedy. A valid request file in the
lane worktree marks it blocked even when a headless harness exits cleanly. `pending` is different: the prompt is in
flight, so a resume settles it rather than resending.

_Avoid:_ nit, issue (those are reviewer findings)

## Round

One pass of a worker fix and the review or verify that follows it, bounded by `max_rounds`. A reviewer rejection or a
failed gate spends a round; a repair that precedes the first review does not.

_Avoid:_ attempt

## Verify

The configured commands a gate runs, such as lint, test, and docs lint. A pass is reused when the files it covers have
not changed.

## Gate

One verify run: one ordered set of named checks, with every fixing check first, then the reading checks, and the
changed-file guard around them. A fixing check's writes count as changes for the checks after it.

## Fixing check

A check configured with `fix = true`. The gate runs it before the reading checks, in config order, and it may rewrite
files. Its `paths` must cover every file it reads and writes.

## Fix

`good-vibes fix`, and the step of the same name. It rewrites drift that has one right answer, such as ADR folders,
closed dates, generated regions, and the docs index. It is idempotent; `check` only reports.

_Avoid:_ autoformat, repair

## Final gate

The optional last step after every phase: verify commands plus final reviewers, and the high-level doc guards. A gate
that runs a fix round and passes writes the `final` checkpoint.

## Checkpoint

A saved record of one finished task or handoff, with its commit and usage. The binary writes it.

## Provenance trailers

The keyed lines at the end of a run commit that tie it to its change: `Change`, `ADR`, `Phase`, `Task`, and `Ticket`. A
task commit carries one `Task:` line, a phase commit one per task it folds in, and a squash commit every task.

_Avoid:_ commit metadata, git notes

## Transcript

The complete terminal output of one harness turn, saved under `.good-vibes/runs/<id>/` for diagnosing that turn. A phase
handoff has none: the binary assembles it from the task notes.

## Worktree

The git worktree a run or lane works in. The main tree holds the main copy of the change.

## Complexity

An author's rating of a change or phase (`low`, `medium`, or `high`) by how hard it is for an agent to implement
correctly. The change's maximum sets the run-wide round budget through `implement.complexity`.

## Risk

An author's rating of a change or phase (`low`, `medium`, or `high`) by blast radius and verification coverage. The
maximum sets review cadence and final-gate overrides through `implement.risk`.

## Role

A slot in a run: the worker, or reviewer N. Each role runs one harness agent.

## Worker

The role that writes code for a task.

## Working set

The files a run has changed through its last checkpoint, with added and removed line counts. A fresh worker session
lists them under `## Working set`, current-phase files first and marked `this phase`, leaving out the change folder.

## Review standards

The text every reviewer applies to its findings: the built-in coding-standards document, or the files
`implement.review_context` names, followed by the review-stage lenses. `@default` names the built-in; an empty list
turns them off.

## Reviewer

A role that reviews a task or phase and writes a verdict.

## Diff packet

The folder an orchestrated run writes for one reviewer turn. `index.md` lists every changed file, and `source.diff`,
`generated.diff`, and per-file patches hold the diffs. A reviewer reads it instead of receiving the diff in its prompt.

_Avoid:_ diff bundle, patch folder

## Lineup

The worker, reviewers, and round budget for one phase.

## Roster

The saved lineup for every phase of a run. Phase boundaries follow it.

## Review cadence

When a phase's reviewers run: `change` defers the phase to the final gate, `phase` reviews after the phase, and `task`
reviews after every task.

## Suggested cadence

The review cadence a new run proposes from a phase's ratings, starting from `implement.suggest.cadence` and raised one
step by high complexity. The Launchpad, `--print`, and `status` mark it `suggested`, and a person's edit or explicit
`implement.review_cadence` wins.

## Reviews checklist

The optional `## Reviews` section in `design.md`. The binary seeds, ticks, and resets its `Phase <N> review:` and
`Final review:` checkboxes, and `done`, `check`, and `implement` enforce them.

## Profile

A saved set of run settings that `--profile` starts from. It changes values, not the order of steps.

## Pair

A named worker-and-reviewer lineup from `[implement.pairs.<name>]`, applied to a whole run. `implement.rating_pairs`
maps a rating to a pair, a profile may name one, and the pair replaces per-level workers and reviewers.

_Avoid:_ team, combo

## Tier

An abstract model slot such as `top` or `mid`, mapped to a concrete model per harness in `[harness.<name>.tiers]`. A
role can also name a harness or an exact model id instead.

_Avoid:_ model class

## Harness

An agent CLI good-vibes drives, such as Claude, OpenCode, or agy, through a harness adapter.

## Machine

What this computer can run: the harnesses discovery probed, each role's exact model, and the ranked candidates. The
start plan and pair warnings read it through one port.

## Step

What a harness turn is for: a task, a fix, a handoff, an integration, or a final turn. It travels on the harness request
next to the role.

## Usage

The spend of one or more turns: active time, cost (and whether it is known), and input, output, and cached tokens, with
a per-role split.

## Run view

The one read-only answer to "what is this run doing": the run record, the copy of the change to show, progress including
lane ticks, phase state, latest reviews, and usage. Status, watch, the feed, and the dashboard render it.

## Hosted dashboard

The status-only dashboard a desktop Herdr run draws when each agent has its own pane. It shows the plan, lanes, the
`COMPONENTS` table, open `REVIEW ISSUES`, and the Cost & Stats band, with no Live Inspector.

## Status feed

The JSON from `good-vibes status --json`. A wire shape over the run view for the Herdr panel.

## Start plan

What a new run can start with: single session, each resolved pair (flag, profile, rating config, used, or suggested),
the current config, and each named profile, plus the `--no-pick` and `--print` default.

## Resume plan

What a resume will run: roles, roster, final gate lineup, and team count. The saved run sets its defaults, and the run
starts from the preview the person can change.

## Round loop

The shared `work -> verify -> review -> approve` cycle used by tasks, phase reviews, group integration, and the final
gate. Each round loop tracks its own round counter, budgets, stage store, and feedback sink.

## Publish

Pushing a finished run branch safely, checking the remote tip before any force-with-lease update, and opening or
updating its pull request with the ADR or proposal title and rendered `pr-body`.

## Stack

A chain of dependent pull requests whose base branches follow each change's base branch or dependency order, published
bottom-to-top and linked when the provider supports stacks.
