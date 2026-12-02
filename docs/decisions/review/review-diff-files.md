---
id: adr-review-diff-files
title: Hand reviewers the diff as files, not prompt text
type: decision
summary: Hand reviewers the diff as files, not prompt text
touched:
    - GLOSSARY.md
    - internal/config
    - internal/diffpacket
    - internal/gitx
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/orchestrate/testdata/round_trace
related:
    - commands
    - config
    - glossary
    - orchestrated-runs
area: review
closed: "2026-11-24"
---

# Hand reviewers the diff as files, not prompt text

## Context

Reviewers get the diff pasted into their prompt. Final reviewers get it inline up to 200 KB, and above that they get a
diff stat and the path to one big `final.diff`. Task and phase reviewers get it inline with no limit at all. The rules
for the verdict (where to write it, what format) come after the diff, at the end of the prompt.

A large prompt is fragile on every path it takes. The binary passes it as one argv string (`hc send`, `agy -p=`,
`claude`, `opencode`), and Linux rejects any single argv string over 128 KiB. Herdr pastes it into the agent's terminal
UI, and that UI can cut it. When it gets cut, the part lost is often the part that matters most: the instructions at the
end.

That is what happened in parlay-club run `20261124-175506-dynamic-nfl-schedule-slips`. Its `final.diff` was 201,276
bytes, 3.5 KB under the inline limit, so it went in the prompt. Antigravity's UI dropped 12,365 bytes from the middle of
the paste. The reviewer decided the verdict path and format were gone, refused to write a verdict, and every resume
re-sent the same prompt and hit the same cut. The run stalled.

```mermaid
flowchart LR
  DIFF[git diff since base] -->|up to 200 KB, or no cap for task and phase| PROMPT[one prompt: rules, diff, verdict contract last]
  PROMPT -->|one argv string| SEND[hc send or harness CLI]
  SEND -->|paste into TUI| AGENT[reviewer]
  SEND -. Linux: over 128 KiB fails .-> X1[E2BIG]
  AGENT -. TUI truncates the middle .-> X2[verdict contract seems lost, run stalls]
```

The best review tools avoid this. Codex `/review`, Claude Code `/code-review`, and `claude-code-action` keep the diff
out of the prompt. The prompt holds the target, the rubric, and the output contract, and the agent reads the diff with
its own tools. Qodo PR-Agent, which makes one-shot API calls, does inline, but it adds whole files largest first, never
cuts a file in half, and lists by name every file it left out, so the model knows what it did not see. Cursor Bugbot,
CodeRabbit, and Greptile split large reviews by file. Anthropic's long-context guidance puts documents first and the
question last; OpenAI's puts instructions at both ends.

The `change-review-cadence` ADR already lists the open question: how to review a whole-change diff above the inline
limit without the review going shallow.

## Goals and non-goals

Every run where review is the main gate now hangs on prompt size. A larger change is exactly the one that most needs a
good review, and today it is the one most likely to stall or get a shallow read.

Goals:

- A reviewer prompt stays small whatever the diff size, so no harness, terminal, or OS limit can cut it.
- The verdict contract always reaches the reviewer, no matter what else in the prompt gets cut.
- A reviewer can see the whole change at a glance and read any file's patch on its own, without paging through one huge
  file.
- Task, phase, and final reviewers all get the diff the same way, whatever its size. There is no size cutoff to guess.
- Generated files do not crowd out source. A lockfile, vendored package, or file marked generated in git attributes sits
  apart from the patches the reviewer reads. The reviewer still sees that it changed and can open its diff when it
  matters.

Non-goals:

- Splitting one review across several reviewer agents by file group. Per-file patches make that possible later; this
  change does not do it.
- Changing how the worker's prompts carry the proposal, design, and handoffs. They can also grow, but that is a separate
  problem.
- Passing prompts by file or stdin instead of argv. Small prompts make it less urgent; it can follow if a harness still
  needs it.
- Smarter diff content beyond the generated split, such as dropping delete-only hunks or adding line numbers to hunks.
- Changing the rule that skips review for a diff of only tests and docs. Generated files do not join that rule.

## Decision

Write every reviewed diff into the run folder as a **diff packet**: one patch file per changed source file, a diff of
the source files, a separate diff of the generated files, and an index that lists every file with its status and line
counts. The prompt always carries the index and the packet's path, never patch text, whatever the diff size. The
reviewer reads the patches. A tiny diff costs one extra read, and in return every reviewer works the same way and no
cutoff has to be guessed.

A file counts as generated when git attributes say so (`linguist-generated`, `linguist-vendored`, `gitlab-generated`,
from `.gitattributes`, `.git/info/attributes`, or `core.attributesFile`), when it matches a short built-in list of
common lockfiles, vendored folders, and generated extensions, when it matches a project's own list, or when its header
says so (Go's `Code generated … DO NOT EDIT.`, `@generated`). An attribute set to false wins over the built-in list, so
a project can always pull a file back into review. Generated files appear in the index, marked with the reason, and
their diff sits in its own file the reviewer opens when a source change should have regenerated them.

The verdict path and format move up, near the top of the prompt, and are repeated briefly at the end. If anything in the
middle is lost, the reviewer still knows where to write and in what shape.

```mermaid
flowchart LR
  subgraph Before
    D1[git diff] -->|inline, maybe 200 KB+| P1[prompt: rules, diff, verdict contract last]
    P1 --> A1[reviewer]
  end
```

```mermaid
flowchart LR
  subgraph After
    D2[git diff] --> CL{generated?}:::new
    GA[git attributes, built-in and project lists, headers]:::new --> CL
    CL -->|no| SRC[source patches + source diff]:::new
    CL -->|yes| GEN[generated diff]:::new
    SRC & GEN --> IDX[index: every file, generated ones marked]:::new
    IDX -->|index and packet path, always| P2[small prompt: verdict contract first and last]:::new
    P2 --> A2[reviewer]
    A2 -->|reads source patches| SRC
    A2 -.->|opens when it matters| GEN
  end
  classDef new fill:#d4f7d4,stroke:#2a2
```

This beats the alternatives:

- **Raise or lower the inline limit.** Any fixed cap is a guess about every harness's paste and argv limits. This run
  failed 3.5 KB under one.
- **Let the reviewer run `git diff` itself.** That is what Codex and Claude Code do, but it hands the base commit to the
  agent and lets it diff against the wrong thing. The binary already owns the base, so it should hand over the exact
  diff it means.
- **Keep one big diff file and point at it.** That is today's large-diff fallback. A reviewer has to page through a 200
  KB file to find one patch, and the stat alone does not say where to look.
- **Inline small diffs.** It saves one read on a tiny change, but it means two paths to keep correct and one more cutoff
  to guess. Codex and Claude Code never inline, even for small changes.
- **Drop generated files entirely, or tell the reviewer to run git for them.** Dropping them hides a missed regeneration
  or a surprise dependency bump. Running git hands the base to the agent, as above. A separate file keeps them one read
  away.
- **Fan out one reviewer per file group now.** That changes how verdicts merge and how the gate counts approvals. It is
  a bigger change, and the packet is the step it needs first.

`complexity: medium` because the change spans the three reviewer prompt kinds, their templates, the run folder, and a
generated-file rule with a clear precedence order, and must keep resumed reviewer sessions and the doc re-ask turn
pointing at the right packet. `risk: medium` because a broken prompt does not fail a test. It quietly makes reviews
worse or stalls a run, and the unit and golden tests only check prompt text, not review quality.

## Overview

Every reviewer turn now writes the diff to a packet and sends only an index and paths. The same code path serves task
reviews (`review-t<n>-a<n>`), phase reviews (`review-p<n>-a<n>`), final review rounds (`final-r<n>`), and the doc
re-ask, which reuses its round's packet.

```mermaid
flowchart TB
  D[git diff since base] --> P[Parse: one file per diff --git block]
  P --> SKIP[shouldSkipReview reads the same paths]
  P --> C{Classify}
  ATTR[git check-attr, one call] --> C
  CFG[implement.review_generated] --> C
  BUILT[built-in lockfile, vendor, build list] --> C
  HDR[first 1 KiB header marker] --> C
  C -->|source| SRC[source.diff and files/...patch]
  C -->|generated| GEN[generated.diff, absent when none]
  SRC --> IDX[index.md: status, counts, generated reason]
  GEN --> IDX
  IDX --> V[diffView: 250 index lines plus paths]
  V --> T[prompt: verdict contract first, index, contract last]
  T --> S[prompt saved beside the verdict and archived]
  S --> R[reviewer reads source.diff or one patch]
```

## Consequences

- **Easier:** a reviewer prompt stays small at any diff size, so the argv and paste limits that stalled runs stop
  deciding whether a review happens.
- **Easier:** the verdict path and format sit first and are repeated last, and a saved copy of every prompt survives a
  cut. A stalled resume lands on the same packet and the same prompt.
- **Easier:** one index shows the whole change, and one file's patch can be read without paging through a single large
  diff.
- **Easier:** generated files no longer push source out of view. They stay visible in the index with a reason, and
  `linguist-generated=false` pulls one back into review.
- **Easier:** the skip rule and the packet share one parser, and the prompt naming lives in one helper.
- **Harder:** every review pays a packet write and at least one extra read, even for a one-line change, and the run
  folder holds roughly twice the diff bytes per round.
- **Harder:** custom reviewer templates that read `.Diff` as patch text, or still use `.DiffStat`, `.DiffPath`, or
  `.LargeDiff`, fail at the first review until updated.
- **Harder:** the prompt tests pin size and layout, not review quality. A regression that makes reviewers skim still
  passes.
- **Harder:** the concept and config docs sit close to their line budgets, so more prompt or packet prose needs a budget
  raise or a cut.
- **Revisit:** the built-in generated list, especially leaving out `dist/` and `build/`. A false positive hides source,
  so the list stays short.
- **Revisit:** the 250-line index cap and source-first ordering if a large change's generated files matter more than the
  tail of its source files.
- **Revisit:** splitting a review across reviewers by file group if verdicts come back thinner or cite fewer lines.
- **Revisit:** passing prompts by file or stdin if any harness still truncates, which this change made less urgent
  rather than unnecessary.

## Alternatives considered

- **Raise or lower the inline limit.** Any fixed cap guesses at every harness's paste and argv limits; the run that
  prompted this failed 3.5 KB under the cap. Rejected in favor of no cutoff at all.
- **Inline small diffs only.** It saves one read on a tiny change but keeps two prompt paths and a cutoff to maintain.
  Reviewers now read files on every change, small or large.
- **Let the reviewer run `git diff <base>`.** That hands the base to the agent, and a worker fix round or a landing
  moves what "base" means. The binary owns the base, so it hands over the exact diff it means.
- **Keep one big diff file and point at it.** A reviewer has to page through it to find one patch, and the stat does not
  say where to look. Per-file patches under `files/` were cheaper for the reader.
- **Drop generated files, or make the reviewer run git for them.** Dropping them hides a missed regeneration or a
  surprise dependency bump; running git hands over the base. A separate `generated.diff` keeps them one read away.
- **Exclude generated files with a git pathspec.** It needs one diff call per rule, cannot express "false wins", and
  leaves no record that the files changed.
- **Per-file patches from `git diff -- <path>`.** That is one git process per file, and it can drift from the full diff
  when rename detection differs. Splitting the one diff already in hand stays byte-exact.
- **Keep `final.diff` at its old path.** It is overwritten every round, so a resumed reviewer can read a stale copy.
  Each round now gets its own stem.
- **Fan out one reviewer per file group now.** It changes how verdicts merge and how the gate counts approvals, and it
  needs per-file patches first.

## Implementation notes

- The final review keeps its `final-review-<n>.md` verdict names while its packet and prompt stem is `final-r<round>`.
  Task and phase verdicts match their stems, so the final pairing is by convention: `final-review-1.md` sits beside
  `final-r1-1.prompt.md` in `diffs/final-r1/`.
- A binary add or delete keeps status `A` or `D` and shows `bin` in the counts; only a binary modification gets the
  `Binary` status. The design named one `Binary` status, but losing whether a file appeared or vanished seemed worse.
- Status precedence is rename, add, delete, binary, mode, modified. An unknown header shape falls back to `Modified`
  rather than failing the review, and submodule and combined diffs have no dedicated fixture.
- A generated file gets no patch under `files/`; its whole patch appears only in `generated.diff`.
- `Write` clears the stem directory before writing, so rewriting a round's packet never leaves a stale patch behind.
- `Packet.Paths` reads `diff --git` blocks only. The old helper also accepted bare `---`/`+++` headers, so a header-only
  fragment now yields no paths and the review runs instead of being skipped. Every diff the runner passes in starts with
  `diff --git`.
- A failed `git check-attr` costs one warning, not the review: the packet treats all attributes as unspecified and the
  remaining classification rules still apply. Building a packet adds one git process, and none for an empty diff.

## Follow-ups

- Resume the stalled parlay-club run with the installed binary
  (`good-vibes implement dynamic-nfl-schedule-slips --resume`) and confirm the Antigravity final reviewer writes a
  verdict. The stall shape is covered by tests, but no real-harness run was recorded.
- Add the `.Diff` fields to the generated key-table descriptions for `implement.prompts.reviewer` and
  `implement.prompts.final_reviewer` in `internal/config/defaults.toml`, then run `good-vibes docs generate`. The prose
  section names the fields; the one-line table rows still do not.
- Add a parser fixture for a submodule change and a combined diff the first time one appears, and give them a real
  status if the `Modified` fallback loses something a reviewer needs.
- If verdicts get shorter or stop citing lines, partition one review across reviewer agents by file group. The per-file
  patches make that a scheduling change, not a new packet format.
