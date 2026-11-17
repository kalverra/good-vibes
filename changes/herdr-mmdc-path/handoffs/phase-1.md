# Phase 1: Phase 1: Pin the renderer and its tool environment

## Done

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

## Deviations

### Task 1

The design said the fixed script "shifts its two setup parameters away". A single `shift` is what works: the script's
`$0` is the label `mmdc`, `$1` is the captured PATH, and after the shift `"$@"` is the absolute renderer plus the diagram
arguments. Shifting two would drop the renderer and `exec` would receive `-p`. The approach section now says this.

## Open issues

### Task 1

- Setup is now sensitive to PATH: rerunning it from a different environment makes the installed mod outdated, which is
  the intended refresh signal. The changed-tool-path test documents it.
- `npm`, Homebrew, and mise all work through the captured PATH; a renderer moved or removed after setup still fails with
  the existing error until setup runs again.

### Task 2

- `docs/guides/herdr.md` sits at exactly its 500-line budget override. Any further line needs a trim or a new budget
  reason.
- `good-vibes check herdr-mmdc-path` also warns that `docs/llms.txt` and `docs/decisions/llms.txt` are out of date.
  That predates this change (the last close-out did not regenerate them), and docs lint passes. Regenerating them here
  would add an unrelated diff, so they were left alone.

## Next-phase notes

### Task 1

No public Go API changed. The mod still ships the same nine files, with `main.js` written last. Live verification needs a
reopen of a document with a Mermaid fence after `good-vibes herdr setup` runs from the mise shell; do not restart Herdr.

### Task 2

No code or interface changed in this task; only comments and docs. The live check from the design still needs
`good-vibes herdr setup` run from the mise shell, then a reopen of a document with a Mermaid fence in the existing
Herdr app. Do not restart Herdr or its core.

## Files touched

- `docs/guides/herdr.md`
- `internal/herdr/install.go`
- `internal/herdr/install_internal_test.go`
- `internal/herdr/install_test.go`
- `internal/herdr/mod/mermaid.js`
- `internal/herdr/mod_mermaid_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: mod 1.5s, docs 1.4s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
