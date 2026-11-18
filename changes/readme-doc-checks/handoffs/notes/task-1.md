## Done

- Added `Doc.NoFrontMatter` and `LoadHighLevel(path, docType)` in `internal/docs/doc.go`, and wired `Tree.scanHighLevel` in `internal/docs/tree.go` to load high-level docs with optional YAML front matter.
- Updated `lintDoc` (`internal/docs/lint.go`), `Scan.highLevelDocs` (`internal/docs/index.go`), and `docsListCmd` (`internal/cli/docs_cmds.go`) to skip front-matter-only checks and `llms.txt` / `docs list` entries when `NoFrontMatter` is true.
- Added `[docs.high_level.readme]` (`path = "README.md"`, `guard = "file"`, empty template/sections) to `internal/config/defaults.toml` and added `readme` to `amends` in `changes/readme-doc-checks/proposal.md`.
- Added unit tests in `internal/config/config_test.go`, `internal/docs/docs_test.go`, and `internal/check/check_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `[docs.high_level.readme]` is now active by default with `guard = "file"` and `path = "README.md"`, and `changes/readme-doc-checks/proposal.md` lists `readme` in `amends`, so the next phase can update `README.md` and living docs/skills under the new guard.
