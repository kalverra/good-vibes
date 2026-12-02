# Close-out

## Overview

`internal/provenance` now owns the trailer grammar for both writers and readers. Every run commit names its tasks, a
published pull request body ends in the change-level block, and two lookups read that block back: `docs for --git` per
path, and the new `docs why` per line, with an optional fetch that follows a squash commit to its task.

```mermaid
flowchart LR
  subgraph Write
    ORCH["orchestrate<br/>Task trailer"] --> COMMIT["run commits<br/>Change, ADR, Phase, Task, Ticket"]
    PB["pr-body"] --> BODY["PR body<br/>change-level trailer block"]
  end
  subgraph Read
    LINE["code line"] --> WHY["docs why"]
    WHY --> BLAME["git blame HEAD"]
    BLAME --> PARSE["provenance.Parse<br/>any line in the body"]
    PARSE --> ADR["ADR by file stem,<br/>then adr-slug id"]
    PARSE -. "squash + --fetch" .-> PR["refs/pull/N/head<br/>blame near the line"] --> TASK["task commit<br/>Task and design"]
    PATH["code path"] --> FOR["docs for --git"]
    FOR --> PARSE
  end
  COMMIT -.-> BLAME
  BODY -. "PR_BODY squash" .-> BLAME
  PUB["publish<br/>squash settings warning"] -.-> BODY
```

## Consequences

- Easier: a reader gets the change, the commit's why, the task, and the ADR behind one line, without knowing the
  history layout.
- Easier: `docs for --git` now links `--per task` and `--per phase` runs, because it reads commit bodies instead of
  relying on an ADR added in the same commit.
- Easier: a moved or renamed ADR still resolves, because a slug is looked up by ADR file stem and then by `adr-<slug>`
  id, with the path only a hint.
- Easier: the trailer vocabulary has one owner, so the orchestrate writer, `pr-body`, `gitx`, and `docs why` cannot
  drift apart.
- Easier: a squash merge on a repo set to `PR_TITLE`/`PR_BODY` keeps a readable record, and `publish` warns with the
  command that fixes the settings when it would not.
- Harder: squash repos depend on two repository settings, and a reader cannot rely on the task history surviving.
- Harder: `docs why --fetch` needs the network, matches by exact line text within 50 lines, and gives up rather than
  guess when the line moved or repeats.
- Harder: `docs for --git` reads up to 200 commit bodies instead of subjects, so a deep history costs more.
- Revisit: a large squash lists every task, so the trailer block grows with the run.
- Revisit: the squash-settings warning reaches `pr` and `pr --current` but not the landing flow, and a dry run never
  reads the settings.

## Alternatives considered

- **Keep the trailers write-only.** Rejected. Per-task and per-phase runs stay unlinked, and a squash merge leaves no
  readable link at all.
- **Require merge or rebase.** Rejected as a requirement. Teams choose their merge style; the docs recommend merge or
  rebase for the full history, and the pull request carries the record under squash.
- **Rebuild the plan from the commit that deleted the change folder.** Rejected as the main path. Under squash that
  commit never reaches the main branch, so only pull request refs and the ADR remain.
- **Store commit hashes or pull request numbers in the ADR.** Rejected. Replay and signing would churn the ADR, and the
  number is often unknown at close.
- **Parse only the final trailer block, as git does.** Rejected. GitHub's default squash message buries the trailers in
  concatenated commit messages, and many repos keep that default.
- **Use `gh` to map a squash commit to its pull request.** Rejected in favor of `git fetch refs/pull/N/head`, which
  works against any fetchable GitHub remote and needs no extra tool call.
- **Keep task text only in phase-commit bullets.** Rejected. Bullets are prose that changes with wording, and a task
  commit has none; a keyed trailer parses everywhere.
- **List every task in the pull request body.** Rejected. Reviewers read that body first, and the task is recoverable
  with `--fetch`; the body keeps change-level keys only.
- **Warn from `good-vibes check`.** Rejected. `check` runs as an offline commit hook and in CI and must not call `gh`;
  `publish` already talks to GitHub, so the warning lives there.

## Implementation notes

The plan moved in two places. The proposal put the squash-settings warning in `check`; the design moved it to `publish`
because `check` must stay offline. The design asked for a blame over `merge-base..FETCH_HEAD`; git blame accepts one
revision, so the code blames `FETCH_HEAD` and rejects a hit at the merge base or an ancestor of it, which gives the same
range. The final review also pulled `docs why` and `gitx` onto `provenance.Parse` and `IsTrailerLine`, removing their
own copies of the grammar.

Limits a user will hit:

- `docs why` blames `HEAD` only, so the line must be committed, and a squash commit answers with the change and ADR
  until `--fetch` reaches the task.
- `--fetch` writes the shared `FETCH_HEAD`, so two runs in one repository can race; a successful fetch prints nothing
  extra in text, and `--json` carries the `fetch` details.
- The `pr` hint appears only when the subject ends in `(#N)`; `--remote` is ignored without `--fetch`.
- A commit with only `Task` or `Phase` trailers still falls back to the path's `docs for` matches, because the fallback
  keys on `Change` or `ADR`.
- The PR body's `ADR` trailer names the record path even for an active change, so a squash before close can point at a
  file that does not exist yet.
- `docs for --git` returns every slug it parses; the docs layer drops the ones that resolve to no ADR, so any other
  caller must filter too.
- Only GitHub answers `SquashSettings`; another provider must return `ok = false` to stay silent.

## Follow-ups

- Surface `Result.Warnings` in the landing flow, which calls `publishSingleRun` without printing them, so a squash
  setting that buries the record is reported wherever a pull request is published.
- Cap the number of `Task` trailers a squash commit carries, or summarize past a threshold, so a large run does not
  bury the change-level record.
- Skip or mark the `ADR` trailer in a PR body when the record path does not exist yet, so a squash before close never
  names a missing file.
- Add a revision or range argument to `docs why`, so an agent can ask about a line at a ref other than `HEAD` without
  checking the ref out.
- Fetch pull request heads into a per-run `FETCH_HEAD` substitute, or serialize the fetch, so concurrent `docs why
  --fetch` runs cannot race.
- Measure `docs for --git` on this repository's full history and lower the 200-commit scan if reading bodies pushes the
  command past a comfortable time.
- Reject `--remote` without `--fetch` instead of ignoring it, so a typo in a flag name does not pass silently.
