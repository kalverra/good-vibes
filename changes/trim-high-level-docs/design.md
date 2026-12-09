# Design: Trim the glossary and architecture to what planners need

## Key decisions

**Approach:** Cut both docs by hand against fixed, countable targets. A glossary term stays only if a reader meets it
outside the code: a living doc or skill uses it by name, a doc or ADR links to its anchor, or a person sees it in
command output, config, or a file they edit. Twelve terms fail and go. Every survivor shrinks to at most three sentences
plus its `_Avoid:_` line. Architecture prose keeps each section's rules and invariants and drops what its diagram labels
or a guide owns. This rules out a lint rule for code names (it cannot tell Run the domain word from `Run` the struct)
and a second, internal glossary (another file to sync, and most of the savings come from shorter definitions anyway).

**Touches:** `GLOSSARY.md`, `ARCHITECTURE.md`, the `[docs.high_level.architecture]` table in `good-vibes.toml`, and doc
comments in `internal/` for the twelve cut terms. Unchanged: what any surviving term means, every ADR, `README.md`, the
generated references, the embedded defaults and templates, and all code behavior.

**Done when:** `GLOSSARY.md` holds 87 terms and under 3,000 words. `ARCHITECTURE.md` prose is under 550 words with no
section over 10 prose lines, and the repo's cap is 10. Every cut term's fact sits in a comment beside its code. A
planner can still find every rule the architecture lists under Invariants. `good-vibes check` passes.

## Context

The glossary and architecture are guarded high-level docs. `internal/check` runs the guard on any changed high-level
doc. It passes only when an accepted active change lists the doc in `amends`. Glossary additions pass without one;
removals and rewordings do not. This change's proposal is accepted and amends both, so the guard passes for the lifetime
of the change folder.

```mermaid
flowchart LR
  EDIT[edit GLOSSARY.md or ARCHITECTURE.md] --> GUARD{high-level guard}
  GUARD -->|change lists doc in amends| PASS[pass]
  GUARD -->|no amends| FAIL[check error]
  LINT[docs lint] -->|prose lines per section| CAP[max_prose_lines]
  CAP -->|embedded default 25| ARCHDOC[ARCHITECTURE.md]
  TOML[good-vibes.toml override: 25 today, 10 after] --> CAP
```

Constraints that shape the cut:

- **Anchors linked from elsewhere must survive.** Links into `GLOSSARY.md` come from `ARCHITECTURE.md` (`starter-doc`),
  `docs/concepts/living-docs.md` (`starter-doc`), `docs/guides/agent-access.md` (`managed-copy`), and ADRs (`turn`,
  `blocker`, `lane-recorder`, `checkpoint`, `conflict-forecast`, `ship-recipe`). ADRs are out of scope, so these terms
  stay and keep their headings. `internal/docs/relocate_test.go` uses `GLOSSARY.md#turn` as fixture text, not a read of
  the real file.
- **Links inside the glossary.** Done file links `#blocker`, Generated file links `#diff-packet` and
  `#generated-region`, Budget override links `#doc-budget`, Release notes and Breaking change link `#adr`, `#area`,
  `#proposal`, and `#breaking-change`. All targets survive. May-touch policy names Turn guard, and both go.
- **Prose lines** are counted per heading of any level, as architecture-prose-budget (a `depends_on`) makes lint count
  them: visible lines only, without headings, fences, or comments. Under the old per-`##` count, Code map holds 25 lines
  and a 10-line cap cannot pass. The `max_prose_lines` key sits in `good-vibes.toml` with a comment explaining the 25;
  that comment must change with the value.
- `good-vibes.toml` has uncommitted edits in the main checkout. Edit only the `[docs.high_level.architecture]` table and
  its comment.

## Approach

### Glossary

```mermaid
flowchart TD
  TERM[each of 99 terms] --> USED{used by name in a living doc or skill,<br/>linked from any doc or ADR,<br/>or shown to a person?}
  USED -->|no: 12 terms| COMMENT[check the code comment holds its fact]
  COMMENT --> CUT[delete the term]
  USED -->|yes: 87 terms| SHORT[cut to at most 3 sentences plus _Avoid:_]
  SHORT --> OWNED{mechanic owned by a concept,<br/>reference, or code comment?}
  OWNED -->|yes| LINK[drop it, or link the owning doc]
  OWNED -->|no, and a reader needs it| KEEP[keep one sentence]
```

The twelve cuts and where each fact belongs:

| Term | Code home | Comment today |
| --- | --- | --- |
| Turn guard | `internal/orchestrate/turn.go`, `turnGuard` | Partial: add that it runs on every outcome, that a guard stop ends the run, and that a repaired turn continues with a warning |
| May-touch policy | `internal/orchestrate/turn.go`, `mayTouch` and its constructors | Complete |
| Whole-run test | `internal/testkit/testkit.go`, `WholeRun` | Complete |
| Failure fingerprint | `internal/gate/gate.go`, `Result.Fingerprint` | Check that it names dropped timing and `(cached)` markers |
| Checkpoint kind | the checkpoint kind type in `internal/orchestrate` | Find it; add the list of kinds and what a kind decides if missing |
| Materialize | `internal/orchestrate/materialize.go` | Complete |
| Time ledger | `internal/orchestrate/time_ledger.go`, `TimeLedger` | Complete |
| Usage rollup | the usage total function in `internal/orchestrate` (`BuildTimeLedger` consumes it) | Find it; add the unknown-cost, in-flight, and landed-lane rules if missing |
| Run policy | `internal/orchestrate/policy.go`, `Policy` | Complete |
| Phase state | `internal/runview/runview.go`, `PhaseState` | Add the three values if missing |
| In-flight | the in-flight usage window in `internal/orchestrate/lane.go` | Complete enough in `beginTask` |
| Review plan | `internal/orchestrate/roster.go`, `ReviewPlan` | Add the four status labels if missing |

Comment edits change no code. A term that turns out to be in a living doc after all (search by name, case-insensitive,
outside `docs/decisions/`) stays and is shortened instead; note it in the handoff.

Shortening rules for survivors:

- Lead with what the thing is, in one sentence. Then at most two sentences on what a planner must know to use the word:
  who writes it, where it lives, or the one rule that tells it from a neighbor term.
- Drop config fallbacks, lock rules, file layouts, hash details, and edge cases. A concept or reference doc owns them,
  or a code comment does.
- Keep every `_Avoid:_` line as is.
- Keep every heading text as is, so anchors do not move.
- Keep the intro paragraph's rule about adding and removing terms.

The longest entries carry most of the savings: Conflict forecast (117 words), Hold (108), Follow-up (106), Managed copy
(105), Blocker (95), Provenance trailers (84), Gate (83), Base sync (82), Managed block, Doc verdict, and Fence check
(80 each).

### Architecture

Each section keeps its diagrams untouched and its prose cut to the rules a diagram cannot draw. Target prose per
section:

| Section | Words today | Keep | Drop |
| --- | --- | --- | --- |
| Overview | 43 | All | Nothing |
| Code map | 30 | All | Nothing |
| Entry and flow | 202 | `cli` parses, calls, prints, and holds no landing state; `check` is read-only and `fix` is the one rewriter; `closing` is the one close recipe for `done` and auto-close; `upgrade` is the one unasked network read and fails closed | Per-package job lists the diagram already labels: ship's steps, publish's forge links, pre-check timing |
| Orchestration and adapters | 110 | `tui` renders drafts it does not compute; `runner` changes where a turn runs, never what runs; `herdr` absence never changes a result | The blocker and hold paragraph; link `docs/concepts/orchestrated-runs.md` |
| Storage and read models | 55 | `runview` is the one read model every view and the feed render | Interview and template detail |
| Invariants | 168 | Every ownership rule, the `done` gate, run worktree as truth, the amends guard and starter doc exemption | Final-gate docs pass mechanics beyond one clause |
| Config layering | 19 | All | Nothing |
| Lenses | 78 | A lens feeds the scaffold, `check`, and reviewers; no lenses changes nothing | Review standards stacking; link `docs/concepts/change-lifecycle.md` |
| Harness adapters | 47 | One request shape; folder access comes from the request's directory | Nothing much |
| Git and worktree safety | 62 | Stage only what a run owns; lanes land in order; base branch moves only after the gate | Sync mechanics beyond one clause |
| Herdr integration | 93 | The panel reads status and cannot mutate a run; a display failure never changes the run | Banner, Open, and Resume behavior; link `docs/guides/herdr.md` |

Total target: under 550 prose words. Then set `max_prose_lines = 10` in this repo's `[docs.high_level.architecture]`
table and rewrite its comment to say the cap keeps the doc a map. The embedded default stays at 25.

## Verification

- **Term count:** `rg -c '^## ' GLOSSARY.md` prints 87, down from 99.
- **Glossary size:** `wc -w GLOSSARY.md` prints under 3,000.
- **Definition length:** read each survivor; none has more than three sentences outside its `_Avoid:_` line.
- **Cut terms gone:** for each of the twelve, `rg -n '^## <Term>$' GLOSSARY.md` finds nothing, and
  `rg -il '<term>' docs README.md ARCHITECTURE.md .agents/skills -g '!docs/decisions/**'` finds no use that needs a
  definition.
- **Anchors intact:** `rg -o 'GLOSSARY\.md#[a-z0-9-]+' . -g '!changes/**'` lists only anchors whose headings still
  exist. This grep is the only guard: `rumdl` checks anchors within a file, not links into another file's anchors.
- **Architecture prose:** strip front matter and fences and count words. The total is under 550. `good-vibes docs lint`
  passes with the cap at 10, which proves no section exceeds 10 prose lines.
- **Invariants intact:** every rule in today's Invariants section is still stated, or drawn in its diagram.
- **Code comments:** `git diff internal/` shows comment lines only.
- **Standard:** `good-vibes fix`, then `good-vibes check`, `good-vibes docs lint --all`, and the test suite pass.

## Risks

- **A shortened definition drops a fact a planner needed.** No check catches this. The reviewer compares each old and
  new definition against the owning doc and flags any fact that now lives nowhere.
- **A cut term turns out to be in use.** A search that misses a variant spelling hides a use. The verify step searches
  case-insensitively and with hyphen or space; a missed use shows up as an undefined word in review, not a broken build.
- **The 10-line cap fails a section the trim missed.** `docs lint` fails loudly, so the gate catches it before review.
- **A later change needs more architecture prose.** It can raise the cap in the same change and say why. That is the
  push-back the cap exists for.
- **The worker rewords a heading.** The anchor moves and a link from another file breaks silently, because no check
  follows cross-file anchors. The anchor grep in Verification catches it.

## TODO

### Phase 1: Cut and shorten the glossary

Complexity: low (local prose edits against an explicit term list and sentence cap; no state or cross-package contracts)

Risk: low (one doc and comment-only code edits; an anchor grep catches moved headings, and a word count proves the
target)

- [x] Remove the twelve code-only terms from `GLOSSARY.md` (Turn guard, May-touch policy, Whole-run test, Failure
      fingerprint, Checkpoint kind, Materialize, Time ledger, Usage rollup, Run policy, Phase state, In-flight, Review
      plan). Before each removal, make sure the code comment beside its type or function holds the fact, using the table
      in the design, and add comment lines where it does not. Re-search each term in living docs first; keep and shorten
      any term that turns out to be in use, and say so in the handoff.
- [x] Shorten every remaining glossary definition to at most three sentences plus its `_Avoid:_` line, longest entries
  first, following the shortening rules in the design. Keep every heading and `_Avoid:_` line unchanged. Leave
  `GLOSSARY.md` under 3,000 words.

### Phase 2: Trim the architecture prose and tighten its cap

Complexity: low (prose cuts guided by a per-section keep and drop table; diagrams stay untouched)

Risk: low (one doc and one config value; docs lint enforces the new cap and the three new links point at files, which
the markdown check verifies)

- [x] Rewrite the prose under each `ARCHITECTURE.md` section to the keep column of the design's table, linking the
  orchestrated runs concept, the change lifecycle concept, and the Herdr guide where the table says. Leave every
  diagram and heading unchanged and total prose under 550 words.
- [x] Set `max_prose_lines = 10` in the `[docs.high_level.architecture]` table of `good-vibes.toml` and rewrite the
      comment above it to say the cap keeps the doc a map. Touch nothing else in that file. `good-vibes docs lint`
      passes.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
