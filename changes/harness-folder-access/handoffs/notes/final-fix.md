# Final fix notes

## Done

- `pathForms` in `internal/harness/access.go` is now the one helper for a folder's given and symlink-resolved
  spellings. `mainTree` calls it for the resolved main path, `agySettings` calls it for `trustedWorkspaces`, and
  `opencodeGrant` calls it for the worktree edit allow. `opencodePathForms` is gone.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Any later rule for a folder should call `pathForms` rather than re-deriving the two spellings.

## Commit

Share one path-forms helper across harness grants

Three copies of the abs-plus-resolve block let one adapter add a rule for only one spelling of a macOS path. One helper
keeps every grant covering both forms of a folder.
