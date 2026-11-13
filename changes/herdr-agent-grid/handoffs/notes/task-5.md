# Task 5

## Done

- Removed `c.writePanelPointer(ui)`, `writePanelPointer`, and `showsPanelPointer` from `internal/cli/implement.go` so runs in the app no longer print a panel pointer line.
- Deleted `TestShowsPanelPointer` in `internal/cli/implement_internal_test.go` and `TestImplementPlainRunInsideAppPointsAtPanel` / `TestImplementPlainRunOutsideAppOmitsPanelPointer` in `internal/cli/herdr_test.go`.
- Added terminal cases to `TestResolveUI` in `internal/cli/implement_internal_test.go` verifying that `auto` resolves to `dashboard` in the app (`RunnerHerdr` on a terminal) and `--ui plain` still resolves to `plain`.
- Verified `go test ./internal/cli/...` and `golangci-lint run ./internal/cli/...` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
