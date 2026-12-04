---
slug: release-notes-from-adrs
run: 20261204-213825-release-notes-from-adrs
outcome: done
generated: 2026-12-04T22:23:22Z
---

# Run summary: release-notes-from-adrs

## Outcome

- Status: done
- Branch: release-notes-from-adrs
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 38m20s
- Cost: $2.57
- Fresh input tokens: 654607
- Cache read tokens: 24424831
- Cache write tokens: 524060
- Output tokens: 163727

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 4864044 | $2.10 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 20903181 | $0.47 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 12m38s | 33% |
| Worker commands | 12m13s | 32% |
| Worker other | 1m38s | 4% |
| Gate checks | 5m50s | 15% |
| Review | 3m25s | 9% |
| Other | 2m34s | 7% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -race ./...` | test | 3 | 4m44s |
| `go run ./cmd/good-vibes verify test test-runs` | other | 1 | 1m42s |
| `go run ./cmd/good-vibes verify test-runs` | other | 1 | 1m27s |
| `go run ./cmd/good-vibes verify test` | other | 1 | 20s |
| `gofmt -l internal/gitx/gitx.go internal/cli/release.go internal/docs/releasenotes.go` | lint | 1 | 19s |

Duplicate work:

- `go test -race ./...`: 3 runs, 4m44s; the gate ran `race` 4 times, 6m30s.
- `go test -short ./...`: 1 run, 16s; the gate ran `test` 3 times, 3m32s.
- `go run ./cmd/good-vibes docs generate --check`: 1 run, 3s; the gate ran `docs-generated` 4 times, 18s.
- `go run ./cmd/good-vibes docs fences`: 1 run, 3s; the gate ran `docs-fences` 4 times, 17s.
- `go run ./cmd/good-vibes docs lint`: 5 runs, 2s; the gate ran `docs` 3 times, 1s.
## Phases

### Phase 1: Carry a breaking note from proposal to ADR

Tasks:

- [x] Add `breaking` to proposal front matter with `propose --breaking`, a `check` finding that reuses the summary rule, and the `done.go` copy into a new `docs.Decision`/`FrontMatter` field that `RenderDecision` writes; lint rejects `breaking` on non-decision docs. Update `docs/reference/change-files.md` (new `### breaking` section and table row), `docs/reference/doc-front-matter.md` (field and lint rule), and the `propose` flags in `docs/reference/commands.md`.
- [x] Tell proposal authors when to set it: add one rule to the embedded `gv-propose` skill in `internal/templates/files/skills/propose` and refresh the repo's installed copy, and add a `Breaking change` term to `GLOSSARY.md` (an addition, no amendment needed).

Phase totals: 2 checkpoints, 10m51s, $0.14, 6769356 input / 37075 output / 6591654 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `breaking` to proposal front matter with `propose --breaking`, a `check` finding that reuses the summary rule, and the `done.go` copy into a new `docs.Decision`/`FrontMatter` field that `RenderDecision` writes; lint rejects `breaking` on non-decision docs. Update `docs/reference/change-files.md` (new `### breaking` section and table row), `docs/reference/doc-front-matter.md` (field and lint rule), and the `propose` flags in `docs/reference/commands.md`.

- Proposals accept a `breaking` string through `propose --breaking`, hand edits, and the scaffold template, and `check` validates it with the same one-sentence rule as `summary`.
- `done` copies the trimmed note into the ADR, `docs.FrontMatter` and `docs.Decision` carry it, and `RenderDecision` writes it.
- `docs lint` reports `breaking` on any non-decision doc.
- Updated `docs/reference/change-files.md`, `docs/reference/doc-front-matter.md`, and `docs/reference/commands.md`.

### Task 2: Tell proposal authors when to set it: add one rule to the embedded `gv-propose` skill in `internal/templates/files/skills/propose` and refresh the repo's installed copy, and add a `Breaking change` term to `GLOSSARY.md` (an addition, no amendment needed).

- Added one rule to the embedded `gv-propose` skill: set `breaking` with `--breaking <note>` or the front-matter field
  only when an upgrade needs a hand edit, and write one sentence naming what broke and the fix.
- Refreshed the installed copy at `.agents/skills/gv-propose/SKILL.md` so its body matches the template.
- Added a `Breaking change` term to `GLOSSARY.md` covering the proposal field, the ADR copy, and its place in release
  notes.

### Phase 2: Print release notes for a tag range

Tasks:

- [x] Add `good-vibes release notes --from --to` end to end: `gitx.FilesAt` and `gitx.PreviousTag`, `docs.ParseDoc`, `docs.PlanRelease` and `ReleaseNotes.Markdown` (entries by area with title, summary, and repo-relative link; slug-set difference so moves are not new; recursive walk), and the `release` parent command in `cli`. Add the command to `docs/reference/commands.md` and a `Release notes` term to `GLOSSARY.md`.
- [x] Add the Breaking section, `Replaces:` lines, forge permalinks pinned to the tag (or sha), parse warnings on stderr, and the empty-range line, with the fixture-repo CLI test.

Phase totals: 2 checkpoints, 10m11s, $0.17, 9073771 input / 44628 output / 8852936 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `good-vibes release notes --from --to` end to end: `gitx.FilesAt` and `gitx.PreviousTag`, `docs.ParseDoc`, `docs.PlanRelease` and `ReleaseNotes.Markdown` (entries by area with title, summary, and repo-relative link; slug-set difference so moves are not new; recursive walk), and the `release` parent command in `cli`. Add the command to `docs/reference/commands.md` and a `Release notes` term to `GLOSSARY.md`.

- Added `good-vibes release notes --from --to`, under a new `release` parent in the Docs help group, that prints a
  GitHub-ready body from the ADRs whose slug is absent at `--from` and present at `--to`.
- Added `gitx.PreviousTag`, which finds the tag before `--to` via `git describe --tags --abbrev=0 <rev>^`, and
  `gitx.RevFiles.ReadFiles`, which lists a folder recursively and reads every file with one `cat-file --batch`.
- Added `docs.ParseDoc`, `docs.PlanRelease`, and `docs.ReleaseNotes.Markdown`: entries group by declared area and render
  last as `Other`, sort by `closed` then slug, and stay flat or nested under the same slug set.
- Wired links through `publish.Links` pinned to the tag (or full sha when `--to` is not a tag), with repo-relative
  fallback when no forge URL resolves; parse warnings go to stderr and an empty range prints
  `No changes closed in this release.`
- Added table tests for the planner and renderer, real-repo tests for both git reads, and a fixture-repo CLI test with
  tag-pinned links, repo-relative links, an unknown ref, an empty range, and an old ADR carrying an unknown field.
- Regenerated `docs/reference/commands.md` and added the `Release notes` term to `GLOSSARY.md`.

### Task 4: Add the Breaking section, `Replaces:` lines, forge permalinks pinned to the tag (or sha), parse warnings on stderr, and the empty-range line, with the fixture-repo CLI test.

- Verified the end-to-end `good-vibes release notes` path already renders the Breaking section, `Replaces:` lines,
  tag-pinned forge permalinks (full shas when `--to` is not a tag), parse warnings on stderr, and the empty-range line,
  so no second renderer was added.
- Fixed the Breaking section to print each ADR's `breaking` note in place of its summary, so the release body says what
  broke and what to do, matching the design's output example.
- Added CLI coverage for commit-pinned links when `--to` names no tag and for a malformed ADR at `--to` that warns while
  the release still renders.
- Updated the renderer table test to pin the breaking note, including a check that the summary no longer appears in the
  Breaking bullet.

### Phase 3: Use the notes as the GitHub release body

Tasks:

- [x] Add the notes step to `.github/workflows/release.yml`, pass `--release-notes` to GoReleaser, drop the commit filters from `.goreleaser.yaml`, and prove it with a local `goreleaser release --snapshot --skip=publish` run.
- [x] Docs: update `docs/runbooks/release.md` with a preview step before tagging, where the notes come from, and how to fix a wrong note on the release page.

Phase totals: 3 checkpoints, 16m48s, $2.25, 9576941 input / 79001 output / 8815641 cache read / 524060 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add the notes step to `.github/workflows/release.yml`, pass `--release-notes` to GoReleaser, drop the commit filters from `.goreleaser.yaml`, and prove it with a local `goreleaser release --snapshot --skip=publish` run.

- Added a `Build release notes` step to `.github/workflows/release.yml` that runs the tagged source's `good-vibes
  release notes --to "$GITHUB_REF_NAME"` and writes the body to `$RUNNER_TEMP/release-notes.md`.
- Passed `--release-notes=${{ runner.temp }}/release-notes.md` to GoReleaser so the ADR notes become the GitHub release
  body.
- Dropped the `docs:`, `test:`, `ci:`, and `chore:` commit-subject filters from `.goreleaser.yaml`; only `sort: asc`
  remains, because `--release-notes` supplies the body.
- Updated the checkout comment to say full history and tags are for the notes range, not the changelog.
- Proved the config with `actionlint` and a local `goreleaser release --snapshot --clean --skip=publish
  --release-notes <file>` run, which built all four archives and the cask.

### Task 6: Docs: update `docs/runbooks/release.md` with a preview step before tagging, where the notes come from, and how to fix a wrong note on the release page.

- Added a preview step to `docs/runbooks/release.md` before tagging: `good-vibes release notes --to HEAD`, with the slug
  range explained, the `--from <tag>` override for a patch cut from a branch, and the warning to commit an ADR fix
  before tagging because the workflow reads the tagged source.
- Said where the body comes from: the workflow's `Build release notes` step runs the notes command at the tag, writes
  `$RUNNER_TEMP/release-notes.md`, and passes it to GoReleaser through `--release-notes`. The commit log no longer builds
  the body, and a notes error fails the job before publishing.
- Added a `Fix a wrong note` section: the release body and its tag-pinned links are a frozen copy, so edit the page with
  `gh release view`/`gh release edit`, fix the ADR separately for the next release, and check the notes step's log when
  the body is empty.
- Added a Verify bullet that the published body matches the preview and points at the fix section otherwise.

## Final gate

- Rounds used: 2; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/change-lifecycle.md — updated
- docs/concepts/living-docs.md — still true: it explains the docs model, lint rules, maps, and generated regions, and sends the field list to the front matter reference, which this change updated. The diff adds `ParseDoc`, `PlanRelease`, and a decision-only `breaking` field with a lint rule. None of that changes a rule the doc states. The decision-only field rule follows the same shape as `closed`, `tickets`, and `builds_on`, which the doc leaves to the reference. Release notes read ADRs but do not alter how living docs, the ADR map, or `docs for` work. (docs:claude@claude-sonnet-5-5)
- docs/concepts/orchestrated-runs.md — still true: it covers the run loop, gates, worktrees, handoffs, and close-out. The gitx additions (`PreviousTag`, `RevFiles.ReadFiles`) serve only `good-vibes release notes` and touch no worktree, checkpoint, or run behavior the doc describes. `done` still folds the close-out into the ADR as before, now with one more copied field, and the doc states no field list. (docs:claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it describes `guide`, the stubs, repo-skill precedence, and version stamps. The diff adds one rule to the embedded `propose` skill text. The guide never quotes skill content, since the stub holds no flow text and `guide propose` prints the live text. The skill list and names are unchanged. (docs:claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: it says the pre-commit and pre-push checks cover proposals, designs, the TODO grammar, and doc lint, without listing proposal rules. The new `breaking` finding is one more proposal check that rides that coverage. The fast and full split, the bypass advice, and the CI job are unchanged. (docs:claude@claude-sonnet-5-5)
