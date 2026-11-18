# Task 2 handoff

## Done

- Added an `update` paragraph to `docs/reference/commands.md` covering its refresh set, `created`/`updated`/`unchanged`
  reporting, legacy migration, the replaced hand edits, the byte-for-byte preserved project files, and the optional
  `--harness claude` relink.
- Added an "Update an existing repo" section to `docs/guides/getting-started.md` with the command, the same
  overwrite/preservation contract, and the harness flag.
- Regenerated the generated setup command table, which now lists `good-vibes update [--harness <name>]`, and refreshed
  the docs indexes; no other generated output changed.
- Ran `golangci-lint run ./... --fix`, `go test ./...`, the embedded-mod check, `docs generate --check`, `docs lint`,
  `docs fences`, and `good-vibes check update-command`; all pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The design's approach and risks still match the implementation and docs; no correction was needed.
