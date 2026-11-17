# Task 1 notes

## Done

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

## Deviations

The design said the fixed script "shifts its two setup parameters away". A single `shift` is what works: the script's
`$0` is the label `mmdc`, `$1` is the captured PATH, and after the shift `"$@"` is the absolute renderer plus the diagram
arguments. Shifting two would drop the renderer and `exec` would receive `-p`. The approach section now says this.

## Open issues

- Setup is now sensitive to PATH: rerunning it from a different environment makes the installed mod outdated, which is
  the intended refresh signal. The changed-tool-path test documents it.
- `npm`, Homebrew, and mise all work through the captured PATH; a renderer moved or removed after setup still fails with
  the existing error until setup runs again.

## Next-phase notes

No public Go API changed. The mod still ships the same nine files, with `main.js` written last. Live verification needs a
reopen of a document with a Mermaid fence after `good-vibes herdr setup` runs from the mise shell; do not restart Herdr.
