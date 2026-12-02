---
slug: commit-provenance
run: 20261202-172903-commit-provenance
outcome: done
generated: 2026-12-02T20:35:09Z
---

# Run summary: commit-provenance

## Outcome

- Status: done
- Branch: commit-provenance
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 5
- Checkpoints: 8
- Duration: 2h25m
- Cost: $1.70
- Fresh input tokens: 873222
- Cache read tokens: 26403246
- Cache write tokens: 142801
- Output tokens: 205906

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 1178391 | $1.05 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 26446784 | $0.65 |

## Phases

### Phase 1: Write provenance trailers from one place

Tasks:

- [x] Add `internal/provenance` with the trailer keys, `Format`, `Parse` (every line, list markers allowed, deduped), and `PRNumber`, and switch the orchestrate commit formatter to build `provenance.Trailers` and call `Format`, with byte-identical output for existing goldens.
- [x] Write a `Task: <n> (<first sentence>)` trailer on task commits, one per task on phase and squash commits, none on final and close commits or when `Checkpoint.Task` is 0. Update the commit section of `docs/concepts/orchestrated-runs.md` and add a **Provenance trailers** term to `GLOSSARY.md`.

Phase totals: 2 checkpoints, 35m35s, $0.14, 5624038 input / 40746 output / 5445254 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/provenance` with the trailer keys, `Format`, `Parse` (every line, list markers allowed, deduped), and `PRNumber`, and switch the orchestrate commit formatter to build `provenance.Trailers` and call `Format`, with byte-identical output for existing goldens.

- Added `internal/provenance` with the `Change`, `ADR`, `Phase`, `Task`, and `Ticket` keys, `Trailers` and `Task` types,
  `Format`, `Parse`, and `PRNumber`.
- `Format` emits the trailer block in key order, skips empty values, and dedupes values and task numbers.
- `Parse` scans every line for a trailer, allows leading list markers and indentation, and dedupes values in order.
- `PRNumber` reads the last trailing `(#123)` on a subject.
- Reworked `orchestrate`'s commit formatter to build `provenance.Trailers` and call `provenance.Format`; existing commit
  messages are byte-identical.

### Task 2: Write a `Task: <n> (<first sentence>)` trailer on task commits, one per task on phase and squash commits, none on final and close commits or when `Checkpoint.Task` is 0. Update the commit section of `docs/concepts/orchestrated-runs.md` and add a **Provenance trailers** term to `GLOSSARY.md`.

- `orchestrate` builds one `provenance.Task` per task checkpoint from `Checkpoint.Task` and `Checkpoint.Message`.
- Task commits write one `Task` trailer, phase commits one per constituent task, and squash commits every task.
- Task text drops backticks, keeps the first sentence, and caps at 60 runes on a word boundary with `...`.
- Final and close commits, and checkpoints with no task number, write no `Task` trailer.
- Documented the line in the commit section of `docs/concepts/orchestrated-runs.md` and added the **Provenance
  trailers** term to `GLOSSARY.md`.

### Phase 2: Read trailers in history lookups

Tasks:

- [x] Make `DecisionSlugsForPaths` read commit bodies and add slugs from `provenance.Parse` (changes and ADR file stems), and make `AddHistoryMatches` resolve a slug by file stem, then by `adr-<slug>` id. Cover per-task, per-phase, squash-merged, and moved-ADR fixture repos, and update the `docs for` entry in `docs/reference/commands.md`.

Phase totals: 1 checkpoints, 15m41s, $0.07, 2442521 input / 22544 output / 2348816 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Make `DecisionSlugsForPaths` read commit bodies and add slugs from `provenance.Parse` (changes and ADR file stems), and make `AddHistoryMatches` resolve a slug by file stem, then by `adr-<slug>` id. Cover per-task, per-phase, squash-merged, and moved-ADR fixture repos, and update the `docs for` entry in `docs/reference/commands.md`.

- `DecisionSlugsForPaths` now reads each commit's body and adds change slugs from `provenance.Parse`, plus the file
  stem of every parsed `ADR` path, alongside the same-commit ADR and subject matches.
- `commitsForPaths` reads `%H%x00%s%x00%B%x1e`, so records keep a body without splitting on blank lines.
- `AddHistoryMatches` resolves a slug by ADR file stem first, then by the ADR's `adr-<slug>` id, and passes both kinds
  of slug to the history callback so a moved ADR still matches a subject.
- Fixture tests cover per-task, per-phase, squash-merged, moved-ADR, and prose bodies in `gitx`; `docs` tests pin the
  moved-ADR id fallback and the stem-first order; a `cli` test runs `docs for --git` on a moved ADR.
- The `docs for` entry in `docs/reference/commands.md` explains body trailers and slug resolution. Two nearby
  paragraphs were trimmed to keep the reference doc inside its line budget.

### Phase 3: Answer why a line exists

Tasks:

- [x] Add `gitx.BlameLine` and `gitx.CommitMessage`, and add `good-vibes docs why <path>:<line> [--json]` printing the commit, why, change, task, ADR (with summary, id, and replaced-by), and a `design` line when the commit's tree or its first parent's still holds the change folder; fall back to `docs for` matches with no trailers. Document it in `docs/reference/commands.md`.

Phase totals: 1 checkpoints, 16m57s, $0.12, 5881744 input / 34339 output / 5721300 cache read / 0 cache write tokens

Checkpoints: task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `gitx.BlameLine` and `gitx.CommitMessage`, and add `good-vibes docs why <path>:<line> [--json]` printing the commit, why, change, task, ADR (with summary, id, and replaced-by), and a `design` line when the commit's tree or its first parent's still holds the change folder; fall back to `docs for` matches with no trailers. Document it in `docs/reference/commands.md`.

- Added `gitx.BlameLine` (`BlameHit` with commit, original path and line, and line text) and `gitx.CommitMessage`
  (subject plus body) in `internal/gitx/blame.go`, with fixture tests.
- Added `good-vibes docs why <path>:<line> [--json]`, which prints the blamed commit, its prose, `Change`, `Task`, and
  `ADR` details (path, id, summary, replaced-by), plus a `design` line when the commit or its first parent still holds
  the change folder.
- A commit with no `Change` or `ADR` trailer falls back to the path's `docs for` matches under a `fallback docs for`
  heading, in text and JSON.
- Documented the command and its JSON fields in `docs/reference/commands.md`, raised that doc's line budget, and
  regenerated the docs command table.

### Phase 4: Make the squash commit carry the record

Tasks:

- [x] End `RenderPRBody` output with a `provenance.Format` block filled from the run or the change record and proposal front matter, in both `pr-body` and `publish`.
- [x] Add `SquashSettings` to the publish provider, implement it for GitHub with `gh api`, and have `publish` warn once with the fix command when squash is allowed and the title and message are not `PR_TITLE` and `PR_BODY`. Document the recommended settings, and that merge and rebase keep the full per-task history, in the publish section of `docs/reference/commands.md` and in `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 31m21s, $0.09, 2929565 input / 24467 output / 2799714 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: End `RenderPRBody` output with a `provenance.Format` block filled from the run or the change record and proposal front matter, in both `pr-body` and `publish`.

- `change.RenderPRBody` now takes a `provenance.Trailers` and appends `provenance.Format` as its last section, after
  the footer and separated by one blank line. An empty block adds nothing, so a record with no facts renders as before.
- `cli.prBodyTrailers` fills the block from the record (`Change`, `ADR`) and the proposal front matter (`Ticket`),
  with each field overridden by the run when one exists. `pr-body` passes no run; `publish` passes its run and reads
  the record and proposal from the pushed revision through `gitx.FilesAt`.
- `change.ReadProposalMeta` reads only a proposal's front matter through a `FileSource`, returning an empty `Meta` for a
  missing proposal so a closed change whose folder is gone still renders, and an error for a present but malformed one.
- Tests pin the block after the footer in the renderer, a record-plus-proposal ticket in `pr-body`, a run-supplied
  ticket in `publish`, and that the ADR path stays in the trailer block when no GitHub URL omits the footer link.
- The `pr-body` entry in `docs/reference/commands.md` and the commit-trailer passage in
  `docs/concepts/orchestrated-runs.md` say the body closes with the change-level block.

### Task 6: Add `SquashSettings` to the publish provider, implement it for GitHub with `gh api`, and have `publish` warn once with the fix command when squash is allowed and the title and message are not `PR_TITLE` and `PR_BODY`. Document the recommended settings, and that merge and rebase keep the full per-task history, in the publish section of `docs/reference/commands.md` and in `docs/concepts/orchestrated-runs.md`.

- The publish provider interface gained `SquashSettings(ctx, dir) (SquashSettings, bool, error)`, and
  `GitHubProvider` reads `allow_squash_merge`, `squash_merge_commit_title`, and `squash_merge_commit_message` with
  `gh api repos/{owner}/{repo}`.
- `publish.Publish` asks once per non-dry-run publish, adds one warning to `Result.Warnings` when squash is allowed and
  the title or message is not `PR_TITLE`/`PR_BODY`, and the existing result printer writes it to stderr with the
  `gh api -X PATCH` command that fixes the settings.
- Tests cover the GitHub read and its silent read failure, the warning combinations, one warning per publish, and the
  warning reaching `good-vibes pr` output.
- `docs/reference/commands.md` and `docs/concepts/orchestrated-runs.md` give the recommended settings, the fix command,
  and note that merge and rebase keep every per-task commit and its `Task` trailer.

### Phase 5: Follow a squash commit to its task

Tasks:

- [x] Add `--fetch` and `--remote` to `docs why`: when the blamed commit has a PR number, fetch `refs/pull/N/head` into `FETCH_HEAD` only, blame the path over `merge-base..FETCH_HEAD`, match the line by text within 50 lines, and print the task commit's why, `Task`, and design; on any miss or fetch error, say why and print the offline answer. Document the flag in `docs/reference/commands.md`.

Phase totals: 2 checkpoints, 35m24s, $1.26, 10265769 input / 78932 output / 9861774 cache read / 142801 cache write tokens

Checkpoints: task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add `--fetch` and `--remote` to `docs why`: when the blamed commit has a PR number, fetch `refs/pull/N/head` into `FETCH_HEAD` only, blame the path over `merge-base..FETCH_HEAD`, match the line by text within 50 lines, and print the task commit's why, `Task`, and design; on any miss or fetch error, say why and print the offline answer. Document the flag in `docs/reference/commands.md`.

- `docs why` gained `--fetch` and `--remote`. When the blamed commit's subject ends in `(#N)`, it fetches
  `refs/pull/N/head` from the remote into `FETCH_HEAD` only, with no branch or remote-tracking ref.
- `gitx.FetchRef` performs the fetch, `gitx.MergeBase` returns the squash's divergence point, and
  `gitx.BlameNear` matches the line by exact text within 50 lines of the squash line and rejects a hit that belongs to
  the merge base or an earlier commit.
- A unique hit is re-read as the task commit, so the answer prints that commit's prose, `Change`, `Task`, `ADR`, and
  `design`, with the same text and JSON shape as the offline answer. JSON adds `fetch` with `pr`, `remote`, `commit`,
  `task`, and a `reason` on a fallback.
- A missing or repeated line, a line that stays on the base, a fetch failure, a merge-base failure, and a commit with
  no pull request number each print a `fetch` line with the reason and then the offline answer.
- Tests cover the fetch happy path over a local bare remote with a shifted base, the one-ref write, the duplicate,
  out-of-window, and fetch-failure fallbacks, no PR number, and the JSON field. `docs/reference/commands.md` documents
  the flags and raises its line budget.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/living-docs.md — still true: it says `docs for` matches ADRs via `touched`, `related`, or git history, which still holds; trailer and id details live in the commands reference. (claude@claude-opus-5-5)
- docs/reference/doc-front-matter.md — still true: the diff reads the existing `id` field for `adr-<slug>` resolution and adds no front matter field or lint rule. (claude@claude-opus-5-5)
- docs/reference/run-state.md — still true: the commit formatter reads `Checkpoint.Task` and `Checkpoint.Message` it already saved; the run record, blocker fields, and read model are unchanged. (claude@claude-opus-5-5)
