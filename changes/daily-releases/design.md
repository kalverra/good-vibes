# Design: Cut a stable release daily and compute the bump from ADRs

## Key decisions

- **Approach:** Change the existing `cut-release.yml` schedule from weekly to daily (`0 14 * * *`), add an `auto` bump
  mode as the default for both scheduled runs and manual dispatches, and resolve `auto` to `minor` when
  `good-vibes release notes --to HEAD` contains a `## Breaking changes` section (otherwise `patch`). Ruled out: adding a
  canary/prerelease channel (unneeded for a solo maintainer with a small team on Homebrew) and pushing ADR parsing into
  `tools/nexttag` (would duplicate `release notes` and couple a standalone tool to `internal/docs`).
- **Touches:** `.github/workflows/cut-release.yml`, `docs/runbooks/release.md`, and `AGENTS.md`. Must not change:
  `tools/nexttag`, `.github/workflows/release.yml`, `.goreleaser.yaml`, `internal/upgrade`, `min_version` behavior, or
  the release notes format.
- **Done when:** `actionlint` and `good-vibes check daily-releases` pass, `cut-release.yml` with `dry_run: true`
  resolves `auto` to the expected bump and prints the next tag (or exits cleanly when `HEAD` is already tagged), and a
  real scheduled run cuts at most one release per day when `main` has new green commits.

## Context

The release pipeline is split across two workflows and one small Go tool:

- `.github/workflows/cut-release.yml` owns *when* and *what* to tag. Today it runs weekly (`0 14 * * 2`) with a
  hard-coded `patch` bump, checks `tools/nexttag --bump "$BUMP"` to compute the tag or exit early when `HEAD` is already
  at the latest tag, gates on green `test.yml`, `lint.yml`, and `release-check.yml` runs for `HEAD`, refuses a `patch`
  cut if `good-vibes release notes --to HEAD` contains `## Breaking changes` (skipping the check before the first `v*`
  tag), pushes the annotated tag with `GITHUB_TOKEN`, and invokes `release.yml` via `workflow_call`.
- `tools/nexttag` is a pure git/semver helper (`--bump patch|minor`). It returns `v0.1.0` when no `v*` tag is merged
  into `HEAD`, returns empty output when `commitsSince == 0`, ignores prerelease/malformed tags, and refuses `major`.
- `.github/workflows/release.yml` builds archives and updates `kalverra/homebrew-tap` via GoReleaser using the ADR
  release notes generated from the tagged source.
- `docs/runbooks/release.md` and `AGENTS.md` document the weekly schedule and the rule that breaking changes ship only
  in a hand-dispatched `minor` release.

```mermaid
flowchart LR
  CRON[weekly cron<br/>Tue 14:00 UTC] -->|BUMP=patch| CUT[cut-release.yml]
  DISP[workflow_dispatch<br/>patch or minor] --> CUT
  CUT --> NEXT[tools/nexttag]
  NEXT -->|tag| GATE[CI gate]
  GATE --> REFUSE[refuse breaking patch]
  REFUSE --> TAG[push tag]
  TAG -->|workflow_call| REL[release.yml]
```

## Approach

Keep `tools/nexttag` and `release.yml` unchanged. Update `cut-release.yml` to run daily and resolve the bump from the
ADR release notes before calling `tools/nexttag`.

### Schedule and dispatch inputs

- Change `on.schedule` from `"0 14 * * 2"` to `"0 14 * * *"` (daily at 14:00 UTC).
- Change `on.workflow_dispatch.inputs.bump` options to `[auto, patch, minor]` with `default: auto`.
- Set `BUMP: ${{ inputs.bump || 'auto' }}` on the `tag` job so scheduled runs (which carry no inputs) use `auto`.

### Bump resolution flow

Replace the late `Refuse a breaking patch` step with an earlier `Resolve bump` step that outputs `bump` (`patch` or
`minor`) for `tools/nexttag`:

```mermaid
flowchart TD
  START[Resolve bump<br/>input: auto, patch, or minor] --> CHECK_TAG{any v* tag<br/>merged into HEAD?}
  CHECK_TAG -->|no: first release| FIRST[resolved = patch<br/>nexttag yields v0.1.0]
  CHECK_TAG -->|yes| MODE{input bump}
  MODE -->|minor| OUT_MIN[resolved = minor]
  MODE -->|auto| NOTES_A[run good-vibes release notes --to HEAD]
  NOTES_A --> HAS_B1{matches<br/>^## Breaking changes$?}
  HAS_B1 -->|yes| OUT_MIN
  HAS_B1 -->|no| OUT_PAT[resolved = patch]
  MODE -->|patch| NOTES_P[run good-vibes release notes --to HEAD]
  NOTES_P --> HAS_B2{matches<br/>^## Breaking changes$?}
  HAS_B2 -->|yes| FAIL[fail: explicit patch<br/>must not ship breaking]
  HAS_B2 -->|no| OUT_PAT
  FIRST --> NEXT[tools/nexttag --bump resolved]
  OUT_MIN --> NEXT
  OUT_PAT --> NEXT
  NEXT -->|empty: HEAD at latest tag| NOOP[exit 0: nothing to release]
  NEXT -->|tag| GATE[Gate on CI<br/>test, lint, release-check]
  GATE -->|not green on schedule| SKIP[skip today, exit 0]
  GATE -->|not green on dispatch| ERR[fail loudly]
  GATE -->|green| DRY{dry_run?}
  DRY -->|true| PREVIEW[print resolved bump + tag]
  DRY -->|false| PUSH[push tag -> call release.yml]
```

Key properties of this order:

- **First release (`v0.1.0`) stays safe:** When no `v*` tag is merged into `HEAD`, `Resolve bump` skips `release notes`
  and resolves to `patch`, so existing historical `breaking` ADRs do not affect the first cut and `tools/nexttag` still
  returns `v0.1.0`.
- **No-change days exit cleanly:** When `HEAD` already carries the latest release tag, `release notes --to HEAD` sees an
  empty range (no `## Breaking changes`), `Resolve bump` outputs `patch`, and `tools/nexttag` prints nothing and exits 0
  with `"HEAD already carries the latest release tag; nothing to release."` before the CI gate runs.
- **Explicit `patch` guard stays intact:** A person who explicitly dispatches `--field bump=patch` still gets a hard
  failure if a breaking ADR is in range, preventing an accidental mislabelled patch release.
- **Dry runs preview the computed bump:** Step summaries record both the requested mode (`auto`) and resolved bump
  (`patch` or `minor`) alongside the computed tag.
- **Daily skip copy:** Update the scheduled CI-gate skip message from `"Skipped this week."` to `"Skipped today."`.

### Documentation updates

- `docs/runbooks/release.md`: update front matter `summary`, Purpose, `Cut on the schedule` (daily 14:00 UTC, `auto`
  bump), `Dispatch a cut by hand` (`auto` default, `patch`/`minor` overrides), `Breaking changes` (auto-bumps to `minor`
  on schedule and `auto` dispatch; explicit `patch` still refuses), and `Check for a stalled schedule` (flag runs older
  than ~2 days instead of ~8 days).
- `AGENTS.md`: replace the sentence
  `"A breaking change ships in a hand-dispatched minor release, never in a scheduled patch."` with the new rule that a
  breaking change bumps the next scheduled or dispatched release to `minor` automatically and never ships in a `patch`.

## Verification

- Run `actionlint`, `go test ./tools/nexttag/...`, `good-vibes docs lint`, `rumdl check`, and
  `good-vibes check daily-releases`.
- After merge, run `gh workflow run cut-release.yml --field dry_run=true` against `main` and inspect the job summary to
  confirm `auto` resolves the expected bump and prints the expected tag without pushing.
- Verify on a tagged `HEAD` (no new commits) that a dry-run dispatch prints `"nothing to release"` and skips the CI gate
  and tag push.
- Confirm `cut-release.yml` rejects `--field bump=patch` if a breaking ADR exists after a release tag, while
  `--field bump=auto` resolves to `minor`.

## Risks

- **Multi-PR breaking changes split across a daily cut:** If a breaking change lands across two merges on consecutive
  days, the daily schedule at 14:00 UTC could cut a `minor` after the first merge. Mitigation: keep each breaking change
  in one change/PR, or land follow-up commits before 14:00 UTC.
- **GitHub Actions workflow bugs are not caught by unit tests:** `actionlint` validates syntax and expressions, not
  runtime shell behavior or `GITHUB_TOKEN` permissions. Mitigation: run `dry_run: true` immediately after merge and
  retain the rollback steps in `docs/runbooks/release.md`.
- **Silent schedule stall:** GitHub still disables schedules after 60 days of repo inactivity, and a pending CI run
  skips a day quietly. Mitigation: the runbook documents checking `gh run list --workflow cut-release.yml --limit 5` if
  no cut appears for ~2 days.

## TODO

### Phase 1: Switch cut-release to a daily schedule with auto-computed bump

Complexity: low (localized workflow and documentation edits following the existing release notes and nexttag patterns,
with no Go package seams or state changes)

Risk: medium (the workflow publishes directly to GitHub Releases and Homebrew, and automated checks cover syntax via
actionlint rather than a live scheduled run)

- [x] Update `.github/workflows/cut-release.yml` to run daily at 14:00 UTC (`0 14 * * *`), add `auto` as the default
      `bump` for scheduled runs and `workflow_dispatch` (keeping `patch` and `minor` as explicit overrides), add the
      `Resolve bump` step using `good-vibes release notes --to HEAD` (skipping notes before the first `v*` tag and
      refusing breaking ranges on explicit `patch`), update the scheduled CI skip summary to `"Skipped today."`, and
      verify with `actionlint`.
- [x] Update `docs/runbooks/release.md` and `AGENTS.md` to document the daily schedule, `auto` bump default and
  overrides, automatic `minor` bumps for breaking changes, and the ~2-day stalled-schedule check, then verify with
  `good-vibes docs lint` and `rumdl check`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
