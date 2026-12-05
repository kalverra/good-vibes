---
id: adr-release-notes-from-adrs
title: Build release notes from the ADRs
type: decision
summary: Add a release notes command that finds the ADRs added between two refs, using git rather than `closed` dates so a release holds exactly what its tag holds.
area: release
touched:
    - .agents/skills/gv-propose
    - .github/workflows
    - .goreleaser.yaml
    - GLOSSARY.md
    - internal/change
    - internal/check
    - internal/cli
    - internal/docs
    - internal/gitx
    - internal/templates
    - internal/templates/files
    - internal/templates/files/skills/propose
related:
    - agent-access
    - change-files
    - change-lifecycle
    - commands
    - doc-front-matter
    - git-hooks
    - glossary
    - living-docs
    - orchestrated-runs
    - release
closed: "2026-12-04"
---

# Build release notes from the ADRs

## Context

GoReleaser builds the changelog from commit subjects and drops commits that start with `docs:`, `test:`, `ci:`, or
`chore:`. This repo does not use those prefixes, so the filter drops nothing. A release would list hundreds of subjects
such as "Shrink the start plan characterization test". `main` has 667 commits and no tag.

The repo already has a better record. Every change closes into one ADR with a title, a one-sentence summary, a `closed`
date, an `area`, and a `replaces` list. That is what a reader of release notes wants: what changed and why, grouped by
subject.

```mermaid
flowchart LR
  COMMITS[667 commit subjects] -->|unfiltered| NOTES[release notes: noise]
  ADRS[ADRs: title, summary, area, closed] -.->|unused| NOTES
```

## Goals and non-goals

**Why now:** the first team release needs notes people will read, and every later release repeats the need.

**Success looks like:**

- One command prints notes for a range of tags, built from the ADRs that closed in that range, grouped by area.
- Each entry gives the title, the summary, and a link to the ADR.
- An ADR that replaces another says so, so a reader sees what was reversed.
- Changes marked as breaking get their own section at the top.
- The release workflow uses this output as the GitHub release body.
- Any repo using good-vibes can run the same command for its own releases.

**Non-goals:**

- Versioning or tagging. That is `release-cadence`.
- Listing commits that close no change. A small fix with no ADR does not appear.
- A `CHANGELOG.md` file. The GitHub release and the ADRs are the record.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BC[commits] --> BG[GoReleaser changelog] --> BR[release body]
  end
  subgraph After
    AT[tag range] --> AA[ADRs added in range]:::new
    AA --> AN[good-vibes release notes]:::new
    AN --> AR[release body]
  end
  classDef new stroke-width:3px
```

Add a release notes command that finds the ADRs added between two refs, using git rather than `closed` dates so a
release holds exactly what its tag holds. Add a way for a proposal to mark itself as breaking, carried into the ADR. The
release workflow passes the output to GoReleaser as the release notes.

**Why this way.** ADRs are curated, one per change, and already say why. Switching the team to conventional commits
would need a new habit and still gives one line per commit, not per change. Hand-written notes skip releases.

**Why `medium` complexity.** It joins git history with the ADR record, adds a front-matter field that flows from
proposal to ADR, and wires the release workflow.

**Why `low` risk.** It only produces text, a wrong note is easy to fix on the release page, and tests can pin the output
for a fixture repo.

## Overview

```mermaid
flowchart LR
  subgraph Before
    BC[commit subjects] --> BG[GoReleaser changelog] --> BR[release body]
  end
  subgraph After
    TAG[tag range] --> AT[ADRs added in range]
    AT --> AN[good-vibes release notes]
    PROP["proposal breaking note"] --> ADR[ADR breaking field]
    ADR --> AN
    AN --> FILE["$RUNNER_TEMP/release-notes.md"]
    FILE --> GR["GoReleaser --release-notes"]
    GR --> BODY[GitHub release body]
  end
```

## Consequences

- **Easier:** a release body now comes from curated ADRs instead of hundreds of commit subjects, so each entry has a
  title, a summary, and a stable link.
- **Easier:** a proposal can record what broke and what to do in one `breaking` sentence, and that sentence reaches the
  ADR and the Breaking section without a second place to keep in step.
- **Easier:** comparing ADR slug sets means a file move or a replace inside `replaced/` never makes an old ADR look new,
  and an old ADR with fields the current decoder rejects cannot break the command.
- **Easier:** release commands now have a `release` parent, so scheduled or other release commands can be added without
  a rename.
- **Harder:** an author who needs a breaking note must remember to set it; an unset note silently means not breaking.
- **Harder:** the tag workflow now depends on full history and tags in the checkout, and a notes error stops publishing
  before any artifact ships.
- **Harder:** there is one more command to document and one more front-matter rule for proposal authors to learn.
- **Revisit:** whether the first release body, which lists every ADR because no earlier tag exists, should be trimmed by
  hand or summarized before publishing.
- **Revisit:** whether commit-only fixes that close no change should ever appear; today they do not.
- **Revisit:** the shared decisions-root and forge-URL helpers if another release command or link surface starts
  deriving either rule again.

## Alternatives considered

- **GoReleaser's commit-subject changelog, with conventional-commit prefixes.** Rejected. It needs a new habit from
  every author, still yields one line per commit rather than per change, and the existing prefix filters matched nothing
  in this repo.
- **Hand-written release notes.** Rejected. It works once, but it skips the releases nobody remembers to write.
- **A `CHANGELOG.md` file.** Rejected. The GitHub release and the ADRs are the record; a checked-in file adds a second
  copy to keep in step.
- **`git diff --diff-filter=A` between tags.** Rejected. Rename-detection misses and bulk moves would turn old ADRs into
  new entries.
- **Filtering ADRs by `closed` date against tag dates.** Rejected. A change closed on a branch and merged after the tag
  lands in the wrong release.
- **`breaking: true` plus a section in the ADR body.** Rejected. Two places to keep in step, and the notes would have to
  parse prose. A string field carries both the signal and the fix.
- **`good-vibes docs release-notes`.** Rejected. `release` will gain siblings, and the proposal names `release notes`.
- **Writing the notes file into the checkout.** Rejected during implementation. GoReleaser refuses a dirty tree; the
  workflow writes to `$RUNNER_TEMP` instead.

## Implementation notes

- The design called for a new `gitx.FilesAt(rev, dir, withContent)`. `Repo.FilesAt(rev)` already returned a `RevFiles`
  handle, so the work landed as `RevFiles.ReadFiles(dir)`, and the design was corrected in place.
- The renderer was built once, end to end, so the Breaking section, `Replaces:` lines, tag-pinned links, warnings, and
  the empty-range line all existed before the task that was meant to add them. The later task corrected the Breaking
  bullet to use the `breaking` note instead of the summary rather than adding a second path.
- A local `goreleaser release --snapshot --skip=publish` proves the flag and config are accepted, not that GoReleaser
  reads the body. Snapshot mode never publishes, and `--release-notes` skips changelog generation, so no
  `dist/CHANGELOG.md` exists to compare. Only a real tag push exercises the publish path.
- The installed `gv-propose` skill copy was edited by hand rather than with `good-vibes update`, because a dev build
  would have rewritten its stamp to `dev-<rev>-dirty`.
- Limits: the notes list only changes that closed into an ADR, never commit-only fixes. The command walks the decisions
  tree recursively and keys by slug, so it does not build paths and works flat or nested. `docs` still never imports
  `gitx`; the CLI supplies the git reads. The runbook's preview and fix steps assume `--to HEAD`, `--from <tag>`, and
  stdout redirection keep working, so a contract change must update both steps together.
- `goreleaser check` still fails on a pre-existing `homebrew_casks.hooks.post.install` deprecation unrelated to this
  change.

## Follow-ups

- **Verify the first tagged release body.** After the next tag pushes, compare the GitHub release body with
  `good-vibes release notes --to <tag>`; edit the release page if it is wrong, and confirm the `--release-notes` file
  was read during publish. This is the one path a snapshot run cannot prove.
- **Fix the cask hook deprecation.** Move `homebrew_casks.hooks.post.install` from `system_command` to `install_steps`
  so `goreleaser check` passes again.
- **Wire tag pushes from release-cadence.** A tag pushed with `GITHUB_TOKEN` does not trigger `release.yml`; ensure
  whatever creates scheduled tags uses a token or path that fires the workflow.
- **Clear the remaining docs-lint warnings.** `build-version.md` has a short summary, `getting-started.md` exceeds the
  code-span budget, and `change-files.md` has a hand-reference warning.
- **Decide the first release's length.** With no earlier tag, `v0.1.0` lists every ADR; if the body is too long, decide
  whether the first release needs a hand-trimmed body or a shortened preview.

## Docs checked

- docs/concepts/change-lifecycle.md — updated
- docs/concepts/living-docs.md — still true: it explains the docs model, lint rules, maps, and generated regions, and
  sends the field list to the front matter reference, which this change updated. The diff adds `ParseDoc`,
  `PlanRelease`, and a decision-only `breaking` field with a lint rule. None of that changes a rule the doc states. The
  decision-only field rule follows the same shape as `closed`, `tickets`, and `builds_on`, which the doc leaves to the
  reference. Release notes read ADRs but do not alter how living docs, the ADR map, or `docs for` work.
  (docs:claude@claude-sonnet-5-5)
- docs/concepts/orchestrated-runs.md — still true: it covers the run loop, gates, worktrees, handoffs, and close-out.
  The gitx additions (`PreviousTag`, `RevFiles.ReadFiles`) serve only `good-vibes release notes` and touch no worktree,
  checkpoint, or run behavior the doc describes. `done` still folds the close-out into the ADR as before, now with one
  more copied field, and the doc states no field list. (docs:claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it describes `guide`, the stubs, repo-skill precedence, and version stamps.
  The diff adds one rule to the embedded `propose` skill text. The guide never quotes skill content, since the stub
  holds no flow text and `guide propose` prints the live text. The skill list and names are unchanged.
  (docs:claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: it says the pre-commit and pre-push checks cover proposals, designs, the TODO
  grammar, and doc lint, without listing proposal rules. The new `breaking` finding is one more proposal check that
  rides that coverage. The fast and full split, the bypass advice, and the CI job are unchanged.
  (docs:claude@claude-sonnet-5-5)
