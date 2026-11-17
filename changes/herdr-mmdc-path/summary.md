---
slug: herdr-mmdc-path
run: 20261117-213559-herdr-mmdc-path
outcome: done
generated: 2026-11-17T21:57:58Z
---

# Run summary: herdr-mmdc-path

## Outcome

- Status: done
- Branch: herdr-mmdc-path
- Close-out: drafted
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 3
- Duration: 16m42s
- Cost: $0.21
- Fresh input tokens: 229008
- Cache read tokens: 7479754
- Cache write tokens: 0
- Output tokens: 78611

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 7787373 | $0.21 |

## Phases

### Phase 1: Pin the renderer and its tool environment

Tasks:

- [x] Extend Herdr setup to pin mmdc's absolute path and the setup PATH, use them for Mermaid rendering with safe positional arguments, retain the missing-renderer fallback, and cover pinning, dependency lookup, state, and installer regressions.
- [x] Docs: update `docs/guides/herdr.md` and the Mermaid source comments to explain setup-time discovery and when to rerun setup, then run the Go, mod, docs, and affected-app checks.

Phase totals: 3 checkpoints, 15m39s, $0.19, 7340676 input / 71359 output / 7138748 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Extend Herdr setup to pin mmdc's absolute path and the setup PATH, use them for Mermaid rendering with safe positional arguments, retain the missing-renderer fallback, and cover pinning, dependency lookup, state, and installer regressions.

- Replaced `pinBinary` with `pinConst`, a marker-anchored helper that rewrites any marked JavaScript constant line with a
  JSON-quoted value; an empty value keeps the embedded default.
- Added `MMDC` and `MMDC_PATH` constants to `mermaid.js`; setup pins mmdc's absolute path and the PATH it ran with when
  `LookPath` finds the renderer, and leaves both defaults when it does not.
- Rendering keeps one `runMMDC` helper: the bare direct call when no PATH was captured, and a fixed `sh -c` script that
  exports the captured PATH and runs the absolute renderer with the diagram arguments as positional parameters otherwise.
- Added Go tests for the pin helper (ordinary text, quotes, empty value), marker presence, pinned and default installs,
  PATH-change outdated state, and a node-driven test that installs the real mod and renders through a renderer shim whose
  helper only exists on the captured PATH, with spaces and metacharacters in the diagram paths.
- Updated `docs/guides/herdr.md` so the requirement and diagram sections say setup pins the renderer and its PATH.

### Task 2: Docs: update `docs/guides/herdr.md` and the Mermaid source comments to explain setup-time discovery and when to rerun setup, then run the Go, mod, docs, and affected-app checks.

- `docs/guides/herdr.md` now says setup discovers `mmdc` on the PATH of the shell that runs it, pins the absolute
  renderer and that PATH, and must run again after installing, upgrading, or moving `mmdc`, or after a package manager
  changes its PATH. A PATH that differs from the one setup last saw leaves the installed mod outdated.
- The requirements section repeats that refresh rule and keeps the missing-renderer fallback: the Document view shows
  the error and the diagram's source, and everything else works.
- `internal/herdr/mod/mermaid.js` comments explain setup-time discovery and rerun timing at the file header, on `MMDC`,
  and on `MMDC_PATH`.
- Ran the Go package tests, the embedded-mod check, lint on `internal/herdr`, and docs lint; all pass.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: it describes the runner's settle behavior (idle report, child-process wait, quiet window) and nothing about Mermaid or mod pinning. The `settle_test.go` edit only changes how the test scripts the agent's wake, and runner behavior is unchanged. (claude@claude-sonnet-5-5)
