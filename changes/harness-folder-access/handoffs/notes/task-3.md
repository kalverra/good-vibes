# Task 3 notes

## Done

- `docs/concepts/implement-sessions.md` gains a "Folder access" section: a session in a linked worktree can read the
  main tree but not edit it, the grant comes from the request's directory rather than a request field, and a table shows
  each harness's form (Claude's `Read(//<main>/**)`, agy's `read_file(<main>)` beside `trustedWorkspaces`, and
  `generic`'s unchanged template).
- `ARCHITECTURE.md`'s Harness adapters section now lists folder access among what an adapter hides and says it is
  derived from the request's directory by reading the worktree's git metadata.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2's docs task should add OpenCode's form and `--standalone` cost to the same "Folder access" table and section.
- The section avoids naming OpenCode as having no grant, so the phase 2 edit only adds a row and a note.

## Commit

Document harness folder access in the concept and architecture docs

The adapters now grant read-only reach into the main tree for a linked worktree, and readers need to know what each
harness emits and where the grant comes from. The docs state both without implying a request field exists.
