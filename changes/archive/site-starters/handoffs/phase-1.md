# Phase 1: Embedded site starters

## Done

- Added `internal/templates/sites/mkdocs` and `sites/starlight` with generator config and GitHub Pages
  workflows.
- Added the site catalog, `SiteFiles`, and `SiteContent`. The content helper replaces `{{PROJECT}}` with a
  JSON-quoted project name and never runs `text/template`, so `${{ ... }}` survives.
- Added catalog, golden, quoting, and GitHub-expression tests.

## Deviations

- The starter does not write a landing page. A top-level `docs/index.md` would fail the doc type folder rule;
  the guide tells users to put a home page under a doc type.

## Open issues

- Starlight and Astro versions in `package.json` are pinned to the current majors and will need a bump.

## Files touched

- `internal/templates/site.go`
- `internal/templates/site_test.go`
- `internal/templates/sites/**`
- `internal/templates/testdata/golden/sites/**`

## Next-phase notes

- `--site` only needs `LookupSite` for validation and `SiteFiles`/`SiteContent` to write.
