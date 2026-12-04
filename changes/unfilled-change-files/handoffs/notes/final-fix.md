# Final fix: point the unfilled pointer at the implement entry

## Done

- Added the `implement` refusal to its paragraph in `docs/reference/commands.md`: it refuses an unfilled proposal or design section, or a starter TODO, and names each. The pointer from `docs/reference/change-files.md` now lands on a claim that matches it.
- Trimmed nearby wording in the same paragraph to stay under the reference doc line budget, without dropping the dependency, start-screen, or `--print` behavior.
- Added `architecture` and `readme` to the proposal's `amends`, so the guarded-doc check accepts the round-1 edits to those high-level docs.

## Checks

- `good-vibes check unfilled-change-files` passes with only the open-review and pre-existing summary warnings.
- `go test ./...` passes, as do `docs generate --check`, `docs names`, and `docs fences`.

## Commit

docs(change): say implement refuses unfilled files

The change-files reference sent readers to the commands reference for `implement`, whose entry never mentioned the refusal. The added sentence closes that gap, and listing the guarded docs in `amends` lets the round-1 architecture and readme edits pass the check.
