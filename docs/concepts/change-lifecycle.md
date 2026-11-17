---
id: change-lifecycle
title: Change lifecycle
type: concept
summary: A change moves from a proposal through a design and a close-out to an ADR, the only record it leaves.
tags: [flow, changes]
covers:
  - internal/change
  - internal/check
  - internal/templates/files/proposal.md
  - internal/templates/files/design.md
---

# Change lifecycle

A change is one folder under `changes/`. It holds a proposal, a design, the phase handoffs, the run summary, and at the
end a close-out. The binary owns structure, status, and closing. People and agents own the prose. When a change closes,
its ADR is the only record it leaves; the folder is deleted.

## Statuses

`proposal.md` front matter carries the status:

| Status | Meaning |
|---|---|
| `proposed` | Someone wrote the why and the problem |
| `accepted` | A person or team agreed to it |
| `designed` | The design passes the TODO grammar |
| `implementing` | A session started; unfinished tasks remain |
| `done` | Set by older versions of `done`; a closed change now has no folder |
| `rejected` | The change will not happen |

`good-vibes status` lists active changes. A leftover `changes/archive/` folder from an older version is skipped.

An orchestrated run works in `.good-vibes/worktrees/<slug>`. After the run finishes, `status` keeps reading that
worktree until its tasks are landed in the main checkout, so a completed run does not drop back to `0/N` before
`good-vibes commit <slug> --merge` or `--checkout`. `status` also flags open reviews with `(reviews D/T)` or
`(gate: unapproved)`, and `status <slug>` prints `reviews: D/T passed` when `## Reviews` is present, alongside the
final gate's stage and the path to the run summary.

When an orchestrated run ends, the binary writes `changes/<slug>/summary.md` with the outcome, totals, phase notes, gate
result, and open issues. The summary lands with the branch and gives the close-out its facts.

## Proposal front matter

Every proposal starts with strict YAML front matter. `propose` writes `slug`, `status`, and `created`. `accept` records
`accepted_by`, `accepted_at`, and, when a review link is given, `accepted_in`.

Add `depends_on` to list the changes that must finish before this one starts:

```yaml
depends_on: [usage-rollup, rate-limit-api]
```

Entries keep their order, and a change can edit the list by hand at any point. `good-vibes check` reports a `depends`
error for an invalid slug, a duplicate, a change that depends on itself, a missing or rejected change, and a cycle such
as `a -> b -> a`. An open dependency that resolves is waiting, not a finding.

`good-vibes implement` refuses a change with an unmet dependency before the start screen, a resume picker, a session, or
an orchestrated run begins. The error names each dependency and its state, such as `a (designed)`, and points at
`depends_on` as the override. A dependency is met when it reaches `done` or `good-vibes done` writes its ADR. The gate
reads the main checkout, not a run worktree, so closing a dependency on main unblocks a resume even though the worktree
still holds the old copy. `--print` never stops: it adds a `waits on: a (designed)` line to the plan and writes nothing.

Add `tickets` to link the change to its issue in an external tracker:

```yaml
tickets: [jira:PLAT-123, linear:ENG-1]
```

Each entry is `<system>:<key>`. The system is a lowercase name such as `jira` or `linear`; the key starts with a letter
or digit and uses letters, digits, and `-_.:/+#`, so it is safe to pass to a fetcher.
`good-vibes propose <slug> --ticket jira:PLAT-123` writes the list, and `good-vibes ticket <slug> --add` / `--remove`
edits it. The command validates and de-duplicates the list, and refuses to remove a link that is not there. The list can
also be edited by hand at any point.
`good-vibes check` reports a `tickets` error for a malformed reference and warns when a linked system has no fetch
command. `good-vibes status <slug>` prints the links. `good-vibes ticket <slug>` fetches each linked ticket's context
and prints it under a `## <ref>` heading; a failed fetch prints in place and still exits 0. `propose`, `status`, and
`check` never fetch a ticket.

Add `effort` to rate how hard the whole change is:

```yaml
effort: medium
```

The level is `easy`, `medium`, or `hard`. It rates the model reasoning depth and context breadth the work needs, not
human hours or diff size, because `[implement.effort]` uses it to pick worker and reviewer models. The design replaces
this first guess once the work is planned, and the propose skill asks for a one-sentence reason in Decision. Leave the
key out to leave the change unrated.

Add `amends` to declare the high-level docs the change may edit:

```yaml
amends: [architecture, glossary]
```

The names are the configured `[docs.high_level.<name>]` tables, `architecture` and `glossary` by default. The list is
how a person accepts an edit to a guarded page. `good-vibes check` fails an edit to `ARCHITECTURE.md` that no accepted
change amends, and the same for a change to or removal of a `GLOSSARY.md` term. Adding a glossary term is free. A
`proposed` or `rejected` change does not unlock a doc, even with `flow.require_accept` off: the guard exists to require
a person. The rule runs under `--fast` too, so the pre-commit hook catches a session-style edit.
`good-vibes propose <slug> --amends architecture,glossary` writes the list, and it can be edited by hand at any point.
`check` reports an `amends` error for a name that is not a configured high-level doc.

## Steps

1. **Propose.** `good-vibes propose <slug>` writes the template. Fill in Context, Goals and non-goals, and Decision.
   `--depends-on` records changes that must finish first, `--ticket` records tracker links, and `--amends` declares the
   high-level docs the change may edit.
2. **Accept.** `good-vibes accept <slug> --by a,b [--in <url>]` records who agreed and when, plus where the review lives
   when there is a link. With `flow.require_accept` on, `design` and `implement` refuse an unaccepted change.
3. **Design.** `good-vibes design <slug>` writes the template. Run it again once the TODO section is valid to move the
   status to `designed`.
4. **Implement.** `good-vibes implement <slug>` starts one harness session for the next phase. The prompt carries the
   proposal, the design, the latest handoff, and that phase's tasks. Manual runs work the phases in order and update the
   docs each phase invalidates. Orchestrated runs work in a linked worktree and leave hidden checkpoints; see
   [orchestrated runs](orchestrated-runs.md#worktree-and-main-tree) for landing the branch.
5. **Close out.** The `close` skill reads the proposal, design, run summary when one exists, and handoffs, then writes
   `changes/<slug>/closeout.md`. A person reviews it. The summary's `Docs checked` section is carried into the ADR as
   the record of what was judged, so the close-out mentions a doc only when a judgment needs explaining.
6. **Done.** `good-vibes done <slug>` writes `docs/decisions/<slug>.md` from the proposal and the close-out, then
   deletes `changes/<slug>/`. It also removes any leftover run worktree under `.good-vibes/worktrees/<slug>`, deletes
   the change's hidden `refs/good-vibes/<slug>/*` checkpoint refs, and deletes the local run branch when it is already
   merged into `HEAD`. Anything worth keeping must be in the ADR or `docs/` by then.

## The TODO contract

`design.md` ends with a `## TODO` section. Each `###` heading is a phase and each checkbox is a task. Phases run in
order, and each phase should leave the repo green. A task may wrap onto indented continuation lines; the parser joins
them into one task, so a reflowed task keeps its full text.

Give each phase 1–3 vertical tasks. A task is a working slice: behavior and its tests land together. Do not write
standalone "add tests" tasks or split one feature into horizontal layers like types, helpers, wiring, and tests.

A `Docs:` task is optional. Put doc updates in the task that changes the behavior. When doc work spans the whole phase,
end the phase with one `Docs:` task naming the docs it updates. `Docs: none (reason)` is still valid and the binary
approves it without an agent turn, but a phase with no doc work can leave the task out.

```markdown
## TODO

### Phase 1: Storage

- [ ] Add the rate_limits migration with its migration test
- [ ] Add the rate limit store and test its window trimming
- [ ] Docs: update docs/reference/schema.md
```

`good-vibes check` enforces this grammar. `good-vibes done` refuses to close a change while any task is unchecked,
unless `--force` is passed.

An optional `## Reviews` section after `## TODO` holds binary-owned checkboxes for phase and final reviews
(`- [ ] Phase <N> review: <reviewer>` and `- [ ] Final review: <reviewer>`). The binary seeds and ticks them during
orchestrated runs; agents never edit or tick them. `good-vibes check` validates the section's syntax, errors when
`status: done` leaves any `## TODO` or `## Reviews` box open, and warns when all tasks are checked while reviews remain
open. `good-vibes done` refuses to close a change with open `## Reviews` boxes (unless `--force` is passed) or an
unapproved final gate on its latest run, and `good-vibes implement` refuses to recommend `done` while open reviews
remain.

### Parallel groups

A phase can join a parallel group with a `Parallel: <name>` line directly under its heading, before its tasks. Use the
same name on every phase in the group:

```markdown
### Phase 3: Add the export command

Parallel: surfaces

- [ ] ...

### Phase 4: Add the dashboard panel

Parallel: surfaces

- [ ] ...
```

A group marks phases that depend only on the work before the group, not on each other. `good-vibes check` enforces two
rules:

- A group needs at least two phases.
- A group's phases must be next to each other in the TODO. Reusing a name for a second run of phases breaks this rule;
  give each group its own name.

A TODO without `Parallel:` lines reads as it always did: every phase runs in order.

### Effort ratings

Rate the design with an `Effort: <level> (<reason>)` line under `## TODO`, before the first phase. A phase can carry its
own line under its heading, before its tasks. The first word is the level, `easy`, `medium`, or `hard`, and the rest is
the reason:

```markdown
## TODO

Effort: hard (subtle state-machine invariants across resume and lanes)

### Phase 1: Add the rating parser

Effort: easy (follows the existing front-matter parser in one package)

- [ ] ...
```

The level rates the reasoning depth and context breadth an agent needs to implement and review the work, so
`implement.effort` can route it to models that can hold it. It is not human hours, file count, or lines of code:

- `easy` — narrow, pattern-following context. A local, well-specified change that follows an existing pattern in one or
  a few files, with simple verification and no subtle state or cross-package invariants. A fast or mid-tier model
  implements and reviews it reliably.
- `medium` — multi-seam context and moderate design judgment. Coordinates across several packages or interfaces, adds a
  seam or state transition, or weighs trade-offs while holding multiple modules in context. A capable model tracks
  contracts across boundaries.
- `hard` — deep reasoning and broad or subtle context. Ambiguous requirements, concurrency or state machines, security
  or git/worktree invariants, or architectural redesign where a surface fix hides regressions. A frontier reasoning
  model implements and reviews it.

Give a phase its own line whenever its cognitive load or context scope differs from the design, such as an `easy`
mechanical wiring phase inside a `medium` design or a `hard` concurrency phase inside a `medium` design. A phase without
a line inherits the design's rating, and the design replaces the proposal's rating. The `Effort:` line can sit next to
`Parallel:` in either order. An `Effort:` line after the first task is prose, not a rating. `good-vibes check` reports a
level that is not on the scale.

## Decisions

`done` copies the proposal's Context, Goals and non-goals, and Decision sections into the ADR, so the decision record
never drifts from what was agreed. It then appends the close-out's sections: Consequences, Alternatives considered,
Implementation notes, and Follow-ups. These carry what the work taught, which the proposal could not know. Each section
must exist and have content; "None." is enough. A run summary ending in `## Docs checked` adds that section last, so the
ADR keeps what the final gate judged about the docs the change touched. `done` refuses to close without a close-out
unless `--force` is passed, and then writes only the proposal's sections. The ADR's summary is the first sentence of
Decision. Its doc id is `adr-<slug>`, so it cannot collide with a doc named after the change; `done` refuses to run when
that id is already taken.
