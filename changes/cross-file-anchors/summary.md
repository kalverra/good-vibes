---
slug: cross-file-anchors
run: 20261209-171137-cross-file-anchors
outcome: done
generated: 2026-12-09T17:31:58Z
---

# Run summary: cross-file-anchors

## Outcome

- Status: done
- Branch: cross-file-anchors
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 2
- Checkpoints: 3
- Duration: 15m4s
- Cost: $0.99
- Fresh input tokens: 280326
- Cache read tokens: 9841043
- Cache write tokens: 134452
- Output tokens: 82514

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1439825 | $0.77 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 8898510 | $0.22 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 7m28s | 50% |
| Worker commands | 3m49s | 25% |
| Worker other | 1m8s | 7% |
| Gate checks | 46s | 5% |
| Review | 1m13s | 8% |
| Other | 40s | 4% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/orchestrate/ ./internal/cli/ -count=1` | test | 1 | 1m2s |
| `go test -short ./...` | test | 2 | 47s |
| `go run ./cmd/good-vibes verify test` | other | 2 | 31s |
| `go run ./cmd/good-vibes fix` | other | 1 | 15s |
| `go test -run TestZZRumdlParity -v ./...` | test | 2 | 9s |

Duplicate work:

- `go test -short ./...`: 2 runs, 47s; the gate ran `test` 1 time, 33s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 2 runs, 5s; the gate ran `gv-fix` 3 times, 12s.
## Phases

### Phase 1: Heading anchors in markdown

Tasks:

- [x] Add `markdown.Slug` and `markdown.Anchors` in `internal/markdown/anchors.go`, following the slug rules and fence handling in the design, with table tests built from this repo's real headings, repeats, a fenced heading, and the `rumdl` parity cases.

Phase totals: 1 checkpoints, 3m40s, $0.06, 2088895 input / 21114 output / 2013460 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `markdown.Slug` and `markdown.Anchors` in `internal/markdown/anchors.go`, following…

- Added `internal/markdown/anchors.go` with `Slug` (inline markup reduced to its text, lowercase, GitHub rune filter,
  space to hyphen without collapsing, intraword underscore kept) and `Anchors` (ATX headings outside fences, closing
  hash run stripped, `-1`/`-2` suffix on repeats, empty slugs dropped).
- Added `internal/markdown/anchors_test.go` with a `Slug` table built from this repo's real headings (`Ship recipe`,
  `` `good-vibes consult` ``, `Close-out`, `Pre-check`, `Cost & Stats`, `2. Run a change (no `init` required)`,
  non-ASCII text) and an `Anchors` table covering order, repeats, both fence styles, closing hashes, an emoji-only
  heading, and setext headings.

### Phase 2: The anchor lint rule

Tasks:

- [x] Add `Scan.lintAnchors` in `internal/docs/anchors.go` and call it from `Scan.Lint`, with the resolution, skip, decode, and severity rules from the design. Add the `anchor` row to `LintRules` after `related` and run `good-vibes fix` to regenerate the reference list. Cover the renamed-heading, skip, repeat, decode, and unscanned-target fixtures in tests, and confirm `good-vibes docs lint --all` on this repo reports no `anchor` finding.

Phase totals: 2 checkpoints, 10m38s, $0.92, 7887867 input / 57407 output / 7574037 cache read / 134452 cache write tokens

Checkpoints: task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `Scan.lintAnchors` in `internal/docs/anchors.go` and call it from `Scan.Lint`, with…

- Added `Scan.lintAnchors` in `internal/docs/anchors.go` and called it after `lintADRFolders` in `Scan.Lint`.
- Resolution follows the design: relative `.md` targets with a `#fragment` only; targets outside the project root,
  missing targets, non-Markdown files, and bare fragments are skipped; fragments are `url.PathUnescape`d and compared
  case-insensitively.
- Targets already in the scan use their stripped `Body`; targets outside it (`AGENTS.md`, files under `changes/`) are
  read from disk once, split with `frontmatter.Split`, and cached by target path.
- Decision docs always warn; living docs use `severityFor`. The message names the destination, the target path, and the
  missing anchor.
- Added the `anchor` row to `LintRules` after `related`; `good-vibes fix` regenerated the
  `docs/reference/doc-front-matter.md` list.
- Added tests for a renamed heading (changed error, untouched warn, ADR warn), skip cases, repeats and percent-decoding,
  a same-file link written with its path, and an unscanned target whose front matter comment must not become a heading.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/living-docs.md — updated
- docs/guides/markdown.md — still true: it covers the rumdl rules, how to run the linter, and where linting runs. The fix only changes how the internal `markdown.Slug` helper handles underscores in code spans. That does not change rumdl config or where it runs, and the guide describes neither. (docs:claude@claude-sonnet-5-5)
