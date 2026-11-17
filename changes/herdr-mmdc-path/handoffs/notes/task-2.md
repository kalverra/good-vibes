# Task 2 notes

## Done

- `docs/guides/herdr.md` now says setup discovers `mmdc` on the PATH of the shell that runs it, pins the absolute
  renderer and that PATH, and must run again after installing, upgrading, or moving `mmdc`, or after a package manager
  changes its PATH. A PATH that differs from the one setup last saw leaves the installed mod outdated.
- The requirements section repeats that refresh rule and keeps the missing-renderer fallback: the Document view shows
  the error and the diagram's source, and everything else works.
- `internal/herdr/mod/mermaid.js` comments explain setup-time discovery and rerun timing at the file header, on `MMDC`,
  and on `MMDC_PATH`.
- Ran the Go package tests, the embedded-mod check, lint on `internal/herdr`, and docs lint; all pass.

## Deviations

None.

## Open issues

- `docs/guides/herdr.md` sits at exactly its 500-line budget override. Any further line needs a trim or a new budget
  reason.
- `good-vibes check herdr-mmdc-path` also warns that `docs/llms.txt` and `docs/decisions/llms.txt` are out of date.
  That predates this change (the last close-out did not regenerate them), and docs lint passes. Regenerating them here
  would add an unrelated diff, so they were left alone.

## Next-phase notes

No code or interface changed in this task; only comments and docs. The live check from the design still needs
`good-vibes herdr setup` run from the mise shell, then a reopen of a document with a Mermaid fence in the existing
Herdr app. Do not restart Herdr or its core.
