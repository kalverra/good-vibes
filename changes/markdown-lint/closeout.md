# Close-out

## Consequences

Markdown now has one standard everywhere: 120-column lines with reflowed paragraphs, a blank line after front matter,
one visible H1, and a language on every fence. A contributor, CI, and a project that `init` scaffolds all lint with the
same `rumdl.toml`.

Easier: fixing Markdown is one command (`rumdl fmt .`), a broken link or fence fails before commit, and a template
cannot rot without failing a test.

Harder: `rumdl fmt` rewrites prose line breaks, so a commit that touches Markdown carries a wider diff than the edit.
The root config and the embedded copy are two files, and editing one without the other fails the template test. Design
tasks now have to stay on one line, because reflow splits longer list items and the TODO parser reads one task per line.

## Alternatives considered

- **Relax the rules to match the current corpus.** Rejected: it would have kept 278 over-wrapped paragraphs and 82
  front-matter and heading findings as the accepted norm, and the standard would not have matched the docs' existing
  120-column shape.
- **Turn off `MD013` instead of reflowing.** Rejected: hand-wrapped prose drifts, and the repo already wrapped at 120.
  Reflow keeps the corpus uniform and makes `fmt` the fixer.
- **Run rumdl from `good-vibes check`.** Rejected: it would make the binary depend on a tool many users do not have, and
  the hook plus CI already gate the repo.
- **Drop the body H1 or the front-matter `title`.** Rejected: both are part of the docs schema and what the generated
  sites and `docs get` expect. Telling `MD025` to ignore the front-matter title fixes the conflict with no schema
  change.

## Implementation notes

- `frontmatter.Split` drops the single separator line after the closing delimiter, and `Join` writes it back. Without
  that symmetry, load-then-save added a second blank line.
- The corpus pass was large and touched Markdown that already had uncommitted work. No Go code was reformatted.
- The template lint test skips when `rumdl` is not on `PATH`, so `go test ./...` still works on a machine without it. CI
  installs the pinned version, so the guard runs on every pull request.
- rumdl is pinned to `0.3.1` while every other tool uses `latest`. A linter whose rules can change deserves a deliberate
  bump.
- lefthook's default matcher treats `*.md` as any depth, so root files and nested docs both match the hook.
- `init` writes `rumdl.toml` and ignores `.rumdl_cache/`, but it does not install rumdl. The hook fails on a machine
  without it, which is the same contract as a missing `good-vibes` binary.

## Follow-ups

- Make `good-vibes check` warn when a TODO task has a continuation line, so a reflowed task cannot be shortened
  silently.
- Scaffold a tool install path for new projects, such as a `mise.toml` with rumdl, so the hook works after `init`
  without a separate install step.
- If `changes/archive/` is ever restored, lint its artifacts then. The corpus pass covered the tree as it stood.
