# Close-out

## Overview

Every reviewer turn now writes the diff to a packet and sends only an index and paths. The same code path serves task
reviews (`review-t<n>-a<n>`), phase reviews (`review-p<n>-a<n>`), final review rounds (`final-r<n>`), and the doc re-ask,
which reuses its round's packet.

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
- `Packet.Paths` reads `diff --git` blocks only. The old helper also accepted bare `---`/`+++` headers, so a
  header-only fragment now yields no paths and the review runs instead of being skipped. Every diff the runner passes
  in starts with `diff --git`.
- A failed `git check-attr` costs one warning, not the review: the packet treats all attributes as unspecified and the
  remaining classification rules still apply. Building a packet adds one git process, and none for an empty diff.

## Follow-ups

- Resume the stalled parlay-club run with the installed binary (`good-vibes implement dynamic-nfl-schedule-slips
  --resume`) and confirm the Antigravity final reviewer writes a verdict. The stall shape is covered by tests, but no
  real-harness run was recorded.
- Add the `.Diff` fields to the generated key-table descriptions for `implement.prompts.reviewer` and
  `implement.prompts.final_reviewer` in `internal/config/defaults.toml`, then run `good-vibes docs generate`. The prose
  section names the fields; the one-line table rows still do not.
- Add a parser fixture for a submodule change and a combined diff the first time one appears, and give them a real
  status if the `Modified` fallback loses something a reviewer needs.
- If verdicts get shorter or stop citing lines, partition one review across reviewer agents by file group. The
  per-file patches make that a scheduling change, not a new packet format.
