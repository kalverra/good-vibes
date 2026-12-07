## Done

- `init` writes a starter root `REVIEW.md` from `internal/templates/files/review/REVIEW.md`, skipping an existing file
  unless `--force` is set, and `uninstall` removes the unedited starter so its round trip still leaves a clean repo.
- Root `REVIEW.md` joins `standardRootMetaFiles`, so `docs lint` reports no root-doc finding for it.
- The docs tree skips any nested `REVIEW.md` by exact base name, so it needs no front matter and is not reported as a
  broken doc.
- `README.md` lists `REVIEW.md` among the files `init` scaffolds for a new repo.
- Tests cover the starter content, the skip on a second `init`, the kept hand-edited file, the root-doc exemption, the
  nested docs-tree skip, and the uninstall plan.

## Deviations

None. Uninstall needed the new starter in its plan to keep the existing round-trip test passing.

## Open issues

- The docs-tree skip matches `REVIEW.md` exactly, like `review.Load`'s base-name check. A differently cased file is
  treated as an ordinary doc.

## Next-phase notes

- `templates/files/review/REVIEW.md` is rendered by the template lint test like every other Markdown template, so keep
  it under the shared line-length rules.
- Use `templates.TemplateReview` for the starter path rather than a second string literal.

## Commit

feat(cli): scaffold REVIEW.md on init

New repos get a starter file for their own review rules, and the docs tree
ignores nested copies so they live beside the code they govern.
